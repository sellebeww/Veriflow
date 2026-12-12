// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Vassel Goleyu

package main

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"testing"

	"veriflow/core/canonical"
	"veriflow/core/merkle"
	"veriflow/core/sign"
	"veriflow/core/types"
)

const goldenFile = "../../spec/vectors/v1.json"

func loadVectors(t *testing.T) []byte {
	t.Helper()
	data, err := os.ReadFile(goldenFile)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestGoldenVectors(t *testing.T) {
	want := loadVectors(t)
	got, err := generate()
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Fatal("vectors differ from go run ./cmd/genvectors")
	}
}

func TestVectorReplay(t *testing.T) {
	var data vectors
	if err := json.Unmarshal(loadVectors(t), &data); err != nil {
		t.Fatal(err)
	}
	t.Run("canonical", func(t *testing.T) {
		for _, vector := range data.Canonical {
			raw := []byte(vector.Input)
			if vector.InputHex != "" {
				raw = unhex(t, vector.InputHex)
			}
			value, err := canonical.Parse(raw, false)
			_, strictErr := canonical.Parse(raw, true)
			if vector.Canonical == nil {
				if !errors.Is(err, canonical.ErrInvalid) || !errors.Is(strictErr, canonical.ErrInvalid) {
					t.Errorf("%s: accepted invalid input", vector.Name)
				}
				continue
			}
			if err != nil || (strictErr == nil) != vector.Strict {
				t.Errorf("%s: Parse = %v, strict = %v", vector.Name, err, strictErr)
				continue
			}
			requireBytes(t, value, *vector.Canonical)
		}
	})
	t.Run("merkle", func(t *testing.T) {
		for _, vector := range data.Merkle.Leaves {
			if got := merkle.HashLeaf(unhex(t, vector.Data)); got.String() != vector.Hash {
				t.Errorf("leaf %s: %s", vector.Data, got)
			}
		}
		for _, vector := range data.Merkle.Nodes {
			if got := merkle.HashNode(digest(t, vector.Left), digest(t, vector.Right)); got.String() != vector.Hash {
				t.Errorf("node: %s", got)
			}
		}
		for _, vector := range data.Merkle.Roots {
			if got := sequenceTree(vector.Count).Root(); got.String() != vector.Root {
				t.Errorf("size %d: %s", vector.Count, got)
			}
		}
		for _, vector := range data.Merkle.Proofs {
			path := make([]merkle.Hash, len(vector.Path))
			for i, hash := range vector.Path {
				path[i] = digest(t, hash)
			}
			valid := merkle.VerifyInclusion(merkle.HashLeaf(unhex(t, vector.Leaf)), vector.Index, vector.Count, path, digest(t, vector.Root))
			if valid != vector.Valid {
				t.Errorf("%s, index %d, size %d: valid = %t", vector.Name, vector.Index, vector.Count, valid)
			}
		}
	})
	t.Run("signatures", func(t *testing.T) {
		key := ed25519.NewKeyFromSeed(unhex(t, data.Signatures.TestSeed))
		public := ed25519.PublicKey(unhex(t, data.Signatures.TestPublicKey))
		if data.Signatures.Purpose != "TEST ONLY" || !bytes.Equal(key.Public().(ed25519.PublicKey), public) {
			t.Fatal("fixture key mismatch")
		}
		for _, vector := range data.Signatures.Cases {
			signature := unhex(t, vector.Signature)
			payload := []byte(vector.Payload)
			message := "veriflow/v1/" + string(vector.Domain) + "\n" + vector.Payload
			if vector.MessageHex != hex.EncodeToString([]byte(message)) {
				t.Error("incorrect signing preimage")
			}
			if sign.Verify(vector.Domain, public, payload, signature) != vector.Valid {
				t.Errorf("%s: signature validity mismatch", vector.Domain)
			}
			if vector.Valid {
				got, err := sign.Sign(vector.Domain, key, payload)
				if err != nil || !bytes.Equal(got, signature) {
					t.Errorf("%s: signing = %x, %v", vector.Domain, got, err)
				}
			}
		}
	})
	t.Run("protocol", func(t *testing.T) {
		for _, record := range data.Protocol.Records {
			raw := []byte(record.Canonical)
			if _, err := canonical.Parse(raw, true); err != nil {
				t.Fatalf("%s: %v", record.Name, err)
			}
			var hash merkle.Hash
			switch record.HashKind {
			case "":
				continue
			case "merkle_leaf":
				hash = merkle.HashLeaf(raw)
			case "sha256":
				hash = sha256.Sum256(raw)
			default:
				t.Fatalf("unknown hash kind %s", record.HashKind)
			}
			if hash.String() != record.Hash {
				t.Errorf("%s: hash mismatch", record.Name)
			}
		}
		owner, err := types.OwnerCommitment(unhex(t, data.Protocol.Owner.TestSecret))
		if err != nil || owner.String() != data.Protocol.Owner.Commitment {
			t.Fatalf("owner commitment result = %s, %v", owner, err)
		}
	})
}

func requireBytes(t *testing.T, v any, want string) {
	t.Helper()
	got, err := canonical.Marshal(v)
	if err != nil || string(got) != want {
		t.Errorf("encoding = %q, %v, want %q", got, err, want)
	}
}

func unhex(t *testing.T, s string) []byte {
	t.Helper()
	b, err := hex.DecodeString(s)
	if err != nil || hex.EncodeToString(b) != s {
		t.Fatalf("invalid fixture hex %q (%v)", s, err)
	}
	return b
}

func digest(t *testing.T, s string) merkle.Hash {
	t.Helper()
	b := unhex(t, s)
	if len(b) != 32 {
		t.Fatalf("invalid digest length %d", len(b))
	}
	return merkle.Hash(b)
}
