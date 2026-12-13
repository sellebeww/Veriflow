// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Vassel Goleyu

package store

import (
	"context"
	"encoding/hex"
	json "encoding/json/v2"

	"github.com/jackc/pgx/v5"
	"veriflow/core/allocate"
	"veriflow/core/lifecycle"
	"veriflow/core/merkle"
	"veriflow/core/quicknet"
	"veriflow/core/sign"
	"veriflow/core/types"
)

type Work struct {
	ID    string
	From  string
	To    string
	Round int64
}

const lifecycleCandidates = `SELECT s.id,s.status,r.opens_at,r.closes_at,r.verification_closes_at,t.now
 FROM veriflow.selections s JOIN veriflow.rules_versions r ON s.id=r.selection_id AND r.locked_at IS NOT NULL
 CROSS JOIN (SELECT veriflow.current_second() AS now) t
 WHERE (s.status='locked' AND r.opens_at<=t.now) OR (s.status='open' AND r.closes_at<=t.now)
 OR (s.status='verifying' AND r.verification_closes_at<=t.now)
 OR (s.status='awaiting_randomness' AND r.verification_closes_at+60<=t.now)
 ORDER BY s.id`

func (s *Store) Due(ctx context.Context) ([]Work, error) {
	rows, err := s.pool.Query(ctx, lifecycleCandidates)
	if err != nil {
		return nil, publicError(err)
	}
	list, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Work, error) {
		var w Work
		var schedule lifecycle.Schedule
		var now int64
		err := row.Scan(&w.ID, &w.From, &schedule.Opens, &schedule.Closes, &schedule.ReviewEnds, &now)
		schedule.RoundTime = schedule.ReviewEnds + 60
		w.To = lifecycle.Due(w.From, now, schedule)
		if w.To == lifecycle.Executed {
			w.Round, _ = quicknetRound(schedule.RoundTime)
			scheduled, _ := quicknet.TimeOf(w.Round)
			if now < scheduled {
				w.To = lifecycle.None
			}
		}
		return w, err
	})
	return list, publicError(err)
}

// FreezeDue latches an elapsed window before potentially slow network I/O.
func (s *Store) FreezeDue(ctx context.Context, w Work) (bool, error) {
	var frozen bool
	err := s.pool.QueryRow(ctx, `SELECT veriflow.freeze_due($1,$2)`, w.ID, w.From).Scan(&frozen)
	return frozen, publicError(err)
}

func (s *Store) Advance(ctx context.Context, w Work, beacon quicknet.Round) (bool, error) {
	if !validID.MatchString(w.ID) {
		return false, problem(InvalidInput)
	}
	// Verify before acquiring the transaction lock. Each use is bound again to
	// the signed schedule and database time under the selection row lock.
	var random []byte
	if w.To != lifecycle.Open {
		var err error
		random, err = quicknet.Verify(beacon, w.Round)
		if err != nil {
			return false, err
		}
	}
	var changed bool
	err := transaction(ctx, s.pool, pgx.TxOptions{}, func(tx pgx.Tx) error {
		var acquired bool
		if err := tx.QueryRow(ctx, `SELECT pg_try_advisory_xact_lock(hashtextextended($1,901658941))`, w.ID).Scan(&acquired); err != nil || !acquired {
			return err
		}
		row, err := lockSelection(ctx, tx, w.ID, nil)
		if err != nil || row.status != w.From {
			return err
		}
		r, err := lockedRules(ctx, tx, w.ID, row.public)
		if err != nil {
			return err
		}
		now, err := databaseSecond(ctx, tx)
		if err != nil {
			return err
		}
		roundTime, ok := quicknet.TimeOf(r.Randomness.Round)
		if !ok {
			return problem(StorageFailure)
		}
		to := lifecycle.Due(row.status, now, lifecycle.Schedule{Opens: r.OpensAt, Closes: r.ClosesAt, ReviewEnds: r.VerificationClosesAt, RoundTime: roundTime})
		if to == lifecycle.None || to != w.To {
			return nil
		}
		if to != lifecycle.Open {
			observed, ok := quicknet.TimeOf(beacon.Round)
			if !ok || observed > now {
				return quicknet.ErrInvalid
			}
			if to == lifecycle.Executed {
				if beacon.Round != r.Randomness.Round {
					return quicknet.ErrInvalid
				}
				err = s.persistResult(ctx, tx, w.ID, row, r, beacon, random)
			} else {
				closeAt := r.ClosesAt
				if to == lifecycle.Awaiting {
					closeAt = r.VerificationClosesAt
				}
				// A live round at the cutoff can precede it by at most two seconds.
				if !quicknet.AnchorAtCutoff(beacon.Round, closeAt) {
					return quicknet.ErrInvalid
				}
				err = s.persistCommitment(ctx, tx, w.ID, row, r, to, beacon)
			}
			if err != nil {
				return err
			}
			if err = storeRound(ctx, tx, w.ID, beacon, random); err != nil {
				return err
			}
		}
		if err = advancePhase(ctx, tx, w.ID, row.status, to); err != nil {
			return err
		}
		changed = true
		return nil
	})
	if err == quicknet.ErrInvalid {
		return false, err
	}
	return changed && err == nil, publicError(err)
}

