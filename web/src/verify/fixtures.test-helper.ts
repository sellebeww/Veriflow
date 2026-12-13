// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Vassel Goleyu

import { ed25519 } from "@noble/curves/ed25519.js";
import beacon from "../../../spec/vectors/drand/quicknet-round-10000000.json";
import { allocate } from "./allocate";
import {
  bytesToHex,
  hexToBytes,
  ownerCommitment,
  resultHash,
  rulesHash,
  signatureMessage,
  type Domain,
} from "./crypto";
import { quicknet } from "./drand";
import { leafHash, merkleRoot } from "./merkle";
import type {
  Bundle,
  Commitment,
  Decision,
  Leaf,
  ReceiptFile,
  Result,
  Rules,
  Signature,
} from "./model";

const testSeed = new Uint8Array(32).fill(0x42);
const testSecret = new Uint8Array(32).fill(0x24);
export const testPublicKey = bytesToHex(ed25519.getPublicKey(testSeed));
export const testTicket = (n: number) => n.toString(16).padStart(32, "0");

export function testRules(a = 1, b = 1): Rules {
  return {
    v: 1,
    sel: "test-selection",
    public_key: testPublicKey,
    tracks: [
      { id: "a", name: "A", quota: a },
      { id: "b", name: "B", quota: b },
    ],
    order: ["a", "b"],
    overflow: { a: "b" },
    attributes: [
      {
        key: "score",
        type: "int",
        min: -Number.MAX_SAFE_INTEGER,
        max: Number.MAX_SAFE_INTEGER,
        scale: 1,
      },
      { key: "ready", type: "bool" },
    ],
    eligibility: {
      a: [{ attr: "ready", op: "==", value: true }],
      b: [{ attr: "ready", op: "==", value: true }],
    },
    ranking: {
      a: [{ attr: "score", dir: "desc" }],
      b: [{ attr: "score", dir: "desc" }],
    },
    reasons: ["syarat"],
    opens_at: 1722803100,
    closes_at: 1722803260,
    verification_closes_at: 1722803304,
    randomness: { chain_hash: quicknet.chainHash, round: beacon.round },
  };
}

export function testLeaf(
  seq: number,
  track: string,
  score: number,
  ready = true,
): Leaf {
  return {
    v: 1,
    sel: "test-selection",
    seq,
    ticket: testTicket(seq),
    track,
    attrs: { score, ready },
    at: 1722803200,
    owner:
      seq === 1
        ? bytesToHex(ownerCommitment(testSecret))
        : seq.toString(16).padStart(64, "0"),
  };
}

export function signFixture<T>(domain: Domain, payload: T): Signature<T> {
  return {
    payload,
    signature: bytesToHex(
      ed25519.sign(signatureMessage(domain, payload), testSeed),
    ),
  };
}

export function testReceipt(leaf: Leaf): ReceiptFile {
  const { sel, seq, ticket, at } = leaf;
  return {
    receipt: signFixture("receipt", {
      v: 1,
      sel,
      seq,
      ticket,
      at,
      leaf: bytesToHex(leafHash(leaf)),
    }),
    leaf,
    secret: bytesToHex(testSecret),
  };
}

export function testBundle(size = 4): Bundle {
  const r = testRules(
    size > 4 ? Math.ceil(size * 0.2) : 1,
    size > 4 ? Math.ceil(size * 0.1) : 1,
  );
  const entries = Array.from({ length: size }, (_, i) =>
    testLeaf(i + 1, i % 2 === 0 ? "a" : "b", (i * 17) % 101, i % 19 !== 18),
  );
  const decisions: Decision[] = [];
  for (let i = 1; i < size; i += 101) {
    decisions.push({
      v: 1,
      sel: r.sel,
      seq: decisions.length + 1,
      ticket: entries[i].ticket,
      decision: "disqualify",
      reason: "syarat",
      at: r.closes_at,
    });
  }
  const outcomes = allocate(
    r,
    entries,
    decisions,
    hexToBytes(beacon.randomness),
  );
  const rulesDigest = rulesHash(r);
  const entriesRoot = bytesToHex(merkleRoot(entries.map(leafHash)));
  const decisionsRoot = bytesToHex(merkleRoot(decisions.map(leafHash)));
  const round = { ...r.randomness, randomness: beacon.randomness };
  const anchor = {
    chain: round.chain_hash,
    round: round.round,
    randomness: round.randomness,
  };
  const entryCommit: Commitment = {
    v: 1,
    sel: r.sel,
    kind: "entries",
    root: entriesRoot,
    count: entries.length,
    rules: rulesDigest,
    anchor,
  };
  const decisionCommit: Commitment = {
    v: 1,
    sel: r.sel,
    kind: "decisions",
    root: decisionsRoot,
    count: decisions.length,
    rules: rulesDigest,
    anchor,
    entries_root: entriesRoot,
  };
  const result: Result = {
    v: 1,
    sel: r.sel,
    entries_root: entriesRoot,
    decisions_root: decisionsRoot,
    rules_hash: rulesDigest,
    result_hash: resultHash(outcomes),
    randomness: round,
  };
  return {
    v: 1,
    sel: r.sel,
    rules: signFixture("rules", r),
    entries,
    decisions,
    commitments: {
      entries: signFixture("commit", entryCommit),
      decisions: signFixture("commit", decisionCommit),
    },
    result: { ...signFixture("result", result), outcomes },
    rounds: [{ ...round, signature: beacon.signature }],
  };
}
