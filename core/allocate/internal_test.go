// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Vassel Goleyu

package allocate

import (
	"testing"

	"veriflow/core/types"
)

func TestCompareCandidatesUsesTicketForEqualDigests(t *testing.T) {
	a := candidate{primary: []int64{10}, ticket: [16]byte{0x7f}}
	b := candidate{primary: []int64{10}, ticket: [16]byte{0x80}}
	if compareCandidates(a, b) >= 0 || compareCandidates(b, a) <= 0 {
		t.Fatal("expected unsigned ticket bytes as the final comparison")
	}
	b.tie[0] = 1
	a.primary[0] = 11
	if compareCandidates(a, b) <= 0 {
		t.Fatal("primary ranking must precede both byte comparisons")
	}
}

func TestRepeatedRankingKeyKeepsFirstDirection(t *testing.T) {
	keys := []types.RankKey{{Attr: "score", Dir: "desc"}, {Attr: "score", Dir: "asc"}, {Attr: "penalty", Dir: "asc"}}
	got := rankingKeys(map[string][]types.RankKey{"a": keys})["a"]
	if len(got) != 2 || got[0] != keys[0] || got[1] != keys[2] {
		t.Fatalf("effective ranking: %+v", got)
	}
}
