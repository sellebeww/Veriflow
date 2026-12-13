// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Vassel Goleyu

import previousRound from "../../../spec/vectors/drand/quicknet-round-9999979.json";
import { expect, test } from "vitest";
import { verifyBundle, type Progress } from "./bundle";
import { resultHash, rulesHash } from "./crypto";
import {
  signFixture,
  testBundle,
  testPublicKey,
  testReceipt,
} from "./fixtures.test-helper";
import type { Bundle } from "./model";
import { verifyReceipt } from "./receipt";
import { handleVerificationRequest, type Response } from "./worker-protocol";

const digest = "35".repeat(32);
const signature = "45".repeat(64);

test("authenticates the full bundle and reports trust and progress", async () => {
  const bundle = testBundle();
  const events: Progress[] = [];
  const result = await verifyBundle(JSON.stringify(bundle), {
    trustedPublicKey: testPublicKey,
    trustedRulesHash: rulesHash(bundle.rules.payload),
    onProgress: (event) => events.push(event),
  });
  expect(result).toEqual({
    status: "pass",
    organizer: "anchored",
    outcomes: bundle.result.outcomes,
  });
  expect(events.map((event) => event.stage)).toEqual(
    expect.arrayContaining([
      "parse",
      "rules",
      "entries",
      "decisions",
      "rounds",
      "allocation",
      "result",
    ]),
  );
  expect(events.at(-1)).toEqual({ stage: "result", completed: 2, total: 2 });
  expect(await verifyBundle(bundle)).toMatchObject({
    status: "pass",
    organizer: "unconfirmed",
  });
});

const damage: [string, (bundle: Bundle) => void][] = [
  [
    "rules_signature",
    (b) => {
      b.rules.signature = signature;
    },
  ],
  [
    "entries_root",
    (b) => {
      b.entries[0].attrs.score = 61;
    },
  ],
  [
    "entries_signature",
    (b) => {
      b.commitments.entries.signature = signature;
    },
  ],
  [
    "entries_count",
    (b) => {
      b.entries.splice(0, 1);
    },
  ],
  [
    "entries_schema",
    (b) => {
      b.entries[1].owner = b.entries[0].owner;
    },
  ],
  [
    "entries_schema",
    (b) => {
      b.entries.reverse();
    },
  ],
  [
    "entries_schema",
    (b) => {
      Object.assign(b.entries[0], { contact: "private" });
    },
  ],
  [
    "entries_root",
    (b) => {
      b.commitments.entries = signFixture("commit", {
        ...b.commitments.entries.payload,
        root: digest,
      });
    },
  ],
  [
    "decisions_root",
    (b) => {
      b.decisions[0].decision = "reinstate";
    },
  ],
  [
    "decisions_count",
    (b) => {
      b.decisions = [];
    },
  ],
  [
    "decisions_commitment",
    (b) => {
      const payload = b.commitments.decisions.payload;
      if (payload.kind === "decisions") {
        b.commitments.decisions = signFixture("commit", {
          ...payload,
          entries_root: digest,
        });
      }
    },
  ],
  [
    "round_reference",
    (b) => {
      b.result.payload.randomness.round++;
    },
  ],
  [
    "round_reference",
    (b) => {
      b.rounds.push(b.rounds[0]);
    },
  ],
  [
    "round_reference",
    (b) => {
      b.rounds[0].round--;
    },
  ],
  [
    "round_chain",
    (b) => {
      b.rounds[0].chain_hash = digest;
    },
  ],
  [
    "round_randomness",
    (b) => {
      const payload = b.commitments.entries.payload;
      b.commitments.entries = signFixture("commit", {
        ...payload,
        anchor: { ...payload.anchor, randomness: digest },
      });
    },
  ],
  [
    "round_signature",
    (b) => {
      b.rounds[0].signature = "00".repeat(48);
    },
  ],
  [
    "result_signature",
    (b) => {
      b.result.signature = signature;
    },
  ],
  [
    "result_hash",
    (b) => {
      b.result.outcomes[0].tie_used = true;
    },
  ],
  [
    "outcomes_mismatch",
    (b) => {
      b.result.outcomes[0].tie_used = true;
      const env = signFixture("result", {
        ...b.result.payload,
        result_hash: resultHash(b.result.outcomes),
      });
      b.result = { ...env, outcomes: b.result.outcomes };
    },
  ],
];
for (const [i, [code, change]] of damage.entries()) {
  test(`damaged complete bundle ${i + 1} reports ${code}`, async () => {
    const b = testBundle();
    change(b);
    expect(await verifyBundle(b)).toMatchObject({ status: "fail", code });
  });
}

test("rejects duplicate JSON members, a missing result and a mismatched external trust pin", async () => {
  const b = testBundle();
  expect(
    await verifyBundle('{"v":1,"v":1,' + JSON.stringify(b).slice(1)),
  ).toMatchObject({ status: "fail", code: "invalid_json" });
  expect(await verifyBundle(b, { trustedRulesHash: digest })).toMatchObject({
    status: "fail",
    code: "untrusted_rules",
  });
  const incomplete: Partial<Bundle> = b;
  delete incomplete.result;
  expect(await verifyBundle(incomplete)).toMatchObject({
    status: "fail",
    code: "bundle_schema",
  });
});

