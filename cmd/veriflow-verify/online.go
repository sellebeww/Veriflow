// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Vassel Goleyu

package main

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"time"

	"veriflow/core/canonical"
	"veriflow/core/quicknet"
	"veriflow/core/rules"
)

func compareRounds(ctx context.Context, rounds []quicknet.Round) string {
	client := &http.Client{Timeout: 5 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	for _, expected := range rounds {
		var observed, matching bool
		for _, host := range []string{"api.drand.sh", "api2.drand.sh"} {
			lookup := fmt.Sprintf("https://%s/%s/public/%d", host, rules.QuicknetChainHash, expected.Round)
			actual, ok := relayRound(ctx, client, lookup, expected)
			if ok {
				observed = true
				matching = actual == expected
				break
			}
		}
		if !observed {
			return "online_round_unavailable"
		}
		if !matching {
			return "online_round_mismatch"
		}
	}
	return ""
}

func relayRound(ctx context.Context, client *http.Client, url string, expected quicknet.Round) (quicknet.Round, bool) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return quicknet.Round{}, false
	}
	res, err := client.Do(req)
	if err != nil {
		return quicknet.Round{}, false
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		return quicknet.Round{}, false
	}
	raw, err := io.ReadAll(io.LimitReader(res.Body, 4097))
	if err != nil || len(raw) > 4096 {
		return quicknet.Round{}, false
	}
	value, err := canonical.Parse(raw, false)
	object, ok := value.(map[string]any)
	if err != nil || !ok || len(object) != 3 {
		return quicknet.Round{}, false
	}
	actual := expected
	actual.Round, _ = object["round"].(int64)
	actual.Randomness, _ = object["randomness"].(string)
	actual.Signature, _ = object["signature"].(string)
	_, err = quicknet.Verify(actual, expected.Round)
	return actual, err == nil
}
