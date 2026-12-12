// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Vassel Goleyu

import { execFileSync } from "node:child_process";
import { lstatSync, readFileSync } from "node:fs";

const files = new Set(
  execFileSync(
    "git",
    ["ls-files", "--cached", "--others", "--exclude-standard", "-z"],
    {
      encoding: "utf8",
    },
  )
    .split("\0")
    .filter(Boolean),
);
const forbidden = String.fromCodePoint(0x2014);

for (const file of files) {
  if (!lstatSync(file, { throwIfNoEntry: false })?.isFile()) {
    continue;
  }
  readFileSync(file, "utf8")
    .split("\n")
    .forEach((line, index) => {
      if (line.includes(forbidden)) {
        console.error(`${file}:${index + 1}: U+2014`);
        process.exitCode = 1;
      }
    });
}
if (!process.exitCode) {
  console.log("U+2014 scan passed.");
}
