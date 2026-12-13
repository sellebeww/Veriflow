// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Vassel Goleyu

package store

import (
	"context"
	"errors"
	"slices"

	"github.com/jackc/pgx/v5"

	"veriflow/core/canonical"
	"veriflow/core/types"
)

type DecisionInput struct {
	Ticket   string
	Decision string
	Reason   string
}

// RecordDecision accepts an organizer identity from the authenticated caller.
func (s *Store) RecordDecision(ctx context.Context, organizer, selection string, input DecisionInput) (types.Decision, error) {
	ticket, valid := decodeHex(input.Ticket, 16)
	if !valid || !validID.MatchString(organizer) || !validID.MatchString(selection) ||
		!validID.MatchString(input.Reason) || (input.Decision != "disqualify" && input.Decision != "reinstate") {
		return types.Decision{}, problem(InvalidInput)
	}
	var result types.Decision
	err := transaction(ctx, s.pool, pgx.TxOptions{IsoLevel: pgx.ReadCommitted}, func(tx pgx.Tx) error {
		row, err := lockSelection(ctx, tx, selection, &organizer)
		if err != nil {
			return err
		}
		if row.status != "verifying" {
			return problem(DecisionClosed)
		}
		r, err := lockedRules(ctx, tx, selection, row.public)
		if err != nil {
			return err
		}
		now, err := databaseSecond(ctx, tx)
		if err != nil {
			return err
		}
		if now < r.ClosesAt || now >= r.VerificationClosesAt {
			return problem(DecisionClosed)
		}
		if !slices.Contains(r.Reasons, input.Reason) {
			return problem(InvalidInput)
		}
		if row.decisionSeq > canonical.MaxSafeInteger {
			return problem(EntryLimit)
		}
		result = types.Decision{V: 1, Selection: selection, Seq: row.decisionSeq,
			Ticket: input.Ticket, Decision: input.Decision, Reason: input.Reason, At: now}
		if _, err := tx.Exec(ctx, `INSERT INTO veriflow.decisions (selection_id,seq,ticket,decision,reason,at)
			VALUES($1,$2,$3,$4,$5,$6)`, selection, result.Seq, ticket, result.Decision, result.Reason, now); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `INSERT INTO veriflow.audit_events (selection_id,organizer_id,kind,at,details)
			VALUES($1,$2,'decision.recorded',$3,jsonb_build_object('ticket',$4::text,'seq',$5::bigint))`,
			selection, organizer, now, result.Ticket, result.Seq)
		return err
	})
	if err != nil {
		return types.Decision{}, publicError(err)
	}
	return result, nil
}

type VerificationTicket struct {
	Leaf     types.Leaf      `json:"leaf"`
	Decision *types.Decision `json:"decision,omitempty"`
}

// VerificationTicket reads public leaf fields and the latest decision while
// verification is open, under the organizer's ownership.
func (s *Store) VerificationTicket(ctx context.Context, actor, selection, ticket string) (VerificationTicket, error) {
	var result VerificationTicket
	err := transaction(ctx, s.pool, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		var phase string
		var now, closes int64
		err := tx.QueryRow(ctx, `SELECT s.status,veriflow.current_second(),coalesce(r.verification_closes_at,0)
   FROM veriflow.selections s LEFT JOIN veriflow.rules_versions r ON r.selection_id=s.id AND r.locked_at IS NOT NULL
   WHERE s.organizer_id=$1 AND s.id=$2`, actor, selection).Scan(&phase, &now, &closes)
		if err != nil {
			return err
		}
		if phase != "verifying" || now >= closes {
			return problem(DecisionClosed)
		}
		raw, ok := decodeHex(ticket, 16)
		if !ok {
			return problem(InvalidInput)
		}
		result.Leaf, err = scanLeaf(selection, tx.QueryRow(ctx, publicEntry+" WHERE selection_id=$1 AND ticket=$2", selection, raw))
		if err != nil {
			return err
		}
		d, err := scanDecision(selection, tx.QueryRow(ctx, `SELECT seq,ticket,decision,reason,at FROM veriflow.decisions
   WHERE selection_id=$1 AND ticket=$2 ORDER BY seq DESC LIMIT 1`, selection, raw))
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err == nil {
			result.Decision = &d
		}
		return err
	})
	return result, publicError(err)
}
