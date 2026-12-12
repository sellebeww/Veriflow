// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Vassel Goleyu

package drand

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math/rand"
	"os"
	"strings"
	"testing"
	"testing/quick"
	"time"

	"github.com/drand/drand/v2/common"
	"github.com/drand/drand/v2/crypto"
)

const (
	chainHash = "52db9ba70e0cc0f6eaf7803dd07447a1f5477735fd3f661792ba94600c84e971"
	publicKey = "83cf0f2896adee7eb8b5f01fcad3912212c437e0073e911fb90022d3e760183c8c4b450b6a0a6c3ac6a5776a2d1064510d1fec758c921cc22b0e17e63aaf4bcb5ed66304de9cf809bd274ca73bab4af5a6e9c76a4bc09e76eae8991ef5ece45a"
	genesis   = 1692803367
	period    = 3 * time.Second
)

type chainInfo struct {
	Hash       string `json:"hash"`
	PublicKey  string `json:"public_key"`
	Scheme     string `json:"schemeID"`
	Genesis    int64  `json:"genesis_time"`
	PeriodSecs int64  `json:"period"`
}

type relayBeacon struct {
	Round      uint64 `json:"round"`
	Signature  string `json:"signature"`
	Randomness string `json:"randomness"`
}

func readFixture[T any](t *testing.T, file string) T {
	t.Helper()
	raw, err := os.ReadFile("../../../spec/vectors/drand/" + file)
	if err != nil {
		t.Fatal(err)
	}
	var fixture T
	if err := json.Unmarshal(raw, &fixture); err != nil {
		t.Fatal(err)
	}
	return fixture
}

func verifyQuicknet(expectedRound uint64, beacon relayBeacon) (string, error) {
	if expectedRound == 0 || beacon.Round != expectedRound {
		return "", fmt.Errorf("unexpected Quicknet round %d", beacon.Round)
	}
	sig, err := hex.DecodeString(beacon.Signature)
	if err != nil || len(sig) != 48 || hex.EncodeToString(sig) != beacon.Signature {
		return "", fmt.Errorf("invalid Quicknet signature encoding")
	}

	scheme := crypto.NewPedersenBLSUnchainedG1()
	keyBytes, err := hex.DecodeString(publicKey)
	if err != nil {
		return "", err
	}
	key := scheme.KeyGroup.Point()
	if err := key.UnmarshalBinary(keyBytes); err != nil {
		return "", err
	}
	if err := scheme.VerifyBeacon(&common.Beacon{Round: beacon.Round, Signature: sig}, key); err != nil {
		return "", fmt.Errorf("invalid Quicknet signature: %w", err)
	}

	sum := sha256.Sum256(sig)
	randomness := hex.EncodeToString(sum[:])
	if randomness != beacon.Randomness {
		return "", fmt.Errorf("invalid Quicknet randomness")
	}
	return randomness, nil
}

func TestQuicknetFixture(t *testing.T) {
	info := readFixture[chainInfo](t, "quicknet-info.json")
	wantInfo := chainInfo{
		Hash: chainHash, PublicKey: publicKey, Scheme: crypto.SigsOnG1ID,
		Genesis: genesis, PeriodSecs: 3,
	}
	if info != wantInfo {
		t.Fatalf("chain info mismatch: %+v", info)
	}
	beacon := readFixture[relayBeacon](t, "quicknet-round-10000000.json")
	randomness, err := verifyQuicknet(10_000_000, beacon)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("Quicknet round %d: %s", beacon.Round, randomness)
}

func TestQuicknetRejectsInvalidInputs(t *testing.T) {
	beacon := readFixture[relayBeacon](t, "quicknet-round-10000000.json")
	forgedRound := beacon
	forgedRound.Round++
	wrongDigest := beacon
	wrongDigest.Randomness = strings.Repeat("00", 32)

	for _, tc := range []struct {
		name string
		want string
		next uint64
		data relayBeacon
	}{
		{"unexpected round", "unexpected Quicknet round", beacon.Round + 1, beacon},
		{"signature from another round", "invalid Quicknet signature:", beacon.Round + 1, forgedRound},
		{"bad digest", "invalid Quicknet randomness", beacon.Round, wrongDigest},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := verifyQuicknet(tc.next, tc.data); err == nil || !strings.HasPrefix(err.Error(), tc.want) {
				t.Fatalf("got %v, want %s", err, tc.want)
			}
		})
	}
}

func roundAt(unix int64) uint64 {
	if unix < genesis {
		return 0
	}
	return uint64(unix-genesis)/3 + 1
}

func TestQuicknetFixtureTime(t *testing.T) {
	const unix = 1722803364
	const round = 10_000_000
	for _, tc := range []struct {
		time int64
		want uint64
	}{
		{genesis - 1, 0},
		{genesis, 1},
		{unix - 1, round - 1},
		{unix, round},
		{unix + 2, round},
		{unix + 3, round + 1},
	} {
		if got := roundAt(tc.time); got != tc.want {
			t.Errorf("roundAt(%d) = %d, want %d", tc.time, got, tc.want)
		}
	}
	got := common.TimeOfRound(period, genesis, round)
	if got != unix || common.CurrentRound(unix, period, genesis) != round {
		t.Fatalf("official time helpers disagree with fixture: %d", got)
	}
	t.Log(time.Unix(got, 0).UTC().Format(time.RFC3339))
}

func TestRoundTripProperty(t *testing.T) {
	const cases = 1000
	config := &quick.Config{MaxCount: cases, Rand: rand.New(rand.NewSource(1))}
	property := func(offset uint32) bool {
		round := uint64(offset) + 1
		start := common.TimeOfRound(period, genesis, round)
		return roundAt(start) == round && roundAt(start+2) == round && roundAt(start+3) == round+1
	}
	if err := quick.Check(property, config); err != nil {
		t.Fatal(err)
	}
	t.Logf("testing/quick passed %d generated offsets", cases)
}
