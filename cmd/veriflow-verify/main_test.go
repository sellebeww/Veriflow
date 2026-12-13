// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Vassel Goleyu

package main

import (
	"bytes"
	"encoding/json"
	"testing"
)

func TestUsageAndFileErrors(t *testing.T) {
	for _, tc := range []struct {
		args   []string
		code   string
		status int
	}{
		{[]string{"--json"}, "usage", 2},
		{[]string{"--json", "missing.json", "--receipt"}, "usage", 2},
		{[]string{"--json", "missing.json", "--online"}, "bundle_unreadable", 1},
		{[]string{"--json", "--rules-hash", "invalid", "missing.json"}, "usage", 2},
	} {
		var out bytes.Buffer
		if status := run(t.Context(), tc.args, &out); status != tc.status {
			t.Fatalf("exit %d, want %d", status, tc.status)
		}
		var report output
		if err := json.Unmarshal(out.Bytes(), &report); err != nil || report.OK || report.Code != tc.code {
			t.Fatalf("unexpected report: %s (%v)", out.String(), err)
		}
	}
}
