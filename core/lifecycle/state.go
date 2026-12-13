// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Vassel Goleyu

// Package lifecycle defines the automatic selection transitions.
package lifecycle

const (
	None      = ""
	Draft     = "draft"
	Locked    = "locked"
	Open      = "open"
	Verifying = "verifying"
	Awaiting  = "awaiting_randomness"
	Executed  = "executed"
)

type Schedule struct{ Opens, Closes, ReviewEnds, RoundTime int64 }

// Due returns at most one transition. Late workers must still persist every
// intermediate state in sequence.
func Due(status string, now int64, s Schedule) string {
	switch {
	case status == Locked && now >= s.Opens:
		return Open
	case status == Open && now >= s.Closes:
		return Verifying
	case status == Verifying && now >= s.ReviewEnds:
		return Awaiting
	case status == Awaiting && now >= s.RoundTime:
		return Executed
	default:
		return None
	}
}
