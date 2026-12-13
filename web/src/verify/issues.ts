// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Vassel Goleyu

import { CanonicalError, isObject, parseCanonical } from "./canonical";
import { isHex } from "./crypto";

export type Code =
  | "invalid_json"
  | "bundle_schema"
  | "selection_mismatch"
  | "rules_invalid"
  | "rules_signature"
  | "untrusted_rules"
  | "entries_schema"
  | "entries_count"
  | "entries_root"
  | "entries_commitment"
  | "entries_signature"
  | "decisions_schema"
  | "decisions_count"
  | "decisions_root"
  | "decisions_commitment"
  | "decisions_signature"
  | "rounds_schema"
  | "round_chain"
  | "round_reference"
  | "round_signature"
  | "round_randomness"
  | "result_schema"
  | "result_links"
  | "result_signature"
  | "result_hash"
  | "outcomes_mismatch"
  | "receipt_schema"
  | "receipt_signature"
  | "receipt_leaf"
  | "receipt_owner"
  | "receipt_omitted"
  | "inclusion_proof"
  | "entry_invalid"
  | "decision_invalid"
  | "allocation_randomness";

export class VerificationError extends Error {
  constructor(
    readonly code: Code,
    readonly path: string,
  ) {
    super(code + " " + path);
  }
}

export function insist(
  condition: unknown,
  code: Code,
  path: string,
): asserts condition {
  if (!condition) {
    throw new VerificationError(code, path);
  }
}

export function object(
  value: unknown,
  code: Code,
  path: string,
): Record<string, unknown> {
  insist(isObject(value), code, path);
  return value;
}

export function fields(
  value: unknown,
  names: readonly string[],
  code: Code,
  path: string,
): Record<string, unknown> {
  const obj = object(value, code, path);
  insist(
    Object.keys(obj).length === names.length &&
      names.every((key) => Object.hasOwn(obj, key)),
    code,
    path,
  );
  return obj;
}

export function array(value: unknown, code: Code, path: string): unknown[] {
  insist(Array.isArray(value), code, path);
  return value;
}

export function identifier(value: unknown): value is string {
  return (
    typeof value === "string" &&
    value.length > 0 &&
    value.length <= 64 &&
    !/[^A-Za-z0-9_-]/.test(value)
  );
}

export function integer(value: unknown, min = 0): value is number {
  return (
    typeof value === "number" && Number.isSafeInteger(value) && value >= min
  );
}

export function pointer(segment: string): string {
  return segment.replaceAll("~", "~0").replaceAll("/", "~1");
}

export function wire(value: unknown, path: string): unknown {
  try {
    if (typeof value === "string" || value instanceof Uint8Array) {
      return parseCanonical(value);
    }
    return structuredClone(value);
  } catch (error) {
    if (
      error instanceof CanonicalError ||
      (typeof error === "object" &&
        error !== null &&
        "name" in error &&
        error.name === "DataCloneError")
    ) {
      throw new VerificationError("invalid_json", path);
    }
    throw error;
  }
}

export function envelope(
  value: unknown,
  code: Code,
  path: string,
  signatureCode = code,
) {
  const { payload, signature } = fields(
    value,
    ["payload", "signature"],
    code,
    path,
  );
  insist(isHex(signature, 64), signatureCode, path + "/signature");
  return { payload, signature };
}
