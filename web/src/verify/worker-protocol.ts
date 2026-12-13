// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Vassel Goleyu

import {
  verifyBundle,
  type BundleResult,
  type Progress,
  type Trust,
} from "./bundle";
import { isObject } from "./canonical";
import {
  verifyReceipt,
  type ReceiptEvidence,
  type ReceiptResult,
} from "./receipt";

export type Request =
  | { id: string; type: "verify_bundle"; bundle: unknown; trust?: Trust }
  | {
      id: string;
      type: "verify_receipt";
      receipt: unknown;
      bundle?: unknown;
      evidence?: ReceiptEvidence;
      trust?: Trust;
    };

export type Response =
  | { id: string; type: "progress"; progress: Progress }
  | { id: string; type: "bundle_result"; result: BundleResult }
  | { id: string; type: "receipt_result"; result: ReceiptResult }
  | { id: string; type: "error"; code: "invalid_request" | "internal_error" };

export async function handleVerificationRequest(
  message: unknown,
  send: (response: Response) => void,
) {
  if (!isObject(message) || typeof message.id !== "string") {
    send({ id: "", type: "error", code: "invalid_request" });
    return;
  }
  const { id } = message;
  if (message.type !== "verify_bundle" && message.type !== "verify_receipt") {
    send({ id, type: "error", code: "invalid_request" });
    return;
  }
  const request = message as Request;
  const options = {
    ...request.trust,
    onProgress: (progress: Progress) =>
      send({ id, type: "progress", progress }),
  };
  try {
    if (request.type === "verify_bundle") {
      const result = await verifyBundle(request.bundle, options);
      send({ id, type: "bundle_result", result });
    } else {
      const result = await verifyReceipt(request.receipt, request.bundle, {
        ...options,
        evidence: request.evidence,
      });
      send({ id, type: "receipt_result", result });
    }
  } catch {
    send({ id, type: "error", code: "internal_error" });
  }
}
