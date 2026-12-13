// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Vassel Goleyu

package allocate_test

import (
	"math/rand"
	"reflect"
	"slices"
	"testing"
	"testing/quick"

	"veriflow/core/allocate"
	"veriflow/core/rules"
	"veriflow/core/types"
)

type selectionCase struct {
	rules      rules.Rules
	entries    []types.Leaf
	decisions  []types.Decision
	randomness [32]byte
}

func (s selectionCase) run() (allocate.Outcomes, error) {
	return allocate.Allocate(s.rules, s.entries, s.decisions, s.randomness[:])
}

func generatedSelection(seed int64) selectionCase {
	rng := rand.New(rand.NewSource(seed))
	quotas := make([]int64, 1+rng.Intn(5))
	for i := range quotas {
		quotas[i] = int64(rng.Intn(10))
	}
	s := selectionCase{rules: testRules(quotas...)}
	for index, track := range s.rules.Order {
		later := s.rules.Order[index+1:]
		if len(later) != 0 && rng.Intn(3) != 0 {
			s.rules.Overflow[track] = later[rng.Intn(len(later))]
		}
	}
	count := rng.Intn(60) + 1
	for i := 1; i <= count; i++ {
		track := s.rules.Order[rng.Intn(len(quotas))]
		s.entries = append(s.entries, testEntry(i, track, int64(rng.Intn(7)-3), rng.Intn(5) > 0))
		if rng.Intn(4) == 0 {
			s.decisions = append(s.decisions, testDecision(len(s.decisions)+1, i, "disqualify", "dokumen"))
			if rng.Intn(2) == 0 {
				s.decisions = append(s.decisions, testDecision(len(s.decisions)+1, i, "reinstate", "pulih"))
			}
		}
	}
	for i := range s.randomness {
		s.randomness[i] = byte(rng.Intn(256))
	}
	return s
}

func TestAllocationProperties(t *testing.T) {
	const seed, runs = 101213, 1200
	for _, property := range []struct {
		name  string
		check func(int64) bool
	}{
		{"input_order_independent", orderIndependent},
		{"deterministic", deterministic},
		{"one_status_per_ticket", oneStatusPerTicket},
		{"track_capacity", trackCapacity},
		{"seat_conservation", seatConservation},
		{"removing_lower_preserves_higher", removingLower},
		{"adding_below_cutoff_preserves_higher", addingBelowCutoff},
	} {
		t.Run(property.name, func(t *testing.T) {
			config := &quick.Config{MaxCount: runs, Rand: rand.New(rand.NewSource(seed))}
			if err := quick.Check(property.check, config); err != nil {
				t.Fatal(err)
			}
			t.Logf("%d generated selections, seed %d", runs, seed)
		})
	}
}

func orderIndependent(seed int64) bool {
	s := generatedSelection(seed)
	before, err := s.run()
	if err != nil {
		return false
	}
	rng := rand.New(rand.NewSource(seed ^ 7907))
	rng.Shuffle(len(s.entries), func(i, j int) { s.entries[i], s.entries[j] = s.entries[j], s.entries[i] })
	rng.Shuffle(len(s.decisions), func(i, j int) { s.decisions[i], s.decisions[j] = s.decisions[j], s.decisions[i] })
	rng.Shuffle(len(s.rules.Tracks), func(i, j int) { s.rules.Tracks[i], s.rules.Tracks[j] = s.rules.Tracks[j], s.rules.Tracks[i] })
	rng.Shuffle(len(s.rules.Attributes), func(i, j int) {
		s.rules.Attributes[i], s.rules.Attributes[j] = s.rules.Attributes[j], s.rules.Attributes[i]
	})
	after, err := s.run()
	return err == nil && reflect.DeepEqual(before, after)
}

func deterministic(seed int64) bool {
	s := generatedSelection(seed)
	first, err := s.run()
	if err != nil {
		return false
	}
	second, err := s.run()
	if err != nil || !reflect.DeepEqual(first, second) {
		return false
	}
	firstHash, err := allocate.ResultHash(first)
	secondHash, secondErr := allocate.ResultHash(second)
	return err == nil && secondErr == nil && firstHash == secondHash
}

// activeTickets is an independent count of the generated scenario. The generator
// supplies one readiness predicate and creates decision records in log order.
func activeTickets(s selectionCase) map[string]bool {
	disqualified := disqualifications(s)
	active := make(map[string]bool, len(s.entries))
	for _, entry := range s.entries {
		ready, _ := entry.Attrs["ready"].(bool)
		active[entry.Ticket] = ready && !disqualified[entry.Ticket]
	}
	return active
}

func disqualifications(s selectionCase) map[string]bool {
	final := make(map[string]bool)
	for _, decision := range s.decisions {
		final[decision.Ticket] = decision.Decision == "disqualify"
	}
	return final
}

