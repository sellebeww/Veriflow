// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Vassel Goleyu

import { isHex } from "./crypto";
import {
  array,
  fields,
  identifier,
  insist,
  integer,
  object,
  type Code,
} from "./issues";
import type {
  Commitment,
  Decision,
  InclusionProof,
  Leaf,
  Outcome,
  ReceiptFile,
  Result,
  RoundProof,
} from "./model";
import { checkAttributes, type Prepared } from "./rules";

export function readLeaf(
  value: unknown,
  ctx: Prepared,
  path: string,
  code: Code,
): Leaf {
  const x = fields(
    value,
    ["v", "sel", "ticket", "seq", "track", "attrs", "owner", "at"],
    code,
    path,
  );
  insist(x.v === 1 && x.sel === ctx.rules.sel, code, path);
  insist(isHex(x.ticket, 16), code, path + "/ticket");
  insist(integer(x.seq, 1), code, path + "/seq");
  insist(isHex(x.owner, 32), code, path + "/owner");
  insist(
    integer(x.at, ctx.rules.opens_at) && x.at < ctx.rules.closes_at,
    code,
    path + "/at",
  );
  checkAttributes(ctx, x.track, x.attrs, path, code);
  return x as Leaf;
}

export function readDecision(
  value: unknown,
  ctx: Prepared,
  path: string,
): Decision {
  const code = "decisions_schema";
  const x = fields(
    value,
    ["v", "sel", "seq", "ticket", "decision", "reason", "at"],
    code,
    path,
  );
  insist(x.v === 1 && x.sel === ctx.rules.sel, code, path);
  insist(isHex(x.ticket, 16), code, path + "/ticket");
  insist(integer(x.seq, 1), code, path + "/seq");
  insist(
    x.decision === "disqualify" || x.decision === "reinstate",
    code,
    path + "/decision",
  );
  insist(
    typeof x.reason === "string" && ctx.reasons.has(x.reason),
    code,
    path + "/reason",
  );
  insist(
    integer(x.at, ctx.rules.closes_at) &&
      x.at < ctx.rules.verification_closes_at,
    code,
    path + "/at",
  );
  return x as Decision;
}

export function readCommitment(
  value: unknown,
  kind: "entries" | "decisions",
  path: string,
): Commitment {
  const code =
    kind === "entries" ? "entries_commitment" : "decisions_commitment";
  const names = ["v", "sel", "kind", "root", "count", "rules", "anchor"];
  if (kind === "decisions") {
    names.push("entries_root");
  }
  const x = fields(value, names, code, path);
  insist(x.v === 1 && identifier(x.sel) && x.kind === kind, code, path);
  insist(isHex(x.root, 32), code, path + "/root");
  insist(integer(x.count), code, path + "/count");
  insist(isHex(x.rules, 32), code, path + "/rules");
  if (kind === "decisions") {
    insist(isHex(x.entries_root, 32), code, path + "/entries_root");
  }
  const anchor = fields(
    x.anchor,
    ["chain", "round", "randomness"],
    code,
    path + "/anchor",
  );
  insist(
    isHex(anchor.chain, 32) &&
      integer(anchor.round, 1) &&
      isHex(anchor.randomness, 32),
    code,
    path + "/anchor",
  );
  return x as Commitment;
}

function readRoundValue(
  value: unknown,
  path: string,
  code: Code,
  proof: boolean,
) {
  const names = ["chain_hash", "round", "randomness"];
  if (proof) {
    names.push("signature");
  }
  const x = fields(value, names, code, path);
  insist(isHex(x.chain_hash, 32), code, path + "/chain_hash");
  insist(integer(x.round, 1), code, path + "/round");
  insist(
    isHex(x.randomness, 32),
    proof ? "round_randomness" : code,
    path + "/randomness",
  );
  return x;
}

export function readRoundProof(value: unknown, path: string): RoundProof {
  const x = readRoundValue(value, path, "rounds_schema", true);
  insist(isHex(x.signature, 48), "round_signature", path + "/signature");
  return x as RoundProof;
}

export function readResult(value: unknown, path: string): Result {
  const code = "result_schema";
  const x = fields(
    value,
    [
      "v",
      "sel",
      "entries_root",
      "decisions_root",
      "rules_hash",
      "result_hash",
      "randomness",
    ],
    code,
    path,
  );
  insist(x.v === 1 && identifier(x.sel), code, path);
  for (const digest of [
    "entries_root",
    "decisions_root",
    "rules_hash",
    "result_hash",
  ]) {
    insist(isHex(x[digest], 32), code, path + "/" + digest);
  }
  readRoundValue(x.randomness, path + "/randomness", code, false);
  return x as Result;
}

export function readOutcomes(value: unknown, entries: number): Outcome[] {
  const code = "result_schema";
  const list = array(value, code, "/result/outcomes");
  insist(list.length === entries, code, "/result/outcomes");
  for (const [i, value] of list.entries()) {
    const path = `/result/outcomes/${i}`;
    const x = object(value, code, path);
    insist(
      isHex(x.ticket, 16) &&
        identifier(x.track) &&
        typeof x.tie_used === "boolean",
      code,
      path,
    );
    const keys = ["ticket", "track", "status", "tie_used"];
    switch (x.status) {
      case "accepted":
      case "waitlist":
        keys.push("rank");
        insist(integer(x.rank, 1), code, path + "/rank");
        if (x.status === "waitlist") {
          keys.push("waitlist_position");
          insist(
            integer(x.waitlist_position, 1),
            code,
            path + "/waitlist_position",
          );
        }
        break;
      case "disqualified":
        keys.push("reason");
        insist(
          x.tie_used === false && identifier(x.reason),
          code,
          path + "/reason",
        );
        break;
      case "ineligible":
        keys.push("failed_predicate");
        insist(
          x.tie_used === false && integer(x.failed_predicate),
          code,
          path + "/failed_predicate",
        );
        break;
      default:
        insist(false, code, path + "/status");
    }
    fields(x, keys, code, path);
  }
  return list as Outcome[];
}

export function readReceipt(value: unknown): ReceiptFile {
  const code = "receipt_schema";
  const x = fields(value, ["receipt", "leaf", "secret"], code, "/receipt_file");
  insist(isHex(x.secret, 32), code, "/receipt_file/secret");
  const r = fields(
    x.receipt,
    ["payload", "signature"],
    code,
    "/receipt_file/receipt",
  );
  insist(
    isHex(r.signature, 64),
    "receipt_signature",
    "/receipt_file/receipt/signature",
  );
  const data = fields(
    r.payload,
    ["v", "sel", "ticket", "seq", "leaf", "at"],
    code,
    "/receipt_file/receipt/payload",
  );
  insist(
    data.v === 1 &&
      identifier(data.sel) &&
      isHex(data.ticket, 16) &&
      integer(data.seq, 1) &&
      isHex(data.leaf, 32) &&
      integer(data.at),
    code,
    "/receipt_file/receipt/payload",
  );
  return x as ReceiptFile;
}

export function readProof(value: unknown): InclusionProof {
  const code = "inclusion_proof";
  const x = fields(value, ["index", "count", "path"], code, "/proof");
  insist(integer(x.index) && integer(x.count, 1), code, "/proof");
  const path = array(x.path, code, "/proof/path");
  insist(
    path.length <= 53 && path.every((item) => isHex(item, 32)),
    code,
    "/proof/path",
  );
  return x as InclusionProof;
}
