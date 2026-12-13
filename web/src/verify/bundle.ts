// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Vassel Goleyu

import { allocatePrepared } from "./allocate";
import { canonicalString, CanonicalError, utf8 } from "./canonical";
import {
  bytesToHex,
  isHex,
  rulesHash,
  sha256,
  verifySignature,
} from "./crypto";
import { quicknet, verifyRound } from "./drand";
import {
  array,
  envelope,
  fields,
  identifier,
  insist,
  object,
  VerificationError,
  wire,
  type Code,
} from "./issues";
import { leafHash, merkleRoot } from "./merkle";
import type { Commitment, Decision, Leaf, Outcome, RoundValue } from "./model";
import {
  readCommitment,
  readDecision,
  readLeaf,
  readOutcomes,
  readResult,
  readRoundProof,
} from "./records";
import { MAX_ENTRIES, prepareRules, type Prepared } from "./rules";

export type Progress = {
  stage:
    | "parse"
    | "rules"
    | "entries"
    | "decisions"
    | "rounds"
    | "allocation"
    | "result";
  completed: number;
  total: number;
};
export type Trust = { trustedPublicKey?: string; trustedRulesHash?: string };
export type VerifyOptions = Trust & {
  onProgress?: (progress: Progress) => void;
};
export type Failure = { status: "fail"; code: Code; path: string };
export type BundleResult =
  | {
      status: "pass";
      organizer: "anchored" | "unconfirmed";
      outcomes: Outcome[];
    }
  | Failure;
type Context = Prepared & {
  hash: string;
  organizer: "anchored" | "unconfirmed";
};
type Entries = {
  commitment: Commitment;
  leaves: Leaf[];
  tickets: Set<string>;
  hashes: Uint8Array[];
};
const names = [
  "v",
  "sel",
  "rules",
  "entries",
  "decisions",
  "commitments",
  "result",
  "rounds",
];

export function progress(
  options: VerifyOptions,
  stage: Progress["stage"],
  completed: number,
  total: number,
) {
  options.onProgress?.({ stage, completed, total });
}

export function failure(error: unknown): Failure {
  if (error instanceof VerificationError) {
    return { status: "fail", code: error.code, path: error.path };
  }
  if (error instanceof CanonicalError) {
    return { status: "fail", code: "invalid_json", path: "" };
  }
  throw error;
}

export function readBundle(value: unknown, options: VerifyOptions) {
  progress(options, "parse", 0, 1);
  const b = object(wire(value, ""), "bundle_schema", "");
  insist(b.v === 1 && identifier(b.sel), "bundle_schema", "");
  progress(options, "parse", 1, 1);
  return b;
}

export async function authenticateRules(
  signed: unknown,
  selection: unknown,
  options: VerifyOptions,
): Promise<Context> {
  progress(options, "rules", 0, 1);
  const env = envelope(signed, "rules_invalid", "/rules", "rules_signature");
  const ctx = prepareRules(env.payload, "/rules/payload");
  const { rules } = ctx;
  insist(
    selection === undefined || rules.sel === selection,
    "selection_mismatch",
    "/rules/payload/sel",
  );
  const hash = rulesHash(rules);
  const key = options.trustedPublicKey;
  const expectedHash = options.trustedRulesHash;
  insist(
    (key === undefined || key === rules.public_key) &&
      (expectedHash === undefined || expectedHash === hash),
    "untrusted_rules",
    "/rules",
  );
  insist(
    await verifySignature("rules", rules, rules.public_key, env.signature),
    "rules_signature",
    "/rules/signature",
  );
  progress(options, "rules", 1, 1);
  return {
    ...ctx,
    hash,
    organizer:
      key !== undefined || expectedHash !== undefined
        ? "anchored"
        : "unconfirmed",
  };
}