func oneStatusPerTicket(seed int64) bool {
	s := generatedSelection(seed)
	outcomes, err := s.run()
	if err != nil || len(outcomes) != len(s.entries) {
		return false
	}
	active := activeTickets(s)
	disqualified := disqualifications(s)
	seen := make(map[string]bool, len(outcomes))
	for i, outcome := range outcomes {
		entry := s.entries[i]
		if seen[outcome.Ticket] || outcome.Ticket != entry.Ticket || outcome.Track != entry.Track {
			return false
		}
		seen[outcome.Ticket] = true
		switch outcome.Status {
		case allocate.Accepted:
			if !active[outcome.Ticket] || outcome.Rank == nil || *outcome.Rank < 1 || outcome.WaitlistPosition != nil ||
				outcome.Reason != "" || outcome.FailedPredicate != nil {
				return false
			}
		case allocate.Waitlist:
			if !active[outcome.Ticket] || outcome.Rank == nil || *outcome.Rank < 1 ||
				outcome.WaitlistPosition == nil || *outcome.WaitlistPosition < 1 || outcome.Reason != "" || outcome.FailedPredicate != nil {
				return false
			}
		case allocate.Ineligible:
			if disqualified[outcome.Ticket] || active[outcome.Ticket] || outcome.Rank != nil || outcome.WaitlistPosition != nil || outcome.Reason != "" ||
				outcome.FailedPredicate == nil || *outcome.FailedPredicate != 0 || outcome.TieUsed {
				return false
			}
		case allocate.Disqualified:
			if !disqualified[outcome.Ticket] || active[outcome.Ticket] || outcome.Rank != nil || outcome.WaitlistPosition != nil ||
				outcome.Reason != "dokumen" || outcome.FailedPredicate != nil || outcome.TieUsed {
				return false
			}
		default:
			return false
		}
	}
	return true
}

// expectedSeats counts eligible people using the inputs, then accounts for
// forwarded and terminal seats independently of the returned outcome rows.
func expectedSeats(s selectionCase) (available, accepted map[string]int64, base, terminal int64) {
	available = make(map[string]int64)
	accepted = make(map[string]int64)
	eligible := make(map[string]int64)
	active := activeTickets(s)
	for _, entry := range s.entries {
		if active[entry.Ticket] {
			eligible[entry.Track]++
		}
	}
	for _, track := range s.rules.Tracks {
		available[track.ID] = track.Quota
		base += track.Quota
	}
	for _, track := range s.rules.Order {
		accepted[track] = min(eligible[track], available[track])
		spare := available[track] - accepted[track]
		if destination := s.rules.Overflow[track]; destination != "" {
			available[destination] += spare
		} else {
			terminal += spare
		}
	}
	return
}

func trackCapacity(seed int64) bool {
	s := generatedSelection(seed)
	outcomes, err := s.run()
	if err != nil {
		return false
	}
	available, expected, _, _ := expectedSeats(s)
	actual := make(map[string]int64)
	for _, outcome := range outcomes {
		if outcome.Status == allocate.Accepted {
			actual[outcome.Track]++
		}
	}
	for _, track := range s.rules.Order {
		if actual[track] > available[track] || actual[track] != expected[track] {
			return false
		}
	}
	return true
}

func seatConservation(seed int64) bool {
	s := generatedSelection(seed)
	outcomes, err := s.run()
	if err != nil {
		return false
	}
	_, _, base, terminal := expectedSeats(s)
	var actual int64
	for _, outcome := range outcomes {
		if outcome.Status == allocate.Accepted {
			actual++
		}
	}
	return actual+terminal == base
}

func rankedSelection(seed int64) selectionCase {
	rng := rand.New(rand.NewSource(seed))
	n := 2 + rng.Intn(30)
	s := selectionCase{rules: testRules(int64(1 + rng.Intn(n)))}
	for i, score := range rng.Perm(n) {
		s.entries = append(s.entries, testEntry(i+1, "a", int64(score), true))
	}
	return s
}

func removingLower(seed int64) bool {
	s := rankedSelection(seed)
	before, err := s.run()
	if err != nil {
		return false
	}
	remove := slices.IndexFunc(before, func(o types.Outcome) bool { return o.Rank != nil && *o.Rank == int64(len(before)) })
	if remove < 0 {
		return false
	}
	s.entries = slices.Delete(s.entries, remove, remove+1)
	after, err := s.run()
	return err == nil && unaffected(before, after, before[remove].Ticket)
}

func addingBelowCutoff(seed int64) bool {
	s := rankedSelection(seed)
	before, err := s.run()
	if err != nil {
		return false
	}
	s.entries = append(s.entries, testEntry(len(s.entries)+1, "a", -1000, true))
	after, err := s.run()
	if err != nil || len(after) != len(before)+1 {
		return false
	}
	added := after[len(after)-1]
	return added.Status == allocate.Waitlist && added.Rank != nil && *added.Rank == int64(len(after)) &&
		unaffected(before, after[:len(after)-1], "")
}

func unaffected(before, after allocate.Outcomes, excluded string) bool {
	next := 0
	for _, original := range before {
		if original.Ticket == excluded {
			continue
		}
		if next == len(after) || !reflect.DeepEqual(original, after[next]) {
			return false
		}
		next++
	}
	return next == len(after)
}

func BenchmarkAllocate50000(b *testing.B) {
	s := selectionCase{rules: testRules(1000, 2000, 3000, 4000, 5000)}
	s.rules.Overflow = map[string]string{"a": "b", "b": "d", "c": "d", "d": "e"}
	for i := 1; i <= rules.MaxEntries; i++ {
		track := s.rules.Order[(i-1)%len(s.rules.Order)]
		s.entries = append(s.entries, testEntry(i, track, int64((i*17)%131), i%17 != 0))
		if i%13 == 0 {
			s.decisions = append(s.decisions, testDecision(len(s.decisions)+1, i, "disqualify", "dokumen"))
		}
	}
	slices.Reverse(s.entries)
	b.ReportAllocs()
	for b.Loop() {
		outcomes, err := s.run()
		if err != nil || len(outcomes) != rules.MaxEntries {
			b.Fatalf("Allocate returned %d outcomes: %v", len(outcomes), err)
		}
	}
}
