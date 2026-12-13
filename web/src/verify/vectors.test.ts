// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Vassel Goleyu

import { ed25519 } from "@noble/curves/ed25519.js";
import { describe, expect, test, vi } from "vitest";
import vectors from "../../../spec/vectors/v1.json";
import info from "../../../spec/vectors/drand/quicknet-info.json";
import beacon from "../../../spec/vectors/drand/quicknet-round-10000000.json";
import allocation from "../../../spec/vectors/allocation-v1.json";
import auditAllocation from "../../../spec/vectors/audit-allocation-v1.json";
import { allocate } from "./allocate";
import { canonicalBytes, canonicalString, parseCanonical } from "./canonical";
import {
  bytesToHex,
  hexToBytes,
  ownerCommitment,
  resultHash,
  rulesHash,
  signatureMessage,
  verifySignature,
  type Domain,
} from "./crypto";
import { quicknet, roundAtOrAfter, verifyRound } from "./drand";
import {
  hashLeaf,
  hashNode,
  leafHash,
  merkleRoot,
  verifyInclusion,
} from "./merkle";
import type { Decision, Leaf } from "./model";

describe("canonical vectors", () => {
  for (const row of vectors.canonical) {
    test(row.name, () => {
      const input =
        row.input_hex === undefined
          ? (row.input ?? "")
          : hexToBytes(row.input_hex);
      if (row.canonical === undefined) {
        expect(() => parseCanonical(input)).toThrow("invalid_json");
        expect(() => parseCanonical(input, true)).toThrow("invalid_json");
        return;
      }
      expect(canonicalString(parseCanonical(input))).toBe(row.canonical);
      expect(canonicalString(parseCanonical(row.canonical, true))).toBe(
        row.canonical,
      );
      if (row.strict) {
        expect(parseCanonical(input, true)).toEqual(
          parseCanonical(row.canonical, true),
        );
      } else {
        expect(() => parseCanonical(input, true)).toThrow("noncanonical_json");
      }
    });
  }

  test("ASCII byte sorting ignores JS enumeration, collation and Unicode normalization", () => {
    const parsed = parseCanonical(
      '{"2":"é","10":"e\\u0301","__proto__":{"x":0},"Z":1,"a":2}',
    );
    expect(canonicalString(parsed)).toBe(
      '{"10":"e\u0301","2":"é","Z":1,"__proto__":{"x":0},"a":2}',
    );
    expect(() => canonicalBytes({ x: "\ud800" })).toThrow("invalid_json");
    expect(() => canonicalBytes({ é: 1 })).toThrow("invalid_json");
    expect(() => parseCanonical('"\u2028"')).not.toThrow();
    expect(() => parseCanonical("9007199254740991.1")).toThrow("invalid_json");
    expect(() => parseCanonical("1e-400")).toThrow("invalid_json");
    expect(canonicalString(parseCanonical("-9007199254740991"))).toBe(
      "-9007199254740991",
    );
    expect(() =>
      parseCanonical("[".repeat(129) + "0" + "]".repeat(129)),
    ).toThrow("invalid_json");
    expect(
      parseCanonical("[".repeat(128) + "0" + "]".repeat(128), true),
    ).toBeDefined();
  });
});

describe("RFC 6962 vectors", () => {
  test("matches the published reference tree", () => {
    // transparency-dev/merkle v0.0.2, testonly/constants.go
    const leaves = [
      "",
      "00",
      "10",
      "2021",
      "3031",
      "40414243",
      "5051525354555657",
      "606162636465666768696a6b6c6d6e6f",
    ].map(hexToBytes);
    const roots = [
      [0, "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"],
      [3, "aeb6bcfe274b70a14fb067a5e5578264db0fa9b51af5e0ba159158f329e06e77"],
      [8, "5dc9da79a70659a9ad559cb701ded9a2ab9d823aad2f4960cfe370eff4604328"],
    ] as const;
    for (const [size, expected] of roots) {
      expect(bytesToHex(merkleRoot(leaves.slice(0, size).map(hashLeaf)))).toBe(
        expected,
      );
    }
  });
  test("leaf and node hashes", () => {
    for (const x of vectors.merkle.leaves) {
      expect(bytesToHex(hashLeaf(hexToBytes(x.data_hex)))).toBe(x.hash);
    }
    for (const x of vectors.merkle.nodes) {
      expect(
        bytesToHex(hashNode(hexToBytes(x.left), hexToBytes(x.right))),
      ).toBe(x.hash);
    }
  });

  test("all 47 roots including 200,000 leaves", () => {
    const data = new DataView(new ArrayBuffer(4));
    const input = new Uint8Array(data.buffer);
    const hashes = Array.from(
      { length: Math.max(...vectors.merkle.roots.map((row) => row.count)) },
      (_, index) => {
        data.setUint32(0, index, false);
        return hashLeaf(input);
      },
    );
    for (const x of vectors.merkle.roots) {
      expect(
        bytesToHex(merkleRoot(hashes.slice(0, x.count))),
        `count ${x.count}`,
      ).toBe(x.root);
    }
  }, 15000);

  test("all 50 proof cases", () => {
    for (const x of vectors.merkle.proofs) {
      expect(
        verifyInclusion(
          hashLeaf(hexToBytes(x.leaf_hex)),
          x.index,
          x.count,
          x.path.map(hexToBytes),
          hexToBytes(x.root),
        ),
        `${x.name}:${x.count}:${x.index}`,
      ).toBe(x.valid);
    }
  });
});

