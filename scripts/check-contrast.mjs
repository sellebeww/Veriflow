// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Vassel Goleyu

import { readFileSync } from "node:fs";

const css = readFileSync(
  new URL("../web/src/styles/tokens.css", import.meta.url),
  "utf8",
);
const colors = new Map(
  [...css.matchAll(/--color-([a-z]+): #([0-9a-f]{6});/gi)].map(
    ([, name, hex]) => [name, hex],
  ),
);

function luminance(name) {
  const hex = colors.get(name);
  if (!hex) {
    throw new Error(`Missing color token ${name}`);
  }
  const [r, g, b] = hex.match(/../g).map((byte) => {
    const channel = Number.parseInt(byte, 16) / 255;
    return channel <= 0.04045
      ? channel / 12.92
      : ((channel + 0.055) / 1.055) ** 2.4;
  });
  return 0.2126 * r + 0.7152 * g + 0.0722 * b;
}

for (const background of ["background", "surface"]) {
  for (const foreground of [
    "text",
    "muted",
    "accent",
    "proven",
    "failed",
    "pending",
  ]) {
    const a = luminance(background);
    const b = luminance(foreground);
    const ratio = (Math.max(a, b) + 0.05) / (Math.min(a, b) + 0.05);
    console.log(`${foreground} on ${background}: ${ratio.toFixed(2)}:1`);
    if (ratio < 4.5) {
      process.exitCode = 1;
    }
  }
}
