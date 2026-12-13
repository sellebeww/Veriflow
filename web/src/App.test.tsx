// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Vassel Goleyu

import { act } from "react";
import { createRoot } from "react-dom/client";
import { afterEach, beforeEach, expect, test } from "vitest";
import { App } from "./App";
import { ConsoleAPI, type Selection } from "./console/api";
import { local, unix } from "./console/time";
import { messages as m } from "./i18n";
import {
  Badge,
  Banner,
  Button,
  Confirm,
  Hash,
  Input,
  Steps,
} from "./ui/components";
import { rulesHash } from "./verify/crypto";
import type { Rules } from "./verify/model";

let host: HTMLDivElement;
let root: ReturnType<typeof createRoot>;
beforeEach(() => {
  Object.assign(globalThis, { IS_REACT_ACT_ENVIRONMENT: true });
  location.hash = "/";
  sessionStorage.clear();
  host = document.createElement("div");
  document.body.append(host);
  root = createRoot(host);
});
afterEach(async () => {
  await act(async () => root.unmount());
  host.remove();
});

function control(label: string) {
  const node = [...host.querySelectorAll("label")].find(
    (n) => n.textContent === label,
  );
  const input = node?.control;
  if (!(input instanceof HTMLInputElement)) {
    throw new Error("Input not found: " + label);
  }
  return input;
}
async function enter(label: string, value: string) {
  const input = control(label);
  await act(async () => {
    Object.getOwnPropertyDescriptor(
      HTMLInputElement.prototype,
      "value",
    )!.set!.call(input, value);
    input.dispatchEvent(new Event("input", { bubbles: true }));
  });
}
function action(label: string) {
  const node = [...host.querySelectorAll("button, a")].find(
    (n) => n.textContent === label,
  );
  if (!(node instanceof HTMLElement)) {
    throw new Error("Action not found: " + label);
  }
  return node;
}
async function click(label: string) {
  await act(async () => {
    action(label).click();
    await new Promise((r) => setTimeout(r, 10));
  });
}
async function submit() {
  await act(async () => {
    host
      .querySelector("form")
      ?.dispatchEvent(new Event("submit", { bubbles: true, cancelable: true }));
    await new Promise((r) => setTimeout(r, 10));
  });
}

test("components expose field errors, status, steps, disabled actions and expanded hashes", async () => {
  await act(async () =>
    root.render(
      <>
        <Input label={m.quota} error={m.fieldInvalid} disabled />
        <Badge tone="good">{m.locked}</Badge>
        <Banner simulation>{m.simTitle}</Banner>
        <Steps items={[m.draft, m.locked]} current={1} />
        <Hash value={"a".repeat(64)} />
        <Button disabled>{m.lock}</Button>
      </>,
    ),
  );
  const input = control(m.quota);
  expect(input.disabled).toBe(true);
  expect(
    document.getElementById(input.getAttribute("aria-describedby")!)
      ?.textContent,
  ).toBe(m.fieldInvalid);
  expect(host.querySelector("li[aria-current=step]")?.textContent).toContain(
    m.locked,
  );
  expect(host.querySelector("svg[aria-hidden=true]")).not.toBeNull();
  expect(host.querySelector("code")?.textContent).toHaveLength(21);
  await click(m.expand);
  expect(host.querySelector("code")?.textContent).toHaveLength(64);
  expect(action(m.collapse).getAttribute("aria-expanded")).toBe("true");
});

test("confirmation is modal and restores the trigger on dismissal", async () => {
  const close = () => root.render(<Button>{m.lock}</Button>);
  await act(async () => close());
  action(m.lock).focus();
  await act(async () =>
    root.render(
      <>
        <Button>{m.lock}</Button>
        <Confirm
          title={m.lockTitle}
          confirm={m.lockConfirm}
          busy={false}
          close={close}
          run={() => undefined}
        >
          {m.lockBody}
        </Confirm>
      </>,
    ),
  );
  const dialog = host.querySelector("dialog")!;
  expect(dialog.open).toBe(true);
  expect(document.activeElement).toBe(action(m.cancel));
  expect(
    document.getElementById(dialog.getAttribute("aria-labelledby")!)
      ?.textContent,
  ).toBe(m.lockTitle);
  await click(m.cancel);
  expect(host.querySelector("dialog")).toBeNull();
  expect(document.activeElement).toBe(action(m.lock));
});

test("Jakarta and eastern time convert to explicit Unix seconds and reject normalized calendar dates", () => {
  const date = "2027-01-01T09:15:52";
  const jakarta = unix(date, "Asia/Jakarta");
  expect(local(jakarta, "Asia/Jakarta")).toBe(date);
  expect(unix(date, "Asia/Jayapura")).toBe(jakarta - 7200);
  expect(unix("2027-02-29T09:15", "UTC")).toBeNaN();
});