export async function authenticateCommit(
  signed: unknown,
  kind: "entries" | "decisions",
  ctx: Context,
) {
  const path = "/commitments/" + kind;
  const code =
    kind === "entries" ? "entries_commitment" : "decisions_commitment";
  const sigCode =
    kind === "entries" ? "entries_signature" : "decisions_signature";
  const env = envelope(signed, code, path, sigCode);
  const commit = readCommitment(env.payload, kind, path + "/payload");
  insist(
    commit.sel === ctx.rules.sel && commit.rules === ctx.hash,
    code,
    path + "/payload",
  );
  const cutoff =
    kind === "entries" ? ctx.rules.closes_at : ctx.rules.verification_closes_at;
  const pulse =
    BigInt(quicknet.genesis) +
    (BigInt(commit.anchor.round) - 1n) * BigInt(quicknet.period);
  insist(
    commit.anchor.chain === quicknet.chainHash &&
      pulse >= BigInt(cutoff) - (BigInt(quicknet.period) - 1n),
    code,
    path + "/payload/anchor",
  );
  insist(
    await verifySignature(
      "commit",
      commit,
      ctx.rules.public_key,
      env.signature,
    ),
    sigCode,
    path + "/signature",
  );
  return commit;
}

export async function authenticateEntries(
  b: Record<string, unknown>,
  ctx: Context,
  options: VerifyOptions,
): Promise<Entries> {
  const commitments = object(
    b.commitments,
    "entries_commitment",
    "/commitments",
  );
  insist(
    Object.hasOwn(commitments, "entries"),
    "entries_commitment",
    "/commitments/entries",
  );
  const commitment = await authenticateCommit(
    commitments.entries,
    "entries",
    ctx,
  );
  const list = array(b.entries, "entries_schema", "/entries");
  insist(list.length <= MAX_ENTRIES, "entries_schema", "/entries");
  insist(list.length === commitment.count, "entries_count", "/entries");
  const tickets = new Set<string>();
  const owners = new Set<string>();
  const leaves: Leaf[] = [];
  const hashes: Uint8Array[] = [];
  progress(options, "entries", 0, list.length);
  for (const [index, value] of list.entries()) {
    const path = `/entries/${index}`;
    const leaf = readLeaf(value, ctx, path, "entries_schema");
    insist(leaf.seq === index + 1, "entries_schema", path + "/seq");
    insist(!tickets.has(leaf.ticket), "entries_schema", path + "/ticket");
    insist(!owners.has(leaf.owner), "entries_schema", path + "/owner");
    tickets.add(leaf.ticket);
    owners.add(leaf.owner);
    leaves.push(leaf);
    hashes.push(leafHash(leaf));
    if ((index + 1) % 1024 === 0) {
      progress(options, "entries", index + 1, list.length);
    }
  }
  insist(
    bytesToHex(merkleRoot(hashes)) === commitment.root,
    "entries_root",
    "/entries",
  );
  progress(options, "entries", list.length, list.length);
  return { commitment, leaves, tickets, hashes };
}

async function authenticateDecisions(
  b: Record<string, unknown>,
  ctx: Context,
  entries: Entries,
  options: VerifyOptions,
) {
  const commitments = fields(
    b.commitments,
    ["entries", "decisions"],
    "bundle_schema",
    "/commitments",
  );
  const commitment = await authenticateCommit(
    commitments.decisions,
    "decisions",
    ctx,
  );
  insist(
    commitment.kind === "decisions" &&
      commitment.entries_root === entries.commitment.root &&
      commitment.anchor.round >= entries.commitment.anchor.round,
    "decisions_commitment",
    "/commitments/decisions/payload/entries_root",
  );
  const list = array(b.decisions, "decisions_schema", "/decisions");
  insist(list.length === commitment.count, "decisions_count", "/decisions");
  const decisions: Decision[] = [];
  const hashes: Uint8Array[] = [];
  progress(options, "decisions", 0, list.length);
  for (const [index, value] of list.entries()) {
    const path = `/decisions/${index}`;
    const decision = readDecision(value, ctx, path);
    insist(decision.seq === index + 1, "decisions_schema", path + "/seq");
    insist(
      entries.tickets.has(decision.ticket),
      "decisions_schema",
      path + "/ticket",
    );
    decisions.push(decision);
    hashes.push(leafHash(decision));
    if ((index + 1) % 1024 === 0) {
      progress(options, "decisions", index + 1, list.length);
    }
  }
  insist(
    bytesToHex(merkleRoot(hashes)) === commitment.root,
    "decisions_root",
    "/decisions",
  );
  progress(options, "decisions", list.length, list.length);
  return { decisions, commitment };
}

function roundReference(anchor: Commitment["anchor"]): RoundValue {
  return {
    chain_hash: anchor.chain,
    round: anchor.round,
    randomness: anchor.randomness,
  };
}

