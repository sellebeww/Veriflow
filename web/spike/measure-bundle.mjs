// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Vassel Goleyu

import { gzipSync } from "node:zlib";
import { fileURLToPath } from "node:url";
import { build } from "vite";

const baseline = "virtual:veriflow-spike-baseline";
const verifier = fileURLToPath(new URL("./quicknet.ts", import.meta.url));

async function measure(input) {
  const { output } = await build({
    configFile: false,
    logLevel: "warn",
    plugins: [
      {
        name: "veriflow-spike-baseline",
        resolveId(id) {
          return id === baseline ? "\0" + id : undefined;
        },
        load(id) {
          return id === "\0" + baseline
            ? "export const quicknet = {}; export function verifyQuicknet() {} export function roundAt() {} export function roundTime() {}"
            : undefined;
        },
      },
    ],
    build: {
      write: false,
      target: "es2022",
      minify: true,
      rolldownOptions: { input, preserveEntrySignatures: "strict" },
    },
  });
  const chunks = output.filter((file) => file.type === "chunk");
  return {
    raw: chunks.reduce(
      (total, chunk) => total + Buffer.byteLength(chunk.code),
      0,
    ),
    gzip: chunks.reduce(
      (total, chunk) => total + gzipSync(chunk.code).length,
      0,
    ),
  };
}

const empty = await measure(baseline);
const full = await measure(verifier);
console.log(
  JSON.stringify({
    baseline: empty,
    quicknet: full,
    additional: { raw: full.raw - empty.raw, gzip: full.gzip - empty.gzip },
  }),
);