test("reports receipt authenticity, inclusion and outcome independently", async () => {
  const bundle = testBundle();
  const file = testReceipt(bundle.entries[0]);
  const input = JSON.stringify(file);
  expect(await verifyReceipt(input, bundle)).toMatchObject({
    status: "pass",
    receipt: { status: "pass" },
    inclusion: { status: "pass" },
    outcome: { status: "pass" },
    allocation: bundle.result.outcomes[0],
  });
  bundle.result.signature = signature;
  expect(await verifyReceipt(input, bundle)).toMatchObject({
    status: "fail",
    receipt: { status: "pass" },
    inclusion: { status: "pass" },
    outcome: { status: "fail", code: "result_signature" },
  });
  file.secret = digest;
  expect(await verifyReceipt(file, bundle)).toMatchObject({
    status: "fail",
    receipt: { status: "fail", code: "receipt_owner" },
    inclusion: { status: "unavailable" },
  });
});

test("a valid signed receipt disagrees with the authenticated complete entry list", async () => {
  const bundle = testBundle();
  const file = testReceipt({ ...bundle.entries[0], ticket: "77".repeat(16) });
  expect(await verifyReceipt(file, bundle)).toMatchObject({
    status: "fail",
    receipt: { status: "pass" },
    inclusion: { status: "fail", code: "receipt_omitted" },
    outcome: { status: "unavailable", code: "inclusion_unverified" },
  });
});

test("proof-only and rules-only evidence leave the result unavailable", async () => {
  const bundle = testBundle(1);
  const file = testReceipt(bundle.entries[0]);
  expect(await verifyReceipt(file)).toMatchObject({
    status: "unavailable",
    receipt: { status: "unavailable", code: "rules_unavailable" },
  });
  const evidence = {
    rules: bundle.rules,
    entryCommitment: bundle.commitments.entries,
    proof: { index: 0, count: 1, path: [] as string[] },
  };
  expect(await verifyReceipt(file, undefined, { evidence })).toMatchObject({
    status: "unavailable",
    receipt: { status: "pass" },
    inclusion: { status: "pass" },
    outcome: { status: "unavailable", code: "result_unavailable" },
  });
  expect(
    await verifyReceipt(file, undefined, { evidence: { rules: bundle.rules } }),
  ).toMatchObject({
    receipt: { status: "pass" },
    inclusion: { status: "unavailable", code: "inclusion_unavailable" },
  });
  evidence.proof.path.push(digest);
  expect(await verifyReceipt(file, undefined, { evidence })).toMatchObject({
    status: "fail",
    inclusion: { status: "fail", code: "inclusion_proof" },
  });
});

test("Worker dispatcher returns progress and one correlated terminal result", async () => {
  const responses: Response[] = [];
  const bundle = testBundle();
  const receipt = testReceipt(bundle.entries[0]);
  await handleVerificationRequest(
    {
      id: "worker-1",
      type: "verify_receipt",
      receipt: JSON.stringify(receipt),
      bundle: JSON.stringify(bundle),
    },
    (response) => responses.push(response),
  );
  expect(responses.every(({ id }) => id === "worker-1")).toBe(true);
  expect(
    responses.filter(({ type }) => type === "progress").length,
  ).toBeGreaterThan(5);
  expect(responses.at(-1)).toMatchObject({
    type: "receipt_result",
    result: { status: "pass" },
  });
  expect(JSON.stringify(responses)).not.toContain(receipt.secret);
});

test("an asynchronous verification uses a private snapshot of object input", async () => {
  const bundle = testBundle();
  const result = await verifyBundle(bundle, {
    onProgress: (event) => {
      if (event.stage === "rules") {
        bundle.entries[0].attrs.score = 125;
      }
    },
  });
  expect(result).toMatchObject({ status: "pass" });
  expect(await verifyBundle(bundle)).toMatchObject({
    status: "fail",
    code: "entries_root",
  });
});

test("verifies the entry anchor independently of the result round", async () => {
  const bundle = testBundle();
  const earlier = bundle.rounds[0].round - 1;
  const commit = bundle.commitments.entries.payload;
  bundle.commitments.entries = signFixture("commit", {
    ...commit,
    anchor: { ...commit.anchor, round: earlier },
  });
  bundle.rounds.unshift({ ...bundle.rounds[0], round: earlier });
  expect(await verifyBundle(bundle)).toEqual({
    status: "fail",
    code: "round_signature",
    path: "/rounds/0",
  });
});

test("verifies a completed empty selection against both empty roots", async () => {
  const b = testBundle(0);
  expect(await verifyBundle(JSON.stringify(b))).toMatchObject({
    status: "pass",
    outcomes: [],
  });
});

test("rejects a genuinely signed anchor older than the published cutoff", async () => {
  const bundle = testBundle();
  const round = { ...previousRound, chain_hash: bundle.rounds[0].chain_hash };
  bundle.commitments.decisions = signFixture("commit", {
    ...bundle.commitments.decisions.payload,
    anchor: {
      chain: round.chain_hash,
      round: round.round,
      randomness: round.randomness,
    },
  });
  bundle.rounds.unshift(round);
  expect(await verifyBundle(bundle)).toMatchObject({
    status: "fail",
    code: "decisions_commitment",
  });
});
