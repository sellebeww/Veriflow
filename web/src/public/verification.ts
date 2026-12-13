// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Vassel Goleyu

import { messages as m } from "../i18n";
import {
  createVerificationWorker,
  type Request,
  type Response,
} from "../verify/client";
import type { Progress } from "../verify/bundle";
import type { Check, ReceiptResult } from "../verify/receipt";

export type RunVerification = (
  request: Request,
  progress: (progress: Progress) => void,
  signal: AbortSignal,
) => Promise<Response>;

export const workerVerification: RunVerification = (
  request,
  progress,
  signal,
) =>
  new Promise((resolve, reject) => {
    const worker = createVerificationWorker();
    const stop = () => {
      worker.terminate();
      signal.removeEventListener("abort", cancel);
    };
    const cancel = () => {
      stop();
      reject(new DOMException("Cancelled", "AbortError"));
    };
    if (signal.aborted) {
      cancel();
      return;
    }
    signal.addEventListener("abort", cancel, { once: true });
    worker.addEventListener("message", ({ data }: MessageEvent<Response>) => {
      if (data.id !== request.id) {
        return;
      }
      if (data.type === "progress") {
        progress(data.progress);
        return;
      }
      stop();
      resolve(data);
    });
    worker.addEventListener(
      "error",
      () => {
        stop();
        reject(new Error("Verification worker unavailable"));
      },
      { once: true },
    );
    worker.addEventListener(
      "messageerror",
      () => {
        stop();
        reject(new Error("Invalid verification response"));
      },
      { once: true },
    );
    const transfer: Transferable[] = [];
    for (const item of request.type === "verify_receipt"
      ? [request.receipt, request.bundle]
      : [request.bundle]) {
      if (item instanceof Uint8Array && item.buffer instanceof ArrayBuffer) {
        transfer.push(item.buffer);
      }
    }
    try {
      worker.postMessage(request, transfer);
    } catch (e) {
      stop();
      reject(e);
    }
  });

export function verdict(
  report: ReceiptResult,
): "pass" | "fail" | "unavailable" {
  const checks = [report.receipt, report.inclusion, report.outcome];
  if (checks.some((c) => c.status === "fail")) {
    return "fail";
  }
  if (report.status === "pass" && checks.every((c) => c.status === "pass")) {
    return "pass";
  }
  return "unavailable";
}

export function finding(code: string, path = ""): string {
  switch (code) {
    case "receipt_signature":
      return m.badReceiptSignature;
    case "receipt_leaf":
      return m.badReceiptLeaf;
    case "receipt_owner":
      return m.badReceiptOwner;
    case "receipt_schema":
      return path.endsWith("/secret") ? m.badReceiptOwner : m.invalidReceipt;
    case "selection_mismatch":
      return m.wrongSelection;
    case "untrusted_rules":
    case "rules_invalid":
    case "rules_signature":
      return m.wrongRules;
    case "inclusion_proof":
      return m.badInclusion;
    case "receipt_omitted":
      return m.missingEntry;
    case "receipt_unverified":
      return m.waitingReceipt;
    case "inclusion_unavailable":
    case "inclusion_unverified":
      return m.waitingProof;
    case "result_unavailable":
      return m.waitingResult;
    case "rules_unavailable":
      return m.wrongRules;
    case "invalid_json":
      return path === "/receipt_file" ? m.invalidReceipt : m.malformedBundle;
    case "bundle_schema":
      return m.malformedBundle;
  }
  if (code.startsWith("entries_")) {
    return m.badEntries;
  }
  if (code.startsWith("decisions_")) {
    return m.badDecisions;
  }
  if (code.startsWith("round")) {
    return m.badRound;
  }
  return m.badResult;
}

export function checkText(check: Check, success: string) {
  return check.status === "pass"
    ? success
    : finding(check.code, "path" in check ? check.path : undefined);
}
