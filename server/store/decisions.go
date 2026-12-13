// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Vassel Goleyu

package store

import (
	"context"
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
