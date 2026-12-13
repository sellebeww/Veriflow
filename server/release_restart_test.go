// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Vassel Goleyu

package server

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"github.com/jackc/pgx/v5"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"veriflow/core/bundle"
	cstate "veriflow/core/lifecycle"
	"veriflow/core/quicknet"
	"veriflow/core/rules"
	"veriflow/core/types"
	"veriflow/server/store"
)

func TestReleaseRestart(t *testing.T) {
	if os.Getenv("VERIFLOW_RELEASE_RESTART") != "1" {
		t.Skip("VERIFLOW_RELEASE_RESTART is unset")
	}
	db, s := lifecycleStore(t)
	ctx, cancel := context.WithTimeout(t.Context(), 75*time.Second)
	defer cancel()
	dir := t.TempDir()
	binary := filepath.Join(dir, "veriflow-server")
	cmd := exec.CommandContext(ctx, "go", "build", "-trimpath", "-o", binary, "./cmd/veriflow-server")
	cmd.Dir = ".."
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("server build: %v %s", err, output)
	}
	cfg := db.Config().ConnConfig
	login := "release_" + randomHex(8)
	password := randomHex(24)
	// Both values are generated ASCII identifiers for this disposable cluster.
	_, err := db.Exec(ctx, fmt.Sprintf("CREATE ROLE %s LOGIN PASSWORD '%s' IN ROLE veriflow_app", pgx.Identifier{login}.Sanitize(), password))
	requireOK(t, err)
	t.Cleanup(func() {
		cleanup, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_, err := db.Exec(cleanup, "DROP ROLE "+pgx.Identifier{login}.Sanitize())
		if err != nil {
			t.Error(err)
		}
	})
	base := url.URL{Scheme: "postgres", Host: net.JoinHostPort(cfg.Host, strconv.Itoa(int(cfg.Port))), Path: "/" + cfg.Database,
		User: url.UserPassword(login, password)}

	const actor = "restart-owner"
	requireOK(t, s.CreateOrganizer(ctx, actor, "restart@example.invalid", "test-password-hash"))
	sel, err := s.CreateSelection(ctx, store.NewSelection{ID: "restart", OrganizerID: actor, Slug: "restart"})
	requireOK(t, err)
	closeAt, _ := quicknet.TimeOf(9999979)
	reviewAt, _ := quicknet.TimeOf(9999980)
	resultAt, _ := quicknet.TimeOf(10000000)
	r := types.Rules{V: 1, Selection: sel.ID, PublicKey: sel.PublicKey, Tracks: []types.Track{{ID: "a", Name: "Umum", Quota: 1}},
		Order: []string{"a"}, Eligibility: map[string][]types.Predicate{"a": {}}, Ranking: map[string][]types.RankKey{"a": {}}, Reasons: []string{"syarat"},
		OpensAt: closeAt - 600, ClosesAt: closeAt, VerificationClosesAt: reviewAt, Randomness: types.RoundRef{ChainHash: rules.QuicknetChainHash, Round: 10000000}}
	setTime := func(at int64) {
		_, err := db.Exec(ctx, "UPDATE public.test_clock SET second=$1", at)
		requireOK(t, err)
	}
	setTime(r.OpensAt - 1)
	requireOK(t, s.SaveRules(ctx, actor, sel.ID, r))

	var childNumber int
	const keyByte = 42
	master := base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{keyByte}, 32))
	client := &http.Client{Timeout: 2 * time.Second}
	type child struct {
		process       *exec.Cmd
		log           *os.File
		address, name string
	}
	launch := func(maxRound int64) child {
		t.Helper()
		childNumber++
		name := fmt.Sprintf("release-restart-%d", childNumber)
		var replay []byte
		for _, round := range []int64{9999979, 9999980, 10000000} {
			if round > maxRound {
				break
			}
			raw, err := os.ReadFile(fmt.Sprintf("../spec/vectors/drand/quicknet-round-%d.json", round))
			requireOK(t, err)
			replay = append(replay, bytes.TrimSpace(raw)...)
			replay = append(replay, '\n')
		}
		fixture := filepath.Join(dir, name+".rounds")
		requireOK(t, os.WriteFile(fixture, replay, 0600))
		file, err := os.Create(filepath.Join(dir, name+".log"))
		requireOK(t, err)
		listener, err := net.Listen("tcp", "127.0.0.1:0")
		requireOK(t, err)
		address := listener.Addr().String()
		requireOK(t, listener.Close())
		conn := base
		conn.RawQuery = url.Values{"application_name": {name}, "sslmode": {"disable"}}.Encode()
		command := exec.CommandContext(ctx, binary)
		command.Env = append(os.Environ(), "VERIFLOW_ENV=development", "VERIFLOW_MODE=simulation",
			"VERIFLOW_HTTP_ADDR="+address, "VERIFLOW_REPLAY="+fixture, "VERIFLOW_DATABASE_URL="+conn.String(), "VERIFLOW_MASTER_KEY="+master)
		command.Stdout, command.Stderr = file, file
		requireOK(t, command.Start())
		t.Cleanup(func() {
			if command.ProcessState == nil {
				_ = command.Process.Kill()
				_ = command.Wait()
				_ = file.Close()
			}
		})
		deadline := time.Now().Add(8 * time.Second)
		for time.Now().Before(deadline) {
			reply, err := client.Get("http://" + address + "/healthz")
			if err == nil {
				_ = reply.Body.Close()
				if reply.StatusCode == 204 {
					return child{command, file, address, name}
				}
			}
			time.Sleep(40 * time.Millisecond)
		}
		output, _ := os.ReadFile(file.Name())
		t.Fatalf("server did not become healthy: %s", output)
		return child{}
	}
	kill := func(c child) {
		t.Helper()
		requireOK(t, c.process.Process.Kill())
		if err := c.process.Wait(); err == nil {
			t.Fatal("server exited cleanly after kill")
		}
		requireOK(t, c.log.Close())
		output, err := os.ReadFile(c.log.Name())
		requireOK(t, err)
		for _, needle := range []string{master, password, cfg.Password, "PHASE9_RESTART_PRIVATE", "PHASE9_RESTART_SECRET"} {
			if needle != "" && strings.Contains(string(output), needle) {
				t.Fatal("a server log contains protected input")
			}
		}
	}
	expectStatus := func(c child, status string) {
		t.Helper()
		deadline := time.Now().Add(8 * time.Second)
		for time.Now().Before(deadline) {
			reply, err := client.Get("http://" + c.address + "/api/v1/s/restart")
			if err == nil {
				var summary store.Summary
				decodeErr := json.NewDecoder(reply.Body).Decode(&summary)
				_ = reply.Body.Close()
				if reply.StatusCode == 200 && decodeErr == nil && summary.Status == status {
					return
				}
			}
			time.Sleep(40 * time.Millisecond)
		}
		t.Fatalf("could not observe %s from %s", status, c.name)
	}
	current := launch(9999979)
	draftBefore, err := s.DraftRules(ctx, actor, sel.ID)
	requireOK(t, err)
	kill(current)

	current = launch(9999979)
	draftAfter, err := s.DraftRules(ctx, actor, sel.ID)
	requireOK(t, err)
	draft, err := s.Owned(ctx, actor, sel.ID)
	requireOK(t, err)
	if draft.Status != cstate.Draft || !bytes.Equal(draftBefore, draftAfter) {
		t.Fatal("draft changed after server restart")
	}
	requireOK(t, s.LockRules(ctx, actor, sel.ID, ""))
	expectStatus(current, cstate.Locked)
	kill(current)

	setTime(r.OpensAt)
	current = launch(9999979)
	expectStatus(current, cstate.Open)
	// PostgreSQL disconnects all connections held by this process. Its pool
	// must reconnect and the registration must succeed without a restart.
	var terminated int
	requireOK(t, db.QueryRow(ctx, `WITH targets AS MATERIALIZED (
   SELECT pid FROM pg_stat_activity WHERE application_name=$1 AND datname=current_database() AND pid<>pg_backend_pid()
  ) SELECT count(*) FROM targets WHERE pg_terminate_backend(pid)`, current.name).Scan(&terminated))
	if terminated < 1 {
		t.Fatal("no database connections were actually cut")
	}
	owner := strings.Repeat("a", 64)
	input := fmt.Sprintf(`{"track":"a","attrs":{},"owner":%q,"full_name":"PHASE9_RESTART_PRIVATE","contact":"restart@example.invalid","unique_id":"restart-id"}`, owner)
	var receipt store.Registration
	for i := range 12 {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://"+current.address+"/api/v1/s/restart/register", strings.NewReader(input))
		requireOK(t, err)
		req.Header.Set("Idempotency-Key", "phase9-restart")
		reply, err := client.Do(req)
		requireOK(t, err)
		if reply.StatusCode == 200 {
			requireOK(t, json.NewDecoder(reply.Body).Decode(&receipt))
			requireOK(t, reply.Body.Close())
			break
		}
		requireOK(t, reply.Body.Close())
		if reply.StatusCode != 500 || i == 11 {
			t.Fatalf("server did not recover after DB disconnection: %d", reply.StatusCode)
		}
		time.Sleep(100 * time.Millisecond)
	}
	if receipt.Leaf.Seq != 1 {
		t.Fatal("registration sequence changed during reconnection")
	}

	forged := strings.Replace(input, `"attrs":{}`, `"attrs":{},"secret":"PHASE9_RESTART_SECRET"`, 1)
	res, err := client.Post("http://"+current.address+"/api/v1/s/restart/register", "application/json", strings.NewReader(forged))
	requireOK(t, err)
	requireOK(t, res.Body.Close())
	if res.StatusCode != 400 {
		t.Fatal("secret accepted as a registration field")
	}
	kill(current)

	setTime(closeAt)
	current = launch(9999979)
	expectStatus(current, cstate.Verifying)
	_, err = s.RecordDecision(ctx, actor, sel.ID, store.DecisionInput{Ticket: receipt.Leaf.Ticket, Decision: "disqualify", Reason: "syarat"})
	requireOK(t, err)
	kill(current)

	setTime(reviewAt)
	current = launch(9999980)
	expectStatus(current, cstate.Awaiting)
	kill(current)

	// Two independent processes start against the same pending selection.
	first, second := launch(10000000), launch(10000000)
	expectStatus(first, cstate.Awaiting)
	expectStatus(second, cstate.Awaiting)
	setTime(resultAt)
	expectStatus(first, cstate.Executed)
	expectStatus(second, cstate.Executed)
	download := func(c child) []byte {
		t.Helper()
		reply, err := client.Get("http://" + c.address + "/api/v1/s/restart/bundle")
		requireOK(t, err)
		defer func() { _ = reply.Body.Close() }()
		if reply.StatusCode != 200 {
			t.Fatalf("bundle status %d", reply.StatusCode)
		}
		raw, err := io.ReadAll(reply.Body)
		requireOK(t, err)
		return raw
	}
	before := download(first)
	if !bytes.Equal(before, download(second)) {
		t.Fatal("concurrent servers published different bundle bytes")
	}
	kill(first)
	kill(second)
	current = launch(10000000)
	expectStatus(current, cstate.Executed)
	if !bytes.Equal(before, download(current)) {
		t.Fatal("bundle changed after executed restart")
	}
	kill(current)
	summary, err := bundle.Verify(before, nil, "")
	requireOK(t, err)
	if summary.EntryCount != 1 || summary.DecisionCount != 1 {
		t.Fatalf("duplicate or missing records: %+v", summary)
	}
	var commitments, results int
	requireOK(t, db.QueryRow(ctx, `SELECT (SELECT count(*) FROM veriflow.commitments),(SELECT count(*) FROM veriflow.results)`).Scan(&commitments, &results))
	if commitments != 2 || results != 1 {
		t.Fatalf("publication count commitments=%d results=%d", commitments, results)
	}
	t.Logf("terminated_db_connections=%d processes=%d bundle_bytes=%d", terminated, childNumber, len(before))
}
