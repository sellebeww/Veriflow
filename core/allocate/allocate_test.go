// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Vassel Goleyu

package allocate_test

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"strings"
	"testing"

	"veriflow/core/allocate"
	"veriflow/core/canonical"
	"veriflow/core/rules"
	"veriflow/core/types"
)

const fixtureKey = "2152f8d19b791d24453242e15f2eab6cb7cffa7b6a5ed30097960e069881db12"

func ticket(n int) string    { return fmt.Sprintf("%032x", n) }
func pointer(n int64) *int64 { return &n }

func testRules(quotas ...int64) rules.Rules {
	r := rules.Rules{
		V: 1, Selection: "synthetic", PublicKey: fixtureKey,
		Overflow: map[string]string{}, Eligibility: map[string][]types.Predicate{}, Ranking: map[string][]types.RankKey{},
		Attributes: []types.Attribute{
			{Key: "score", Type: "int", Min: pointer(-1000), Max: pointer(1000), Scale: pointer(1)},
			{Key: "ready", Type: "bool"},
		},
		Reasons: []string{"dokumen", "pulih"}, OpensAt: 1722803100, ClosesAt: 1722803260, VerificationClosesAt: 1722803304,
		Randomness: types.RoundRef{ChainHash: rules.QuicknetChainHash, Round: 10_000_000},
	}
	for i, quota := range quotas {
		track := string(rune('a' + i))
		r.Tracks = append(r.Tracks, types.Track{ID: track, Name: track, Quota: quota})
		r.Order = append(r.Order, track)
		r.Eligibility[track] = []types.Predicate{{Attr: "ready", Op: "==", Value: true}}
		r.Ranking[track] = []types.RankKey{{Attr: "score", Dir: "desc"}}
	}
	return r
}

func testEntry(n int, track string, score int64, ready bool) types.Leaf {
	return types.Leaf{V: 1, Selection: "synthetic", Ticket: ticket(n), Seq: int64(n), Track: track, At: 1722803200,
		Attrs: map[string]any{"score": score, "ready": ready}}
}

func testDecision(n, entry int, action, reason string) types.Decision {
	return types.Decision{V: 1, Selection: "synthetic", Seq: int64(n), Ticket: ticket(entry), Decision: action, Reason: reason, At: 1722803280}
}

func TestWorkedExamples(t *testing.T) {
	checkAllocationVectors(t, "allocation-v1.json", 18)
}

func TestIndependentAuditExamples(t *testing.T) {
	checkAllocationVectors(t, "audit-allocation-v1.json", 5)
}

func checkAllocationVectors(t *testing.T, file string, count int) {
	t.Helper()
	type example struct {
		Name       string            `json:"name"`
		Rules      rules.Rules       `json:"rules"`
		Entries    []types.Leaf      `json:"entries"`
		Decisions  []types.Decision  `json:"decisions"`
		Randomness string            `json:"randomness"`
		Outcomes   allocate.Outcomes `json:"outcomes"`
		ResultHash string            `json:"result_hash"`
	}
	var corpus struct {
		Version int       `json:"version"`
		Cases   []example `json:"cases"`
	}
	raw, err := os.ReadFile("../../spec/vectors/" + file)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := canonical.Parse(raw, false); err != nil {
		t.Fatal(err)
	}
	decoder := json.NewDecoder(strings.NewReader(string(raw)))
	decoder.UseNumber()
	if err := decoder.Decode(&corpus); err != nil {
		t.Fatal(err)
	}
	if corpus.Version != 1 || len(corpus.Cases) != count {
		t.Fatal("unexpected number or version of worked examples")
	}
	for i, e := range corpus.Cases {
		if file == "allocation-v1.json" && !strings.HasPrefix(e.Name, fmt.Sprintf("%02d_", i+1)) {
			t.Fatalf("incorrect example number in %q", e.Name)
		}
		t.Run(e.Name, func(t *testing.T) {
			for _, entry := range e.Entries {
				for attr, value := range entry.Attrs {
					entry.Attrs[attr] = wireInteger(t, value)
				}
			}
			for _, predicates := range e.Rules.Eligibility {
				for i, predicate := range predicates {
					predicates[i].Value = wireInteger(t, predicate.Value)
				}
			}
			randomness, err := hex.DecodeString(e.Randomness)
			if err != nil {
				t.Fatal(err)
			}
			got, err := allocate.Allocate(e.Rules, e.Entries, e.Decisions, randomness)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, e.Outcomes) {
				gotBytes, _ := types.CanonicalOutcomes(got)
				wantBytes, _ := types.CanonicalOutcomes(e.Outcomes)
				t.Fatalf("got %s\nwant %s", gotBytes, wantBytes)
			}
			hash, err := allocate.ResultHash(got)
			if err != nil || hash.String() != e.ResultHash {
				t.Fatalf("ResultHash = %s, %v, want %s", hash, err, e.ResultHash)
			}
		})
	}
}

