// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Vassel Goleyu

// Package merkle implements RFC 6962 SHA-256 tree hashes and inclusion proofs.
package merkle

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"math/bits"
)

// Hash is a 32-byte SHA-256 digest.
type Hash [sha256.Size]byte

func (h Hash) String() string { return hex.EncodeToString(h[:]) }

func HashLeaf(data []byte) Hash {
	h := sha256.New()
	h.Write([]byte{0})
	h.Write(data)
	return Hash(h.Sum(nil))
}

func HashNode(left, right Hash) Hash {
	var preimage [1 + 2*sha256.Size]byte
	preimage[0] = 1
	copy(preimage[1:], left[:])
	copy(preimage[1+sha256.Size:], right[:])
	return sha256.Sum256(preimage[:])
}

// Tree stores every node in preorder. Construction takes O(n) time and space.
// The tree is immutable and its zero value represents an empty tree.
type Tree struct {
	count int
	nodes []Hash
}

func New(leaves [][]byte) *Tree {
	tree := newTree(len(leaves))
	if tree.count > 0 {
		tree.fill(0, 0, tree.count, func(i int) Hash { return HashLeaf(leaves[i]) })
	}
	return tree
}

// NewFromLeafHashes builds a tree from already domain-hashed leaves.
func NewFromLeafHashes(leaves []Hash) *Tree {
	tree := newTree(len(leaves))
	if tree.count > 0 {
		tree.fill(0, 0, tree.count, func(i int) Hash { return leaves[i] })
	}
	return tree
}

func newTree(count int) *Tree {
	tree := &Tree{count: count}
	if count > 0 {
		tree.nodes = make([]Hash, 2*count-1)
	}
	return tree
}

func (t *Tree) fill(node, start, count int, leaf func(int) Hash) {
	if count == 1 {
		t.nodes[node] = leaf(start)
		return
	}
	k := split(count)
	right := node + 2*k // The left subtree contains 2*k-1 nodes.
	t.fill(node+1, start, k, leaf)
	t.fill(right, start+k, count-k, leaf)
	t.nodes[node] = HashNode(t.nodes[node+1], t.nodes[right])
}

func (t *Tree) Root() Hash {
	if t.count == 0 {
		return sha256.Sum256(nil)
	}
	return t.nodes[0]
}

// Proof returns the bottom-up audit path for a zero-based index in O(log n).
func (t *Tree) Proof(index int) ([]Hash, error) {
	if index < 0 || index >= t.count {
		return nil, fmt.Errorf("leaf index %d outside tree of size %d", index, t.count)
	}
	return t.proof(make([]Hash, 0, bits.Len(uint(t.count-1))), 0, index, t.count), nil
}

func (t *Tree) proof(path []Hash, node, index, count int) []Hash {
	if count == 1 {
		return path
	}
	k := split(count)
	right := node + 2*k
	if index < k {
		return append(t.proof(path, node+1, index, k), t.nodes[right])
	}
	return append(t.proof(path, right, index-k, count-k), t.nodes[node+1])
}

// VerifyInclusion checks the leaf against the root at the exact index and size.
// It requires the complete minimal path, with no unused trailing hashes.
func VerifyInclusion(leaf Hash, index, count int, path []Hash, root Hash) bool {
	if index < 0 || index >= count || len(path) > bits.Len(uint(count-1)) {
		return false
	}
	got, used := auditRoot(leaf, index, count, path)
	return used == len(path) && got == root
}

func auditRoot(leaf Hash, index, count int, path []Hash) (Hash, int) {
	if count == 1 {
		return leaf, 0
	}
	k := split(count)
	if index < k {
		child, used := auditRoot(leaf, index, k, path)
		if used < 0 || used == len(path) {
			return Hash{}, -1
		}
		return HashNode(child, path[used]), used + 1
	}
	child, used := auditRoot(leaf, index-k, count-k, path)
	if used < 0 || used == len(path) {
		return Hash{}, -1
	}
	return HashNode(path[used], child), used + 1
}

func split(count int) int {
	return 1 << (bits.Len(uint(count-1)) - 1)
}