describe("Ed25519 and record vectors", () => {
  test("all six signatures under the correct and incorrect domains", async () => {
    const {
      test_seed_hex: seed,
      test_public_key_hex: key,
      cases,
    } = vectors.signatures;
    expect(bytesToHex(ed25519.getPublicKey(hexToBytes(seed)))).toBe(key);
    for (const x of cases) {
      const domain = x.domain as Domain;
      const payload = parseCanonical(x.canonical_payload, true);
      expect(bytesToHex(signatureMessage(domain, payload))).toBe(x.message_hex);
      expect(await verifySignature(domain, payload, key, x.signature_hex)).toBe(
        x.valid,
      );
      if (x.valid) {
        expect(
          bytesToHex(
            ed25519.sign(signatureMessage(domain, payload), hexToBytes(seed)),
          ),
        ).toBe(x.signature_hex);
      }
    }
  });

  test("same strict signatures without Web Crypto", async () => {
    vi.stubGlobal("crypto", undefined);
    try {
      for (const x of vectors.signatures.cases) {
        expect(
          await verifySignature(
            x.domain as Domain,
            parseCanonical(x.canonical_payload, true),
            vectors.signatures.test_public_key_hex,
            x.signature_hex,
          ),
        ).toBe(x.valid);
      }
    } finally {
      vi.unstubAllGlobals();
    }
  });

  test("low-order public keys and noncanonical scalars are rejected", async () => {
    const row = vectors.signatures.cases.find((x) => x.domain === "receipt")!;
    const payload = parseCanonical(row.canonical_payload, true);
    const identity = "01" + "00".repeat(31);
    const oversizedScalar = row.signature_hex.slice(0, 64) + "ff".repeat(32);
    expect(
      await verifySignature("receipt", payload, identity, row.signature_hex),
    ).toBe(false);
    expect(
      await verifySignature(
        "receipt",
        payload,
        vectors.signatures.test_public_key_hex,
        oversizedScalar,
      ),
    ).toBe(false);
  });

  test("eight wire records and owner commitment", () => {
    for (const x of vectors.protocol.records) {
      const value = parseCanonical(x.canonical, true);
      expect(canonicalString(value)).toBe(x.canonical);
      if (x.hash_kind === "merkle_leaf") {
        expect(bytesToHex(leafHash(value))).toBe(x.hash);
      } else if (x.hash_kind === "sha256") {
        expect(x.name === "rules" ? rulesHash(value) : resultHash(value)).toBe(
          x.hash,
        );
      }
    }
    expect(
      bytesToHex(
        ownerCommitment(hexToBytes(vectors.protocol.owner.test_secret_hex)),
      ),
    ).toBe(vectors.protocol.owner.commitment);
  });
});

describe("worked allocation vectors", () => {
  for (const row of [...allocation.cases, ...auditAllocation.cases]) {
    test(row.name, () => {
      const outcomes = allocate(
        row.rules,
        row.entries as Leaf[],
        row.decisions as Decision[],
        hexToBytes(row.randomness),
      );
      expect(outcomes).toEqual(row.outcomes);
      expect(resultHash(outcomes)).toBe(row.result_hash);
    });
  }
});

test("Quicknet chain and real relay round match both Go fixtures", () => {
  expect(info).toMatchObject({
    hash: quicknet.chainHash,
    public_key: quicknet.publicKey,
    schemeID: quicknet.scheme,
    genesis_time: quicknet.genesis,
    period: quicknet.period,
  });
  const ref = { chain_hash: quicknet.chainHash, round: beacon.round };
  const proof = { chain_hash: quicknet.chainHash, ...beacon };
  expect(bytesToHex(verifyRound(ref, proof))).toBe(beacon.randomness);
  expect(roundAtOrAfter(1722803364)).toBe(beacon.round);
  expect(roundAtOrAfter(1722803365)).toBe(beacon.round + 1);
  expect(roundAtOrAfter(Number.MAX_SAFE_INTEGER)).toBeUndefined();
  expect(() => verifyRound(ref, { ...proof, round: proof.round + 1 })).toThrow(
    "round_reference",
  );
  expect(() =>
    verifyRound(
      { ...ref, round: ref.round + 1 },
      { ...proof, round: proof.round + 1 },
    ),
  ).toThrow("round_signature");
  expect(() =>
    verifyRound(ref, { ...proof, randomness: "00".repeat(32) }),
  ).toThrow("round_randomness");
  expect(() =>
    verifyRound(ref, { ...proof, chain_hash: "00".repeat(32) }),
  ).toThrow("round_chain");
});

test("falls back only when native Ed25519 is unavailable", async () => {
  const row = vectors.signatures.cases.find((x) => x.domain === "receipt")!;
  const payload = parseCanonical(row.canonical_payload, true);
  const actual = () =>
    verifySignature(
      "receipt",
      payload,
      vectors.signatures.test_public_key_hex,
      row.signature_hex,
    );
  vi.stubGlobal("crypto", {
    subtle: {
      importKey: () =>
        Promise.reject(new DOMException("unsupported", "NotSupportedError")),
    },
  });
  try {
    expect(await actual()).toBe(true);
    vi.stubGlobal("crypto", {
      subtle: {
        importKey: () => Promise.resolve({}),
        verify: () => Promise.resolve(false),
      },
    });
    expect(await actual()).toBe(false);
  } finally {
    vi.unstubAllGlobals();
  }
});
