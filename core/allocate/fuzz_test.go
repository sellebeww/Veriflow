// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Vassel Goleyu

package allocate_test

import (
	"errors"
	"testing"

	"veriflow/core/allocate"
	"veriflow/core/canonical"
	"veriflow/core/rules"
	"veriflow/core/types"
)

func FuzzAllocate(f *testing.F) {
	for i, raw := range []string{`42`, `1.0`, `[true,{"a":0}]`, `"bad"`, `-9007199254740991`, `{}`, `true`, `null`, `[]`, `"a"`, `1`, `"reinstate"`, ""} {
		f.Add(append([]byte{byte(i)}, raw...))
	}
	f.Fuzz(func(t *testing.T, raw []byte) {
		if len(raw) == 0 || len(raw) > rules.MaxRulesBytes {
			return
		}
		value, _ := canonical.Parse(raw[1:], false)
		r := testRules(1, 0)
		entries := []types.Leaf{testEntry(1, "a", 50, true), testEntry(2, "a", 40, true)}
		decisions := []types.Decision{testDecision(1, 1, "reinstate", "pulih")}
		randomness := make([]byte, 32)
		text := string(raw[1:])
		switch raw[0] % 13 {
		case 0:
			entries[0].Attrs["score"] = value
		case 1:
			entries[0].Attrs[text] = value
		case 2:
			r.Eligibility["a"] = []types.Predicate{{Attr: "score", Op: "in", Value: value}}
		case 3:
			r.Eligibility["a"][0].Value = value
		case 4:
			r.Tracks[0].Quota, _ = rules.Integer(value)
		case 5:
			r.Attributes[0].Min = nil
		case 6:
			r.Overflow["a"] = text
		case 7:
			entries[0].Track = text
		case 8:
			entries[0].Ticket = text
		case 9:
			randomness = raw[1:]
		case 10:
			entries[0].Seq, _ = rules.Integer(value)
		case 11:
			decisions[0].Decision, _ = value.(string)
		}
		outcomes, err := allocate.Allocate(r, entries, decisions, randomness)
		if err != nil {
			var field *rules.ValidationError
			if outcomes != nil || !errors.As(err, &field) {
				t.Fatalf("invalid input returned %v, %v", outcomes, err)
			}
			return
		}
		if len(outcomes) != len(entries) {
			t.Fatalf("got %d outcomes for %d entries", len(outcomes), len(entries))
		}
		if _, err := allocate.ResultHash(outcomes); err != nil {
			t.Fatal(err)
		}
	})
}
