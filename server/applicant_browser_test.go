// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Vassel Goleyu

package server

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	corestate "veriflow/core/lifecycle"
	"veriflow/core/quicknet"
	"veriflow/core/rules"
	"veriflow/core/types"
	"veriflow/server/lifecycle"
	"veriflow/server/store"
)

func TestApplicantBrowser(t *testing.T) {
	chrome := os.Getenv("VERIFLOW_CHROME_BIN")
	if chrome == "" {
		t.Skip("VERIFLOW_CHROME_BIN is unset")
	}
	db, s := lifecycleStore(t)
	ctx, cancel := context.WithTimeout(t.Context(), 90*time.Second)
	defer cancel()
	setClock := func(at int64) error { _, err := db.Exec(ctx, "UPDATE public.test_clock SET second=$1", at); return err }
	entriesAt, _ := quicknet.TimeOf(9999979)
	decisionsAt, _ := quicknet.TimeOf(9999980)
	resultAt, _ := quicknet.TimeOf(10000000)
	requireOK(t, setClock(entriesAt-1000))
	const organizer = "browser-organizer"
	salt := make([]byte, 16) // Synthetic account on the disposable database.
	password := passwordDigest("synthetic-browser-passphrase", salt)
	requireOK(t, s.CreateOrganizer(ctx, organizer, "browser-organizer@example.invalid", "argon2id-v1$"+hex.EncodeToString(salt)+"$"+hex.EncodeToString(password)))
	sel, err := s.CreateSelection(ctx, store.NewSelection{ID: "browser-selection", OrganizerID: organizer, Slug: "beasiswa-uji", Name: "Beasiswa Uji"})
	requireOK(t, err)
	min, maxScore, scale := int64(0), int64(10000), int64(100)
	r := types.Rules{
		V: 1, Selection: sel.ID, PublicKey: sel.PublicKey, Tracks: []types.Track{{ID: "umum", Name: "Umum", Quota: 1}}, Order: []string{"umum"},
		Attributes:  []types.Attribute{{Key: "nilai", Type: "int", Min: &min, Max: &maxScore, Scale: &scale}},
		Eligibility: map[string][]types.Predicate{"umum": {}}, Ranking: map[string][]types.RankKey{"umum": {{Attr: "nilai", Dir: "desc"}}},
		OpensAt: entriesAt - 900, ClosesAt: entriesAt, VerificationClosesAt: decisionsAt, Reasons: []string{"syarat"},
		Randomness: types.RoundRef{ChainHash: rules.QuicknetChainHash, Round: 10000000},
	}
	requireOK(t, s.SaveRules(ctx, organizer, sel.ID, r))
	requireOK(t, s.LockRules(ctx, organizer, sel.ID, ""))
	replay := replayFixture(t)
	advance := func(at, anchor int64, phase string) error {
		if err := setClock(at); err != nil {
			return err
		}
		rounds := replay
		rounds.LatestRound = rounds.Rounds[anchor]
		scheduler, err := lifecycle.New(s, lifecycle.Config{Environment: "development", Mode: "simulation"}, rounds)
		if err != nil {
			return err
		}
		due, err := s.Due(ctx)
		if err != nil {
			return err
		}
		if len(due) != 1 || due[0].To != phase {
			return fmt.Errorf("expected phase %s, got %v", phase, due)
		}
		changed, err := scheduler.Step(ctx, due[0])
		if err == nil && !changed {
			return errors.New("phase did not advance")
		}
		return err
	}
	requireOK(t, advance(r.OpensAt, 9999979, corestate.Open))
	cmd := exec.CommandContext(ctx, "npm", "--prefix", "web", "run", "build")
	cmd.Dir = ".."
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build browser assets: %v\n%s", err, out)
	}
	app := NewAPI(http.Dir("../web/dist"), s, APIConfig{Development: true, Simulation: true})
	var dropped, corrupt atomic.Bool
	mux := http.NewServeMux()
	mux.HandleFunc("POST /_phase8/{step}", func(w http.ResponseWriter, r *http.Request) {
		var err error
		switch r.PathValue("step") {
		case "close":
			err = advance(entriesAt, 9999979, corestate.Verifying)
		case "review":
			var list []types.Leaf
			list, err = s.ListEntries(ctx, sel.ID, 0, 2)
			if err == nil && len(list) != 1 {
				err = errors.New("expected exactly one registration after retry")
			}
			if err == nil {
				ticket := list[0].Ticket
				_, err = s.RecordDecision(ctx, organizer, sel.ID, store.DecisionInput{Ticket: ticket, Decision: "disqualify", Reason: "syarat"})
				if err == nil {
					_, err = s.RecordDecision(ctx, organizer, sel.ID, store.DecisionInput{Ticket: ticket, Decision: "reinstate", Reason: "syarat"})
				}
			}
			if err == nil {
				err = advance(decisionsAt, 9999980, corestate.Awaiting)
			}
		case "execute":
			err = advance(resultAt, 9999980, corestate.Executed)
		case "corrupt":
			corrupt.Store(true)
		case "restore":
			corrupt.Store(false)
		default:
			http.NotFound(w, r)
			return
		}
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "POST" && strings.HasSuffix(r.URL.Path, "/register") && dropped.CompareAndSwap(false, true) {
			replay := httptest.NewRecorder()
			app.ServeHTTP(replay, r)
			if replay.Code == 200 {
				writeIssue(w, 503, "connection", "")
				return
			}
			writeIssue(w, replay.Code, "unexpected", "")
			return
		}
		if r.Method == "GET" && strings.HasSuffix(r.URL.Path, "/bundle") && corrupt.Load() {
			response := httptest.NewRecorder()
			app.ServeHTTP(response, r)
			var b map[string]json.RawMessage
			if response.Code != 200 || json.Unmarshal(response.Body.Bytes(), &b) != nil {
				writeIssue(w, 500, "unexpected", "")
				return
			}
			b["entries"] = json.RawMessage("[]")
			reply(w, 200, b)
			return
		}

		app.ServeHTTP(w, r)
	})
	service := httptest.NewServer(mux)
	defer service.Close()
	cmd = exec.CommandContext(ctx, "node", "web/scripts/public-browser.mjs", chrome, service.URL)
	cmd.Dir = ".."
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("Chrome: %v\n%s", err, out)
	}
	t.Logf("%s", out)
	checkCLIArtifactFailures(t, service.URL+"/api/v1/s/beasiswa-uji/bundle")
}

