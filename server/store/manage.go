// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Vassel Goleyu

package store

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	json "encoding/json/v2"

	"github.com/jackc/pgx/v5"
	"veriflow/core/lifecycle"
	"veriflow/core/rules"
	"veriflow/core/sign"
)

func DecodeRules(raw []byte) (rules.Rules, error) {
	var r rules.Rules
	err := json.Unmarshal(raw, &r, ruleValues, json.RejectUnknownMembers(true))
	return r, err
}

func scanSelection(row scanner) (Selection, error) {
	var s Selection
	var public []byte
	err := row.Scan(&s.ID, &s.Slug, &public, &s.Status, &s.Name, &s.TimeZone)
	s.PublicKey = hex.EncodeToString(public)
	return s, err
}

const selectionProjection = "SELECT id,slug,public_key,status,coalesce(nullif(name,''),slug),time_zone FROM veriflow.selections"

func (s *Store) BySlug(ctx context.Context, slug string) (Selection, error) {
	sel, err := scanSelection(s.pool.QueryRow(ctx, selectionProjection+" WHERE slug=$1 AND status<>'draft'", slug))
	return sel, publicError(err)
}

func (s *Store) Owned(ctx context.Context, actor, id string) (Selection, error) {
	sel, err := scanSelection(s.pool.QueryRow(ctx, selectionProjection+" WHERE organizer_id=$1 AND id=$2", actor, id))
	return sel, publicError(err)
}

func (s *Store) OwnedPage(ctx context.Context, actor, after string) ([]Selection, error) {
	rows, err := s.pool.Query(ctx, selectionProjection+" WHERE organizer_id=$1 AND id>$2 ORDER BY id LIMIT 100", actor, after)
	if err != nil {
		return nil, publicError(err)
	}
	list, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Selection, error) { return scanSelection(row) })
	return list, publicError(err)
}

func (s *Store) DraftRules(ctx context.Context, actor, id string) ([]byte, error) {
	var raw []byte
	err := s.pool.QueryRow(ctx, `SELECT r.canonical FROM veriflow.rules_versions r
 JOIN veriflow.selections s ON s.id=r.selection_id WHERE s.organizer_id=$1 AND s.id=$2
 ORDER BY r.version DESC LIMIT 1`, actor, id).Scan(&raw)
	return raw, publicError(err)
}

func (s *Store) SaveRules(ctx context.Context, actor, id string, r rules.Rules) error {
	return s.writeRules(ctx, actor, id, &r, nil)
}

// LockRules signs the latest validated draft and publishes it atomically.
func (s *Store) LockRules(ctx context.Context, actor, id, expectedHash string) error {
	var expected []byte
	if expectedHash != "" {
		var ok bool
		expected, ok = decodeHex(expectedHash, 32)
		if !ok {
			return problem(InvalidInput)
		}
	}
	return s.writeRules(ctx, actor, id, nil, expected)
}

func (s *Store) writeRules(ctx context.Context, actor, id string, draft *rules.Rules, expected []byte) error {
	err := transaction(ctx, s.pool, pgx.TxOptions{}, func(tx pgx.Tx) error {
		row, err := lockSelection(ctx, tx, id, &actor)
		if err != nil {
			return err
		}
		if row.status != lifecycle.Draft {
			if draft == nil {
				if expected != nil {
					var digest []byte
					if err := tx.QueryRow(ctx, `SELECT rules_hash FROM veriflow.rules_versions WHERE selection_id=$1 AND locked_at IS NOT NULL`, id).Scan(&digest); err != nil {
						return err
					}
					if subtle.ConstantTimeCompare(digest, expected) != 1 {
						return problem(SelectionConflict)
					}
				}
				return nil
			}
			return problem(SelectionConflict)
		}
		var version int64
		if err = tx.QueryRow(ctx, `SELECT coalesce(max(version),0)+1 FROM veriflow.rules_versions WHERE selection_id=$1`, id).Scan(&version); err != nil {
			return err
		}
		var r rules.Rules
		locking := draft == nil
		if locking {
			var raw []byte
			if err = tx.QueryRow(ctx, `SELECT canonical FROM veriflow.rules_versions WHERE selection_id=$1 AND version=$2`, id, version-1).Scan(&raw); err != nil {
				return err
			}
			r, err = DecodeRules(raw)
			if err != nil {
				return problem(StorageFailure)
			}
		} else {
			r = *draft
		}
		if r.Selection != id || r.PublicKey != hex.EncodeToString(row.public) {
			return problem(InvalidInput)
		}
		if err = rules.Validate(r, rules.QuicknetTimer{}); err != nil {
			return err
		}
		raw, err := r.Canonical()
		if err != nil {
			return problem(InvalidInput)
		}
		digest := sha256.Sum256(raw)
		if expected != nil && subtle.ConstantTimeCompare(digest[:], expected) != 1 {
			return problem(SelectionConflict)
		}
		var at *int64
		var signature []byte
		if locking {
			now, err := databaseSecond(ctx, tx)
			if err != nil {
				return err
			}
			if now >= r.OpensAt {
				return problem(SelectionConflict)
			}
			at = &now
			signature, err = s.signRecord(id, row, sign.Rules, raw)
			if err != nil {
				return err
			}
		}
		reasons := append([]string{}, r.Reasons...)
		_, err = tx.Exec(ctx, `INSERT INTO veriflow.rules_versions(selection_id,version,canonical,rules_hash,signature,locked_at,opens_at,closes_at,verification_closes_at,reason_codes)
  VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`, id, version, raw, digest[:], signature, at, r.OpensAt, r.ClosesAt, r.VerificationClosesAt, reasons)
		if err != nil || !locking {
			return err
		}
		return advancePhase(ctx, tx, id, lifecycle.Draft, lifecycle.Locked)
	})
	if _, ok := err.(*rules.ValidationError); ok {
		return err
	}
	return publicError(err)
}

func (s *Store) signRecord(id string, row lockedRow, domain sign.Domain, raw []byte) ([]byte, error) {
	private, err := s.keys.open(id, row.sealed)
	if err != nil {
		return nil, err
	}
	defer clear(private)
	return sign.Sign(domain, private, raw)
}

func advancePhase(ctx context.Context, tx pgx.Tx, id, from, to string) error {
	var changed bool
	if err := tx.QueryRow(ctx, `SELECT veriflow.advance_phase($1,$2,$3)`, id, from, to).Scan(&changed); err != nil {
		return err
	}
	if !changed {
		return problem(SelectionConflict)
	}
	return nil
}
