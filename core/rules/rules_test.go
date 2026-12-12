// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Vassel Goleyu

package rules_test

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"veriflow/core/canonical"
	"veriflow/core/rules"
	"veriflow/core/types"
)

const testPublicKey = "2152f8d19b791d24453242e15f2eab6cb7cffa7b6a5ed30097960e069881db12"

func integer(n int64) *int64 { return &n }

func baseRules() rules.Rules {
	return rules.Rules{
		V: 1, Selection: "contoh", PublicKey: testPublicKey,
		Tracks: []types.Track{{ID: "a", Name: "Umum", Quota: 1}, {ID: "b", Name: "Khusus", Quota: 2}},
		Order:  []string{"a", "b"}, Overflow: map[string]string{"a": "b"},
		Attributes: []types.Attribute{
			{Key: "score", Type: "int", Min: integer(-100), Max: integer(100), Scale: integer(1)},
			{Key: "zone", Type: "enum", Values: []string{"utara", "selatan"}},
			{Key: "ready", Type: "bool"},
		},
		Eligibility: map[string][]types.Predicate{"a": {{Attr: "score", Op: ">=", Value: int64(0)}}, "b": {}},
		Ranking:     map[string][]types.RankKey{"a": {{Attr: "score", Dir: "desc"}}, "b": {}},
		Reasons:     []string{"dokumen", "pulih"},
		OpensAt:     1722803100, ClosesAt: 1722803260, VerificationClosesAt: 1722803304,
		Randomness: types.RoundRef{ChainHash: rules.QuicknetChainHash, Round: 10_000_000},
	}
}

func assertField(t *testing.T, err error, path string) rules.ValidationError {
	t.Helper()
	var field *rules.ValidationError
	if !errors.As(err, &field) || field.Path != path || field.Code == "" {
		t.Fatalf("got %v, want typed validation error at %s", err, path)
	}
	return *field
}

