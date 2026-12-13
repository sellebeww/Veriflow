// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Vassel Goleyu

package bundle

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	json "encoding/json/v2"
	"errors"
	"slices"

	"veriflow/core/allocate"
	"veriflow/core/canonical"
	"veriflow/core/merkle"
	"veriflow/core/quicknet"
	"veriflow/core/rules"
	"veriflow/core/sign"
	"veriflow/core/types"
)

type canonicalRecord interface{ Canonical() ([]byte, error) }

var values = json.WithUnmarshalers(json.UnmarshalFunc(func(raw []byte, dst *any) error {
	value, err := canonical.Parse(raw, false)
	if err == nil {
		*dst = value
	}
	return err
}))

func normalized(raw []byte) ([]byte, error) {
	value, err := canonical.Parse(raw, false)
	if err != nil {
		return nil, err
	}
	return canonical.Marshal(value)
}

func exactRecord(raw []byte, record canonicalRecord) bool {
	got, err := normalized(raw)
	if err != nil {
		return false
	}
	want, err := record.Canonical()
	return err == nil && bytes.Equal(want, got)
}

func validSignature(envelope Envelope, key []byte, domain sign.Domain) bool {
	sig, err := hex.DecodeString(envelope.Signature)
	if err != nil || hex.EncodeToString(sig) != envelope.Signature {
		return false
	}
	raw, err := normalized(envelope.Payload)
	return err == nil && sign.Verify(domain, key, raw, sig)
}

func decode(raw []byte, dst any) error {
	return json.Unmarshal(raw, dst, values, json.RejectUnknownMembers(true))
}

func issue(code string) error { return errors.New(code) }

type Summary struct {
	Selection     string  `json:"selection"`
	RulesHash     string  `json:"rules_hash"`
	ResultHash    string  `json:"result_hash"`
	EntryCount    int     `json:"entry_count"`
	DecisionCount int     `json:"decision_count"`
	Rounds        []Round `json:"-"`
	ReceiptTicket string  `json:"receipt_ticket,omitempty"`
}

func Verify(raw, receipt []byte, expectedRulesHash string) (Summary, error) {
	var summary Summary
	err := verify(raw, receipt, expectedRulesHash, &summary)
	if err != nil {
		return Summary{}, err
	}
	return summary, nil
}

func verify(raw, receipt []byte, expectedRulesHash string, summary *Summary) error {
	value, err := canonical.Parse(raw, false)
	root, ok := value.(map[string]any)
	if err != nil || !ok || len(root) != 8 {
		return issue("bundle_schema")
	}
	var b Bundle
	if err = decode(raw, &b); err != nil || b.V != 1 || !arrays(root) {
		return issue("bundle_schema")
	}
	var r types.Rules
	err = decode(b.Rules.Payload, &r)
	if err != nil || !exactRecord(b.Rules.Payload, r) || r.Selection != b.Selection || rules.Validate(r, rules.QuicknetTimer{}) != nil {
		return issue("rules_invalid")
	}
	key, err := hex.DecodeString(r.PublicKey)
	if err != nil || !validSignature(b.Rules, key, sign.Rules) {
		return issue("rules_signature")
	}
	rulesHash, err := types.RulesHash(r)
	if err != nil {
		return issue("rules_invalid")
	}
	if expectedRulesHash != "" && expectedRulesHash != rulesHash.String() {
		return issue("untrusted_rules")
	}
	ec, err := commitment(b.Commitments.Entries, key, r, "entries", rulesHash.String(), "", int64(len(b.Entries)))
	if err != nil {
		return err
	}
	entriesRoot, err := entries(b.Entries, root["entries"].([]any), r)
	if err != nil {
		return err
	}
	if ec.Root != entriesRoot {
		return issue("entries_root")
	}
	dc, err := commitment(b.Commitments.Decisions, key, r, "decisions", rulesHash.String(), entriesRoot, int64(len(b.Decisions)))
	if err != nil {
		return err
	}
	decisionsRoot, err := decisions(b.Decisions, root["decisions"].([]any), b.Entries, r)
	if err != nil {
		return err
	}
	if dc.Root != decisionsRoot {
		return issue("decisions_root")
	}
	if dc.Anchor.Round < ec.Anchor.Round {
		return issue("decisions_commitment")
	}
	var result types.Result
	if decode(b.Result.Payload, &result) != nil || !exactRecord(b.Result.Payload, result) ||
		result.V != 1 || result.Selection != r.Selection || result.RulesHash != rulesHash.String() ||
		result.EntriesRoot != entriesRoot || result.DecisionsRoot != decisionsRoot || result.Randomness.RoundRef != r.Randomness ||
		!validSignature(b.Result.Envelope, key, sign.Result) {
		return issue("result_invalid")
	}
	digest, err := rounds(b.Rounds, root["rounds"].([]any), ec, dc, result)
	if err != nil {
		return err
	}
	data, err := normalized(b.Result.Outcomes)
	if err != nil {
		return issue("result_outcomes")
	}
	hash := sha256.Sum256(data)
	if hex.EncodeToString(hash[:]) != result.ResultHash {
		return issue("result_hash")
	}
	outcomes, err := allocate.Allocate(r, b.Entries, b.Decisions, digest)
	if err != nil {
		return issue("allocation")
	}
	expected, err := types.CanonicalOutcomes(outcomes)
	if err != nil || !bytes.Equal(data, expected) {
		return issue("result_outcomes")
	}
	if receipt != nil {
		ticket, err := verifyReceipt(receipt, r, key, b.Entries)
		if err != nil {
			return err
		}
		summary.ReceiptTicket = ticket
	}
	summary.Selection = b.Selection
	summary.RulesHash, summary.ResultHash = rulesHash.String(), result.ResultHash
	summary.EntryCount, summary.DecisionCount = len(b.Entries), len(b.Decisions)
	summary.Rounds = b.Rounds
	return nil
}

