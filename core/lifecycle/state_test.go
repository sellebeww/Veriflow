// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Vassel Goleyu

package lifecycle

import "testing"

func TestDue(t *testing.T) {
	schedule := Schedule{10, 20, 30, 90}
	for _, tc := range []struct {
		status string
		now    int64
		next   string
	}{
		{Draft, 100, None}, {Locked, 9, None}, {Locked, 10, Open}, {Locked, 100, Open},
		{Open, 19, None}, {Open, 20, Verifying}, {Open, 100, Verifying},
		{Verifying, 29, None}, {Verifying, 30, Awaiting}, {Verifying, 100, Awaiting},
		{Awaiting, 89, None}, {Awaiting, 90, Executed}, {Executed, 100, None}, {"bad", 100, None},
	} {
		if got := Due(tc.status, tc.now, schedule); got != tc.next {
			t.Errorf("Due(%s,%d)=%s want %s", tc.status, tc.now, got, tc.next)
		}
	}
}
