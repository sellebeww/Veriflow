// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Vassel Goleyu

import {
  authenticateCommit,
  authenticateEntries,
  authenticateResult,
  authenticateRules,
  failure,
  readBundle,
  type Failure,
  type VerifyOptions,
} from "./bundle";
import {
  bytesToHex,
  equalBytes,
  hexToBytes,
  ownerCommitment,
  verifySignature,
} from "./crypto";
import { insist, wire } from "./issues";
import { leafHash, merklePath, verifyInclusion } from "./merkle";
import type {
  Commitment,
  Decision,
  InclusionProof,
  Leaf,
  Outcome,
  ReceiptFile,
  Signature,
  Rules,
} from "./model";
import { readLeaf, readProof, readReceipt } from "./records";

type Pending = {
  status: "unavailable";
  code:
    | "rules_unavailable"
    | "receipt_unverified"
    | "inclusion_unavailable"
    | "inclusion_unverified"
    | "result_unavailable";
};
export type Check = { status: "pass" } | Failure | Pending;
export type ReceiptEvidence = {
  rules: unknown;
  entryCommitment?: unknown;
  proof?: unknown;
};
export type ReceiptOptions = VerifyOptions & { evidence?: ReceiptEvidence };
export type ReceiptResult = {
  status: Check["status"];
  organizer: "anchored" | "unconfirmed";
  receipt: Check;
  inclusion: Check;
  outcome: Check;
  allocation?: Outcome;
  decision?: Decision;
  details?: {
    rulesHash: string;
    entryRoot?: string;
    decisionsRoot?: string;
    resultHash?: string;
    proof?: InclusionProof;
  };
  evidence?: {
    receipt: ReceiptFile["receipt"];
    leaf: Leaf;
    rules: Signature<Rules>;
    commitment?: Signature<Commitment>;
    conflictingEntry?: { leaf: Leaf; proof: InclusionProof };
  };
};

const pass = { status: "pass" } as const;
const pending = (code: Pending["code"]): Pending => ({
  status: "unavailable",
  code,
});

export async function verifyReceipt(
  receipt: unknown,
  bundle?: unknown,
  options: ReceiptOptions = {},
): Promise<ReceiptResult> {
  const report: ReceiptResult = {
    status: "unavailable",
    organizer: "unconfirmed",
    receipt: pending("rules_unavailable"),
    inclusion: pending("receipt_unverified"),
    outcome: pending("receipt_unverified"),
  };
  let b: Record<string, unknown> | undefined;
  let evidence: ReceiptEvidence | undefined;
  let ctx: Awaited<ReturnType<typeof authenticateRules>>;
  let file: ReturnType<typeof readReceipt>;
  let hash: Uint8Array;
  try {
    file = readReceipt(wire(receipt, "/receipt_file"));
    if (options.evidence !== undefined) {
      evidence = wire(options.evidence, "/evidence") as ReceiptEvidence;
      ctx = await authenticateRules(evidence.rules, undefined, options);
    } else if (bundle !== undefined && bundle !== null) {
      b = readBundle(bundle, options);
      ctx = await authenticateRules(b.rules, b.sel, options);
    } else {
      return report;
    }

    report.organizer = ctx.organizer;
    const { payload, signature } = file.receipt;
    insist(
      payload.sel === ctx.rules.sel,
      "selection_mismatch",
      "/receipt_file/receipt/payload/sel",
    );
    insist(
      await verifySignature(
        "receipt",
        payload,
        ctx.rules.public_key,
        signature,
      ),
      "receipt_signature",
      "/receipt_file/receipt/signature",
    );
    const leaf = readLeaf(file.leaf, ctx, "/receipt_file/leaf", "receipt_leaf");
    hash = leafHash(leaf);
    insist(
      leaf.ticket === payload.ticket &&
        leaf.seq === payload.seq &&
        leaf.at === payload.at &&
        bytesToHex(hash) === payload.leaf,
      "receipt_leaf",
      "/receipt_file/leaf",
    );
    insist(
      equalBytes(
        ownerCommitment(hexToBytes(file.secret)),
        hexToBytes(leaf.owner),
      ),
      "receipt_owner",
      "/receipt_file/secret",
    );
    report.receipt = pass;
    report.details = { rulesHash: ctx.hash };
    report.evidence = {
      receipt: file.receipt,
      leaf: file.leaf,
      rules: (b?.rules ?? evidence?.rules) as Signature<Rules>,
    };
  } catch (error) {
    report.receipt = failure(error);
    report.status = "fail";
    return report;
  }

  let entries: Awaited<ReturnType<typeof authenticateEntries>>;
  const index = file.receipt.payload.seq - 1;
  if (bundle === undefined || bundle === null) {
    report.inclusion = pending("inclusion_unavailable");
    report.outcome = pending("result_unavailable");
    if (
      evidence?.entryCommitment !== undefined &&
      evidence.proof !== undefined
    ) {
      try {
        const commit = await authenticateCommit(
          evidence.entryCommitment,
          "entries",
          ctx,
        );
        const proof = readProof(evidence.proof);
        insist(
          proof.index === index &&
            proof.count === commit.count &&
            verifyInclusion(
              hash,
              index,
              commit.count,
              proof.path.map(hexToBytes),
              hexToBytes(commit.root),
            ),
          "inclusion_proof",
          "/proof",
        );
        report.inclusion = pass;
        report.details.entryRoot = commit.root;
        report.details.proof = proof;
        report.evidence.commitment =
          evidence.entryCommitment as Signature<Commitment>;
      } catch (error) {
        report.inclusion = failure(error);
        report.status = "fail";
      }
    }
    return report;
  }

  try {
    if (b === undefined) {
      b = readBundle(bundle, options);
      const bundleRules = await authenticateRules(b.rules, b.sel, {
        ...options,
        trustedRulesHash: ctx.hash,
      });
      insist(
        bundleRules.rules.sel === ctx.rules.sel,
        "selection_mismatch",
        "/sel",
      );
    }
    entries = await authenticateEntries(b, ctx, options);
    const committed = entries.leaves[index];
    const commitments = b.commitments as { entries: Signature<Commitment> };
    report.details.entryRoot = entries.commitment.root;
    report.evidence.commitment = commitments.entries;
    const path = committed
      ? {
          index,
          count: entries.commitment.count,
          path: merklePath(entries.hashes, index).map(bytesToHex),
        }
      : undefined;
    if (committed && path && !equalBytes(leafHash(committed), hash)) {
      report.evidence.conflictingEntry = { leaf: committed, proof: path };
    }
    insist(
      committed !== undefined && equalBytes(leafHash(committed), hash),
      "receipt_omitted",
      "/entries/" + index,
    );
    report.inclusion = pass;
    report.details.proof = path;
  } catch (error) {
    report.inclusion = failure(error);
    report.outcome = pending("inclusion_unverified");
    report.status = "fail";
    return report;
  }

  try {
    const verified = await authenticateResult(b, ctx, entries, options);
    report.allocation = verified.outcomes[index];
    for (let i = verified.decisions.length - 1; i >= 0; i--) {
      if (verified.decisions[i].ticket === file.leaf.ticket) {
        report.decision = verified.decisions[i];
        break;
      }
    }
    report.details.decisionsRoot = verified.decisionsRoot;
    report.details.resultHash = verified.resultHash;
    report.outcome = pass;
    report.status = "pass";
  } catch (error) {
    report.outcome = failure(error);
    report.status = "fail";
  }
  return report;
}
