// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Vassel Goleyu

// Package sign signs and verifies canonical Veriflow v1 payloads.
package sign

import (
	"bytes"
	"crypto/ed25519"
	"crypto/subtle"
	"errors"
	"fmt"

	"filippo.io/edwards25519"

	"veriflow/core/canonical"
)

type Domain string

const (
	Rules   Domain = "rules"
	Receipt Domain = "receipt"
	Commit  Domain = "commit"
	Result  Domain = "result"
)

var inverseCofactor = func() *edwards25519.Scalar {
	encoded := [32]byte{8}
	scalar, err := edwards25519.NewScalar().SetCanonicalBytes(encoded[:])
	if err != nil {
		panic("invalid Edwards25519 cofactor")
	}
	return scalar.Invert(scalar)
}()

// Sign applies pure Ed25519 to the domain prefix followed by the canonical object.
func Sign(domain Domain, private ed25519.PrivateKey, payload []byte) ([]byte, error) {
	if len(private) != ed25519.PrivateKeySize {
		return nil, errors.New("invalid Ed25519 private key length")
	}
	derived := ed25519.NewKeyFromSeed(private[:ed25519.SeedSize])
	if subtle.ConstantTimeCompare(private[ed25519.SeedSize:], derived[ed25519.SeedSize:]) != 1 {
		return nil, errors.New("inconsistent Ed25519 private key")
	}
	message, err := signingMessage(domain, payload)
	if err != nil {
		return nil, err
	}
	return ed25519.Sign(derived, message), nil
}

// Verify checks an Ed25519 signature for the exact domain and canonical object.
// The caller authenticates the selection's public key separately.
func Verify(domain Domain, public ed25519.PublicKey, payload, signature []byte) bool {
	if len(public) != ed25519.PublicKeySize || len(signature) != ed25519.SignatureSize {
		return false
	}
	message, err := signingMessage(domain, payload)
	return err == nil && validPublicKey(public) && ed25519.Verify(public, message, signature)
}

func validPublicKey(encoded ed25519.PublicKey) bool {
	point, err := new(edwards25519.Point).SetBytes(encoded)
	if err != nil || !bytes.Equal(point.Bytes(), encoded) {
		return false
	}
	var cleared edwards25519.Point
	cleared.MultByCofactor(point)
	if cleared.Equal(edwards25519.NewIdentityPoint()) == 1 {
		return false
	}
	// Multiplication by 8 removes torsion. Dividing in the prime-order
	// subgroup must recover the original point.
	return cleared.ScalarMult(inverseCofactor, &cleared).Equal(point) == 1
}

func signingMessage(domain Domain, payload []byte) ([]byte, error) {
	switch domain {
	case Rules, Receipt, Commit, Result:
	default:
		return nil, errors.New("unknown signature domain")
	}
	value, err := canonical.Parse(payload, true)
	if err != nil {
		return nil, fmt.Errorf("signed payload: %w", err)
	}
	if _, ok := value.(map[string]any); !ok {
		return nil, errors.New("signed payload must be a canonical object")
	}
	return append([]byte("veriflow/v1/"+domain+"\n"), payload...), nil
}
