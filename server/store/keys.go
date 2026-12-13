// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Vassel Goleyu

package store

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/ed25519"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"os"
)

type keyProtector struct{ aead cipher.AEAD }

func newKeyProtector(master []byte) (keyProtector, error) {
	if len(master) != 32 {
		return keyProtector{}, problem(InvalidMasterKey)
	}
	block, err := aes.NewCipher(master)
	if err != nil {
		return keyProtector{}, problem(InvalidMasterKey)
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return keyProtector{}, problem(InvalidMasterKey)
	}
	return keyProtector{aead}, nil
}

func (p keyProtector) seal(selection string, private ed25519.PrivateKey) ([]byte, error) {
	if len(private) != ed25519.PrivateKeySize {
		return nil, problem(StorageFailure)
	}
	const format = 1
	sealed := make([]byte, 1+p.aead.NonceSize(), 1+p.aead.NonceSize()+ed25519.SeedSize+p.aead.Overhead())
	sealed[0] = format
	nonce := sealed[1:]
	if _, err := rand.Read(nonce); err != nil {
		return nil, problem(StorageFailure)
	}
	seed := private.Seed()
	defer clear(seed)
	return p.aead.Seal(sealed, nonce, seed, selectionAAD(selection)), nil
}

func (p keyProtector) open(selection string, sealed []byte) (ed25519.PrivateKey, error) {
	const format = 1
	offset := 1 + p.aead.NonceSize()
	if len(sealed) != offset+ed25519.SeedSize+p.aead.Overhead() || sealed[0] != format {
		return nil, problem(StorageFailure)
	}
	seed, err := p.aead.Open(nil, sealed[1:offset], sealed[offset:], selectionAAD(selection))
	if err != nil {
		return nil, problem(StorageFailure)
	}
	defer clear(seed)
	return ed25519.NewKeyFromSeed(seed), nil
}

func selectionAAD(selection string) []byte {
	return []byte("veriflow/v1/selection-key\n" + selection)
}

// MasterKeyFromEnvironment validates the configured 32-byte key. The caller clears the returned buffer.
func MasterKeyFromEnvironment() ([]byte, error) {
	raw := os.Getenv("VERIFLOW_MASTER_KEY")
	if len(raw) != base64.StdEncoding.EncodedLen(32) {
		return nil, problem(InvalidMasterKey)
	}
	key, err := base64.StdEncoding.Strict().DecodeString(raw)
	if err != nil || len(key) != 32 || base64.StdEncoding.EncodeToString(key) != raw {
		clear(key)
		return nil, problem(InvalidMasterKey)
	}
	return key, nil
}

func deriveMACKey(master []byte) [sha256.Size]byte {
	mac := hmac.New(sha256.New, master)
	mac.Write([]byte("veriflow/v1/store-hmac"))
	return [sha256.Size]byte(mac.Sum(nil))
}

func (s *Store) digest(domain, selection string, data []byte) []byte {
	mac := hmac.New(sha256.New, s.macKey[:])
	// The domain constants and validated selection identifiers exclude LF.
	mac.Write([]byte(domain + "\n" + selection + "\n"))
	mac.Write(data)
	return mac.Sum(nil)
}