func TestValidateRules(t *testing.T) {
	if err := rules.Validate(baseRules(), rules.QuicknetTimer{}); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, path string
		change     func(*rules.Rules)
	}{
		{"version", "/v", func(r *rules.Rules) { r.V = 2 }},
		{"selection_identifier", "/sel", func(r *rules.Rules) { r.Selection = "sélection" }},
		{"public_key_hex", "/public_key", func(r *rules.Rules) { r.PublicKey = strings.ToUpper(r.PublicKey) }},
		{"missing_tracks", "/tracks", func(r *rules.Rules) { r.Tracks = nil }},
		{"too_many_tracks", "/tracks", func(r *rules.Rules) { r.Tracks = make([]types.Track, 21) }},
		{"track_identifier", "/tracks/0/id", func(r *rules.Rules) { r.Tracks[0].ID = "a/b" }},
		{"track_duplicate", "/tracks/1/id", func(r *rules.Rules) { r.Tracks[1].ID = "a" }},
		{"empty_track_name", "/tracks/0/name", func(r *rules.Rules) { r.Tracks[0].Name = "" }},
		{"invalid_track_utf8", "/tracks/0/name", func(r *rules.Rules) { r.Tracks[0].Name = "\xff" }},
		{"oversized_track_name", "/tracks/0/name", func(r *rules.Rules) { r.Tracks[0].Name = strings.Repeat("a", rules.MaxRulesBytes+1) }},
		{"negative_quota", "/tracks/0/quota", func(r *rules.Rules) { r.Tracks[0].Quota = -1 }},
		{"unsafe_quota", "/tracks/0/quota", func(r *rules.Rules) { r.Tracks[0].Quota = canonical.MaxSafeInteger + 1 }},
		{"unsafe_quota_sum", "/tracks/1/quota", func(r *rules.Rules) { r.Tracks[0].Quota = canonical.MaxSafeInteger }},
		{"order_missing_track", "/order", func(r *rules.Rules) { r.Order = []string{"a"} }},
		{"order_duplicate_track", "/order/1", func(r *rules.Rules) { r.Order[1] = "a" }},
		{"order_unknown_track", "/order/1", func(r *rules.Rules) { r.Order[1] = "c" }},
		{"overflow_unknown_source", "/overflow/c", func(r *rules.Rules) { r.Overflow["c"] = "b" }},
		{"overflow_unknown_destination", "/overflow/a", func(r *rules.Rules) { r.Overflow["a"] = "c" }},
		{"overflow_backwards", "/overflow/b", func(r *rules.Rules) { r.Overflow = map[string]string{"b": "a"} }},
		{"overflow_self_loop", "/overflow/a", func(r *rules.Rules) { r.Overflow["a"] = "a" }},
		{"overflow_cycle", "/overflow/b", func(r *rules.Rules) { r.Overflow["b"] = "a" }},
		{"too_many_attributes", "/attributes", func(r *rules.Rules) { r.Attributes = make([]types.Attribute, 21) }},
		{"attribute_identifier", "/attributes/0/key", func(r *rules.Rules) { r.Attributes[0].Key = "?" }},
		{"duplicate_attribute", "/attributes/1/key", func(r *rules.Rules) { r.Attributes[1].Key = "score" }},
		{"unknown_attribute_type", "/attributes/0/type", func(r *rules.Rules) { r.Attributes[0].Type = "date" }},
		{"missing_min", "/attributes/0/min", func(r *rules.Rules) { r.Attributes[0].Min = nil }},
		{"missing_max", "/attributes/0/max", func(r *rules.Rules) { r.Attributes[0].Max = nil }},
		{"reversed_range", "/attributes/0/max", func(r *rules.Rules) { r.Attributes[0].Max = integer(-101) }},
		{"unsafe_range", "/attributes/0/min", func(r *rules.Rules) { r.Attributes[0].Min = integer(-canonical.MaxSafeInteger - 1) }},
		{"unsafe_maximum", "/attributes/0/max", func(r *rules.Rules) { r.Attributes[0].Max = integer(canonical.MaxSafeInteger + 1) }},
		{"missing_scale", "/attributes/0/scale", func(r *rules.Rules) { r.Attributes[0].Scale = nil }},
		{"invalid_scale", "/attributes/0/scale", func(r *rules.Rules) { r.Attributes[0].Scale = integer(0) }},
		{"unsafe_scale", "/attributes/0/scale", func(r *rules.Rules) { r.Attributes[0].Scale = integer(canonical.MaxSafeInteger + 1) }},
		{"integer_enum_values", "/attributes/0/values", func(r *rules.Rules) { r.Attributes[0].Values = []string{"x"} }},
		{"empty_enum", "/attributes/1/values", func(r *rules.Rules) { r.Attributes[1].Values = nil }},
		{"duplicate_enum_value", "/attributes/1/values/1", func(r *rules.Rules) { r.Attributes[1].Values[1] = "utara" }},
		{"invalid_enum_utf8", "/attributes/1/values/0", func(r *rules.Rules) { r.Attributes[1].Values[0] = "\xff" }},
		{"enum_integer_bounds", "/attributes/1/min", func(r *rules.Rules) { r.Attributes[1].Min = integer(0) }},
		{"enum_integer_maximum", "/attributes/1/max", func(r *rules.Rules) { r.Attributes[1].Max = integer(1) }},
		{"enum_integer_scale", "/attributes/1/scale", func(r *rules.Rules) { r.Attributes[1].Scale = integer(1) }},
		{"boolean_enum_values", "/attributes/2/values", func(r *rules.Rules) { r.Attributes[2].Values = []string{"x"} }},
		{"eligibility_unknown_track", "/eligibility/c", func(r *rules.Rules) { r.Eligibility["c"] = nil }},
		{"eligibility_missing_track", "/eligibility/b", func(r *rules.Rules) { delete(r.Eligibility, "b") }},
		{"predicate_unknown_attribute", "/eligibility/a/0/attr", func(r *rules.Rules) { r.Eligibility["a"][0].Attr = "missing" }},
		{"unknown_operator", "/eligibility/a/0/op", func(r *rules.Rules) { r.Eligibility["a"][0].Op = ">" }},
		{"ordering_predicate_noninteger", "/eligibility/a/0/op", func(r *rules.Rules) { r.Eligibility["a"][0].Attr = "ready" }},
		{"predicate_outside_range", "/eligibility/a/0/value", func(r *rules.Rules) { r.Eligibility["a"][0].Value = int64(101) }},
		{"predicate_float", "/eligibility/a/0/value", func(r *rules.Rules) { r.Eligibility["a"][0].Value = 5.0 }},
		{"membership_not_array", "/eligibility/a/0/value", func(r *rules.Rules) { r.Eligibility["a"][0].Op = "in" }},
		{"membership_empty", "/eligibility/a/0/value", func(r *rules.Rules) {
			r.Eligibility["a"][0] = types.Predicate{Attr: "zone", Op: "in", Value: []any{}}
		}},
		{"membership_unknown_enum", "/eligibility/a/0/value/1", func(r *rules.Rules) {
			r.Eligibility["a"][0] = types.Predicate{Attr: "zone", Op: "in", Value: []any{"utara", "timur"}}
		}},
		{"ranking_unknown_track", "/ranking/c", func(r *rules.Rules) { r.Ranking["c"] = nil }},
		{"ranking_missing_track", "/ranking/b", func(r *rules.Rules) { delete(r.Ranking, "b") }},
		{"rank_key_unknown_attribute", "/ranking/a/0/attr", func(r *rules.Rules) { r.Ranking["a"][0].Attr = "nope" }},
		{"rank_key_enum", "/ranking/a/0/attr", func(r *rules.Rules) { r.Ranking["a"][0].Attr = "zone" }},
		{"rank_key_bool", "/ranking/a/0/attr", func(r *rules.Rules) { r.Ranking["a"][0].Attr = "ready" }},
		{"rank_key_direction", "/ranking/a/0/dir", func(r *rules.Rules) { r.Ranking["a"][0].Dir = "-" }},
		{"reason_identifier", "/reasons/0", func(r *rules.Rules) { r.Reasons[0] = "" }},
		{"reason_duplicate", "/reasons/1", func(r *rules.Rules) { r.Reasons[1] = r.Reasons[0] }},
		{"negative_opening_time", "/opens_at", func(r *rules.Rules) { r.OpensAt = -1 }},
		{"registration_schedule", "/closes_at", func(r *rules.Rules) { r.ClosesAt = r.OpensAt }},
		{"verification_schedule", "/verification_closes_at", func(r *rules.Rules) { r.VerificationClosesAt = r.ClosesAt }},
		{"unsafe_round_deadline", "/verification_closes_at", func(r *rules.Rules) { r.VerificationClosesAt = canonical.MaxSafeInteger - 59 }},
		{"wrong_chain", "/randomness/chain_hash", func(r *rules.Rules) { r.Randomness.ChainHash = strings.Repeat("1", 64) }},
		{"zero_round", "/randomness/round", func(r *rules.Rules) { r.Randomness.Round = 0 }},
		{"unsafe_round", "/randomness/round", func(r *rules.Rules) { r.Randomness.Round = canonical.MaxSafeInteger + 1 }},
		{"round_too_early", "/randomness/round", func(r *rules.Rules) { r.Randomness.Round-- }},
		{"round_later_than_locked_formula", "/randomness/round", func(r *rules.Rules) { r.Randomness.Round++ }},
		{"oversized_rules", "", func(r *rules.Rules) {
			r.Tracks[0].Name = strings.Repeat("a", rules.MaxRulesBytes)
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := baseRules()
			tc.change(&r)
			assertField(t, rules.Validate(r, rules.QuicknetTimer{}), tc.path)
		})
	}
}

