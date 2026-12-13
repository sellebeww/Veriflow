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

const light = ["background", "surface"];
const ink = ["text", "muted", "accent", "proven", "failed", "pending"];
for (const [i, first] of [...colors.keys()].entries()) {
  for (const second of [...colors.keys()].slice(i + 1)) {
    const a = luminance(first),
      b = luminance(second);
    const ratio = (Math.max(a, b) + 0.05) / (Math.min(a, b) + 0.05);
    const roles = [first, second];
    const textPair =
      roles.some((t) => light.includes(t)) &&
      roles.some((t) => ink.includes(t));
    const rule = textPair ? 4.5 : 0;
    console.log(
      `${first} / ${second}: ${ratio.toFixed(2)}:1 ${rule ? "(AA text)" : "(not paired as text)"}`,
    );
    if (rule && ratio < rule) process.exitCode = 1;
  }
}
