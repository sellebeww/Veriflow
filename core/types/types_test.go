// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Vassel Goleyu

package types_test

import (
	"bytes"
	"crypto/sha256"
	"strings"
	"testing"

	"veriflow/core/types"
)

func TestLeafCanonicalAndHash(t *testing.T) {
	leaf := types.Leaf{
		V: 1, Selection: "demo", Ticket: strings.Repeat("12", 16), Seq: 1, Track: "umum",
		Attrs: map[string]any{"nilai": int64(8550), "aktif": true}, Owner: strings.Repeat("ab", 32), At: 1750000000,
	}
	want := `{"at":1750000000,"attrs":{"aktif":true,"nilai":8550},"owner":"` + leaf.Owner +
		`","sel":"demo","seq":1,"ticket":"` + leaf.Ticket + `","track":"umum","v":1}`
	data, err := leaf.Canonical()
	if err != nil || string(data) != want {
		t.Fatalf("leaf = %q, %v", data, err)
	}
	hash, err := types.LeafHash(leaf)
	if err != nil || hash != sha256.Sum256(append([]byte{0}, want...)) {
		t.Fatalf("LeafHash = %x, %v", hash, err)
	}
	leaf.Attrs["nilai"] = 8550.0
	if _, err := types.LeafHash(leaf); err == nil {
		t.Fatal("accepted integer-valued float")
	}
}

func TestOwnerCommitment(t *testing.T) {
	secret := bytes.Repeat([]byte{7}, 32)
	got, err := types.OwnerCommitment(secret)
	if err != nil || got != sha256.Sum256(append([]byte("veriflow/v1/owner"), secret...)) {
		t.Fatalf("commitment = %x, %v", got, err)
	}
	for _, size := range []int{0, 31, 33} {
		if _, err := types.OwnerCommitment(make([]byte, size)); err == nil {
			t.Errorf("accepted secret length %d", size)
		}
	}
}

func TestRulesAndResultHashes(t *testing.T) {
	rules := types.Rules{V: 1, Selection: "demo"}
	data, err := rules.Canonical()
	if err != nil || !bytes.Contains(data, []byte(`"tracks":[]`)) || !bytes.Contains(data, []byte(`"overflow":{}`)) {
		t.Fatalf("rules encoding = %q, %v", data, err)
	}
	hash, err := types.RulesHash(rules)
	if err != nil || hash != sha256.Sum256(data) {
		t.Fatalf("RulesHash = %x, %v", hash, err)
	}
	resultHash, err := types.ResultHash(nil)
	if err != nil || resultHash != sha256.Sum256([]byte("[]")) {
		t.Fatalf("empty ResultHash = %x, %v", resultHash, err)
	}
	rules.Tracks = []types.Track{{ID: "umum", Name: "\xff"}}
	if _, err := types.RulesHash(rules); err == nil {
		t.Fatal("accepted invalid UTF-8 in typed rules")
	}
}

func TestOutcomeOptionalZero(t *testing.T) {
	var failed int64
	outcome := types.Outcome{Ticket: strings.Repeat("ab", 16), Track: "umum", Status: "ineligible", FailedPredicate: &failed}
	want := `[{"failed_predicate":0,"status":"ineligible","ticket":"` + outcome.Ticket + `","tie_used":false,"track":"umum"}]`
	got, err := types.CanonicalOutcomes([]types.Outcome{outcome})
	if err != nil || string(got) != want {
		t.Fatalf("outcomes = %q, %v, want %q", got, err, want)
	}
}
