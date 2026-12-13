// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Vassel Goleyu

import { useEffect, useRef, useState, type FormEvent } from "react";
import { messages as m } from "../i18n";
import type { Summary } from "../console/api";
import { dateText } from "../console/time";
import { Button, Card, Flash, Hash, Input, Select } from "../ui/components";
import { bytesToHex, ownerCommitment, rulesHash } from "../verify/crypto";
import { canonicalString } from "../verify/canonical";
import { pointer, VerificationError } from "../verify/issues";
import type { Attribute, Attributes, ReceiptFile } from "../verify/model";
import { validateEntry } from "../verify/rules";
import {
  PublicAPI,
  PublicError,
  errorText,
  type RegistrationBody,
} from "./api";
import { Heading, scaledText, url } from "./presentation";
import type { RunVerification } from "./verification";

type Attempt = { body: RegistrationBody; secret: string; key: string };

export function integerInput(raw: string, scale: number): number {
  const match = /^([+-]?)(\d+)(?:[,.](\d+))?$/.exec(raw.trim());
  if (!match || raw.length > 64) {
    return NaN;
  }
  const [, sign, whole, fraction = ""] = match;
  const divisor = 10n ** BigInt(fraction.length);
  const numerator =
    BigInt((sign === "-" ? "-" : "") + whole + fraction) * BigInt(scale);
  if (numerator % divisor !== 0n) {
    return NaN;
  }
  const n = Number(numerator / divisor);
  return Number.isSafeInteger(n) ? n : NaN;
}
function createAttributes(
  attributes: Attribute[],
  raw: Record<string, string>,
): Attributes {
  return Object.fromEntries(
    attributes.map((a) => {
      const value = raw[a.key];
      if (value === undefined || value === "") {
        return [a.key, undefined];
      }
      switch (a.type) {
        case "int":
          return [a.key, integerInput(value, a.scale)];
        case "enum":
          return [a.key, a.values[Number(value)]];
        case "bool":
          return [a.key, value === "true"];
      }
    }),
  ) as Attributes;
}

