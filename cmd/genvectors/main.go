// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Vassel Goleyu

// Command genvectors writes the deterministic v1 fixtures to standard output.
package main

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"slices"

	"veriflow/core/canonical"
	"veriflow/core/merkle"
)

type vectors struct {
	Version    int               `json:"version"`
	Canonical  []canonicalVector `json:"canonical"`
	Merkle     merkleVectors     `json:"merkle"`
	Signatures signatureVectors  `json:"signatures"`
	Protocol   protocolVectors   `json:"protocol"`
}

type canonicalVector struct {
	Name      string  `json:"name"`
	Input     string  `json:"input,omitempty"`
	InputHex  string  `json:"input_hex,omitempty"`
	Canonical *string `json:"canonical,omitempty"`
	Strict    bool    `json:"strict"`
}

type merkleVectors struct {
	LeafSequence string        `json:"leaf_sequence"`
	Leaves       []leafVector  `json:"leaves"`
	Nodes        []nodeVector  `json:"nodes"`
	Roots        []rootVector  `json:"roots"`
	Proofs       []proofVector `json:"proofs"`
}

type leafVector struct {
	Data string `json:"data_hex"`
	Hash string `json:"hash"`
}

type nodeVector struct {
	Left  string `json:"left"`
	Right string `json:"right"`
	Hash  string `json:"hash"`
}

type rootVector struct {
	Count int    `json:"count"`
	Root  string `json:"root"`
}

type proofVector struct {
	Name  string   `json:"name"`
	Leaf  string   `json:"leaf_hex"`
	Index int      `json:"index"`
	Count int      `json:"count"`
	Path  []string `json:"path"`
	Root  string   `json:"root"`
	Valid bool     `json:"valid"`
}

func main() {
	data, err := generate()
	if err != nil {
		log.Fatal(err)
	}
	if _, err := os.Stdout.Write(data); err != nil {
		log.Fatal(err)
	}
}

