// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Vassel Goleyu

// Package types defines Veriflow v1 wire records and their hash preimages.
package types

import (
	"crypto/sha256"
	json "encoding/json/v2"
	"fmt"

	"veriflow/core/canonical"
	"veriflow/core/merkle"
)

type Leaf struct {
	V         int64          `json:"v"`
	Selection string         `json:"sel"`
	Ticket    string         `json:"ticket"`
	Seq       int64          `json:"seq"`
	Track     string         `json:"track"`
	Attrs     map[string]any `json:"attrs"`
	Owner     string         `json:"owner"`
	At        int64          `json:"at"`
}

type Receipt struct {
	V         int64  `json:"v"`
	Selection string `json:"sel"`
	Ticket    string `json:"ticket"`
	Seq       int64  `json:"seq"`
	Leaf      string `json:"leaf"`
	At        int64  `json:"at"`
}

type Decision struct {
	V         int64  `json:"v"`
	Selection string `json:"sel"`
	Seq       int64  `json:"seq"`
	Ticket    string `json:"ticket"`
	Decision  string `json:"decision"`
	Reason    string `json:"reason"`
	At        int64  `json:"at"`
}

type Commitment struct {
	V           int64  `json:"v"`
	Selection   string `json:"sel"`
	Kind        string `json:"kind"`
	Root        string `json:"root"`
	Count       int64  `json:"count"`
	Rules       string `json:"rules"`
	Anchor      Anchor `json:"anchor"`
	EntriesRoot string `json:"entries_root,omitempty"`
}

type Anchor struct {
	Chain      string `json:"chain"`
	Round      int64  `json:"round"`
	Randomness string `json:"randomness"`
}

type RoundRef struct {
	ChainHash string `json:"chain_hash"`
	Round     int64  `json:"round"`
}

type RoundValue struct {
	RoundRef
	Randomness string `json:"randomness"`
}

type Result struct {
	V             int64      `json:"v"`
	Selection     string     `json:"sel"`
	RulesHash     string     `json:"rules_hash"`
	EntriesRoot   string     `json:"entries_root"`
	DecisionsRoot string     `json:"decisions_root"`
	ResultHash    string     `json:"result_hash"`
	Randomness    RoundValue `json:"randomness"`
}

type Outcome struct {
	Ticket           string `json:"ticket"`
	Track            string `json:"track"`
	Status           string `json:"status"`
	TieUsed          bool   `json:"tie_used"`
	Rank             *int64 `json:"rank,omitzero"`
	WaitlistPosition *int64 `json:"waitlist_position,omitzero"`
	Reason           string `json:"reason,omitempty"`
	FailedPredicate  *int64 `json:"failed_predicate,omitzero"`
}

// Canonical methods encode wire records. Callers validate record fields and
// cross-record semantics against the v1 specification before trusting them.
func (l Leaf) Canonical() ([]byte, error) {
	for key, value := range l.Attrs {
		if !scalar(value) {
			return nil, fmt.Errorf("attribute %q must be a string, integer or boolean", key)
		}
	}
	return encode(l)
}
func (r Receipt) Canonical() ([]byte, error)    { return encode(r) }
func (d Decision) Canonical() ([]byte, error)   { return encode(d) }
func (c Commitment) Canonical() ([]byte, error) { return encode(c) }
func (r Result) Canonical() ([]byte, error)     { return encode(r) }

func LeafHash(leaf Leaf) (merkle.Hash, error) {
	data, err := leaf.Canonical()
	if err != nil {
		return merkle.Hash{}, err
	}
	return merkle.HashLeaf(data), nil
}

func OwnerCommitment(secret []byte) (merkle.Hash, error) {
	const prefix = "veriflow/v1/owner"
	if len(secret) != 32 {
		return merkle.Hash{}, fmt.Errorf("owner secret must be exactly 32 bytes, got %d", len(secret))
	}
	var preimage [len(prefix) + 32]byte
	copy(preimage[:], prefix)
	copy(preimage[len(prefix):], secret)
	return sha256.Sum256(preimage[:]), nil
}

// CanonicalOutcomes encodes the outcome array in its supplied sequence order.
func CanonicalOutcomes(outcomes []Outcome) ([]byte, error) {
	return encode(outcomes)
}

func ResultHash(outcomes []Outcome) (merkle.Hash, error) {
	data, err := CanonicalOutcomes(outcomes)
	if err != nil {
		return merkle.Hash{}, err
	}
	return sha256.Sum256(data), nil
}

func encode(value any) ([]byte, error) {
	// json/v2 rejects invalid UTF-8 in Go strings. The restricted parser then
	// validates numeric bounds and canonicalizes JSON field order and escapes.
	data, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	parsed, err := canonical.Parse(data, false)
	if err != nil {
		return nil, err
	}
	return canonical.Marshal(parsed)
}

func scalar(value any) bool {
	switch value.(type) {
	case string, int, int64, bool:
		return true
	default:
		return false
	}
}
