// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Vassel Goleyu

package merkle_test

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"math/rand"
	"slices"
	"testing"
	"testing/quick"

	"veriflow/core/merkle"
)

func TestRFC6962Reference(t *testing.T) {
	// Published hash values from transparency-dev/merkle v0.0.2, testonly/constants.go.
	inputs := []string{"", "00", "10", "2021", "3031", "40414243", "5051525354555657", "606162636465666768696a6b6c6d6e6f"}
	want := []string{
		"e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855",
		"6e340b9cffb37a989ca544e6bb780a2c78901d3fb33738768511a30617afa01d",
		"fac54203e7cc696cf0dfcb42c92a1d9dbaf70ad9e621f4bd8d98662f00e3c125",
		"aeb6bcfe274b70a14fb067a5e5578264db0fa9b51af5e0ba159158f329e06e77",
		"d37ee418976dd95753c1c73862b9398fa2a2cf9b4ff0fdfe8b30cd95209614b7",
		"4e3bbb1f7b478dcfe71fb631631519a3bca12c9aefca1612bfce4c13a86264d4",
		"76e67dadbcdf1e10e1b74ddc608abd2f98dfb16fbce75277b5232a127f2087ef",
		"ddb89be403809e325750d3d263cd78929c2942b7942a34b77e122c9594a74c8c",
		"5dc9da79a70659a9ad559cb701ded9a2ab9d823aad2f4960cfe370eff4604328",
	}
	var leaves [][]byte
	for _, input := range inputs {
		data, err := hex.DecodeString(input)
		if err != nil {
			t.Fatal(err)
		}
		leaves = append(leaves, data)
	}
	for n, expected := range want {
		if got := merkle.New(leaves[:n]).Root(); got.String() != expected {
			t.Errorf("size %d: got %s, want %s", n, got, expected)
		}
	}
	n := len(leaves)
	tree := merkle.New(leaves)
	path, err := tree.Proof(2)
	if err != nil || len(path) != 3 ||
		path[0].String() != "07506a85fd9dd2f120eb694f86011e5bb4662e5c415a62917033d4a9624487e7" ||
		path[1].String() != want[2] ||
		path[2].String() != "6b47aaf29ee3c2af9af889bc1fb9254dabd31177f16232dd6aab035ca39bf6e4" ||
		!merkle.VerifyInclusion(merkle.HashLeaf(leaves[2]), 2, n, path, tree.Root()) {
		t.Fatalf("reference path: %v, %v", path, err)
	}
}

func naiveRoot(leaves [][]byte) merkle.Hash {
	switch len(leaves) {
	case 0:
		return sha256.Sum256(nil)
	case 1:
		return sha256.Sum256(append([]byte{0}, leaves[0]...))
	default:
		leftSize := 1
		for leftSize*2 < len(leaves) {
			leftSize *= 2
		}
		left, right := naiveRoot(leaves[:leftSize]), naiveRoot(leaves[leftSize:])
		return sha256.Sum256(append(append([]byte{1}, left[:]...), right[:]...))
	}
}

func TestMerkleProperties(t *testing.T) {
	const count = 300
	config := &quick.Config{MaxCount: count, Rand: rand.New(rand.NewSource(2))}
	if err := quick.Check(func(values []byte) bool {
		leaves := make([][]byte, len(values))
		for i, value := range values {
			leaves[i] = []byte{byte(i), value}
		}
		tree := merkle.New(leaves)
		root := tree.Root()
		if root != naiveRoot(leaves) {
			return false
		}
		for i, leaf := range leaves {
			path, err := tree.Proof(i)
			if err != nil || !merkle.VerifyInclusion(merkle.HashLeaf(leaf), i, len(leaves), path, root) {
				return false
			}
			if len(path) > 0 {
				broken := slices.Clone(path)
				broken[0][0] ^= 1
				if merkle.VerifyInclusion(merkle.HashLeaf(leaf), i, len(leaves), broken, root) {
					return false
				}
			}
			changed := slices.Clone(leaves)
			changed[i] = append(slices.Clone(leaf), 0)
			if merkle.New(changed).Root() == root {
				return false
			}
		}
		if len(leaves) > 1 {
			leaves[0], leaves[1] = leaves[1], leaves[0]
			if merkle.New(leaves).Root() == root {
				return false
			}
		}
		return true
	}, config); err != nil {
		t.Fatal(err)
	}
	t.Logf("%d generated lists checked at every index", count)
}

func TestProofBoundsAndLength(t *testing.T) {
	for _, n := range []int{0, 1, 2, 3, 4, 5, 8, 9, 16, 17, 32, 33} {
		t.Run(fmt.Sprint(n), func(t *testing.T) {
			leaves := make([][]byte, n)
			tree := merkle.New(leaves)
			for _, index := range []int{-1, n} {
				if _, err := tree.Proof(index); err == nil {
					t.Errorf("accepted index %d for size %d", index, n)
				}
				if merkle.VerifyInclusion(merkle.HashLeaf(nil), index, n, nil, tree.Root()) {
					t.Error("verified invalid index")
				}
			}
			for index := range leaves {
				path, err := tree.Proof(index)
				if err != nil {
					t.Fatal(err)
				}
				check := func(p []merkle.Hash) bool {
					return merkle.VerifyInclusion(merkle.HashLeaf(nil), index, n, p, tree.Root())
				}
				if !check(path) || check(append(slices.Clone(path), merkle.Hash{})) ||
					(len(path) > 0 && check(path[:len(path)-1])) {
					t.Errorf("proof length handling at index %d", index)
				}
			}
		})
	}
}
