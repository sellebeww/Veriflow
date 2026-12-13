// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Vassel Goleyu

package lifecycle

import (
	"io"
	"net/http"
	"strings"
	"testing"
	"veriflow/core/lifecycle"
	"veriflow/internal/quicknet"
	"veriflow/server/store"
)

func TestSimulationConfiguration(t *testing.T) {
	for _, tc := range []struct {
		c    Config
		fake Beacon
		ok   bool
	}{
		{Config{}, nil, true},
		{Config{}, Replay{}, false},
		{Config{Environment: "production", Mode: "simulation"}, Replay{}, false},
		{Config{Mode: "simulation"}, Replay{}, false},
		{Config{Environment: "development", Mode: "simulation"}, Replay{}, true},
		{Config{Environment: "development", Mode: "simulation"}, nil, false},
	} {
		_, err := New(nil, tc.c, tc.fake)
		if (err == nil) != tc.ok {
			t.Errorf("config %+v got %v", tc.c, err)
		}
	}
}
func TestReplayRequiresPinnedSignature(t *testing.T) {
	var replay Replay
	if err := replay.Add([]byte(`{"round":10000000,"randomness":"fake","signature":"fake"}`)); err != quicknet.ErrInvalid {
		t.Fatalf("invalid round accepted: %v", err)
	}
}

type roundTripper func(*http.Request) (*http.Response, error)

func (rt roundTripper) RoundTrip(r *http.Request) (*http.Response, error) { return rt(r) }

func TestProductionHasNoFallback(t *testing.T) {
	runner, err := New(nil, Config{Environment: "production"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	network, ok := runner.beacon.(relay)
	if !ok {
		t.Fatal("production requires the public relay")
	}
	calls := 0
	network.client.Transport = roundTripper(func(r *http.Request) (*http.Response, error) {
		calls++
		if !strings.HasSuffix(r.URL.Path, "/public/10000000") {
			t.Fatalf("unexpected relay path %s", r.URL.Path)
		}
		return &http.Response{StatusCode: 404, Body: io.NopCloser(strings.NewReader(""))}, nil
	})
	// A missing round must stop before storage or allocation can run.
	if ok, err := runner.Step(t.Context(), store.Work{To: lifecycle.Executed, Round: 10000000}); ok || err != ErrUnavailable || calls != 2 {
		t.Fatalf("expected both relays to fail closed, got %v %v after %d calls", ok, err, calls)
	}
}
