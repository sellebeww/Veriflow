// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Vassel Goleyu

import { readFileSync } from "node:fs";
const html = readFileSync(
  new URL("../web/dist/index.html", import.meta.url),
  "utf8",
);
for (const [, attribute, url] of html.matchAll(
  /\b(src|href|srcset)\s*=\s*["']([^"']+)["']/gi,
)) {
  if (attribute.toLowerCase() === "srcset" || /^(?:[\w+.-]+:|\/\/)/.test(url)) {
    console.error(`External HTML resource: ${url}`);
    process.exitCode = 1;
  }
}
if (!process.exitCode) {
  console.log("Built HTML uses local resources.");
}