function authenticateRounds(
  raw: unknown,
  references: RoundValue[],
  selected: RoundValue,
  options: VerifyOptions,
) {
  const referenced = new Map<number, RoundValue>();
  for (const value of references) {
    insist(value.chain_hash === quicknet.chainHash, "round_chain", "/rounds");
    const existing = referenced.get(value.round);
    insist(
      existing === undefined || existing.randomness === value.randomness,
      "round_randomness",
      "/rounds",
    );
    referenced.set(value.round, value);
  }
  const list = array(raw, "rounds_schema", "/rounds");
  insist(list.length === referenced.size, "round_reference", "/rounds");
  progress(options, "rounds", 0, list.length);
  let lastRound = 0;
  let randomness: Uint8Array | undefined;
  for (const [index, value] of list.entries()) {
    const path = `/rounds/${index}`;
    const proof = readRoundProof(value, path);
    insist(
      proof.chain_hash === quicknet.chainHash,
      "round_chain",
      path + "/chain_hash",
    );
    const ref = referenced.get(proof.round);
    insist(
      ref !== undefined && proof.round > lastRound,
      "round_reference",
      path + "/round",
    );
    insist(
      proof.randomness === ref.randomness,
      "round_randomness",
      path + "/randomness",
    );
    const derived = verifyRound(ref, proof, path);
    if (proof.round === selected.round) {
      randomness = derived;
    }
    lastRound = proof.round;
    progress(options, "rounds", index + 1, list.length);
  }
  insist(randomness !== undefined, "round_reference", "/rounds");
  return randomness;
}

export async function authenticateResult(
  b: Record<string, unknown>,
  ctx: Context,
  entries: Entries,
  options: VerifyOptions,
) {
  fields(b, names, "bundle_schema", "");
  const decisions = await authenticateDecisions(b, ctx, entries, options);
  const result = fields(
    b.result,
    ["payload", "signature", "outcomes"],
    "result_schema",
    "/result",
  );
  const payload = readResult(result.payload, "/result/payload");
  const { randomness: scheduled } = ctx.rules;
  insist(
    payload.sel === ctx.rules.sel &&
      payload.rules_hash === ctx.hash &&
      payload.entries_root === entries.commitment.root &&
      payload.decisions_root === decisions.commitment.root,
    "result_links",
    "/result/payload",
  );
  insist(
    payload.randomness.chain_hash === scheduled.chain_hash,
    "round_chain",
    "/result/payload/randomness/chain_hash",
  );
  insist(
    payload.randomness.round === scheduled.round,
    "round_reference",
    "/result/payload/randomness/round",
  );
  const randomness = authenticateRounds(
    b.rounds,
    [
      roundReference(entries.commitment.anchor),
      roundReference(decisions.commitment.anchor),
      payload.randomness,
    ],
    payload.randomness,
    options,
  );

  progress(options, "result", 0, 2);
  insist(
    isHex(result.signature, 64) &&
      (await verifySignature(
        "result",
        payload,
        ctx.rules.public_key,
        result.signature,
      )),
    "result_signature",
    "/result/signature",
  );
  const supplied = canonicalString(
    readOutcomes(result.outcomes, entries.leaves.length),
  );
  insist(
    bytesToHex(sha256(utf8.encode(supplied))) === payload.result_hash,
    "result_hash",
    "/result/outcomes",
  );
  progress(options, "result", 1, 2);
  const outcomes = allocatePrepared(
    ctx,
    entries.leaves,
    decisions.decisions,
    randomness,
    (completed, total) => progress(options, "allocation", completed, total),
  );
  insist(
    canonicalString(outcomes) === supplied,
    "outcomes_mismatch",
    "/result/outcomes",
  );
  progress(options, "result", 2, 2);
  return {
    outcomes,
    decisions: decisions.decisions,
    decisionsRoot: decisions.commitment.root,
    resultHash: payload.result_hash,
  };
}

export async function verifyBundle(
  bundle: unknown,
  options: VerifyOptions = {},
): Promise<BundleResult> {
  try {
    const b = readBundle(bundle, options);
    fields(b, names, "bundle_schema", "");
    const ctx = await authenticateRules(b.rules, b.sel, options);
    const entries = await authenticateEntries(b, ctx, options);
    const { outcomes } = await authenticateResult(b, ctx, entries, options);
    return { status: "pass", organizer: ctx.organizer, outcomes };
  } catch (error) {
    return failure(error);
  }
}
