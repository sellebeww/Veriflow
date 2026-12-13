// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Vassel Goleyu

// @vitest-environment node

import { execFileSync } from "node:child_process";
import { resolve } from "node:path";
import { expect, test } from "vitest";
import { allocate } from "./allocate";
import { hexToBytes, resultHash } from "./crypto";
import type { Decision, Leaf, Outcome, Rules } from "./model";

test("matches the Go verifier on 1000 seeded selections and every outcome", () => {
  const seed = 101215;
  const count = 1_000;
  const bytes = execFileSync(
    "go",
    ["run", "./cmd/gendiff", "-seed", String(seed), "-count", String(count)],
    {
      cwd: resolve(import.meta.dirname, "../../.."),
      maxBuffer: 64 * 1024 * 1024,
      timeout: 60_000,
    },
  );
  const data = JSON.parse(bytes.toString("utf8")) as {
    seed: number;
    cases: {
      rules: Rules;
      entries: Leaf[];
      decisions: Decision[];
      randomness: string;
      outcomes: Outcome[];
      result_hash: string;
    }[];
  };
  expect(data.seed).toBe(seed);
  expect(data.cases).toHaveLength(count);
  let entries = 0;
  let ties = 0;
  let disqualified = 0;
  let usedOverflow = 0;
  for (const [index, selection] of data.cases.entries()) {
    const outcomes = allocate(
      selection.rules,
      selection.entries,
      selection.decisions,
      hexToBytes(selection.randomness),
    );
    expect(outcomes, `selection ${index}`).toEqual(selection.outcomes);
    expect(resultHash(outcomes), `selection ${index} result hash`).toBe(
      selection.result_hash,
    );
    entries += outcomes.length;
    ties += outcomes.filter(({ tie_used }) => tie_used).length;
    disqualified += outcomes.filter(
      ({ status }) => status === "disqualified",
    ).length;
    usedOverflow += selection.rules.tracks.filter(
      (track) =>
        outcomes.filter(
          (outcome) =>
            outcome.track === track.id && outcome.status === "accepted",
        ).length > track.quota,
    ).length;
  }
  expect(entries).toBeGreaterThan(0);
  expect(ties).toBeGreaterThan(0);
  expect(disqualified).toBeGreaterThan(0);
  expect(usedOverflow).toBeGreaterThan(0);
  console.info(
    `Go differential seed ${seed}: ${count} selections, ${entries} entries, ${ties} tied, ${disqualified} disqualified, ${usedOverflow} recipient tracks used overflow`,
  );
}, 80_000);
