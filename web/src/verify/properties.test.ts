// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Vassel Goleyu

import fc from "fast-check";
import { expect, test } from "vitest";
import { allocate } from "./allocate";
import { resultHash } from "./crypto";
import { testLeaf, testRules } from "./fixtures.test-helper";
import type { Decision, Leaf, Rules } from "./model";
import { validateEntry, validateRules } from "./rules";

const seed = 101214;
const numRuns = 800;
const zero = new Uint8Array(32);
const inputs = fc
  .record({
    quotas: fc.tuple(fc.nat(10), fc.nat(10)),
    forward: fc.boolean(),
    people: fc.array(
      fc.tuple(
        fc.boolean(),
        fc.integer({ min: -10, max: 10 }),
        fc.boolean(),
        fc.nat(2),
      ),
      { maxLength: 40 },
    ),
    randomness: fc.uint8Array({ minLength: 32, maxLength: 32 }),
  })
  .map(({ quotas, forward, people, randomness }) => {
    const r = testRules(...quotas);
    r.overflow = forward ? { a: "b" } : {};
    const entries: Leaf[] = [];
    const decisions: Decision[] = [];
    const disqualified = new Set<string>();
    for (const [i, [trackB, score, ready, decision]] of people.entries()) {
      const entry = testLeaf(i + 1, trackB ? "b" : "a", score, ready);
      entries.push(entry);
      if (decision !== 0) {
        decisions.push({
          v: 1,
          sel: r.sel,
          seq: decisions.length + 1,
          ticket: entry.ticket,
          decision: "disqualify",
          at: r.closes_at,
          reason: "syarat",
        });
        if (decision === 2) {
          decisions.push({
            ...decisions.at(-1)!,
            seq: decisions.length + 1,
            decision: "reinstate",
          });
        } else {
          disqualified.add(entry.ticket);
        }
      }
    }
    return { r, entries, decisions, disqualified, randomness };
  });

test("allocation: independent of input order", () =>
  fc.assert(
    fc.property(inputs, (s) => {
      expect(
        allocate(
          {
            ...s.r,
            tracks: [...s.r.tracks].reverse(),
            attributes: [...s.r.attributes].reverse(),
          },
          [...s.entries].reverse(),
          [...s.decisions].reverse(),
          s.randomness,
        ),
      ).toEqual(allocate(s.r, s.entries, s.decisions, s.randomness));
    }),
    { seed, numRuns },
  ));

test("allocation: deterministic outcomes and hashes", () =>
  fc.assert(
    fc.property(inputs, (s) => {
      const one = allocate(s.r, s.entries, s.decisions, s.randomness);
      const two = allocate(
        structuredClone(s.r),
        s.entries,
        s.decisions,
        s.randomness,
      );
      expect(two).toEqual(one);
      expect(resultHash(two)).toBe(resultHash(one));
    }),
    { seed, numRuns },
  ));

test("allocation: exactly one status for every ticket", () =>
  fc.assert(
    fc.property(inputs, (s) => {
      const outcomes = allocate(s.r, s.entries, s.decisions, s.randomness);
      expect(outcomes.map(({ ticket }) => ticket)).toEqual(
        s.entries.map(({ ticket }) => ticket),
      );
      for (const [i, row] of outcomes.entries()) {
        if (s.disqualified.has(row.ticket)) {
          expect(row).toMatchObject({
            status: "disqualified",
            reason: "syarat",
            tie_used: false,
          });
        } else if (!s.entries[i].attrs.ready) {
          expect(row).toMatchObject({
            status: "ineligible",
            failed_predicate: 0,
            tie_used: false,
          });
        } else {
          expect(["accepted", "waitlist"]).toContain(row.status);
        }
      }
    }),
    { seed, numRuns },
  ));

type SelectionInput = typeof inputs extends fc.Arbitrary<infer T> ? T : never;

function capacity(s: SelectionInput) {
  const [a, b] = s.r.tracks.map(({ quota }) => quota);
  const eligible = (track: string) =>
    s.entries.filter(
      (entry) =>
        entry.track === track &&
        entry.attrs.ready &&
        !s.disqualified.has(entry.ticket),
    ).length;
  const expectedA = Math.min(a, eligible("a"));
  const spareA = a - expectedA;
  const sends = s.r.overflow.a === "b";
  const effectiveB = b + (sends ? spareA : 0);
  const expectedB = Math.min(effectiveB, eligible("b"));
  const unused = effectiveB - expectedB + (sends ? 0 : spareA);
  const accepted = allocate(s.r, s.entries, s.decisions, s.randomness).filter(
    ({ status }) => status === "accepted",
  );
  return { total: a + b, unused, accepted, expectedA, expectedB };
}

test("allocation: respected effective track capacity", () =>
  fc.assert(
    fc.property(inputs, (s) => {
      const { accepted, expectedA, expectedB } = capacity(s);
      expect(accepted.filter(({ track }) => track === "a")).toHaveLength(
        expectedA,
      );
      expect(accepted.filter(({ track }) => track === "b")).toHaveLength(
        expectedB,
      );
    }),
    { seed, numRuns },
  ));

