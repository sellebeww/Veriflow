// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Vassel Goleyu

import { ed25519 } from "@noble/curves/ed25519.js";
import { sha256 } from "@noble/hashes/sha2.js";
import { bytesToHex, concatBytes, hexToBytes } from "@noble/hashes/utils.js";
import { canonicalBytes, isObject, utf8 } from "./canonical";

export { sha256, bytesToHex, concatBytes, hexToBytes };

export function isHex(value: unknown, bytes: number): value is string {
  return (
    typeof value === "string" &&
    value.length === bytes * 2 &&
    !/[^0-9a-f]/.test(value)
  );
}

export function equalBytes(a: Uint8Array, b: Uint8Array): boolean {
  if (a.length !== b.length) {
    return false;
  }
  let difference = 0;
  for (let i = 0; i < a.length; i++) {
    difference |= a[i] ^ b[i];
  }
  return difference === 0;
}

export function compareBytes(a: Uint8Array, b: Uint8Array): number {
  for (let i = 0; i < Math.min(a.length, b.length); i++) {
    if (a[i] !== b[i]) {
      return a[i] - b[i];
    }
  }
  return a.length - b.length;
}

// RFC 8032 subgroup order, encoded big-endian for scalar comparison.
const scalarOrder = hexToBytes(
  "1000000000000000000000000000000014def9dea2f79cd65812631a5cf5d3ed",
);

export type Domain = "rules" | "receipt" | "commit" | "result";

export function signatureMessage(
  domain: Domain,
  payload: unknown,
): Uint8Array<ArrayBuffer> {
  if (
    !["rules", "receipt", "commit", "result"].includes(domain) ||
    !isObject(payload)
  ) {
    throw new TypeError("Invalid signature input");
  }
  return concatBytes(
    utf8.encode(`veriflow/v1/${domain}\n`),
    canonicalBytes(payload),
  );
}

export async function verifySignature(
  domain: Domain,
  payload: unknown,
  keyHex: string,
  signatureHex: string,
): Promise<boolean> {
  if (!isHex(keyHex, 32) || !isHex(signatureHex, 64)) {
    return false;
  }
  const key = hexToBytes(keyHex);
  const signature = hexToBytes(signatureHex);
  try {
    if (compareBytes(signature.slice(32).reverse(), scalarOrder) >= 0) {
      return false;
    }
    const a = ed25519.Point.fromBytes(key, false);
    const r = ed25519.Point.fromBytes(signature.subarray(0, 32), false);
    if (a.is0() || !a.isTorsionFree() || !r.isTorsionFree()) {
      return false;
    }
    const message = signatureMessage(domain, payload);
    const subtle = globalThis.crypto?.subtle;
    if (subtle !== undefined) {
      try {
        const publicKey = await subtle.importKey("raw", key, "Ed25519", false, [
          "verify",
        ]);
        return await subtle.verify("Ed25519", publicKey, signature, message);
      } catch (error) {
        if (!(
          typeof error === "object" &&
          error !== null &&
          "name" in error &&
          error.name === "NotSupportedError"
        )) {
          return false;
        }
      }
    }
    return ed25519.verify(signature, message, key, { zip215: false });
  } catch {
    return false;
  }
}

export function ownerCommitment(secret: Uint8Array): Uint8Array {
  if (secret.length !== 32) {
    throw new TypeError("Expected a 32-byte receipt secret");
  }
  return sha256(concatBytes(utf8.encode("veriflow/v1/owner"), secret));
}

export const rulesHash = (rules: unknown): string =>
  bytesToHex(sha256(canonicalBytes(rules)));
export const resultHash = (outcomes: unknown): string =>
  bytesToHex(sha256(canonicalBytes(outcomes)));
