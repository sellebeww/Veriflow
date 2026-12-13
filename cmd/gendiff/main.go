// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Vassel Goleyu

// Command gendiff emits synthetic selections and reference allocation outcomes.
package main

import (
	"crypto/sha256"
	"encoding/hex"
	json "encoding/json/v2"
	"flag"
	"fmt"
	"log"
	"math/rand"
	"os"

	"veriflow/core/allocate"
	"veriflow/core/rules"
	"veriflow/core/types"
)

type selection struct {
	Rules      rules.Rules       `json:"rules"`
	Entries    []types.Leaf      `json:"entries"`
	Decisions  []types.Decision  `json:"decisions"`
	Randomness string            `json:"randomness"`
	Outcomes   allocate.Outcomes `json:"outcomes"`
	ResultHash string            `json:"result_hash"`
}

type corpus struct {
	Seed  int64       `json:"seed"`
	Cases []selection `json:"cases"`
}

func main() {
	seed := flag.Int64("seed", 74021, "synthetic selection seed")
	count := flag.Int("count", 256, "number of selections (1 to 1000)")
	flag.Parse()
	if *count < 1 || *count > 1000 {
		log.Fatal("count must be between 1 and 1000")
	}
	rng := rand.New(rand.NewSource(*seed))
	output := corpus{Seed: *seed, Cases: make([]selection, 0, *count)}
	for i := range *count {
		item, err := generate(rng, i)
		if err != nil {
			log.Fatalf("selection %d: %v", i, err)
		}
		output.Cases = append(output.Cases, item)
	}
	data, err := json.Marshal(output, json.Deterministic(true))
	if err != nil {
		log.Fatal(err)
	}
	if _, err := os.Stdout.Write(append(data, '\n')); err != nil {
		log.Fatal(err)
	}
}

func generate(rng *rand.Rand, index int) (selection, error) {
	const firstRound = 10_000_000
	const scoreLimit = 9_007_199_254_740_991
	sel := fmt.Sprintf("diff-%d", index)
	minScore, maxScore, scale := int64(-scoreLimit), int64(scoreLimit), int64(100)
	r := rules.Rules{
		V: 1, Selection: sel, PublicKey: "2152f8d19b791d24453242e15f2eab6cb7cffa7b6a5ed30097960e069881db12",
		OpensAt: 1722803100, ClosesAt: 1722803260, VerificationClosesAt: 1722803304,
		Randomness: types.RoundRef{ChainHash: rules.QuicknetChainHash, Round: firstRound},
		Attributes: []types.Attribute{
			{Key: "score", Type: "int", Min: &minScore, Max: &maxScore, Scale: &scale},
			{Key: "ready", Type: "bool"},
			{Key: "group", Type: "enum", Values: []string{"é", "e\u0301", "lain"}},
		},
		Reasons: []string{"syarat"}, Overflow: map[string]string{}, Eligibility: map[string][]types.Predicate{},
		Ranking: map[string][]types.RankKey{},
	}
	tracks := 1 + rng.Intn(5)
	for i := range tracks {
		track := fmt.Sprintf("t%d", i)
		quota := int64(rng.Intn(12))
		if i == 0 && index%4 == 0 {
			quota += 40
		}
		r.Tracks = append(r.Tracks, types.Track{ID: track, Name: track, Quota: quota})
		r.Order = append(r.Order, track)
		r.Eligibility[track] = []types.Predicate{{Attr: "ready", Op: "==", Value: true}}
		if i%2 == 0 {
			r.Eligibility[track] = append(r.Eligibility[track], types.Predicate{Attr: "group", Op: "in", Value: []any{"é", "e\u0301"}})
		}
		r.Ranking[track] = []types.RankKey{}
		if index%5 != 0 {
			dir := "desc"
			if i%2 != 0 {
				dir = "asc"
			}
			r.Ranking[track] = []types.RankKey{{Attr: "score", Dir: dir}}
		}
	}
	for i, track := range r.Order[:tracks-1] {
		if index%4 == 0 || rng.Intn(2) == 0 {
			r.Overflow[track] = r.Order[i+1+rng.Intn(tracks-i-1)]
		}
	}

	var entries []types.Leaf
	var decisions []types.Decision
	for i, n := 0, rng.Intn(51); i < n; i++ {
		ticket := fmt.Sprintf("%016x%016x", i+1, rng.Uint64())
		score := []int64{minScore, -1, 0, 1, maxScore}[rng.Intn(5)]
		owner := sha256.Sum256([]byte(sel + ticket))
		entries = append(entries, types.Leaf{
			V: 1, Selection: sel, Ticket: ticket, Seq: int64(i + 1),
			Track: r.Order[rng.Intn(tracks)], Owner: hex.EncodeToString(owner[:]), At: r.OpensAt,
			Attrs: map[string]any{"score": score, "ready": rng.Intn(4) != 0, "group": r.Attributes[2].Values[rng.Intn(3)]},
		})
		if rng.Intn(3) == 0 {
			d := types.Decision{V: 1, Selection: sel, Ticket: ticket, Seq: int64(len(decisions) + 1),
				Decision: "disqualify", Reason: "syarat", At: r.ClosesAt}
			decisions = append(decisions, d)
			if rng.Intn(2) == 0 {
				d.Decision = "reinstate"
				d.Seq++
				decisions = append(decisions, d)
			}
		}
	}
	rng.Shuffle(len(entries), func(i, j int) { entries[i], entries[j] = entries[j], entries[i] })
	rng.Shuffle(len(decisions), func(i, j int) { decisions[i], decisions[j] = decisions[j], decisions[i] })
	var randomness [32]byte
	for i := range randomness {
		randomness[i] = byte(rng.Intn(256))
	}
	outcomes, err := allocate.Allocate(r, entries, decisions, randomness[:])
	if err != nil {
		return selection{}, err
	}
	hash, err := allocate.ResultHash(outcomes)
	if err != nil {
		return selection{}, err
	}
	return selection{r, entries, decisions, hex.EncodeToString(randomness[:]), outcomes, hash.String()}, nil
}
