// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Vassel Goleyu

import { canonicalBytes } from "./canonical";
import { concatBytes, equalBytes, sha256 } from "./crypto";

const leafTag = Uint8Array.of(0);
const nodeTag = Uint8Array.of(1);

export function hashLeaf(leaf: Uint8Array): Uint8Array {
  return sha256(concatBytes(leafTag, leaf));
}

export function hashNode(left: Uint8Array, right: Uint8Array): Uint8Array {
  return sha256(concatBytes(nodeTag, left, right));
}

export const leafHash = (leaf: unknown): Uint8Array =>
  hashLeaf(canonicalBytes(leaf));

// Pair adjacent nodes and promote an unpaired last node. Promotion produces
// the RFC 6962 left-complete shape without duplicating a right-hand leaf.
export function merkleRoot(hashes: readonly Uint8Array[]): Uint8Array {
  if (hashes.length === 0) {
    return sha256(new Uint8Array());
  }
  let level = hashes;
  while (level.length > 1) {
    const next: Uint8Array[] = [];
    for (let i = 0; i < level.length; i += 2) {
      next.push(
        i + 1 < level.length ? hashNode(level[i], level[i + 1]) : level[i],
      );
    }
    level = next;
  }
  return level[0];
}

// Produce the path with the same promotion rule as the root calculation.
export function merklePath(
  hashes: readonly Uint8Array[],
  index: number,
): Uint8Array[] {
  const path: Uint8Array[] = [];
  let level = hashes;
  while (level.length > 1) {
    const sibling = level[index % 2 === 0 ? index + 1 : index - 1];
    if (sibling !== undefined) {
      path.push(sibling);
    }
    const next: Uint8Array[] = [];
    for (let i = 0; i < level.length; i += 2) {
      next.push(
        i + 1 < level.length ? hashNode(level[i], level[i + 1]) : level[i],
      );
    }
    level = next;
    index = Math.floor(index / 2);
  }
  return path;
}

export function verifyInclusion(
  leaf: Uint8Array,
  index: number,
  count: number,
  path: readonly Uint8Array[],
  expectedRoot: Uint8Array,
): boolean {
  if (
    !Number.isSafeInteger(index) ||
    !Number.isSafeInteger(count) ||
    index < 0 ||
    index >= count ||
    path.length > 53 ||
    leaf.length !== 32 ||
    expectedRoot.length !== 32
  ) {
    return false;
  }
  let consumed = 0;
  let root = leaf;
  while (count > 1) {
    const right = index % 2 === 1;
    if (right || index + 1 < count) {
      const sibling = path[consumed++];
      if (sibling?.length !== 32) {
        return false;
      }
      root = right ? hashNode(sibling, root) : hashNode(root, sibling);
    }
    index = Math.floor(index / 2);
    count = Math.ceil(count / 2);
  }
  return consumed === path.length && equalBytes(root, expectedRoot);
}
