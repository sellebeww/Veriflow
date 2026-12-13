// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Vassel Goleyu

// Package quicknet verifies v1 rounds under the pinned League of Entropy key.
package quicknet

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"

	"github.com/drand/drand/v2/common"
	"github.com/drand/drand/v2/crypto"
	"veriflow/core/canonical"
	"veriflow/core/rules"
	"veriflow/core/types"
)

const publicKey = "83cf0f2896adee7eb8b5f01fcad3912212c437e0073e911fb90022d3e760183c8c4b450b6a0a6c3ac6a5776a2d1064510d1fec758c921cc22b0e17e63aaf4bcb5ed66304de9cf809bd274ca73bab4af5a6e9c76a4bc09e76eae8991ef5ece45a"
const genesis = 1692803367
const period = 3

type Round struct {
	types.RoundValue
	Signature string `json:"signature"`
}

var ErrInvalid = errors.New("invalid Quicknet beacon")

func TimeOf(round int64) (int64, bool) {
	if round < 1 || round-1 > (canonical.MaxSafeInteger-genesis)/period {
		return 0, false
	}
	return genesis + (round-1)*period, true
}

func Verify(r Round, exact int64) ([]byte, error) {
	if _, ok := TimeOf(r.Round); !ok || r.ChainHash != rules.QuicknetChainHash || (exact != 0 && r.Round != exact) {
		return nil, ErrInvalid
	}
	sig, err := hex.DecodeString(r.Signature)
	if err != nil || len(sig) != 48 || hex.EncodeToString(sig) != r.Signature {
		return nil, ErrInvalid
	}
	scheme := crypto.NewPedersenBLSUnchainedG1()
	g1 := scheme.SigGroup.Point()
	if err := g1.UnmarshalBinary(sig); err != nil || g1.Equal(scheme.SigGroup.Point().Null()) {
		return nil, ErrInvalid
	}
	encoded, err := g1.MarshalBinary()
	if err != nil || !bytes.Equal(encoded, sig) {
		return nil, ErrInvalid
	}
	keyBytes, err := hex.DecodeString(publicKey)
	if err != nil {
		return nil, ErrInvalid
	}
	key := scheme.KeyGroup.Point()
	if err = key.UnmarshalBinary(keyBytes); err != nil {
		return nil, ErrInvalid
	}
	if err = scheme.VerifyBeacon(&common.Beacon{Round: uint64(r.Round), Signature: sig}, key); err != nil {
		return nil, ErrInvalid
	}
	digest := sha256.Sum256(sig)
	if hex.EncodeToString(digest[:]) != r.Randomness {
		return nil, ErrInvalid
	}
	return digest[:], nil
}

// AnchorAtCutoff allows the pulse that covers the cutoff or a later one.
func AnchorAtCutoff(round, cutoff int64) bool {
	at, ok := TimeOf(round)
	return ok && at >= cutoff-(period-1)
}
