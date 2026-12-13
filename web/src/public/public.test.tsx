// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Vassel Goleyu

import { renderToStaticMarkup } from "react-dom/server";
import { describe, expect, test } from "vitest";
import type { Summary } from "../console/api";
import { messages as m } from "../i18n";
import { bytesToHex, hexToBytes } from "../verify/crypto";
import {
  signFixture,
  testBundle,
  testReceipt,
} from "../verify/fixtures.test-helper";
import { leafHash, merkleRoot, verifyInclusion } from "../verify/merkle";
import { verifyReceipt, type ReceiptResult } from "../verify/receipt";
import { PublicAPI } from "./api";
import { publicRoute } from "./app";
import { ReceiptReport, receiptFragment } from "./proof";
import { integerInput } from "./registration";
import { verdict } from "./verification";

function fixture() {
  const bundle = testBundle();
  const file = testReceipt(bundle.entries[0]);
  const summary: Summary = {
    id: bundle.sel,
    name: "Uji",
    slug: "uji",
    time_zone: "Asia/Jakarta",
    status: "executed",
    public_key: bundle.rules.payload.public_key,
    rules: bundle.rules,
  };
  return { bundle, file, summary };
}
function render(report: ReceiptResult, summary: Summary) {
  const host = document.createElement("div");
  host.innerHTML = renderToStaticMarkup(
    <ReceiptReport report={report} summary={summary} />,
  );
  return host;
}
test("real path routes are independent of private fragments", () => {
  expect(publicRoute("/s/seleksi-1/proof")).toEqual({
    slug: "seleksi-1",
    view: "proof",
  });
  expect(publicRoute("/verify")).toEqual({ audit: true });
  expect(publicRoute("/s/seleksi-1/unlisted")).toBeUndefined();
  const raw = '{"v":1}';
  expect(receiptFragment("#receipt=" + encodeURIComponent(raw))).toBe(raw);
  expect(
    new TextDecoder().decode(
      receiptFragment("#receipt=eyJ2IjoxfQ") as Uint8Array,
    ),
  ).toBe(raw);
  expect(receiptFragment("#main-content")).toBeUndefined();
});

test("scaled input uses exact integer arithmetic and rejects an unrepresentable value", () => {
  expect(integerInput("85,50", 100)).toBe(8550);
  expect(integerInput("-0.5", 2)).toBe(-1);
  expect(integerInput("0,1", 3)).toBeNaN();
  expect(integerInput("9007199254740992", 1)).toBeNaN();
});

describe("applicant verdict", () => {
  test("green requires every check and pending retains proven steps", async () => {
    const { bundle, file, summary } = fixture();
    const good = await verifyReceipt(file, bundle, {
      evidence: { rules: bundle.rules },
    });
    expect(
      render(good, summary).querySelector(".verdict-good")?.textContent,
    ).toContain(m.provenVerdict);
    const waiting = await verifyReceipt(file, undefined, {
      evidence: { rules: bundle.rules },
    });
    const html = render(waiting, summary);
    expect(html.querySelector(".verdict-good")).toBeNull();
    expect(html.textContent).toContain(m.receiptPass);
    expect(html.textContent).toContain(m.pendingVerdict);
    expect(
      verdict({
        ...good,
        outcome: { status: "unavailable", code: "result_unavailable" },
      }),
    ).toBe("unavailable");
    expect(
      verdict({
        ...good,
        inclusion: { status: "fail", code: "inclusion_proof", path: "/proof" },
      }),
    ).toBe("fail");
    expect(good.details?.proof).toBeDefined();
    const proof = good.details!.proof!;
    expect(
      verifyInclusion(
        leafHash(file.leaf),
        proof.index,
        proof.count,
        proof.path.map(hexToBytes),
        hexToBytes(good.details!.entryRoot!),
      ),
    ).toBe(true);
  });

  test.each([
    ["signature", m.badReceiptSignature],
    ["leaf", m.badReceiptLeaf],
    ["secret", m.badReceiptOwner],
  ] as const)("reports an altered %s precisely", async (field, message) => {
    const { bundle, file, summary } = fixture();
    if (field === "signature") {
      file.receipt.signature = "00".repeat(64);
    }
    if (field === "leaf") {
      file.leaf.attrs.score = 11;
    }
    if (field === "secret") {
      file.secret = "00".repeat(32);
    }
    const report = await verifyReceipt(file, bundle, {
      evidence: { rules: bundle.rules },
    });
    const html = render(report, summary);
    expect(html.querySelector(".verdict-bad")?.textContent).toContain(
      m.failedVerdict,
    );
    expect(html.textContent).toContain(message);
  });
  test("a deleted row corrupts the bundle without establishing an omission", async () => {
    const { bundle, file, summary } = fixture();
    bundle.entries.splice(0, 1);
    const result = await verifyReceipt(file, bundle, {
      evidence: { rules: bundle.rules },
    });
    const html = render(result, summary);
    expect(html.textContent).toContain(m.badEntries);
    expect(html.textContent).not.toContain(m.missingEntry);
    expect(result.receipt.status).toBe("pass");
    expect(result.evidence?.commitment).toBeUndefined();
  });
  test("signed list with the receipt omitted supports a redacted auditor summary", async () => {
    const { bundle, file, summary } = fixture();
    bundle.entries = bundle.entries
      .slice(1)
      .map((leaf, i) => ({ ...leaf, seq: i + 1 }));
    const first = bundle.entries[0];
    bundle.commitments.entries = signFixture("commit", {
      ...bundle.commitments.entries.payload,
      count: bundle.entries.length,
      root: bytesToHex(merkleRoot(bundle.entries.map(leafHash))),
    });
    const report = await verifyReceipt(file, bundle, {
      evidence: { rules: bundle.rules },
    });
    expect(report.inclusion).toMatchObject({
      status: "fail",
      code: "receipt_omitted",
    });
    expect(report.evidence?.conflictingEntry?.leaf).toEqual(first);
    const html = render(report, summary);
    expect(html.textContent).toContain(m.missingEntry);
    const share = html.querySelector("textarea")?.value ?? "";
    expect(share).toContain(file.receipt.signature);
    expect(share).toContain("conflicting_entry");
    expect(share).not.toContain(file.secret);
  });
  test("a malformed public bundle cannot invalidate a separately authenticated receipt", async () => {
    const { bundle, file, summary } = fixture();
    const result = await verifyReceipt(file, "{", {
      evidence: { rules: bundle.rules },
    });
    expect(result.receipt.status).toBe("pass");
    expect(result.inclusion).toMatchObject({
      status: "fail",
      code: "invalid_json",
    });
    expect(render(result, summary).textContent).toContain(m.malformedBundle);
  });
});

test("registration network serializer never includes a local secret", async () => {
  const { file } = fixture();
  const requests: RequestInit[] = [];
  const client = new PublicAPI(async (_url, options) => {
    requests.push(options!);
    return Response.json({ leaf: file.leaf, receipt: file.receipt });
  });
  await client.register(
    "uji",
    {
      track: "a",
      attrs: file.leaf.attrs,
      owner: file.leaf.owner,
      full_name: "Contoh",
      contact: "contoh@example.invalid",
      unique_id: "uji",
      ...{ secret: file.secret },
    },
    "idempotent",
  );
  expect(JSON.stringify(requests)).not.toContain(file.secret);
  expect(requests[0]).toMatchObject({
    credentials: "omit",
    referrerPolicy: "no-referrer",
    headers: { "Idempotency-Key": "idempotent" },
  });
});