type fakeTimer func(string, int64) (int64, bool)

func (f fakeTimer) RoundAtOrAfter(chain string, deadline int64) (int64, bool) {
	return f(chain, deadline)
}

func TestChainTimerInjection(t *testing.T) {
	r := baseRules()
	r.Randomness.Round = 7
	calls := 0
	timer := fakeTimer(func(chain string, deadline int64) (int64, bool) {
		calls++
		if chain != r.Randomness.ChainHash || deadline != r.VerificationClosesAt+60 {
			t.Fatalf("received %q at %d", chain, deadline)
		}
		return 7, true
	})
	if err := rules.Validate(r, timer); err != nil || calls != 1 {
		t.Fatalf("Validate = %v, timer calls = %d", err, calls)
	}
	assertField(t, rules.Validate(r, nil), "/randomness/round")
	assertField(t, rules.Validate(r, fakeTimer(func(string, int64) (int64, bool) { return 7, false })), "/randomness/round")
}

func TestQuicknetRoundBoundaries(t *testing.T) {
	for _, tc := range []struct{ deadline, round int64 }{
		{0, 1}, {1692803366, 1}, {1692803367, 1}, {1692803368, 2},
		{1722803363, 10000000}, {1722803364, 10000000}, {1722803365, 10000001},
	} {
		t.Run(fmt.Sprint(tc.deadline), func(t *testing.T) {
			got, ok := (rules.QuicknetTimer{}).RoundAtOrAfter(rules.QuicknetChainHash, tc.deadline)
			if !ok || got != tc.round {
				t.Fatalf("got %d / %t, want %d", got, ok, tc.round)
			}
		})
	}
	for _, deadline := range []int64{-1, canonical.MaxSafeInteger, canonical.MaxSafeInteger + 1} {
		// MaxSafeInteger is past the last Quicknet round whose time is safe.
		if _, found := (rules.QuicknetTimer{}).RoundAtOrAfter(rules.QuicknetChainHash, deadline); found {
			t.Errorf("accepted deadline %d outside the chain timer's safe range", deadline)
		}
	}
	if _, found := (rules.QuicknetTimer{}).RoundAtOrAfter("unknown", 0); found {
		t.Fatal("accepted an unknown chain")
	}
}

