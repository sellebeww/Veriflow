// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Vassel Goleyu

export type { Request, Response } from "./worker-protocol";

export function createVerificationWorker(): Worker {
  return new Worker(new URL("./worker.ts", import.meta.url), {
    type: "module",
  });
}
