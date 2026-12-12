// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Vassel Goleyu

package sign_test

import (
	"bytes"
	"crypto/ed25519"
	"testing"

	"veriflow/core/sign"
)

func TestSigningDomains(t *testing.T) {
	key := ed25519.NewKeyFromSeed(make([]byte, ed25519.SeedSize)) // Public test seed only.
	public := key.Public().(ed25519.PublicKey)
	payload := []byte(`{"v":1}`)
	domains := []sign.Domain{sign.Rules, sign.Receipt, sign.Commit, sign.Result}
	for _, domain := range domains {
		t.Run(string(domain), func(t *testing.T) {
			sig, err := sign.Sign(domain, key, payload)
			if err != nil {
				t.Fatal(err)
			}
			want := ed25519.Sign(key, append([]byte("veriflow/v1/"+string(domain)+"\n"), payload...))
			if !bytes.Equal(sig, want) {
				t.Fatal("signature differs from domain-prefixed Ed25519")
			}
			for _, other := range domains {
				if sign.Verify(other, public, payload, sig) != (other == domain) {
					t.Errorf("verification in domain %q", other)
				}
			}
			if sign.Verify(domain, public, []byte(`{"v":2}`), sig) {
				t.Fatal("verified modified payload")
			}
		})
	}
}

func TestSigningRejectsInvalidInputs(t *testing.T) {
	key := ed25519.NewKeyFromSeed(make([]byte, ed25519.SeedSize)) // Public test seed only.
	public := key.Public().(ed25519.PublicKey)
	for _, raw := range []string{` {"v":1}`, `{"x":0,"x":1}`, `[]`, `null`} {
		if _, err := sign.Sign(sign.Rules, key, []byte(raw)); err == nil {
			t.Errorf("signed %q", raw)
		}
		sig := ed25519.Sign(key, append([]byte("veriflow/v1/rules\n"), raw...))
		if sign.Verify(sign.Rules, public, []byte(raw), sig) {
			t.Errorf("verified %q", raw)
		}
	}
	payload := []byte("{}")
	if _, err := sign.Sign(sign.Domain("other"), key, payload); err == nil {
		t.Fatal("signed unknown domain")
	}
	if _, err := sign.Sign(sign.Rules, key[:10], payload); err == nil {
		t.Fatal("accepted short key")
	}
	sig, err := sign.Sign(sign.Rules, key, payload)
	if err != nil {
		t.Fatal(err)
	}
	if sign.Verify(sign.Rules, public[:10], payload, sig) || sign.Verify(sign.Rules, public, payload, sig[:10]) ||
		sign.Verify(sign.Domain("other"), public, payload, sig) {
		t.Fatal("accepted invalid domain, key or signature length")
	}
}

func TestRejectsNonPrimeOrderKeys(t *testing.T) {
	payload := []byte("{}")
	identity := make(ed25519.PublicKey, ed25519.PublicKeySize)
	identity[0] = 1
	unbound := make([]byte, ed25519.SignatureSize)
	unbound[0] = 1 // R is the identity and S is zero.
	if sign.Verify(sign.Rules, identity, payload, unbound) {
		t.Fatal("accepted an identity key")
	}

	valid := ed25519.NewKeyFromSeed(make([]byte, ed25519.SeedSize))
	valid[ed25519.SeedSize] ^= 1
	if _, err := sign.Sign(sign.Rules, valid, payload); err == nil {
		t.Fatal("accepted an inconsistent private key")
	}
}