func checkCLIArtifactFailures(t *testing.T, url string) {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, url, nil)
	requireOK(t, err)
	res, err := http.DefaultClient.Do(req)
	requireOK(t, err)
	defer func() { requireOK(t, res.Body.Close()) }()
	var raw json.RawMessage
	requireOK(t, json.NewDecoder(res.Body).Decode(&raw))
	if res.StatusCode != 200 {
		t.Fatalf("bundle HTTP %d", res.StatusCode)
	}
	dir := t.TempDir()
	cli := filepath.Join(dir, "veriflow-verify")
	build := exec.CommandContext(t.Context(), "go", "build", "-o", cli, "./cmd/veriflow-verify")
	build.Dir = ".."
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build CLI: %v\n%s", err, out)
	}
	for _, tc := range []struct {
		code   string
		mutate func(map[string]any)
	}{
		{"entries_count", func(b map[string]any) { b["entries"] = []any{} }},
		{"entries_root", func(b map[string]any) {
			b["entries"].([]any)[0].(map[string]any)["attrs"].(map[string]any)["nilai"] = 8551
		}},
		{"decisions_root", func(b map[string]any) {
			b["decisions"].([]any)[0].(map[string]any)["decision"] = "reinstate"
		}},
		{"round_reference", func(b map[string]any) {
			rounds := b["rounds"].([]any)
			rounds[len(rounds)-1].(map[string]any)["round"] = 10000001
		}},
	} {
		t.Run(tc.code, func(t *testing.T) {
			var changed map[string]any
			requireOK(t, json.Unmarshal(raw, &changed))
			tc.mutate(changed)
			data, err := json.Marshal(changed)
			requireOK(t, err)
			path := filepath.Join(dir, tc.code+".json")
			requireOK(t, os.WriteFile(path, data, 0600))
			out, err := exec.CommandContext(t.Context(), cli, "--json", path).CombinedOutput()
			var status *exec.ExitError
			var finding struct {
				OK   bool   `json:"ok"`
				Code string `json:"code"`
			}
			if !errors.As(err, &status) || status.ExitCode() != 1 || json.Unmarshal(out, &finding) != nil || finding.OK || finding.Code != tc.code {
				t.Fatalf("CLI: %v %s", err, out)
			}
		})
	}
}
