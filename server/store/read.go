// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Vassel Goleyu

package store

import (
	"context"
	"encoding/hex"

	"github.com/jackc/pgx/v5"

	"veriflow/core/canonical"
	"veriflow/core/types"
)

const MaxPageSize = 500

func validPage(selection string, after int64, limit int) bool {
	return validID.MatchString(selection) && after >= 0 && after <= canonical.MaxSafeInteger && limit >= 1 && limit <= MaxPageSize
}

const publicEntry = "SELECT seq,ticket,track,attrs,owner,at FROM veriflow.registrations"

type scanner interface{ Scan(dest ...any) error }

func scanLeaf(selection string, row scanner) (types.Leaf, error) {
	leaf := types.Leaf{V: 1, Selection: selection}
	var ticket, attrs, owner []byte
	if err := row.Scan(&leaf.Seq, &ticket, &leaf.Track, &attrs, &owner, &leaf.At); err != nil {
		return types.Leaf{}, err
	}
	decoded, err := readAttrs(attrs, true)
	if err != nil {
		return types.Leaf{}, err
	}
	leaf.Ticket, leaf.Owner, leaf.Attrs = hex.EncodeToString(ticket), hex.EncodeToString(owner), decoded
	return leaf, nil
}

// ListEntries returns a page after the exclusive sequence cursor.
func (s *Store) ListEntries(ctx context.Context, selection string, after int64, limit int) ([]types.Leaf, error) {
	if !validPage(selection, after, limit) {
		return nil, problem(InvalidInput)
	}
	rows, err := s.pool.Query(ctx, publicEntry+" WHERE selection_id=$1 AND seq>$2 ORDER BY seq LIMIT $3", selection, after, limit)
	if err != nil {
		return nil, publicError(err)
	}
	list, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (types.Leaf, error) {
		return scanLeaf(selection, row)
	})
	if err != nil {
		return nil, publicError(err)
	}
	return list, nil
}

func (s *Store) EntryByTicket(ctx context.Context, selection, ticket string) (types.Leaf, error) {
	raw, ok := decodeHex(ticket, 16)
	if !ok || !validID.MatchString(selection) {
		return types.Leaf{}, problem(InvalidInput)
	}
	leaf, err := scanLeaf(selection, s.pool.QueryRow(ctx, publicEntry+" WHERE selection_id=$1 AND ticket=$2", selection, raw))
	return leaf, publicError(err)
}

func (s *Store) ListDecisions(ctx context.Context, selection string, after int64, limit int) ([]types.Decision, error) {
	if !validPage(selection, after, limit) {
		return nil, problem(InvalidInput)
	}
	rows, err := s.pool.Query(ctx, `SELECT seq,ticket,decision,reason,at FROM veriflow.decisions
		WHERE selection_id=$1 AND seq>$2 ORDER BY seq LIMIT $3`, selection, after, limit)
	if err != nil {
		return nil, publicError(err)
	}
	list, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (types.Decision, error) {
		return scanDecision(selection, row)
	})
	if err != nil {
		return nil, publicError(err)
	}
	return list, nil
}

func scanDecision(selection string, row scanner) (types.Decision, error) {
	d := types.Decision{V: 1, Selection: selection}
	var ticket []byte
	err := row.Scan(&d.Seq, &ticket, &d.Decision, &d.Reason, &d.At)
	d.Ticket = hex.EncodeToString(ticket)
	return d, err
}
