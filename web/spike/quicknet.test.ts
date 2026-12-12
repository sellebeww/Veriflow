// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Vassel Goleyu

import fc from "fast-check";
import { expect, test } from "vitest";
import info from "../../spec/vectors/drand/quicknet-info.json";
import beacon from "../../spec/vectors/drand/quicknet-round-10000000.json";
import { quicknet, roundAt, roundTime, verifyQuicknet } from "./quicknet";

test("verifies real Quicknet randomness in a browser-like environment", () => {
  expect(window.document).toBe(document);
  expect(info).toMatchObject({
    hash: quicknet.chainHash,
    public_key: quicknet.publicKey,
    schemeID: quicknet.scheme,
    genesis_time: quicknet.genesis,
    period: quicknet.period,
  });

  const randomness = verifyQuicknet(10_000_000, beacon);
  expect(randomness).toBe(beacon.randomness);
  console.info(`Quicknet round ${beacon.round}: ${randomness}`);
});

test("rejects an unexpected round, a valid signature on another round, and a bad digest", () => {
  expect(() => verifyQuicknet(beacon.round + 1, beacon)).toThrow(
    "Unexpected Quicknet round",
  );
  expect(() =>
    verifyQuicknet(beacon.round + 1, { ...beacon, round: beacon.round + 1 }),
  ).toThrow("Invalid Quicknet signature");
  expect(() =>
    verifyQuicknet(beacon.round, { ...beacon, randomness: "00".repeat(32) }),
  ).toThrow("Invalid Quicknet randomness");
});

test("converts the fixture round at exact and adjacent boundaries", () => {
  const unix = 1722803364;
  expect(roundTime(beacon.round)).toBe(unix);
  expect(roundAt(unix - 1)).toBe(beacon.round - 1);
  expect(roundAt(unix)).toBe(beacon.round);
  expect(roundAt(unix + 2)).toBe(beacon.round);
  expect(roundAt(unix + 3)).toBe(beacon.round + 1);
  expect(roundAt(quicknet.genesis - 1)).toBe(0);
  expect(roundTime(1)).toBe(quicknet.genesis);
});

test("preserves randomized round boundaries", () => {
  fc.assert(
    fc.property(fc.integer({ min: 1, max: 2 ** 32 }), (round) => {
      const start = roundTime(round);
      expect(roundAt(start)).toBe(round);
      expect(roundAt(start + 2)).toBe(round);
      expect(roundAt(start + 3)).toBe(round + 1);
    }),
    { seed: 1, numRuns: 100 },
  );
});