func TestValidateEntry(t *testing.T) {
	input := func() map[string]any { return map[string]any{"score": int(10), "zone": "utara", "ready": false} }
	r := baseRules()
	if err := rules.ValidateEntry(r, "a", input()); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, path, track string
		change            func(map[string]any)
	}{
		{"unknown_track", "/track", "c", func(map[string]any) {}},
		{"unknown_attribute", "/attrs/extra", "a", func(a map[string]any) { a["extra"] = true }},
		{"escaped_path", "/attrs/~0~1", "a", func(a map[string]any) { a["~/"] = true }},
		{"missing_attribute", "/attrs/ready", "a", func(a map[string]any) { delete(a, "ready") }},
		{"integer_out_of_range", "/attrs/score", "a", func(a map[string]any) { a["score"] = int64(-101) }},
		{"integer_wrong_type", "/attrs/score", "a", func(a map[string]any) { a["score"] = 10.0 }},
		{"enum_unknown", "/attrs/zone", "a", func(a map[string]any) { a["zone"] = "timur" }},
		{"boolean_wrong_type", "/attrs/ready", "a", func(a map[string]any) { a["ready"] = "false" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := input()
			tc.change(a)
			field := assertField(t, rules.ValidateEntry(r, tc.track, a), tc.path)
			if field.Track != tc.track {
				t.Errorf("track = %q, want %q", field.Track, tc.track)
			}
		})
	}
	t.Run("attributes_too_large", func(t *testing.T) {
		r := baseRules()
		r.Attributes[1].Values = []string{strings.Repeat("x", rules.MaxEntryAttrsBytes)}
		attrs := input()
		attrs["zone"] = r.Attributes[1].Values[0]
		assertField(t, rules.ValidateEntry(r, "a", attrs), "/attrs")
	})
}

func TestOversizedRulesWithSharedMembership(t *testing.T) {
	r := baseRules()
	value := strings.Repeat("nilai", 800)
	r.Attributes[1].Values = []string{value}
	list := make([]any, 4096)
	for i := range list {
		list[i] = value
	}
	predicates := make([]types.Predicate, 4096)
	for i := range predicates {
		predicates[i] = types.Predicate{Attr: "zone", Op: "in", Value: list}
	}
	r.Eligibility["a"] = predicates
	field := assertField(t, rules.Validate(r, rules.QuicknetTimer{}), "")
	if field.Code != rules.Limit {
		t.Fatalf("got %q, want size limit error", field.Code)
	}
}

func TestValidateEntryInclusiveSafeRange(t *testing.T) {
	r := baseRules()
	r.Attributes[0].Min = integer(-canonical.MaxSafeInteger)
	r.Attributes[0].Max = integer(canonical.MaxSafeInteger)
	for _, value := range []int64{-canonical.MaxSafeInteger, canonical.MaxSafeInteger} {
		attrs := map[string]any{"score": value, "zone": "selatan", "ready": true}
		if err := rules.ValidateEntry(r, "a", attrs); err != nil {
			t.Fatalf("entry at range boundary %d: %v", value, err)
		}
	}
}