func generate() ([]byte, error) {
	canonical, err := canonicalCases()
	if err != nil {
		return nil, err
	}
	merkle, err := merkleCases()
	if err != nil {
		return nil, err
	}
	protocol, signatures, err := protocolCases()
	if err != nil {
		return nil, err
	}

	var out bytes.Buffer
	encoder := json.NewEncoder(&out)
	encoder.SetEscapeHTML(false)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(vectors{1, canonical, merkle, signatures, protocol}); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

func canonicalCases() ([]canonicalVector, error) {
	var vectors []canonicalVector
	for _, tc := range []struct{ name, raw string }{
		{"empty-string", `""`}, {"empty-object", "{}"}, {"empty-array", "[]"},
		{"indonesian-and-unicode", `{"teks":"Pendaftaran berhasil. Nama José 🚀","aksen":"Cafe\u0301","pemisah":"\u2028\u2029"}`},
		{"control-escapes", `"\u0000\u001F\u0008\u0009\u000A\u000c\u000D\u0022\u005c\/<>&"`},
		{"decoded-keys", ` { "z": true, "\u0041": false, "": -0, "a": [], "10": {}, "2": 5, "\u0000": 1 } `},
		{"surrogate-pair", `"\uD83D\uDE80"`},
		{"safe-integer-limits", "[-9007199254740991,9007199254740991,0]"},
		{"mixed-array", `[false,"ya",42,[0],{"a":true}]`},
	} {
		value, err := canonical.Parse([]byte(tc.raw), false)
		if err != nil {
			return nil, fmt.Errorf("canonical case %s: %w", tc.name, err)
		}
		data, err := canonical.Marshal(value)
		if err != nil {
			return nil, err
		}
		text := string(data)
		vectors = append(vectors, canonicalVector{Name: tc.name, Input: tc.raw, Canonical: &text, Strict: tc.raw == text})
	}
	return append(vectors,
		canonicalVector{Name: "null", Input: "null"},
		canonicalVector{Name: "float", Input: "1.0"},
		canonicalVector{Name: "exponent", Input: "1e0"},
		canonicalVector{Name: "leading-zero", Input: "01"},
		canonicalVector{Name: "unsafe-positive", Input: "9007199254740992"},
		canonicalVector{Name: "unsafe-negative", Input: "-9007199254740992"},
		canonicalVector{Name: "non-ascii-key", Input: `{"é":0}`},
		canonicalVector{Name: "duplicate-decoded-key", Input: `{"a":0,"\u0061":1}`},
		canonicalVector{Name: "lone-surrogate", Input: `"\ud800"`},
		canonicalVector{Name: "invalid-utf8", InputHex: "22ff22"},
		canonicalVector{Name: "byte-order-mark", InputHex: "efbbbf7b7d"},
		canonicalVector{Name: "trailing-input", Input: "{} []"},
	), nil
}

func leafInput(index int) [4]byte {
	var data [4]byte
	binary.BigEndian.PutUint32(data[:], uint32(index))
	return data
}

func sequenceTree(count int) *merkle.Tree {
	leaves := make([]merkle.Hash, count)
	for index := range leaves {
		input := leafInput(index)
		leaves[index] = merkle.HashLeaf(input[:])
	}
	return merkle.NewFromLeafHashes(leaves)
}

func merkleCases() (merkleVectors, error) {
	vectors := merkleVectors{LeafSequence: "uint32 big-endian encoding of the zero-based index"}
	for _, input := range [][]byte{nil, {0}, {0x20, 0x21}, []byte("Pendaftaran")} {
		vectors.Leaves = append(vectors.Leaves, leafVector{hex.EncodeToString(input), merkle.HashLeaf(input).String()})
	}
	left, right := merkle.HashLeaf(nil), merkle.HashLeaf([]byte{0})
	vectors.Nodes = []nodeVector{
		{left.String(), right.String(), merkle.HashNode(left, right).String()},
		{right.String(), left.String(), merkle.HashNode(right, left).String()},
	}
	sizes := make([]int, 41)
	for i := range sizes {
		sizes[i] = i
	}
	sizes = append(sizes, 1024, 1025, 50000, 131072, 131073, 200000)
	for _, count := range sizes {
		tree := sequenceTree(count)
		root := tree.Root()
		vectors.Roots = append(vectors.Roots, rootVector{count, root.String()})
		switch count {
		case 1, 2, 3, 4, 5, 8, 9, 17, 33, 40, 1024, 1025, 50000, 131072, 131073, 200000:
			for _, index := range slices.Compact([]int{0, count / 2, count - 1}) {
				proof, err := tree.Proof(index)
				if err != nil {
					return merkleVectors{}, err
				}
				input := leafInput(index)
				path := make([]string, len(proof))
				for i, hash := range proof {
					path[i] = hash.String()
				}
				valid := proofVector{"valid", hex.EncodeToString(input[:]), index, count, path, root.String(), true}
				vectors.Proofs = append(vectors.Proofs, valid)
				if count == 5 && index == 0 {
					vectors.Proofs = append(vectors.Proofs, brokenPaths(valid, proof[0])...)
				}
			}
		}
	}
	return vectors, nil
}

func brokenPaths(valid proofVector, first merkle.Hash) []proofVector {
	changed, short, trailing, badIndex, wrongLeaf := valid, valid, valid, valid, valid
	changed.Name, changed.Valid, changed.Path = "changed-sibling", false, slices.Clone(valid.Path)
	first[0] ^= 1
	changed.Path[0] = first.String()
	short.Name, short.Valid, short.Path = "missing-sibling", false, valid.Path[:len(valid.Path)-1]
	trailing.Name, trailing.Valid = "trailing-sibling", false
	trailing.Path = append(slices.Clone(valid.Path), valid.Path[0])
	badIndex.Name, badIndex.Valid, badIndex.Index = "out-of-range-index", false, valid.Count
	wrongLeaf.Name, wrongLeaf.Valid, wrongLeaf.Leaf = "wrong-leaf-data", false, "ffffffff"
	return []proofVector{changed, short, trailing, badIndex, wrongLeaf}
}
