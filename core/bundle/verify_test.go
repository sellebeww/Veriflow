// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Vassel Goleyu

package bundle

import (
	"bytes"
	"crypto/ed25519"
	"encoding/hex"
	json "encoding/json/v2"
	"strings"
	"testing"

	"veriflow/core/quicknet"
	"veriflow/core/rules"
	"veriflow/core/sign"
	"veriflow/core/types"
)

func TestReceiptMembershipAndFailureCodes(t *testing.T) {
	secret := bytes.Repeat([]byte{0x32}, 32)
	owner, _ := types.OwnerCommitment(secret)
	private := ed25519.NewKeyFromSeed(bytes.Repeat([]byte{0x23}, ed25519.SeedSize))
	key := private.Public().(ed25519.PublicKey)
	r := types.Rules{Selection: "test-only", Tracks: []types.Track{{ID: "a"}}, OpensAt: 10, ClosesAt: 30}
	leaf := types.Leaf{V: 1, Selection: r.Selection, Seq: 1, Ticket: strings.Repeat("a", 32), Track: "a", Attrs: map[string]any{}, Owner: owner.String(), At: 20}
	hash, err := types.LeafHash(leaf)
	if err != nil {
		t.Fatal(err)
	}
	payload := types.Receipt{V: 1, Selection: r.Selection, Seq: leaf.Seq, Ticket: leaf.Ticket, Leaf: hash.String(), At: leaf.At}
	raw, err := payload.Canonical()
	if err != nil {
		t.Fatal(err)
	}
	signature, err := sign.Sign(sign.Receipt, private, raw)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, code string
		mutate     func(*Envelope, *types.Leaf, *string)
		entries    []types.Leaf
	}{
		{"valid", "", nil, []types.Leaf{leaf}},
		{"omitted", "receipt_omitted", nil, nil},
		{"changed secret", "receipt_owner", func(_ *Envelope, _ *types.Leaf, secret *string) { *secret = strings.Repeat("0", 64) }, []types.Leaf{leaf}},
		{"changed leaf", "receipt_leaf", func(_ *Envelope, l *types.Leaf, _ *string) { l.At++ }, []types.Leaf{leaf}},
		{"changed signature", "receipt_signature", func(env *Envelope, _ *types.Leaf, _ *string) { env.Signature = strings.Repeat("0", 128) }, []types.Leaf{leaf}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			env, fileLeaf, secretText := Envelope{Payload: raw, Signature: hex.EncodeToString(signature)}, leaf, hex.EncodeToString(secret)
			if tc.mutate != nil {
				tc.mutate(&env, &fileLeaf, &secretText)
			}
			data, err := json.Marshal(struct {
				Receipt Envelope   `json:"receipt"`
				Leaf    types.Leaf `json:"leaf"`
				Secret  string     `json:"secret"`
			}{env, fileLeaf, secretText})
			if err != nil {
				t.Fatal(err)
			}
			ticket, err := verifyReceipt(data, r, key, tc.entries)
			if tc.code == "" {
				if err != nil || ticket != leaf.Ticket {
					t.Fatalf("valid receipt: %s %v", ticket, err)
				}
			} else if err == nil || err.Error() != tc.code {
				t.Fatalf("expected %s, got %v", tc.code, err)
			}
		})
	}
}

func TestCommitmentRejectsAnchorBeforeCutoff(t *testing.T) {
	private := ed25519.NewKeyFromSeed(make([]byte, 32))
	key := private.Public().(ed25519.PublicKey)
	at, _ := quicknet.TimeOf(10_000_000)
	r := types.Rules{Selection: "test-only", ClosesAt: at + 3}
	digest := strings.Repeat("a", 64)
	c := types.Commitment{V: 1, Selection: r.Selection, Kind: "entries", Root: digest, Rules: digest,
		Anchor: types.Anchor{Chain: rules.QuicknetChainHash, Round: 10_000_000, Randomness: digest}}
	raw, err := c.Canonical()
	if err != nil {
		t.Fatal(err)
	}
	sig, err := sign.Sign(sign.Commit, private, raw)
	if err != nil {
		t.Fatal(err)
	}
	env := Envelope{Payload: raw, Signature: hex.EncodeToString(sig)}
	if _, err = commitment(env, key, r, "entries", digest, digest, "", 0); err == nil {
		t.Fatal("stale anchor accepted")
	}
	r.ClosesAt = at + 2
	if _, err = commitment(env, key, r, "entries", digest, digest, "", 0); err != nil {
		t.Fatalf("scheduled boundary: %v", err)
	}
}
