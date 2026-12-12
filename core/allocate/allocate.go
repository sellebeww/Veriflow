// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Vassel Goleyu

// Package allocate computes Veriflow v1 outcomes from locked selection data.
package allocate

import (
	"bytes"
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"slices"
	"strings"

	"veriflow/core/merkle"
	"veriflow/core/rules"
	"veriflow/core/types"
)

type Outcomes []types.Outcome

const (
	Accepted     = "accepted"
	Waitlist     = "waitlist"
	Ineligible   = "ineligible"
	Disqualified = "disqualified"
)

type entryRef struct {
	index  int
	ticket [16]byte
}

type candidate struct {
	output  int
	primary []int64
	tie     [sha256.Size]byte
	ticket  [16]byte
}

// Allocate computes outcomes in entry sequence order without changing inputs.
// The caller supplies verified randomness for the locked round. This function
// checks the fields needed for allocation; the bundle verifier is responsible
// for wire metadata, cryptographic proofs, and log completeness.
func Allocate(r rules.Rules, entries []types.Leaf, decisions []types.Decision, randomness []byte) (Outcomes, error) {
	if len(entries) > rules.MaxEntries {
		return nil, inputError(rules.Limit, "/entries", "", "the selection exceeds 50,000 entries")
	}
	if len(randomness) != sha256.Size {
		return nil, inputError(rules.Invalid, "/randomness", "", "expected exactly 32 bytes")
	}
	if err := rules.Validate(r, rules.QuicknetTimer{}); err != nil {
		return nil, err
	}
	refs, tickets, err := checkEntries(r, entries)
	if err != nil {
		return nil, err
	}
	latest, err := lastDecisions(r, tickets, decisions)
	if err != nil {
		return nil, err
	}

	ranking := rankingKeys(r.Ranking)
	candidates := make(map[string][]candidate, len(r.Tracks))
	outcomes := make(Outcomes, len(entries))
	for output, ref := range refs {
		entry := entries[ref.index]
		outcome := &outcomes[output]
		outcome.Track, outcome.Ticket = entry.Track, entry.Ticket
		if decision := latest[entry.Ticket]; decision.Decision == "disqualify" {
			outcome.Status, outcome.Reason = Disqualified, decision.Reason
			continue
		}
		if index, failed := firstFailure(r.Eligibility[entry.Track], entry.Attrs); failed {
			outcome.Status, outcome.FailedPredicate = Ineligible, &index
			continue
		}
		candidates[entry.Track] = append(candidates[entry.Track], makeCandidate(entry, ranking[entry.Track], output, ref.ticket, randomness))
	}

	quotas := make(map[string]int64, len(r.Tracks))
	for _, track := range r.Tracks {
		quotas[track.ID] = track.Quota
	}
	for _, track := range r.Order {
		group := candidates[track]
		slices.SortFunc(group, compareCandidates)
		accepted := min(quotas[track], int64(len(group)))
		for i, candidate := range group {
			outcome := &outcomes[candidate.output]
			rank := int64(i) + 1
			outcome.Rank = &rank
			outcome.TieUsed = (i > 0 && slices.Equal(group[i-1].primary, candidate.primary)) ||
				(i+1 < len(group) && slices.Equal(candidate.primary, group[i+1].primary))
			if rank <= accepted {
				outcome.Status = Accepted
			} else {
				position := rank - accepted
				outcome.Status, outcome.WaitlistPosition = Waitlist, &position
			}
		}
		if to, ok := r.Overflow[track]; ok {
			quotas[to] += quotas[track] - accepted
		}
	}
	return outcomes, nil
}

// ResultHash hashes the canonical outcomes, in entry sequence order.
func ResultHash(outcomes Outcomes) (merkle.Hash, error) {
	return types.ResultHash(outcomes)
}

func makeCandidate(entry types.Leaf, keys []types.RankKey, output int, ticket [16]byte, randomness []byte) candidate {
	primary := make([]int64, len(keys))
	for i, key := range keys {
		value, _ := rules.Integer(entry.Attrs[key.Attr])
		if key.Dir == "desc" {
			value = -value // Validated safe integers can be negated without overflow.
		}
		primary[i] = value
	}
	var preimage [sha256.Size + 16]byte
	copy(preimage[:sha256.Size], randomness)
	copy(preimage[sha256.Size:], ticket[:])
	return candidate{output: output, primary: primary, tie: sha256.Sum256(preimage[:]), ticket: ticket}
}

func compareCandidates(a, b candidate) int {
	if primary := slices.Compare(a.primary, b.primary); primary != 0 {
		return primary
	}
	if tie := bytes.Compare(a.tie[:], b.tie[:]); tie != 0 {
		return tie
	}
	return bytes.Compare(a.ticket[:], b.ticket[:])
}

// Later occurrences of an attribute cannot affect a comparison once its
// first occurrence has matched. Keep at most one key per attribute.
func rankingKeys(ranking map[string][]types.RankKey) map[string][]types.RankKey {
	result := make(map[string][]types.RankKey, len(ranking))
	for track, keys := range ranking {
		seen := make(map[string]bool, min(len(keys), rules.MaxAttributes))
		for _, key := range keys {
			if !seen[key.Attr] {
				result[track] = append(result[track], key)
				seen[key.Attr] = true
			}
		}
	}
	return result
}

func checkEntries(r rules.Rules, entries []types.Leaf) ([]entryRef, map[string]struct{}, error) {
	refs := make([]entryRef, 0, len(entries))
	tickets := make(map[string]struct{}, len(entries))
	sequences := make(map[int64]struct{}, len(entries))
	for i, entry := range entries {
		if err := rules.ValidateEntry(r, entry.Track, entry.Attrs); err != nil {
			issue, ok := err.(*rules.ValidationError)
			if !ok {
				return nil, nil, err
			}
			field := *issue
			field.Path = indexPath("/entries", i) + field.Path
			return nil, nil, &field
		}
		if !validSequence(entry.Seq) {
			return nil, nil, inputError(rules.Invalid, indexPath("/entries", i)+"/seq", entry.Track, "expected a positive safe sequence")
		}
		if _, exists := sequences[entry.Seq]; exists {
			return nil, nil, inputError(rules.Duplicate, indexPath("/entries", i)+"/seq", entry.Track, "duplicate entry sequence")
		}
		ref := entryRef{index: i}
		if !decodeTicket(&ref.ticket, entry.Ticket) {
			return nil, nil, inputError(rules.Invalid, indexPath("/entries", i)+"/ticket", entry.Track, "expected a 16-byte ticket in lowercase hex")
		}
		if _, exists := tickets[entry.Ticket]; exists {
			return nil, nil, inputError(rules.Duplicate, indexPath("/entries", i)+"/ticket", entry.Track, "duplicate entry ticket")
		}
		sequences[entry.Seq] = struct{}{}
		tickets[entry.Ticket] = struct{}{}
		refs = append(refs, ref)
	}
	slices.SortFunc(refs, func(a, b entryRef) int { return cmp.Compare(entries[a.index].Seq, entries[b.index].Seq) })
	return refs, tickets, nil
}

func decodeTicket(out *[16]byte, ticket string) bool {
	if len(ticket) != 2*len(out) || strings.ContainsAny(ticket, "ABCDEF") {
		return false
	}
	_, err := hex.Decode(out[:], []byte(ticket))
	return err == nil
}
