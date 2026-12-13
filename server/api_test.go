// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Vassel Goleyu

package server

import (
	"net/http/httptest"
	"net/netip"
	"testing"
)

func TestPeerIPTrustBoundary(t *testing.T) {
	trusted := []netip.Prefix{netip.MustParsePrefix("10.13.0.0/24")}
	for _, tc := range []struct{ peer, forwarded, want string }{
		{"203.0.113.1:1000", "192.0.2.3", "203.0.113.1"},
		{"10.13.0.5:1000", "192.0.2.3, 203.0.113.1, 10.13.0.8", "203.0.113.1"},
		{"10.13.0.5:1000", "192.0.2.3, invalid", "10.13.0.5"},
		{"10.13.0.5:1000", "", "10.13.0.5"},
		{"[::ffff:203.0.113.1]:1000", "192.0.2.3", "203.0.113.1"},
	} {
		req := httptest.NewRequest("GET", "/healthz", nil)
		req.RemoteAddr = tc.peer
		req.Header.Set("X-Forwarded-For", tc.forwarded)
		if got := peerIP(req, trusted); got != tc.want {
			t.Errorf("peer %s forwarded %q: got %s want %s", tc.peer, tc.forwarded, got, tc.want)
		}
	}
}
