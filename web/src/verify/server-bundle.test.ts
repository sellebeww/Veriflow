// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Vassel Goleyu

import { readFile, writeFile } from "node:fs/promises";
import { expect, test } from "vitest";
import { verifyBundle } from "./bundle";

const fixture = process.env.VERIFLOW_SERVER_BUNDLE;

test.skipIf(!fixture)(
  "verifies the completed PostgreSQL HTTP bundle",
  async () => {
    const raw = await readFile(fixture!, "utf8");
    const expected = process.env.VERIFLOW_SERVER_BUNDLE_ENTRIES;
    const begin = performance.now();
    const result = await verifyBundle(raw);
    if (expected) {
      const destination = process.env.VERIFLOW_SERVER_BUNDLE_METRICS;
      if (destination) {
        await writeFile(
          destination,
          JSON.stringify({
            verify_ms: Math.round(performance.now() - begin),
            peak_process_rss_kib: process.resourceUsage().maxRSS,
          }),
        );
      }
      expect(result).toMatchObject({ status: "pass" });
      if (result.status === "pass") {
        expect(result.outcomes).toHaveLength(Number(expected));
      }
      return;
    }
    expect(result).toMatchObject({ status: "pass", organizer: "unconfirmed" });
    if (result.status === "pass") {
      expect(result.outcomes.map((entry) => entry.status).sort()).toEqual([
        "accepted",
        "disqualified",
        "waitlist",
      ]);
      expect(result.outcomes.filter((entry) => entry.tie_used)).toHaveLength(2);
    }
  },
  30_000,
);