export function RegistrationPage({
  summary,
  api,
  run,
}: {
  summary: Summary;
  api: PublicAPI;
  run: RunVerification;
}) {
  const rules = summary.rules.payload;
  const [track, setTrack] = useState("");
  const [raw, setRaw] = useState<Record<string, string>>({});
  const [name, setName] = useState("");
  const [contact, setContact] = useState("");
  const [uniqueID, setID] = useState("");
  const [error, setError] = useState("");
  const [field, setField] = useState("");
  const [busy, setBusy] = useState(false);
  const [pending, setPending] = useState(false);
  const [file, setFile] = useState<ReceiptFile>();
  const [downloaded, setDownloaded] = useState(false);
  const [saved, setSaved] = useState(false);
  const attempt = useRef<Attempt | undefined>(undefined);
  const running = useRef(false);
  const active = useRef<AbortController | undefined>(undefined);
  const receiptHeader = useRef<HTMLHeadingElement>(null);

  useEffect(() => () => active.current?.abort(), []);
  useEffect(() => {
    if (!pending && (!file || saved)) {
      return;
    }
    const block = (event: BeforeUnloadEvent) => event.preventDefault();
    window.addEventListener("beforeunload", block);
    return () => window.removeEventListener("beforeunload", block);
  }, [file, saved, pending]);
  useEffect(() => {
    if (file) {
      receiptHeader.current?.focus();
    }
  }, [file]);

  async function submit(e: FormEvent) {
    e.preventDefault();
    if (running.current || file) {
      return;
    }
    setError("");
    setField("");
    if (!attempt.current) {
      const attrs = createAttributes(rules.attributes, raw);
      try {
        validateEntry(rules, track, attrs);
      } catch (e) {
        setError(m.formRejected);
        if (e instanceof VerificationError) {
          setField(e.path);
        }
        return;
      }
      if (!name.trim() || !contact.trim() || !uniqueID.trim()) {
        setError(m.formRejected);
        return;
      }
      const secret = crypto.getRandomValues(new Uint8Array(32));
      attempt.current = {
        key: crypto.randomUUID(),
        secret: bytesToHex(secret),
        body: {
          track,
          attrs,
          owner: bytesToHex(ownerCommitment(secret)),
          full_name: name,
          contact,
          unique_id: uniqueID,
        },
      };
    }
    const original = attempt.current;
    const controller = new AbortController();
    active.current = controller;
    running.current = true;
    setBusy(true);
    try {
      const reply = await api.register(
        summary.slug,
        original.body,
        original.key,
      );
      if (controller.signal.aborted) {
        return;
      }
      const receipt = {
        receipt: reply.receipt,
        leaf: reply.leaf,
        secret: original.secret,
      };
      const response = await run(
        {
          id: crypto.randomUUID(),
          type: "verify_receipt",
          receipt,
          evidence: { rules: summary.rules },
          trust: { trustedRulesHash: rulesHash(rules) },
        },
        () => undefined,
        controller.signal,
      );
      if (
        response.type !== "receipt_result" ||
        response.result.receipt.status !== "pass" ||
        reply.leaf.track !== original.body.track ||
        canonicalString(reply.leaf.attrs) !==
          canonicalString(original.body.attrs)
      ) {
        throw new PublicError("invalid_receipt");
      }
      setFile(receipt);
      setPending(false);
      attempt.current = undefined;
      setName("");
      setContact("");
      setID("");
    } catch (e) {
      if (controller.signal.aborted) {
        return;
      }
      const retry =
        !(e instanceof PublicError) ||
        ![
          "invalid_input",
          "registration_closed",
          "duplicate_identity",
          "entry_limit",
          "not_found",
        ].includes(e.code);
      setError(errorText(e));
      setPending(retry);
      if (!retry) {
        attempt.current = undefined;
      }
    } finally {
      if (!controller.signal.aborted) {
        setBusy(false);
      }
      running.current = false;
    }
  }
  function download() {
    if (!file) {
      return;
    }
    const ref = URL.createObjectURL(
      new Blob([JSON.stringify(file, null, 2)], { type: "application/json" }),
    );
    const a = document.createElement("a");
    a.href = ref;
    a.download = `veriflow-${file.receipt.payload.ticket}.json`;
    document.body.append(a);
    a.click();
    a.remove();
    setTimeout(() => URL.revokeObjectURL(ref), 30000);
    setDownloaded(true);
  }
  const locked = busy || pending;
  if (file) {
    return (
      <div className="stack">
        <Heading summary={summary} title={m.publicRegister} />
        <Card className="stack">
          <h2 ref={receiptHeader} tabIndex={-1}>
            {m.receiptReady}
          </h2>
          <p>{m.saveReceiptNote}</p>
          <strong>{m.ticket}</strong>
          <Hash value={file.receipt.payload.ticket} />
          <p>
            {m.pair(
              m.receiptTime,
              dateText(file.receipt.payload.at, summary.time_zone),
            )}
          </p>
          <div className="actions">
            <Button onClick={download}>
              {downloaded ? m.downloadAgain : m.saveReceipt}
            </Button>
          </div>
          {downloaded && (
            <label className="checkbox-target">
              <input
                type="checkbox"
                checked={saved}
                onChange={(e) => setSaved(e.target.checked)}
              />
              {m.confirmSaved}
            </label>
          )}
          {saved && (
            <div className="actions">
              <a
                className="button button-secondary"
                href={url(summary.slug, "proof")}
              >
                {m.publicProof}
              </a>
            </div>
          )}
        </Card>
      </div>
    );
  }
  return (
    <div className="stack">
      <Heading summary={summary} title={m.publicRegister} />
      {summary.status !== "open" && !pending ? (
        <Flash tone="wait">{m.registrationClosed}</Flash>
      ) : (
        <Card>
          <form className="stack" onSubmit={submit}>
            <Select
              label={m.selectTrack}
              value={track}
              onChange={(e) => setTrack(e.target.value)}
              disabled={locked}
              required
              error={field === "/track" ? m.formRejected : undefined}
            >
              <option value="">{m.choose}</option>
              {rules.tracks.map((t) => (
                <option key={t.id} value={t.id}>
                  {t.name}
                </option>
              ))}
            </Select>
            {rules.attributes.length > 0 && (
              <fieldset className="stack">
                <legend>{m.publicAttrs}</legend>
                <div className="grid">
                  {rules.attributes.map((a) => {
                    const props = {
                      label: a.key,
                      value: raw[a.key] ?? "",
                      error:
                        field === "/attrs/" + pointer(a.key)
                          ? m.fieldInvalid
                          : undefined,
                      disabled: locked,
                      required: true,
                      onChange: (
                        e: React.ChangeEvent<
                          HTMLInputElement | HTMLSelectElement
                        >,
                      ) => {
                        const value = e.target.value;
                        setRaw((old) => ({ ...old, [a.key]: value }));
                        setField("");
                      },
                    };
                    if (a.type === "int") {
                      return (
                        <Input
                          key={a.key}
                          {...props}
                          inputMode="decimal"
                          maxLength={64}
                          hint={m.intHint(
                            scaledText(a.min, a.scale),
                            scaledText(a.max, a.scale),
                            a.scale,
                          )}
                        />
                      );
                    }
                    return (
                      <Select key={a.key} {...props}>
                        <option value="">{m.choose}</option>
                        {a.type === "enum" ? (
                          a.values.map((v, index) => (
                            <option value={index} key={index}>
                              {v}
                            </option>
                          ))
                        ) : (
                          <>
                            <option value="true">{m.yes}</option>
                            <option value="false">{m.no}</option>
                          </>
                        )}
                      </Select>
                    );
                  })}
                </div>
              </fieldset>
            )}
            <fieldset className="stack">
              <legend>{m.privateIdentity}</legend>
              <p>{m.privateHint}</p>
              <Input
                label={m.accountName}
                autoComplete="name"
                required
                maxLength={256}
                value={name}
                disabled={locked}
                onChange={(e) => setName(e.target.value)}
              />
              <Input
                label={m.applicantContact}
                required
                maxLength={256}
                value={contact}
                disabled={locked}
                onChange={(e) => setContact(e.target.value)}
              />
              <Input
                label={m.uniqueID}
                required
                maxLength={256}
                value={uniqueID}
                disabled={locked}
                onChange={(e) => setID(e.target.value)}
              />
            </fieldset>
            {error && <Flash tone="bad">{error}</Flash>}
            {pending && <p>{m.retryInfo}</p>}
            <div className="actions">
              <Button type="submit" disabled={busy}>
                {busy
                  ? m.working
                  : pending
                    ? m.retryReceipt
                    : m.submitRegistration}
              </Button>
            </div>
          </form>
        </Card>
      )}
    </div>
  );
}
