// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Vassel Goleyu

package store

import (
	"context"
	"encoding/hex"
	json "encoding/json/v2"

	"github.com/jackc/pgx/v5"
	"veriflow/core/bundle"
	"veriflow/core/lifecycle"
	"veriflow/core/rules"
	"veriflow/core/types"
)

const NotReady Code = "not_ready"

type Summary struct {
	Selection
	Rules     bundle.Envelope  `json:"rules"`
	Entries   *bundle.Envelope `json:"entries_commitment,omitempty"`
	Decisions *bundle.Envelope `json:"decisions_commitment,omitempty"`
}

type queryer interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
	QueryRow(context.Context, string, ...any) pgx.Row
}

func quicknetRound(at int64) (int64, bool) {
	return (rules.QuicknetTimer{}).RoundAtOrAfter(rules.QuicknetChainHash, at)
}

func scanEnvelope(row scanner) (bundle.Envelope, error) {
	var raw, sig []byte
	err := row.Scan(&raw, &sig)
	return bundle.Envelope{Payload: raw, Signature: hex.EncodeToString(sig)}, err
}

func loadRules(ctx context.Context, q queryer, id string) (bundle.Envelope, error) {
	return scanEnvelope(q.QueryRow(ctx, `SELECT canonical,signature FROM veriflow.rules_versions WHERE selection_id=$1 AND locked_at IS NOT NULL`, id))
}

func loadCommitment(ctx context.Context, q queryer, id, kind string) (bundle.Envelope, error) {
	return scanEnvelope(q.QueryRow(ctx, `SELECT canonical,signature FROM veriflow.commitments WHERE selection_id=$1 AND kind=$2`, id, kind))
}

func (s *Store) PublicSummary(ctx context.Context, slug string) (Summary, error) {
	var out Summary
	err := transaction(ctx, s.pool, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		var err error
		out.Selection, err = scanSelection(tx.QueryRow(ctx, selectionProjection+" WHERE slug=$1 AND status<>'draft'", slug))
		if err != nil {
			return err
		}
		out.Rules, err = loadRules(ctx, tx, out.ID)
		if err != nil {
			return err
		}
		if EntriesPublished(out.Status) {
			e, err := loadCommitment(ctx, tx, out.ID, "entries")
			if err != nil {
				return err
			}
			out.Entries = &e
		}
		if DecisionsPublished(out.Status) {
			d, err := loadCommitment(ctx, tx, out.ID, "decisions")
			if err != nil {
				return err
			}
			out.Decisions = &d
		}
		return nil
	})
	return out, publicError(err)
}

func EntriesPublished(status string) bool {
	return status == lifecycle.Verifying || DecisionsPublished(status)
}
func DecisionsPublished(status string) bool {
	return status == lifecycle.Awaiting || status == lifecycle.Executed
}

func allEntries(ctx context.Context, q queryer, id string) ([]types.Leaf, error) {
	rows, err := q.Query(ctx, publicEntry+" WHERE selection_id=$1 ORDER BY seq", id)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (types.Leaf, error) { return scanLeaf(id, row) })
}

func allDecisions(ctx context.Context, q queryer, id string) ([]types.Decision, error) {
	rows, err := q.Query(ctx, `SELECT seq,ticket,decision,reason,at FROM veriflow.decisions WHERE selection_id=$1 ORDER BY seq`, id)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (types.Decision, error) { return scanDecision(id, row) })
}

func (s *Store) PublicResult(ctx context.Context, sel Selection) (bundle.Result, error) {
	if sel.Status != lifecycle.Executed {
		return bundle.Result{}, problem(NotReady)
	}
	r, err := loadResult(ctx, s.pool, sel.ID)
	return r, publicError(err)
}

func loadResult(ctx context.Context, q queryer, id string) (bundle.Result, error) {
	var raw, sig, outcomes []byte
	err := q.QueryRow(ctx, `SELECT canonical,signature,outcomes FROM veriflow.results WHERE selection_id=$1`, id).Scan(&raw, &sig, &outcomes)
	return bundle.Result{Envelope: bundle.Envelope{Payload: raw, Signature: hex.EncodeToString(sig)}, Outcomes: outcomes}, err
}

func (s *Store) Bundle(ctx context.Context, sel Selection) ([]byte, error) {
	if sel.Status != lifecycle.Executed {
		return nil, problem(NotReady)
	}
	b := bundle.Bundle{V: 1, Selection: sel.ID}
	err := transaction(ctx, s.pool, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		var err error
		if b.Rules, err = loadRules(ctx, tx, sel.ID); err != nil {
			return err
		}
		if b.Entries, err = allEntries(ctx, tx, sel.ID); err != nil {
			return err
		}
		if b.Decisions, err = allDecisions(ctx, tx, sel.ID); err != nil {
			return err
		}
		if b.Commitments.Entries, err = loadCommitment(ctx, tx, sel.ID, "entries"); err != nil {
			return err
		}
		if b.Commitments.Decisions, err = loadCommitment(ctx, tx, sel.ID, "decisions"); err != nil {
			return err
		}
		if b.Result, err = loadResult(ctx, tx, sel.ID); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `SELECT round,randomness,signature FROM veriflow.beacon_rounds WHERE selection_id=$1 ORDER BY round`, sel.ID)
		if err != nil {
			return err
		}
		b.Rounds, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (bundle.Round, error) {
			var r bundle.Round
			var digest, sig []byte
			err := row.Scan(&r.Round, &digest, &sig)
			r.ChainHash = rules.QuicknetChainHash
			r.Randomness, r.Signature = hex.EncodeToString(digest), hex.EncodeToString(sig)
			return r, err
		})
		return err
	})
	if err != nil {
		return nil, publicError(err)
	}
	raw, err := json.Marshal(b, json.Deterministic(true))
	return raw, publicError(err)
}
