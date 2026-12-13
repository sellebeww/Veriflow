// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Vassel Goleyu

import { bls12_381 } from "@noble/curves/bls12-381.js";
import { bytesToHex, equalBytes, hexToBytes, isHex, sha256 } from "./crypto";
import { insist, integer } from "./issues";
import type { RoundProof, RoundRef } from "./model";

export const quicknet = {
  chainHash: "52db9ba70e0cc0f6eaf7803dd07447a1f5477735fd3f661792ba94600c84e971",
  publicKey:
    "83cf0f2896adee7eb8b5f01fcad3912212c437e0073e911fb90022d3e760183c8c4b450b6a0a6c3ac6a5776a2d1064510d1fec758c921cc22b0e17e63aaf4bcb5ed66304de9cf809bd274ca73bab4af5a6e9c76a4bc09e76eae8991ef5ece45a",
  scheme: "bls-unchained-g1-rfc9380",
  genesis: 1692803367,
  period: 3,
} as const;

const dst = "BLS_SIG_BLS12381G1_XMD:SHA-256_SSWU_RO_NUL_";

export function roundAtOrAfter(deadline: number): number | undefined {
  if (!integer(deadline)) {
    return undefined;
  }
  const genesis = BigInt(quicknet.genesis);
  const period = BigInt(quicknet.period);
  const elapsed = BigInt(deadline) - genesis;
  const offset = elapsed <= 0n ? 0n : (elapsed + period - 1n) / period;
  if (genesis + offset * period > BigInt(Number.MAX_SAFE_INTEGER)) {
    return undefined;
  }
  return Number(offset + 1n);
}

export function verifyRound(
  expected: RoundRef,
  proof: RoundProof,
  path = "/rounds",
): Uint8Array {
  insist(
    expected.chain_hash === quicknet.chainHash &&
      proof.chain_hash === expected.chain_hash,
    "round_chain",
    path,
  );
  insist(
    integer(expected.round, 1) && expected.round === proof.round,
    "round_reference",
    path,
  );
  insist(isHex(proof.signature, 48), "round_signature", path);
  insist(isHex(proof.randomness, 32), "round_randomness", path);
  const signature = hexToBytes(proof.signature);
  const round = new Uint8Array(8);
  new DataView(round.buffer).setBigUint64(0, BigInt(expected.round), false);
  const bls = bls12_381.shortSignatures;
  let valid = false;
  try {
    const point = bls.Signature.fromBytes(signature);
    const message = bls.hash(sha256(round), dst);
    valid =
      !point.is0() &&
      point.isTorsionFree() &&
      equalBytes(bls.Signature.toBytes(point), signature) &&
      bls.verify(point, message, hexToBytes(quicknet.publicKey));
  } catch {
    // Some malformed encodings are rejected by the curve decoder.
  }
  insist(valid, "round_signature", path);
  const randomness = sha256(signature);
  insist(bytesToHex(randomness) === proof.randomness, "round_randomness", path);
  return randomness;
}
