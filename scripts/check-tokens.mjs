// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Vassel Goleyu

import { readdirSync, readFileSync } from "node:fs";

const src = new URL("../web/src/", import.meta.url);
const tokens = readFileSync(new URL("styles/tokens.css", src), "utf8");
const allowed = new Set(
  [...tokens.matchAll(/(--[\w-]+)\s*:/g)].map(([, key]) => key),
);
const rawColor =
  /#(?:[\da-f]{3,8})\b|\b(?:rgb|rgba|hsl|hsla|hwb|lab|lch|oklab|oklch|color|color-mix|\w+-gradient)\s*\(/i;
const colorProperty =
  /^(?:color|background(?:-color)?|border(?:-\w+)?-color|fill|stroke)$/;
const colorKeyword = /^(?:inherit|transparent|currentcolor|none)$/i;
const strokeShorthand =
  /^(?:border(?:-(?:top|bottom|left|right))?|outline|(?:box|text)-shadow)$/;
const strokeWord =
  /^(?:solid|dashed|dotted|double|groove|ridge|inset|outset|hidden|thin|medium|thick|-?(?:\d*\.)?\d+(?:px|em|rem)?)$/i;

function report(name, detail) {
  console.error(`${name}: ${detail}`);
  process.exitCode = 1;
}

for (const name of readdirSync(src, { recursive: true })) {
  if (name.endsWith(".css") && name !== "styles/tokens.css") {
    const text = readFileSync(new URL(name, src), "utf8").replace(
      /\/\*[\s\S]*?\*\//g,
      "",
    );
    if (/@import|url\(/i.test(text)) {
      report(name, "import resources without a CSS URL.");
    }
    for (const [, property, value] of text.matchAll(
      /([\w-]+)\s*:\s*([^;{}]+)[;}]/g,
    )) {
      const refs = [...value.matchAll(/var\((--[\w-]+)/g)].map(
        ([, ref]) => ref,
      );
      const raw = value.replace(/var\(--[\w-]+\)/g, "").trim();
      if (
        property.startsWith("--") ||
        refs.some((ref) => !allowed.has(ref)) ||
        rawColor.test(value) ||
        (property.includes("radius") && raw !== "") ||
        (colorProperty.test(property) && raw && !colorKeyword.test(raw)) ||
        (strokeShorthand.test(property) &&
          raw
            .split(/[\s,]+/)
            .some(
              (word) =>
                word && !strokeWord.test(word) && !colorKeyword.test(word),
            ))
      ) {
        report(
          name,
          `unapproved design value for ${property}: ${value.trim()}`,
        );
      }
    }
  }
  if (/\.[jt]sx?$/.test(name) && !name.includes(".test.")) {
    const text = readFileSync(new URL(name, src), "utf8");
    if (/\bstyle\s*=\s*\{|borderRadius\s*:/.test(text)) {
      report(name, "put visual styles in the token-based stylesheets.");
    }
    for (const [, value] of text.matchAll(
      /\b(?:fill|stroke)=["']([^"']+)["']/g,
    )) {
      if (!colorKeyword.test(value)) {
        report(name, `use a token or current color in SVG: ${value}`);
      }
    }
  }
}
if (!process.exitCode) {
  console.log("Token scan passed.");
}
