// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Vassel Goleyu

package server

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	corestate "veriflow/core/lifecycle"
	"veriflow/core/quicknet"
	"veriflow/core/rules"
	"veriflow/core/types"
	"veriflow/server/lifecycle"
	"veriflow/server/store"
)

func TestReleaseLoad(t *testing.T) {
	if os.Getenv("VERIFLOW_RELEASE_LOAD") != "1" {
		t.Skip("VERIFLOW_RELEASE_LOAD is unset")
	}
	db, s := lifecycleStore(t)
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Minute)
	defer cancel()
	closeAt, _ := quicknet.TimeOf(9999979)
	reviewAt, _ := quicknet.TimeOf(9999980)
	finalAt, _ := quicknet.TimeOf(10000000)
	const actor = "synthetic-load-organizer"
	requireOK(t, s.CreateOrganizer(ctx, actor, "load@example.invalid", "test-password-hash"))
	selection, err := s.CreateSelection(ctx, store.NewSelection{ID: "release-load", OrganizerID: actor, Slug: "release-load", Name: "Synthetic release load"})
	requireOK(t, err)
	minScore, maxScore, scale := int64(0), int64(100), int64(1)
	locked := types.Rules{
		V: 1, Selection: selection.ID, PublicKey: selection.PublicKey,
		Tracks: []types.Track{{ID: "a", Name: "Umum", Quota: 18000}, {ID: "b", Name: "Khusus", Quota: 1000}},
		Order:  []string{"a", "b"}, Overflow: map[string]string{"a": "b"},
		Attributes:  []types.Attribute{{Key: "score", Type: "int", Min: &minScore, Max: &maxScore, Scale: &scale}},
		Eligibility: map[string][]types.Predicate{"a": {}, "b": {}},
		Ranking:     map[string][]types.RankKey{"a": {{Attr: "score", Dir: "desc"}}, "b": {{Attr: "score", Dir: "desc"}}},
		OpensAt:     closeAt - 900, ClosesAt: closeAt, VerificationClosesAt: reviewAt, Reasons: []string{"syarat"},
		Randomness: types.RoundRef{ChainHash: rules.QuicknetChainHash, Round: 10000000},
	}
	setClock := func(at int64) {
		_, err := db.Exec(ctx, "UPDATE public.test_clock SET second=$1", at)
		requireOK(t, err)
	}
	setClock(closeAt - 901)
	requireOK(t, s.SaveRules(ctx, actor, selection.ID, locked))
	requireOK(t, s.LockRules(ctx, actor, selection.ID, ""))
	replay := replayFixture(t)
	step := func(at, anchor int64, to string) time.Duration {
		t.Helper()
		setClock(at)
		pending, err := s.Due(ctx)
		requireOK(t, err)
		if len(pending) != 1 || pending[0].To != to {
			t.Fatalf("expected %s, got %v", to, pending)
		}
		fake := replay
		fake.LatestRound = fake.Rounds[anchor]
		worker, err := lifecycle.New(s, lifecycle.Config{Environment: "development", Mode: "simulation"}, fake)
		requireOK(t, err)
		start := time.Now()
		changed, err := worker.Step(ctx, pending[0])
		requireOK(t, err)
		if !changed {
			t.Fatal("transition did not persist")
		}
		return time.Since(start)
	}
	step(locked.OpensAt, 9999979, corestate.Open)
	applicant := func(i int) (store.Entry, [32]byte) {
		secret := sha256.Sum256([]byte("synthetic-load-" + strconv.Itoa(i)))
		owner, _ := types.OwnerCommitment(secret[:])
		track := "a"
		if i%5 == 0 {
			track = "b"
		}
		return store.Entry{Track: track, Attrs: map[string]any{"score": int64(i % 101)}, Owner: owner.String(),
			Applicant: store.Applicant{FullName: "Synthetic private name", Contact: "private-load@example.invalid", UniqueID: fmt.Sprintf("unique-load-%d", i)}}, secret
	}
	const burst = 2000
	app := NewAPI(http.Dir("../web/dist"), s, APIConfig{Simulation: true})
	durations := make([]time.Duration, burst)
	receipts := make([][]byte, burst)
	statuses := make([]int, burst)
	var children sync.WaitGroup
	peakStop, heaps := measureHeap()
	started := make(chan struct{})
	for i := range burst {
		children.Go(func() {
			in, _ := applicant(i)
			body := fmt.Sprintf(`{"track":%q,"attrs":{"score":%d},"owner":%q,"full_name":%q,"contact":%q,"unique_id":%q}`,
				in.Track, in.Attrs["score"], in.Owner, in.Applicant.FullName, in.Applicant.Contact, in.Applicant.UniqueID)
			req := httptest.NewRequestWithContext(ctx, http.MethodPost, "/api/v1/s/release-load/register", strings.NewReader(body))
			req.RemoteAddr = fmt.Sprintf("198.18.%d.%d:8000", i/256, i%256)
			response := httptest.NewRecorder()
			<-started
			before := time.Now()
			app.ServeHTTP(response, req)
			durations[i] = time.Since(before)
			statuses[i], receipts[i] = response.Code, response.Body.Bytes()
		})
	}
	startedAt := time.Now()
	close(started)
	children.Wait()
	wall := time.Since(startedAt)
	close(peakStop)
	peak := <-heaps
	for _, status := range statuses {
		if status != 200 {
			t.Fatalf("burst returned HTTP %d", status)
		}
	}
	slices.Sort(durations)
	t.Logf("SINTETIS burst=%d wall=%v p50=%v p95=%v max=%v peak_sampled_go_heap_bytes=%d", burst, wall, durations[burst/2-1], durations[burst*95/100-1], durations[burst-1], peak)
	var first store.Registration
	requireOK(t, json.Unmarshal(receipts[0], &first))
	_, secret := applicant(0)
	rawReceipt, err := json.Marshal(struct {
		store.Registration
		Secret string `json:"secret"`
	}{first, hex.EncodeToString(secret[:])})
	requireOK(t, err)
	const entries = 50000
	stageStart := time.Now()
	errs := make(chan error, 32)
	for lane := range 32 {
		children.Go(func() {
			for i := burst + lane; i < entries; i += 32 {
				input, _ := applicant(i)
				if _, err := s.Register(ctx, selection.ID, input); err != nil {
					errs <- err
					return
				}
			}
		})
	}
	children.Wait()
	close(errs)
	for err := range errs {
		requireOK(t, err)
	}
	t.Logf("SINTETIS seeded_through_store=%d elapsed=%v", entries-burst, time.Since(stageStart))

	peakStop, heaps = measureHeap()
	frozen := step(closeAt, 9999979, corestate.Verifying)
	for n := range 20 {
		list, err := s.ListEntries(ctx, selection.ID, int64(n), 1)
		requireOK(t, err)
		_, err = s.RecordDecision(ctx, actor, selection.ID, store.DecisionInput{Ticket: list[0].Ticket, Decision: "disqualify", Reason: "syarat"})
		requireOK(t, err)
	}
	decisions := step(reviewAt, 9999980, corestate.Awaiting)
	executed := step(finalAt, 9999980, corestate.Executed)
	fetchAt := time.Now()
	w := httptest.NewRecorder()
	app.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/s/release-load/bundle", nil))
	if w.Code != 200 {
		t.Fatalf("bundle HTTP %d", w.Code)
	}
	fetchDuration := time.Since(fetchAt)
	close(peakStop)
	t.Logf("SINTETIS entries=%d close=%v decisions=%v execute=%v bundle=%d bytes generate=%v peak_sampled_go_heap_bytes=%d",
		entries, frozen, decisions, executed, w.Body.Len(), fetchDuration, <-heaps)
	verifyReleaseBundle(t, ctx, w.Body.Bytes(), rawReceipt, entries)
}

