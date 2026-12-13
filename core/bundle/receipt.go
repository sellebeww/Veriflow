// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Vassel Goleyu

package bundle

import (
	"crypto/subtle"
	"encoding/hex"

	"veriflow/core/canonical"
	"veriflow/core/rules"
	"veriflow/core/sign"
	"veriflow/core/types"
)

func verifyReceipt(raw []byte, r types.Rules, key []byte, entries []types.Leaf) (string, error) {
	value, err := canonical.Parse(raw, false)
	root, ok := value.(map[string]any)
	if err != nil || !ok || len(root) != 3 {
		return "", issue("receipt_schema")
	}
	var file struct {
		Receipt Envelope   `json:"receipt"`
		Leaf    types.Leaf `json:"leaf"`
		Secret  string     `json:"secret"`
	}
	if decode(raw, &file) != nil {
		return "", issue("receipt_schema")
	}
	var payload types.Receipt
	if decode(file.Receipt.Payload, &payload) != nil || !exactRecord(file.Receipt.Payload, payload) ||
		payload.V != 1 || payload.Selection != r.Selection || payload.Seq < 1 || !lowerHex(payload.Ticket, 16) || !lowerHex(payload.Leaf, 32) {
		return "", issue("receipt_schema")
	}
	if !validSignature(file.Receipt, key, sign.Receipt) {
		return "", issue("receipt_signature")
	}
	l := file.Leaf
	_, matched := textRecord(root["leaf"], l)
	digest, err := types.LeafHash(l)
	if err != nil || !matched || l.V != 1 || l.Selection != r.Selection || l.Seq != payload.Seq || l.Ticket != payload.Ticket || l.At != payload.At ||
		l.At < r.OpensAt || l.At >= r.ClosesAt || digest.String() != payload.Leaf || !lowerHex(l.Owner, 32) ||
		rules.ValidateEntry(r, l.Track, l.Attrs) != nil {
		return "", issue("receipt_leaf")
	}
	if !lowerHex(file.Secret, 32) {
		return "", issue("receipt_owner")
	}
	secret, _ := hex.DecodeString(file.Secret)
	defer clear(secret)
	owner, err := types.OwnerCommitment(secret)
	if err != nil || subtle.ConstantTimeCompare([]byte(owner.String()), []byte(l.Owner)) != 1 {
		return "", issue("receipt_owner")
	}
	if payload.Seq > int64(len(entries)) {
		return "", issue("receipt_omitted")
	}
	committed, err := types.LeafHash(entries[payload.Seq-1])
	if err != nil || digest != committed {
		return "", issue("receipt_omitted")
	}
	return l.Ticket, nil
}
