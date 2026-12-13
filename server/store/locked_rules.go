// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Vassel Goleyu

package store

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	json "encoding/json/v2"
	"errors"
	"slices"

	"github.com/jackc/pgx/v5"

	"veriflow/core/canonical"
	"veriflow/core/rules"
	"veriflow/core/sign"
)

var ruleValues = json.WithUnmarshalers(json.UnmarshalFunc(func(raw []byte, dst *any) error {
	value, err := canonical.Parse(raw, false)
	if err == nil {
		*dst = value
	}
	return err
}))

func lockedRules(ctx context.Context, tx pgx.Tx, selection string, public []byte) (rules.Rules, error) {
	var raw, digest, signature []byte
	var opens, closes, ends int64
	var reasons []string
	err := tx.QueryRow(ctx, `SELECT canonical,rules_hash,signature,opens_at,closes_at,verification_closes_at,reason_codes
		FROM veriflow.rules_versions WHERE selection_id=$1 AND locked_at IS NOT NULL`, selection).
		Scan(&raw, &digest, &signature, &opens, &closes, &ends, &reasons)
	if errors.Is(err, pgx.ErrNoRows) {
		return rules.Rules{}, problem(StorageFailure)
	}
	if err != nil {
		return rules.Rules{}, err
	}
	sum := sha256.Sum256(raw)
	if !bytes.Equal(sum[:], digest) || !sign.Verify(sign.Rules, public, raw, signature) {
		return rules.Rules{}, problem(StorageFailure)
	}
	var r rules.Rules
	if err := json.Unmarshal(raw, &r, ruleValues, json.RejectUnknownMembers(true)); err != nil {
		return rules.Rules{}, problem(StorageFailure)
	}
	if r.Selection != selection || r.PublicKey != hex.EncodeToString(public) ||
		r.OpensAt != opens || r.ClosesAt != closes || r.VerificationClosesAt != ends ||
		!slices.Equal(r.Reasons, reasons) {
		return rules.Rules{}, problem(StorageFailure)
	}
	if err := rules.Validate(r, rules.QuicknetTimer{}); err != nil {
		return rules.Rules{}, problem(StorageFailure)
	}
	encoded, err := r.Canonical()
	if err != nil || !bytes.Equal(encoded, raw) {
		return rules.Rules{}, problem(StorageFailure)
	}
	return r, nil
}