func measureHeap() (chan struct{}, <-chan uint64) {
	stop, peak := make(chan struct{}), make(chan uint64, 1)
	go func() {
		var maxHeap uint64
		sample := func() {
			var stats runtime.MemStats
			runtime.ReadMemStats(&stats)
			maxHeap = max(maxHeap, stats.HeapAlloc)
		}
		ticker := time.NewTicker(25 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				sample()
			case <-stop:
				sample()
				peak <- maxHeap
				return
			}
		}
	}()
	return stop, peak
}

func verifyReleaseBundle(t *testing.T, ctx context.Context, raw, receipt []byte, count int) {
	t.Helper()
	dir := t.TempDir()
	artifact, private, binary := filepath.Join(dir, "bundle.json"), filepath.Join(dir, "private.json"), filepath.Join(dir, "veriflow-verify")
	requireOK(t, os.WriteFile(artifact, raw, 0600))
	requireOK(t, os.WriteFile(private, receipt, 0600))
	build := exec.CommandContext(ctx, "go", "build", "-trimpath", "-o", binary, "./cmd/veriflow-verify")
	build.Dir = ".."
	if data, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build auditor: %v %s", err, data)
	}
	command := []string{binary, "--json", "--receipt", private, artifact}
	if runtime.GOOS == "darwin" {
		command = append([]string{"/usr/bin/time", "-l"}, command...)
	}
	start := time.Now()
	checked, err := exec.CommandContext(ctx, command[0], command[1:]...).CombinedOutput()
	if err != nil || !bytes.Contains(checked, []byte(`"ok":true`)) {
		t.Fatalf("auditor failed: %v %s", err, checked)
	}
	t.Logf("SINTETIS Go CLI elapsed=%v %s", time.Since(start), checked)
	if os.Getenv("VERIFLOW_TEST_ONLINE") == "1" {
		online, err := exec.CommandContext(ctx, binary, "--json", "--online", artifact).CombinedOutput()
		if err != nil || !bytes.Contains(online, []byte(`"online_compared":true`)) {
			t.Fatalf("online auditor failed: %v %s", err, online)
		}
		t.Logf("Live relay comparison: %s", online)
	}
	node := exec.CommandContext(ctx, "npm", "--prefix", "web", "test", "--", "server-bundle.test.ts")
	node.Dir = ".."
	metrics := filepath.Join(dir, "node-metrics.json")
	node.Env = append(os.Environ(), "VERIFLOW_SERVER_BUNDLE="+artifact, "VERIFLOW_SERVER_BUNDLE_ENTRIES="+strconv.Itoa(count), "VERIFLOW_SERVER_BUNDLE_METRICS="+metrics)
	output, err := node.CombinedOutput()
	if err != nil {
		t.Fatalf("TypeScript verifier failed: %v %s", err, output)
	}
	t.Logf("%s", output)
	measurement, err := os.ReadFile(metrics)
	requireOK(t, err)
	t.Logf("SINTETIS %s", measurement)
}