func (s *Store) persistCommitment(ctx context.Context, tx pgx.Tx, id string, row lockedRow, r types.Rules, to string, beacon quicknet.Round) error {
	hash, err := types.RulesHash(r)
	if err != nil {
		return err
	}
	c := types.Commitment{V: 1, Selection: id, Kind: "entries", Count: row.sequence - 1, Rules: hash.String(),
		Anchor: types.Anchor{Chain: beacon.ChainHash, Round: beacon.Round, Randomness: beacon.Randomness}}
	var hashes []merkle.Hash
	if to == lifecycle.Verifying {
		hashes, err = readLeafHashes(ctx, tx, id, int(c.Count))
	} else {
		c.Kind = "decisions"
		c.Count = row.decisionSeq - 1
		entries, err := loadCommitment(ctx, tx, id, "entries")
		if err != nil {
			return err
		}
		var ec types.Commitment
		if err = json.Unmarshal(entries.Payload, &ec); err != nil {
			return err
		}
		if beacon.Round < ec.Anchor.Round {
			return quicknet.ErrInvalid
		}
		c.EntriesRoot = ec.Root
		decisions, err := allDecisions(ctx, tx, id)
		if err != nil {
			return err
		}
		hashes = make([]merkle.Hash, 0, len(decisions))
		for i, d := range decisions {
			raw, err := d.Canonical()
			if err != nil || d.Seq != int64(i+1) {
				return problem(StorageFailure)
			}
			hashes = append(hashes, merkle.HashLeaf(raw))
		}
	}
	if err != nil {
		return err
	}
	if int64(len(hashes)) != c.Count {
		return problem(StorageFailure)
	}
	root := merkle.NewFromLeafHashes(hashes).Root()
	c.Root = root.String()
	raw, err := c.Canonical()
	if err != nil {
		return err
	}
	sig, err := s.signRecord(id, row, sign.Commit, raw)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `INSERT INTO veriflow.commitments(selection_id,kind,root,leaf_count,canonical,signature) VALUES($1,$2,$3,$4,$5,$6)`,
		id, c.Kind, root[:], c.Count, raw, sig)
	return err
}

func (s *Store) persistResult(ctx context.Context, tx pgx.Tx, id string, row lockedRow, r types.Rules, beacon quicknet.Round, random []byte) error {
	entries, err := allEntries(ctx, tx, id)
	if err != nil {
		return err
	}
	decisions, err := allDecisions(ctx, tx, id)
	if err != nil {
		return err
	}
	var er, dr []byte
	err = tx.QueryRow(ctx, `SELECT e.root,d.root FROM veriflow.commitments e JOIN veriflow.commitments d
 ON d.selection_id=e.selection_id AND d.kind='decisions' WHERE e.selection_id=$1 AND e.kind='entries'`, id).Scan(&er, &dr)
	if err != nil {
		return err
	}
	outcomes, err := allocate.Allocate(r, entries, decisions, random)
	if err != nil {
		return err
	}
	data, err := types.CanonicalOutcomes(outcomes)
	if err != nil {
		return err
	}
	resultHash, err := types.ResultHash(outcomes)
	if err != nil {
		return err
	}
	rulesHash, err := types.RulesHash(r)
	if err != nil {
		return err
	}
	payload := types.Result{V: 1, Selection: id, RulesHash: rulesHash.String(), EntriesRoot: hex.EncodeToString(er),
		DecisionsRoot: hex.EncodeToString(dr), ResultHash: resultHash.String(), Randomness: beacon.RoundValue}
	raw, err := payload.Canonical()
	if err != nil {
		return err
	}
	sig, err := s.signRecord(id, row, sign.Result, raw)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `INSERT INTO veriflow.results(selection_id,result_hash,canonical,signature,outcomes) VALUES($1,$2,$3,$4,$5)`, id, resultHash[:], raw, sig, data)
	return err
}

func storeRound(ctx context.Context, tx pgx.Tx, id string, r quicknet.Round, digest []byte) error {
	signature, err := hex.DecodeString(r.Signature)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `INSERT INTO veriflow.beacon_rounds (selection_id,round,randomness,signature) VALUES($1,$2,$3,$4)
 ON CONFLICT (selection_id,round) DO NOTHING`, id, r.Round, digest, signature)
	return err
}