test("allocation: seats conserved through overflow", () =>
  fc.assert(
    fc.property(inputs, (s) => {
      const { total, unused, accepted } = capacity(s);
      expect(accepted.length + unused).toBe(total);
    }),
    { seed, numRuns },
  ));

const cutoffs = fc.integer({ min: 2, max: 45 }).chain((count) =>
  fc
    .tuple(
      fc.integer({ min: 1, max: count }),
      fc.integer({ min: 1, max: count - 1 }),
    )
    .map(([quota, lower]) => ({
      r: testRules(quota, 0),
      quota,
      lower,
      entries: Array.from({ length: count }, (_, i) =>
        testLeaf(i + 1, "a", 2 * (count - i)),
      ),
    })),
);

test("allocation: removing a lower-ranked candidate preserves higher statuses", () =>
  fc.assert(
    fc.property(cutoffs, ({ r, entries, lower }) => {
      const before = allocate(r, entries, [], zero);
      const subset = entries.filter((_, i) => i !== lower);
      const after = allocate(r, subset, [], zero);
      expect(after.slice(0, lower)).toEqual(before.slice(0, lower));
    }),
    { seed, numRuns },
  ));

test("allocation: adding below the cutoff preserves higher statuses", () =>
  fc.assert(
    fc.property(cutoffs, ({ r, entries, quota }) => {
      const before = allocate(r, entries, [], zero);
      const justBelow = (entries[quota - 1].attrs.score as number) - 1;
      const added = testLeaf(entries.length + 1, "a", justBelow);
      const after = allocate(r, [...entries, added], [], zero);
      expect(after.slice(0, quota)).toEqual(before.slice(0, quota));
      expect(after.at(-1)).toMatchObject({
        status: "waitlist",
        rank: quota + 1,
      });
    }),
    { seed, numRuns },
  ));

const invalid: [string, (r: Rules) => void][] = [
  [
    "/rules/tracks/1/id",
    (r) => {
      r.tracks[1].id = "a";
    },
  ],
  [
    "/rules/order/1",
    (r) => {
      r.order[1] = "a";
    },
  ],
  [
    "/rules/overflow/b",
    (r) => {
      r.overflow.b = "a";
    },
  ],
  [
    "/rules/attributes/1/key",
    (r) => {
      r.attributes[1].key = "score";
    },
  ],
  [
    "/rules/ranking/a/0/attr",
    (r) => {
      r.ranking.a[0].attr = "ready";
    },
  ],
  [
    "/rules/eligibility/a/0/attr",
    (r) => {
      r.eligibility.a[0].attr = "unknown";
    },
  ],
  [
    "/rules/eligibility/a/0/value",
    (r) => {
      r.eligibility.a[0] = { attr: "ready", op: "in", value: [] };
    },
  ],
  [
    "/rules/reasons/1",
    (r) => {
      r.reasons.push("syarat");
    },
  ],
  [
    "/rules/closes_at",
    (r) => {
      r.closes_at = r.opens_at;
    },
  ],
  [
    "/rules/randomness/round",
    (r) => {
      r.randomness.round++;
    },
  ],
];
for (const [path, mutate] of invalid) {
  test(`validator rejects ${path}`, () => {
    const r = testRules();
    mutate(r);
    expect(() => validateRules(r)).toThrow(path);
  });
}

test("validator and allocation cover JS integer and key edges", () => {
  const rules = testRules(Number.MAX_SAFE_INTEGER, 0);
  const lower = testLeaf(1, "a", -Number.MAX_SAFE_INTEGER);
  const upper = testLeaf(2, "a", Number.MAX_SAFE_INTEGER);
  expect(allocate(rules, [lower, upper], [], zero)).toMatchObject([
    { rank: 2 },
    { rank: 1 },
  ]);
  expect(() => validateEntry(rules, "missing", lower.attrs)).toThrow("/track");
  expect(() =>
    validateEntry(rules, "a", {
      ...upper.attrs,
      score: Number.MAX_SAFE_INTEGER + 1,
    }),
  ).toThrow("/attrs");
  expect(() =>
    validateEntry(rules, "a", { ...upper.attrs, score: 0.5 }),
  ).toThrow("/attrs/score");
  const special = testRules();
  special.order = ["a", "__proto__"];
  special.tracks[1].id = "__proto__";
  special.overflow = { a: "__proto__" };
  special.eligibility = Object.fromEntries([
    ["a", []],
    ["__proto__", []],
  ]);
  special.ranking = Object.fromEntries([
    ["a", []],
    ["__proto__", []],
  ]);
  expect(
    allocate(special, [testLeaf(1, "__proto__", 0)], [], zero),
  ).toMatchObject([{ status: "accepted" }]);
});