func arrays(root map[string]any) bool {
	for _, name := range []string{"entries", "decisions", "rounds"} {
		if _, ok := root[name].([]any); !ok {
			return false
		}
	}
	for _, name := range []string{"rules", "commitments", "result"} {
		if _, ok := root[name].(map[string]any); !ok {
			return false
		}
	}
	return true
}

func textRecord(raw any, record canonicalRecord) ([]byte, bool) {
	data, err := canonical.Marshal(raw)
	if err != nil {
		return nil, false
	}
	expected, err := record.Canonical()
	return expected, err == nil && bytes.Equal(expected, data)
}

func entries(list []types.Leaf, raw []any, r types.Rules) (string, error) {
	if len(list) > rules.MaxEntries {
		return "", issue("entries_count")
	}
	hashes := make([]merkle.Hash, len(list))
	owners, tickets := make(map[string]bool, len(list)), make(map[string]bool, len(list))
	for i, l := range list {
		data, ok := textRecord(raw[i], l)
		if !ok || l.V != 1 || l.Selection != r.Selection || l.Seq != int64(i+1) ||
			l.At < r.OpensAt || l.At >= r.ClosesAt || !lowerHex(l.Owner, 32) || !lowerHex(l.Ticket, 16) ||
			owners[l.Owner] || tickets[l.Ticket] || rules.ValidateEntry(r, l.Track, l.Attrs) != nil {
			return "", issue("entry_invalid")
		}
		owners[l.Owner], tickets[l.Ticket] = true, true
		hashes[i] = merkle.HashLeaf(data)
	}
	return merkle.NewFromLeafHashes(hashes).Root().String(), nil
}

func decisions(list []types.Decision, raw []any, entries []types.Leaf, r types.Rules) (string, error) {
	hashes := make([]merkle.Hash, len(list))
	tickets := make(map[string]bool, len(entries))
	for _, e := range entries {
		tickets[e.Ticket] = true
	}
	for i, d := range list {
		data, ok := textRecord(raw[i], d)
		if !ok || d.V != 1 || d.Selection != r.Selection || d.Seq != int64(i+1) || !tickets[d.Ticket] ||
			d.At < r.ClosesAt || d.At >= r.VerificationClosesAt || !slices.Contains(r.Reasons, d.Reason) ||
			(d.Decision != "disqualify" && d.Decision != "reinstate") {
			return "", issue("decision_invalid")
		}
		hashes[i] = merkle.HashLeaf(data)
	}
	return merkle.NewFromLeafHashes(hashes).Root().String(), nil
}

func lowerHex(s string, n int) bool {
	data, err := hex.DecodeString(s)
	return err == nil && len(data) == n && hex.EncodeToString(data) == s
}

func commitment(env Envelope, key []byte, r types.Rules, kind, rulesHash, entriesRoot string, count int64) (types.Commitment, error) {
	var c types.Commitment
	cutoff := r.ClosesAt
	if kind == "decisions" {
		cutoff = r.VerificationClosesAt
	}
	if decode(env.Payload, &c) != nil || !exactRecord(env.Payload, c) || c.V != 1 || c.Selection != r.Selection ||
		c.Kind != kind || !lowerHex(c.Root, 32) || c.Rules != rulesHash || c.Count < 0 || c.EntriesRoot != entriesRoot ||
		c.Anchor.Chain != rules.QuicknetChainHash || !quicknet.AnchorAtCutoff(c.Anchor.Round, cutoff) ||
		!validSignature(env, key, sign.Commit) {
		return c, issue(kind + "_commitment")
	}
	if c.Count != count {
		return c, issue(kind + "_count")
	}
	return c, nil
}

func rounds(list []Round, raw []any, ec, dc types.Commitment, result types.Result) ([]byte, error) {
	refs := make(map[int64]string, 3)
	for _, ref := range []types.Anchor{ec.Anchor, dc.Anchor, {Chain: result.Randomness.ChainHash, Round: result.Randomness.Round, Randomness: result.Randomness.Randomness}} {
		previous, ok := refs[ref.Round]
		if ref.Chain != rules.QuicknetChainHash || (ok && previous != ref.Randomness) {
			return nil, issue("round_reference")
		}
		refs[ref.Round] = ref.Randomness
	}
	if len(refs) != len(list) {
		return nil, issue("round_count")
	}
	var last int64
	var digest []byte
	for i, r := range list {
		fields, ok := raw[i].(map[string]any)
		if !ok || len(fields) != 4 || r.Round <= last || refs[r.Round] != r.Randomness {
			return nil, issue("round_reference")
		}
		d, err := quicknet.Verify(r, r.Round)
		if err != nil {
			return nil, issue("round_signature")
		}
		if r.Round == result.Randomness.Round {
			digest = d
		}
		last = r.Round
	}
	return digest, nil
}
