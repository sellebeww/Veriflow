// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Vassel Goleyu

import { readFile } from "node:fs/promises";
import { expect, test } from "vitest";
import { verifyBundle } from "./bundle";

const fixture = process.env.VERIFLOW_SERVER_BUNDLE;

test.skipIf(!fixture)(
  "verifies the completed PostgreSQL HTTP bundle",
  async () => {
    const raw = await readFile(fixture!, "utf8");
    const result = await verifyBundle(raw);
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
);