func wireInteger(t *testing.T, value any) any {
	t.Helper()
	switch value := value.(type) {
	case json.Number:
		n, err := value.Int64()
		if err != nil {
			t.Fatal(err)
		}
		return n
	case []any:
		for i, element := range value {
			value[i] = wireInteger(t, element)
		}
	}
	return value
}

func TestAllocateInvalidInput(t *testing.T) {
	for _, tc := range []struct {
		name, path string
		change     func(*rules.Rules, *[]types.Leaf, *[]types.Decision, *[]byte)
	}{
		{"invalid_rules", "/order", func(r *rules.Rules, _ *[]types.Leaf, _ *[]types.Decision, _ *[]byte) { r.Order = nil }},
		{"missing_randomness", "/randomness", func(_ *rules.Rules, _ *[]types.Leaf, _ *[]types.Decision, b *[]byte) { *b = nil }},
		{"extra_randomness", "/randomness", func(_ *rules.Rules, _ *[]types.Leaf, _ *[]types.Decision, b *[]byte) { *b = make([]byte, 33) }},
		{"too_many_entries", "/entries", func(_ *rules.Rules, e *[]types.Leaf, _ *[]types.Decision, _ *[]byte) {
			*e = make([]types.Leaf, rules.MaxEntries+1)
		}},
		{"unknown_track", "/entries/0/track", func(_ *rules.Rules, e *[]types.Leaf, _ *[]types.Decision, _ *[]byte) { (*e)[0].Track = "c" }},
		{"missing_attribute", "/entries/0/attrs/score", func(_ *rules.Rules, e *[]types.Leaf, _ *[]types.Decision, _ *[]byte) { delete((*e)[0].Attrs, "score") }},
		{"invalid_ticket_hex", "/entries/0/ticket", func(_ *rules.Rules, e *[]types.Leaf, _ *[]types.Decision, _ *[]byte) {
			(*e)[0].Ticket = strings.Repeat("A", 32)
		}},
		{"duplicate_ticket", "/entries/1/ticket", func(_ *rules.Rules, e *[]types.Leaf, _ *[]types.Decision, _ *[]byte) { (*e)[1].Ticket = (*e)[0].Ticket }},
		{"invalid_entry_sequence", "/entries/0/seq", func(_ *rules.Rules, e *[]types.Leaf, _ *[]types.Decision, _ *[]byte) { (*e)[0].Seq = 0 }},
		{"duplicate_entry_sequence", "/entries/1/seq", func(_ *rules.Rules, e *[]types.Leaf, _ *[]types.Decision, _ *[]byte) { (*e)[1].Seq = (*e)[0].Seq }},
		{"unknown_decision_ticket", "/decisions/0/ticket", func(_ *rules.Rules, _ *[]types.Leaf, d *[]types.Decision, _ *[]byte) { (*d)[0].Ticket = ticket(3) }},
		{"unknown_decision_reason", "/decisions/0/reason", func(_ *rules.Rules, _ *[]types.Leaf, d *[]types.Decision, _ *[]byte) { (*d)[0].Reason = "unknown" }},
		{"invalid_decision_action", "/decisions/0/decision", func(_ *rules.Rules, _ *[]types.Leaf, d *[]types.Decision, _ *[]byte) { (*d)[0].Decision = "remove" }},
		{"invalid_decision_sequence", "/decisions/0/seq", func(_ *rules.Rules, _ *[]types.Leaf, d *[]types.Decision, _ *[]byte) { (*d)[0].Seq = 0 }},
		{"duplicate_decision_sequence", "/decisions/1/seq", func(_ *rules.Rules, _ *[]types.Leaf, d *[]types.Decision, _ *[]byte) {
			*d = append(*d, testDecision(1, 1, "reinstate", "pulih"))
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := testRules(1)
			entries := []types.Leaf{testEntry(1, "a", 50, true), testEntry(2, "a", 40, true)}
			decisions := []types.Decision{testDecision(1, 1, "disqualify", "dokumen")}
			randomness := make([]byte, 32)
			tc.change(&r, &entries, &decisions, &randomness)
			out, err := allocate.Allocate(r, entries, decisions, randomness)
			var field *rules.ValidationError
			if out != nil || !errors.As(err, &field) || field.Path != tc.path || field.Code == "" {
				t.Fatalf("Allocate = %v, %v, expected no outcomes and typed error at %s", out, err, tc.path)
			}
		})
	}
}

func TestResultHashEmpty(t *testing.T) {
	got, err := allocate.ResultHash(nil)
	if err != nil || got != sha256.Sum256([]byte("[]")) {
		t.Fatalf("ResultHash = %x, %v", got, err)
	}
}
