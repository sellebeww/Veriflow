// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Vassel Goleyu

package rules

import "veriflow/core/canonical"

const (
	QuicknetChainHash = "52db9ba70e0cc0f6eaf7803dd07447a1f5477735fd3f661792ba94600c84e971"
	quicknetGenesis   = 1692803367
	quicknetPeriod    = 3
	verificationLag   = 60
)

// ChainTimer returns the first round scheduled at or after a Unix second.
// Implementations must be deterministic and perform no I/O.
type ChainTimer interface {
	RoundAtOrAfter(chainHash string, unixSeconds int64) (round int64, ok bool)
}

// QuicknetTimer uses the pinned v1 schedule.
type QuicknetTimer struct{}

func (QuicknetTimer) RoundAtOrAfter(chainHash string, unixSeconds int64) (int64, bool) {
	if chainHash != QuicknetChainHash || unixSeconds < 0 || unixSeconds > canonical.MaxSafeInteger {
		return 0, false
	}
	elapsed := max(0, unixSeconds-quicknetGenesis)
	offset := (elapsed + quicknetPeriod - 1) / quicknetPeriod
	if quicknetGenesis+offset*quicknetPeriod > canonical.MaxSafeInteger {
		return 0, false
	}
	return offset + 1, true
}

func validateSchedule(r Rules, timer ChainTimer) error {
	switch {
	case r.OpensAt < 0 || !safeInteger(r.OpensAt):
		return field(Schedule, "/opens_at", "", "", "expected a nonnegative safe Unix second")
	case r.ClosesAt <= r.OpensAt || !safeInteger(r.ClosesAt):
		return field(Schedule, "/closes_at", "", "", "registration close must follow opening")
	case r.VerificationClosesAt <= r.ClosesAt || r.VerificationClosesAt > canonical.MaxSafeInteger-verificationLag:
		return field(Schedule, "/verification_closes_at", "", "", "verification close must follow registration close and leave a safe deadline")
	case r.Randomness.ChainHash != QuicknetChainHash:
		return field(Schedule, "/randomness/chain_hash", "", "", "expected the pinned Quicknet chain")
	case timer == nil || r.Randomness.Round <= 0 || !safeInteger(r.Randomness.Round):
		return field(Schedule, "/randomness/round", "", "", "expected a positive safe round and a chain timer")
	}
	expected, ok := timer.RoundAtOrAfter(r.Randomness.ChainHash, r.VerificationClosesAt+verificationLag)
	if !ok || expected != r.Randomness.Round {
		return field(Schedule, "/randomness/round", "", "", "expected the first round at or after verification close plus 60 seconds")
	}
	return nil
}
