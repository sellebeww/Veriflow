// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Vassel Goleyu

import { fileURLToPath } from "node:url";
import { gzipSync } from "node:zlib";
import { build } from "vite";

const entry = fileURLToPath(
  new URL("../src/verify/client.ts", import.meta.url),
);
const output = await build({
  configFile: false,
  logLevel: "warn",
  build: {
    target: "es2022",
    minify: true,
    write: false,
    lib: { entry, formats: ["es"], fileName: "verify-client" },
  },
});

const files = (Array.isArray(output) ? output : [output])
  .flatMap((result) => result.output)
  .filter(({ fileName }) => /\.(?:m?js)$/.test(fileName))
  .map((file) => {
    const content = file.type === "chunk" ? file.code : file.source;
    return { fileName: file.fileName, bytes: Buffer.from(content) };
  });
if (!files.some(({ fileName }) => fileName.includes("worker-"))) {
  throw new Error("The Vite build did not emit a verifier Worker");
}
let bytes = 0;
let gzip = 0;
for (const file of files) {
  const compressed = gzipSync(file.bytes).length;
  bytes += file.bytes.length;
  gzip += compressed;
  console.log(
    `${file.fileName} ${file.bytes.length} bytes, ${compressed} gzip bytes`,
  );
}
console.log(`total ${bytes} bytes, ${gzip} gzip bytes`);
