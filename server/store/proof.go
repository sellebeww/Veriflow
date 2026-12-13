// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Vassel Goleyu

package store

import (
	"context"
	"sync"

	"github.com/jackc/pgx/v5"

	"veriflow/core/merkle"
	"veriflow/core/rules"
)

type AuditProof struct {
	Index int      `json:"index"`
	Count int      `json:"count"`
	Path  []string `json:"path"`
	Root  string   `json:"root"`
}

type cachedTree struct {
	selection string
	count     int
	tree      *merkle.Tree
}

type proofCache struct {
	mu    sync.Mutex
	trees []cachedTree
}

func (c *proofCache) get(selection string, count int) *merkle.Tree {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, item := range c.trees {
		if item.selection == selection && item.count == count {
			return item.tree
		}
	}
	return nil
}

func (c *proofCache) put(item cachedTree) {
	const capacity = 8
	c.mu.Lock()
	defer c.mu.Unlock()
	for i, existing := range c.trees {
		if existing.selection == item.selection {
			c.trees[i] = item
			return
		}
	}
	if len(c.trees) == capacity {
		copy(c.trees, c.trees[1:])
		c.trees = c.trees[:capacity-1]
	}
	c.trees = append(c.trees, item)
}

// AuditProof reads the count, ticket and tree from a single snapshot. The
// returned root describes that snapshot. A signed commitment is a separate
// artifact. Frozen snapshots have bounded in-memory caching.
func (s *Store) AuditProof(ctx context.Context, selection, ticket string) (AuditProof, error) {
	raw, ok := decodeHex(ticket, 16)
	if !ok || !validID.MatchString(selection) {
		return AuditProof{}, problem(InvalidInput)
	}
	var result AuditProof
	var pending cachedTree
	err := transaction(ctx, s.pool, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		var status string
		var next, seq int64
		if err := tx.QueryRow(ctx, "SELECT status,next_seq FROM veriflow.selections WHERE id=$1", selection).Scan(&status, &next); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, "SELECT seq FROM veriflow.registrations WHERE selection_id=$1 AND ticket=$2", selection, raw).Scan(&seq); err != nil {
			return err
		}
		count := int(next - 1)
		if seq < 1 || seq > int64(count) || count > rules.MaxEntries {
			return problem(StorageFailure)
		}
		frozen := status == "verifying" || status == "awaiting_randomness" || status == "executed"
		var tree *merkle.Tree
		if frozen {
			tree = s.trees.get(selection, count)
		}
		if tree == nil {
			hashes, err := readLeafHashes(ctx, tx, selection, count)
			if err != nil {
				return err
			}
			tree = merkle.NewFromLeafHashes(hashes)
			if frozen {
				pending = cachedTree{selection, count, tree}
			}
		}
		index := int(seq - 1)
		path, err := tree.Proof(index)
		if err != nil {
			return err
		}
		result = AuditProof{Index: index, Count: count, Root: tree.Root().String(), Path: make([]string, len(path))}
		for i, hash := range path {
			result.Path[i] = hash.String()
		}
		return nil
	})
	if err != nil {
		return AuditProof{}, publicError(err)
	}
	if pending.tree != nil {
		s.trees.put(pending)
	}
	return result, nil
}

func readLeafHashes(ctx context.Context, tx pgx.Tx, selection string, count int) ([]merkle.Hash, error) {
	rows, err := tx.Query(ctx, "SELECT seq,leaf_hash FROM veriflow.registrations WHERE selection_id=$1 ORDER BY seq", selection)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]merkle.Hash, 0, count)
	for rows.Next() {
		var seq int64
		var raw []byte
		if err := rows.Scan(&seq, &raw); err != nil {
			return nil, err
		}
		if seq != int64(len(out)+1) || len(raw) != len(merkle.Hash{}) || len(out) >= count {
			return nil, problem(StorageFailure)
		}
		out = append(out, merkle.Hash(raw))
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(out) != count {
		return nil, problem(StorageFailure)
	}
	return out, nil
}
