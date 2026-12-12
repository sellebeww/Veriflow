// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Vassel Goleyu

package main

import (
	"bytes"
	"crypto/ed25519"
	"encoding/hex"
	"fmt"

	"veriflow/core/merkle"
	"veriflow/core/sign"
	"veriflow/core/types"
)

type protocolVectors struct {
	Records []recordVector `json:"records"`
	Owner   ownerVector    `json:"owner"`
}

type ownerVector struct {
	Purpose    string `json:"purpose"`
	TestSecret string `json:"test_secret_hex"`
	Commitment string `json:"commitment"`
}

type recordVector struct {
	Name      string `json:"name"`
	Canonical string `json:"canonical"`
	HashKind  string `json:"hash_kind,omitempty"`
	Hash      string `json:"hash,omitempty"`
}

type signatureVectors struct {
	Purpose       string            `json:"purpose"`
	TestSeed      string            `json:"test_seed_hex"`
	TestPublicKey string            `json:"test_public_key_hex"`
	Cases         []signatureVector `json:"cases"`
}

type signatureVector struct {
	Domain     sign.Domain `json:"domain"`
	Payload    string      `json:"canonical_payload"`
	MessageHex string      `json:"message_hex"`
	Signature  string      `json:"signature_hex"`
	Valid      bool        `json:"valid"`
}

func protocolCases() (protocolVectors, signatureVectors, error) {
	const selection = "contoh"
	const ticket = "00112233445566778899aabbccddeeff"
	const track = "umum"
	const chain = "52db9ba70e0cc0f6eaf7803dd07447a1f5477735fd3f661792ba94600c84e971"
	const randomness = "5e6508f1a1f689accfc8b027dec7eb999b20b4f66582b2621231cabf9601bf57"

	seed := bytes.Repeat([]byte{0x42}, ed25519.SeedSize)
	key := ed25519.NewKeyFromSeed(seed)
	public := hex.EncodeToString(key.Public().(ed25519.PublicKey))
	signed := signatureVectors{Purpose: "TEST ONLY", TestSeed: hex.EncodeToString(seed), TestPublicKey: public}
	var protocol protocolVectors
	secret := bytes.Repeat([]byte{0x24}, 32)
	owner, err := types.OwnerCommitment(secret)
	if err != nil {
		return protocol, signed, err
	}
	protocol.Owner = ownerVector{"TEST ONLY", hex.EncodeToString(secret), owner.String()}
	leaf := types.Leaf{V: 1, Selection: selection, Ticket: ticket, Seq: 1, Track: track, Attrs: map[string]any{"nilai": int64(8550)}, Owner: owner.String(), At: 1722803200}
	leafHash, err := types.LeafHash(leaf)
	if err != nil {
		return protocol, signed, err
	}
	receipt := types.Receipt{V: 1, Selection: selection, Ticket: ticket, Seq: 1, Leaf: leafHash.String(), At: leaf.At}

	round := types.RoundRef{ChainHash: chain, Round: 10000000}
	var min, max, scale int64 = 0, 10000, 100
	rules := types.Rules{
		V: 1, Selection: selection, PublicKey: public, Tracks: []types.Track{{ID: track, Name: "Jalur Umum", Quota: 1}},
		Order: []string{track}, Attributes: []types.Attribute{{Key: "nilai", Type: "int", Min: &min, Max: &max, Scale: &scale}},
		Eligibility: map[string][]types.Predicate{track: {{Attr: "nilai", Op: ">=", Value: int64(7000)}}},
		Ranking:     map[string][]types.RankKey{track: {{Attr: "nilai", Dir: "desc"}}}, Reasons: []string{"verifikasi"},
		OpensAt: 1722803100, ClosesAt: 1722803260, VerificationClosesAt: 1722803304, Randomness: round,
	}
	rulesHash, err := types.RulesHash(rules)
	if err != nil {
		return protocol, signed, err
	}

	decision := types.Decision{V: 1, Selection: selection, Seq: 1, Ticket: ticket, Decision: "reinstate", Reason: "verifikasi", At: 1722803280}
	decisionBytes, err := decision.Canonical()
	if err != nil {
		return protocol, signed, err
	}
	decisionHash := merkle.HashLeaf(decisionBytes)
	anchor := types.Anchor{Chain: chain, Round: round.Round, Randomness: randomness}
	entries := types.Commitment{V: 1, Selection: selection, Kind: "entries", Root: leafHash.String(), Count: 1, Rules: rulesHash.String(), Anchor: anchor}
	decisions := types.Commitment{V: 1, Selection: selection, Kind: "decisions", Root: decisionHash.String(), Count: 1, Rules: rulesHash.String(), Anchor: anchor, EntriesRoot: entries.Root}

	var rank int64 = 1
	outcomes := []types.Outcome{{Ticket: ticket, Track: track, Status: "accepted", Rank: &rank}}
	outcomesHash, err := types.ResultHash(outcomes)
	if err != nil {
		return protocol, signed, err
	}
	result := types.Result{
		V: 1, Selection: selection, RulesHash: rulesHash.String(), EntriesRoot: entries.Root, DecisionsRoot: decisions.Root,
		ResultHash: outcomesHash.String(), Randomness: types.RoundValue{RoundRef: round, Randomness: randomness},
	}
	for _, record := range []struct {
		name, hashKind, hash string
		domain               sign.Domain
		encode               func() ([]byte, error)
	}{
		{"leaf", "merkle_leaf", leafHash.String(), "", leaf.Canonical},
		{"decision", "merkle_leaf", decisionHash.String(), "", decision.Canonical},
		{"rules", "sha256", rulesHash.String(), sign.Rules, rules.Canonical},
		{"receipt", "", "", sign.Receipt, receipt.Canonical},
		{"entries_commitment", "", "", sign.Commit, entries.Canonical},
		{"decisions_commitment", "", "", sign.Commit, decisions.Canonical},
		{"outcomes", "sha256", outcomesHash.String(), "", func() ([]byte, error) { return types.CanonicalOutcomes(outcomes) }},
		{"result", "", "", sign.Result, result.Canonical},
	} {
		data, err := record.encode()
		if err != nil {
			return protocol, signed, fmt.Errorf("%s: %w", record.name, err)
		}
		protocol.Records = append(protocol.Records, recordVector{record.name, string(data), record.hashKind, record.hash})
		if record.domain != "" {
			sig, err := sign.Sign(record.domain, key, data)
			if err != nil {
				return protocol, signed, err
			}
			signed.Cases = append(signed.Cases, signatureCase(record.domain, data, sig, true))
			if record.domain == sign.Receipt {
				signed.Cases = append(signed.Cases, signatureCase(sign.Rules, data, sig, false))
			}
		}
	}
	return protocol, signed, nil
}

func signatureCase(domain sign.Domain, payload, signature []byte, valid bool) signatureVector {
	message := append([]byte("veriflow/v1/"+domain+"\n"), payload...)
	return signatureVector{domain, string(payload), hex.EncodeToString(message), hex.EncodeToString(signature), valid}
}
