// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Vassel Goleyu

package main

import (
	"encoding/base64"
	"strings"
	"testing"
)

func TestProductionRefusesSimulationAndMissingKey(t *testing.T) {
	for _, tc := range []struct{ mode, key, want string }{
		{"simulation", "", "simulation requires development"},
		{"live", "", "invalid_master_key"},
		{"live", "private-test-invalid-key", "invalid_master_key"},
		{"live", base64.StdEncoding.EncodeToString(make([]byte, 32)), "VERIFLOW_DATABASE_URL is required"},
	} {
		t.Setenv("VERIFLOW_ENV", "production")
		t.Setenv("VERIFLOW_MODE", tc.mode)
		t.Setenv("VERIFLOW_MASTER_KEY", tc.key)
		t.Setenv("VERIFLOW_DATABASE_URL", "")
		err := run(t.Context(), nil)
		if err == nil || !strings.Contains(err.Error(), tc.want) || strings.Contains(err.Error(), "private-test-invalid-key") {
			t.Fatalf("expected sanitized startup rejection, got %v", err)
		}
	}
}
