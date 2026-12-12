// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Vassel Goleyu

import { bls12_381 } from "@noble/curves/bls12-381.js";
import { sha256 } from "@noble/hashes/sha2.js";
import { bytesToHex, hexToBytes } from "@noble/hashes/utils.js";

export const quicknet = {
  chainHash: "52db9ba70e0cc0f6eaf7803dd07447a1f5477735fd3f661792ba94600c84e971",
  publicKey:
    "83cf0f2896adee7eb8b5f01fcad3912212c437e0073e911fb90022d3e760183c8c4b450b6a0a6c3ac6a5776a2d1064510d1fec758c921cc22b0e17e63aaf4bcb5ed66304de9cf809bd274ca73bab4af5a6e9c76a4bc09e76eae8991ef5ece45a",
  scheme: "bls-unchained-g1-rfc9380",
  genesis: 1692803367,
  period: 3,
} as const;

type Beacon = {
  round: number;
  signature: string;
  randomness: string;
};

const dst = "BLS_SIG_BLS12381G1_XMD:SHA-256_SSWU_RO_NUL_";

export function verifyQuicknet(expectedRound: number, beacon: Beacon): string {
  if (
    !Number.isSafeInteger(expectedRound) ||
    expectedRound < 1 ||
    expectedRound !== beacon.round
  ) {
    throw new Error("Unexpected Quicknet round");
  }
  if (!/^[0-9a-f]{96}$/.test(beacon.signature)) {
    throw new Error("Invalid Quicknet signature encoding");
  }

  const signature = hexToBytes(beacon.signature);
  const roundBytes = new Uint8Array(8);
  new DataView(roundBytes.buffer).setBigUint64(0, BigInt(expectedRound));
  const bls = bls12_381.shortSignatures;
  const message = bls.hash(sha256(roundBytes), dst);
  if (!bls.verify(signature, message, hexToBytes(quicknet.publicKey))) {
    throw new Error("Invalid Quicknet signature");
  }
  const randomness = bytesToHex(sha256(signature));
  if (randomness !== beacon.randomness) {
    throw new Error("Invalid Quicknet randomness");
  }
  return randomness;
}

export function roundAt(unixSeconds: number): number {
  if (!Number.isSafeInteger(unixSeconds) || unixSeconds < quicknet.genesis) {
    return 0;
  }
  return Math.floor((unixSeconds - quicknet.genesis) / quicknet.period) + 1;
}

export function roundTime(round: number): number {
  const unixSeconds = quicknet.genesis + (round - 1) * quicknet.period;
  if (
    !Number.isSafeInteger(round) ||
    round < 1 ||
    !Number.isSafeInteger(unixSeconds)
  ) {
    throw new Error("Quicknet round is outside the supported range");
  }
  return unixSeconds;
}