test("registers, signs in, creates a selection, corrects rules and confirms the exact hash", async () => {
  let selection: Selection = {
    id: "selection-ui",
    slug: "seleksi-ui",
    name: "Seleksi UI",
    time_zone: "Asia/Jakarta",
    status: "draft",
    public_key: "aa".repeat(32),
  };
  let saved: Rules | undefined,
    csrf = "";
  const transport = async (url: RequestInfo | URL, init?: RequestInit) => {
    const path = String(url),
      method = init?.method,
      body = init?.body ? JSON.parse(String(init.body)) : undefined;
    const headers = new Headers(init?.headers);
    const json = (data: unknown, status = 200) =>
      Response.json(data, { status });
    if (path.endsWith("/session")) {
      return json({ error: { code: "unauthenticated" } }, 401);
    }
    if (path.endsWith("/accounts")) {
      expect(headers.get("X-Veriflow-CSRF")).toBe("bootstrap");
      return new Response(null, { status: 202 });
    }
    if (path.endsWith("/login")) {
      csrf = "sample-token";
      return json({ csrf });
    }
    if (path.endsWith("/selections?after=")) {
      return json([]);
    }
    if (path.endsWith("/selections")) {
      expect(headers.get("X-Veriflow-CSRF")).toBe(csrf);
      selection = { ...selection, ...body };
      return json(selection, 201);
    }
    if (path.endsWith("/rules") && method === "PUT") {
      saved = body;
      return new Response(null, { status: 204 });
    }
    if (path.endsWith("/rules")) {
      return saved ? json(saved) : json({ error: { code: "not_found" } }, 404);
    }
    if (path.endsWith("/lock")) {
      expect(body.rules_hash).toBe(rulesHash(saved));
      selection = { ...selection, status: "locked" };
      return new Response(null, { status: 204 });
    }
    if (path.includes("/s/")) {
      return json({
        ...selection,
        rules: { payload: saved, signature: "00".repeat(64) },
      });
    }
    if (path.endsWith("/selection-ui")) {
      return json(selection);
    }
    throw new Error("Unexpected route " + path);
  };
  await act(async () =>
    root.render(<App client={new ConsoleAPI(transport, sessionStorage)} />),
  );
  await click(m.signUp);
  await enter(m.email, "fixture@example.invalid");
  await enter(m.password, "synthetic-passphrase");
  await submit();
  expect(host.textContent).toContain(m.signupDone);
  await enter(m.password, "synthetic-passphrase");
  await submit();
  expect(host.textContent).toContain(m.empty);
  await click(m.create);
  await enter(m.name, "Seleksi UI");
  await enter(m.slug, "seleksi-ui");
  await submit();
  expect(host.textContent).toContain(m.editor);
  await enter(m.quota, "-1");
  expect(control(m.quota).getAttribute("aria-invalid")).toBe("true");
  expect((action(m.lock) as HTMLButtonElement).disabled).toBe(true);
  await enter(m.quota, "3");
  await click(m.simulate);
  expect(host.querySelectorAll("tbody tr")).toHaveLength(24);
  await click(m.lock);
  expect(host.querySelector("dialog")?.open).toBe(true);
  await click(m.lockConfirm);
  expect(host.textContent).toContain(m.lockedNote);
  expect(host.textContent).toContain(m.external);
  expect(host.querySelector("input")).toBeNull();
});

test("verifying organizer finds a ticket and writes a reason for each decision", async () => {
  const selection: Selection = {
    id: "test-review",
    name: "Review Fixture",
    slug: "review-fixture",
    status: "verifying",
    public_key: "aa".repeat(32),
    time_zone: "Asia/Jakarta",
  };
  const ticket = "12".repeat(16);
  const sent: unknown[] = [];
  sessionStorage.setItem("veriflow-console-csrf", "fixture-csrf");
  location.hash = "/seleksi/" + selection.id;
  const transport = async (url: RequestInfo | URL, init?: RequestInit) => {
    const path = String(url);
    if (path.endsWith("/session")) {
      return Response.json({ organizer_id: "reviewer" });
    }
    if (path.includes("/s/")) {
      return Response.json({
        ...selection,
        rules: {
          payload: {
            tracks: [{ id: "umum", name: "Umum", quota: 1 }],
            reasons: ["syarat"],
            opens_at: 1770017000,
            closes_at: 1770017300,
            verification_closes_at: 1800017600,
            randomness: { round: 1234 },
          },
        },
      });
    }
    if (path.endsWith("/tickets/" + ticket)) {
      return Response.json({ leaf: { ticket, track: "umum" } });
    }
    if (path.endsWith("/decisions")) {
      const change = JSON.parse(String(init?.body));
      expect(new Headers(init?.headers).get("X-Veriflow-CSRF")).toBe(
        "fixture-csrf",
      );
      sent.push(change);
      return Response.json(change, { status: 201 });
    }
    return Response.json(selection);
  };
  await act(async () =>
    root.render(<App client={new ConsoleAPI(transport, sessionStorage)} />),
  );
  await enter(m.ticket, ticket);
  await submit();
  expect(host.textContent).toContain(m.noDecision);
  expect((action(m.disqualify) as HTMLButtonElement).disabled).toBe(true);
  const reason = [...host.querySelectorAll("label")].find(
    (label) => label.textContent === m.reason,
  )?.control as HTMLSelectElement;
  await act(async () => {
    reason.value = "syarat";
    reason.dispatchEvent(new Event("change", { bubbles: true }));
  });
  await click(m.disqualify);
  await click(m.reinstate);
  expect(sent).toEqual([
    { ticket, decision: "disqualify", reason: "syarat" },
    { ticket, decision: "reinstate", reason: "syarat" },
  ]);
  expect(host.textContent).toContain(m.reinstated);
});
