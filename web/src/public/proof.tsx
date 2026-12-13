// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Vassel Goleyu

import { useEffect, useRef, useState, type FormEvent } from "react";
import { messages as m } from "../i18n";
import type { Summary } from "../console/api";
import {
  Badge,
  Button,
  Card,
  Copy,
  Flash,
  Hash,
  Icon,
  Input,
  Textarea,
} from "../ui/components";
import type { BundleResult, Progress } from "../verify/bundle";
import { parseCanonical } from "../verify/canonical";
import { rulesHash } from "../verify/crypto";
import { readReceipt } from "../verify/records";
import type { Decision } from "../verify/model";
import type { ReceiptResult } from "../verify/receipt";
import {
  PublicAPI,
  PublicError,
  bundleURL,
  errorText,
  limitReceipt,
  localFile,
} from "./api";
import {
  Heading,
  HonestStatement,
  outcomeTone,
  trackLabel,
  url,
} from "./presentation";
import {
  checkText,
  finding,
  verdict,
  type RunVerification,
} from "./verification";

const receiptPrefix = "#receipt=";
export function receiptFragment(hash: string): string | Uint8Array | undefined {
  if (!hash.startsWith(receiptPrefix)) {
    return;
  }
  const value = hash.slice(receiptPrefix.length);
  if (value.length > limitReceipt * 4) {
    throw new PublicError("body_limit");
  }
  const decoded = decodeURIComponent(value);
  if (decoded.trimStart().startsWith("{")) {
    return decoded;
  }
  if (!/^[A-Za-z0-9_-]+$/.test(decoded)) {
    throw new PublicError("invalid_receipt");
  }
  const base64 = decoded.replace(/-/g, "+").replace(/_/g, "/");
  return Uint8Array.from(atob(base64), (char) => char.charCodeAt(0));
}

function useRun() {
  const task = useRef<AbortController | undefined>(undefined);
  const [busy, setBusy] = useState(false);
  const [progress, setProgress] = useState<Progress>();
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  useEffect(() => () => task.current?.abort(), []);
  const start = (work: (signal: AbortSignal) => Promise<void>) => {
    task.current?.abort();
    const controller = new AbortController();
    task.current = controller;
    setBusy(true);
    setError("");
    setNotice("");
    setProgress(undefined);
    void work(controller.signal)
      .catch((error) => {
        if (!controller.signal.aborted) {
          setError(
            error instanceof PublicError && error.code === "body_limit"
              ? m.fileTooLarge
              : m.workerFailure,
          );
        }
      })
      .finally(() => {
        if (!controller.signal.aborted) {
          setBusy(false);
        }
      });
  };
  return {
    busy,
    progress,
    error,
    notice,
    setNotice,
    setError,
    setProgress,
    start,
  };
}

function Activity({
  busy,
  progress,
  error,
  notice,
}: {
  busy: boolean;
  progress?: Progress;
  error: string;
  notice: string;
}) {
  return (
    <>
      {busy && (
        <div role="status" className="stack">
          <span>{progress ? m.progressStages[progress.stage] : m.working}</span>
          {progress && (
            <progress
              aria-label={m.progressStages[progress.stage]}
              max={Math.max(1, progress.total)}
              value={progress.completed}
            />
          )}
        </div>
      )}
      {error && <Flash tone="bad">{error}</Flash>}
      {notice && <Flash tone="wait">{notice}</Flash>}
    </>
  );
}

export function ProofPage({
  summary,
  api,
  run,
}: {
  summary: Summary;
  api: PublicAPI;
  run: RunVerification;
}) {
  const state = useRun();
  const [file, setFile] = useState<File>();
  const [paste, setPaste] = useState("");
  const [report, setReport] = useState<ReceiptResult>();
  const [publishedDecision, setPublishedDecision] = useState<Decision>();
  const [current, setCurrent] = useState(summary);

  function check(source: string | Uint8Array | File) {
    setReport(undefined);
    setPublishedDecision(undefined);
    state.start(async (signal) => {
      const input =
        source instanceof File ? await localFile(source, "receipt") : source;
      if (
        (typeof input === "string"
          ? new TextEncoder().encode(input).byteLength
          : input.byteLength) > limitReceipt
      ) {
        throw new PublicError("body_limit");
      }
      let ticket: string | undefined;
      try {
        ticket = readReceipt(parseCanonical(input)).receipt.payload.ticket;
      } catch {
        /* The worker will classify malformed files. */
      }
      let latest = current;
      try {
        latest = await api.summary(summary.slug);
        if (!signal.aborted) {
          setCurrent(latest);
        }
      } catch (e) {
        if (!signal.aborted) {
          state.setNotice(errorText(e));
        }
      }
      if (signal.aborted) {
        return;
      }
      let data: Uint8Array | undefined;
      let path: unknown;
      if (latest.status === "executed") {
        try {
          data = await api.bundle(summary.slug);
        } catch (e) {
          if (!signal.aborted) {
            state.setNotice(errorText(e));
          }
        }
      }
      if (!data && ticket && latest.entries_commitment) {
        try {
          const proof = await api.proof(summary.slug, ticket);
          path = { index: proof.index, count: proof.count, path: proof.path };
        } catch (e) {
          if (
            !(e instanceof PublicError) ||
            !["not_found", "not_ready"].includes(e.code)
          ) {
            if (!signal.aborted) {
              state.setNotice(errorText(e));
            }
          }
        }
      }
      if (signal.aborted) {
        return;
      }
      const response = await run(
        {
          id: crypto.randomUUID(),
          type: "verify_receipt",
          receipt: input,
          bundle: data,
          evidence: {
            rules: latest.rules,
            entryCommitment: latest.entries_commitment,
            proof: path,
          },
          trust: {
            trustedPublicKey: summary.public_key,
            trustedRulesHash: rulesHash(summary.rules.payload),
          },
        },
        state.setProgress,
        signal,
      );
      if (signal.aborted) {
        return;
      }
      if (response.type !== "receipt_result") {
        throw new Error("Unexpected worker reply");
      }
      setReport(response.result);
      if (
        ticket &&
        latest.decisions_commitment &&
        response.result.receipt.status === "pass" &&
        response.result.status === "unavailable"
      ) {
        try {
          const d = await api.latestDecision(summary.slug, ticket);
          if (!signal.aborted) {
            setPublishedDecision(d);
          }
        } catch {
          /* The verified checks stay visible if the published note is unavailable. */
        }
      }
    });
  }

  const fromLink = useRef(false);
  useEffect(() => {
    if (fromLink.current) {
      return;
    }
    fromLink.current = true;
    const hash = location.hash;
    if (!hash.startsWith(receiptPrefix)) {
      return;
    }
    history.replaceState(
      history.state,
      "",
      location.pathname + location.search,
    );
    try {
      const source = receiptFragment(hash);
      if (source) {
        check(source);
      }
    } catch {
      state.setError(m.invalidReceipt);
    }
    // A private fragment is consumed on initial route entry.
  }, []);

  return (
    <div className="stack">
      <Heading summary={current} title={m.publicProof} />
      <p>{m.proofIntro}</p>
      {report && (
        <ReceiptReport
          key={report.evidence?.receipt.payload.ticket ?? "report"}
          report={report}
          summary={current}
          publishedDecision={publishedDecision}
        />
      )}
      <Card>
        <form
          className="stack"
          onSubmit={(e: FormEvent) => {
            e.preventDefault();
            if (file || paste.trim()) {
              check(file ?? paste);
            }
          }}
        >
          <p>{m.localOnly}</p>
          <Input
            label={m.receiptFile}
            type="file"
            accept=".json,application/json"
            disabled={state.busy}
            onChange={(e) => {
              setFile(e.target.files?.[0]);
              setPaste("");
              setReport(undefined);
            }}
          />
          <Textarea
            label={m.receiptPaste}
            rows={4}
            value={paste}
            disabled={state.busy}
            maxLength={limitReceipt}
            onChange={(e) => {
              setPaste(e.target.value);
              setFile(undefined);
              setReport(undefined);
            }}
          />
          <div className="actions">
            <Button
              type="submit"
              disabled={state.busy || (!file && !paste.trim())}
            >
              {m.useReceipt}
            </Button>
          </div>
          <Activity {...state} />
        </form>
      </Card>
      <HonestStatement limits />
    </div>
  );
}

export function ReceiptReport({
  report,
  summary,
  publishedDecision,
}: {
  publishedDecision?: Decision;
  report: ReceiptResult;
  summary: Summary;
}) {
  const status = verdict(report);
  const tone = status === "pass" ? "good" : status === "fail" ? "bad" : "wait";
  const label =
    status === "pass"
      ? m.provenVerdict
      : status === "fail"
        ? m.failedVerdict
        : m.pendingVerdict;
  const checks = [
    [m.checkReceipt, report.receipt, m.receiptPass],
    [m.checkInclusion, report.inclusion, m.inclusionPass],
    [m.checkOutcome, report.outcome, m.outcomePass],
  ] as const;
  const allocation =
    report.outcome.status === "pass" ? report.allocation : undefined;
  const evidence =
    report.receipt.status === "pass" ? report.evidence : undefined;
  const share = evidence
    ? JSON.stringify(
        {
          selection_url: new URL(url(summary.slug), location.origin).href,
          bundle_url: new URL(bundleURL(summary.slug), location.origin).href,
          receipt: evidence.receipt,
          leaf: evidence.leaf,
          rules: evidence.rules,
          entry_commitment: evidence.commitment,
          conflicting_entry: evidence.conflictingEntry,
        },
        null,
        2,
      )
    : "";
  const d = report.details;
  const decision = report.decision ?? publishedDecision;
  const result = useRef<HTMLElement>(null);
  useEffect(() => {
    result.current?.focus();
  }, [report]);
  return (
    <>
      <Card
        className={`stack verdict verdict-${tone}`}
        tabIndex={-1}
        ref={result}
        aria-labelledby="proof-verdict"
      >
        <div className={`section-head tone-${tone}`}>
          <h2 id="proof-verdict">{label}</h2>
          <Icon tone={tone} />
        </div>
        <p>
          <strong>{m.whatMeans}</strong>
        </p>
        <p>
          {status === "pass"
            ? m.allPassed
            : status === "fail"
              ? m.someFailed
              : m.somePending}
        </p>
        <p>{m.selectionTrust}</p>
      </Card>
      <ol className="proof-checks">
        {checks.map(([name, check, success]) => {
          const itemTone =
            check.status === "pass"
              ? "good"
              : check.status === "fail"
                ? "bad"
                : "wait";
          return (
            <li className="card proof-check" key={name}>
              <span className={`tone-${itemTone}`}>
                <Icon tone={itemTone} />
              </span>
              <div className="stack">
                <div className="section-head">
                  <h3>{name}</h3>
                  <Badge tone={itemTone}>
                    {check.status === "pass"
                      ? m.checkPassed
                      : check.status === "fail"
                        ? m.checkFailed
                        : m.checkPending}
                  </Badge>
                </div>
                <p>{checkText(check, success)}</p>
              </div>
            </li>
          );
        })}
      </ol>
      {allocation && (
        <Card className="stack">
          <h2>{m.publicResult}</h2>
          <Badge tone={outcomeTone(allocation)}>{m[allocation.status]}</Badge>
          <dl className="definition-grid">
            <div>
              <dt>{m.trackName}</dt>
              <dd>{trackLabel(summary.rules.payload, allocation.track)}</dd>
            </div>
            {"rank" in allocation && (
              <div>
                <dt>{m.rank}</dt>
                <dd>{allocation.rank}</dd>
              </div>
            )}
            {"waitlist_position" in allocation && (
              <div>
                <dt>{m.listPosition}</dt>
                <dd>{allocation.waitlist_position}</dd>
              </div>
            )}
            <div>
              <dt>{m.tieUsed}</dt>
              <dd>{allocation.tie_used ? m.yes : m.no}</dd>
            </div>
          </dl>
        </Card>
      )}
      {decision && (
        <Card className="stack">
          <h2>{m.decisions}</h2>
          <Badge tone={decision.decision === "disqualify" ? "bad" : "good"}>
            {decision.decision === "disqualify" ? m.disqualified : m.reinstated}
          </Badge>
          <p>{m.pair(m.reason, decision.reason)}</p>
          {!report.decision && <p>{m.decisionNotVerified}</p>}
        </Card>
      )}
      {d && (
        <Card>
          <details>
            <summary>{m.technical}</summary>
            <div className="stack inset">
              {(
                [
                  [m.rulesHash, d.rulesHash],
                  [m.receiptHash, evidence?.receipt.payload.leaf],
                  [m.entryRoot, d.entryRoot],
                  [m.decisionsRoot, d.decisionsRoot],
                  [m.resultHash, d.resultHash],
                ] as const
              ).map(
                ([name, value]) =>
                  value && (
                    <div key={name}>
                      <strong>{name}</strong>
                      <Hash value={value} />
                    </div>
                  ),
              )}
              {d.proof && (
                <div className="stack">
                  <strong>{m.inclusionPath}</strong>
                  <pre>{JSON.stringify(d.proof, null, 2)}</pre>
                  <div className="actions">
                    <Copy
                      label={m.detailsCopy}
                      value={JSON.stringify(d.proof)}
                    />
                  </div>
                </div>
              )}
            </div>
          </details>
        </Card>
      )}
      <Card>
        <details>
          <summary>{m.missingButton}</summary>
          <div className="stack inset">
            <p>{m.missingPrecondition}</p>
            {evidence && (
              <>
                <p>{m.missingHelp}</p>
                <Textarea
                  label={m.shareSummary}
                  readOnly
                  value={share}
                  rows={7}
                />
                <div className="actions">
                  <Copy value={share} />
                </div>
              </>
            )}
          </div>
        </details>
      </Card>
    </>
  );
}

export function AuditPage({ run }: { run: RunVerification }) {
  const state = useRun();
  const [file, setFile] = useState<File>();
  const [paste, setPaste] = useState("");
  const [hash, setHash] = useState("");
  const [result, setResult] = useState<BundleResult>();
  const place = (file: File) => {
    setFile(file);
    setPaste("");
    setResult(undefined);
  };
  function submit(e: FormEvent) {
    e.preventDefault();
    setResult(undefined);
    state.start(async (signal) => {
      const bytes = file ? await localFile(file, "bundle") : paste;
      const reply = await run(
        {
          id: crypto.randomUUID(),
          type: "verify_bundle",
          bundle: bytes,
          trust: { trustedRulesHash: hash.trim().toLowerCase() || undefined },
        },
        state.setProgress,
        signal,
      );
      if (signal.aborted) {
        return;
      }
      if (reply.type !== "bundle_result") {
        throw new Error("Unexpected worker reply");
      }
      setResult(reply.result);
    });
  }
  return (
    <div className="stack">
      <header className="page-title">
        <h1>{m.auditor}</h1>
        <p>{m.auditIntro}</p>
      </header>
      <Card>
        <form className="stack" onSubmit={submit}>
          <div
            className="drop-zone stack"
            onDragOver={(e) => e.preventDefault()}
            onDrop={(e) => {
              e.preventDefault();
              const drop = e.dataTransfer.files[0];
              if (drop && !state.busy) {
                place(drop);
              }
            }}
          >
            <p>{m.filePanel}</p>
            <Input
              label={m.bundleFile}
              type="file"
              accept=".json,application/json"
              disabled={state.busy}
              onChange={(e) => {
                const chosen = e.target.files?.[0];
                if (chosen) {
                  place(chosen);
                }
              }}
            />
            {file && <p>{file.name}</p>}
          </div>
          <Textarea
            label={m.bundlePaste}
            rows={5}
            value={paste}
            disabled={state.busy}
            onChange={(e) => {
              setPaste(e.target.value);
              setFile(undefined);
              setResult(undefined);
            }}
          />
          <Input
            label={m.trustedHash}
            hint={m.trustHint}
            pattern="[a-fA-F0-9]{64}"
            value={hash}
            disabled={state.busy}
            onChange={(e) => {
              setHash(e.target.value);
              setResult(undefined);
            }}
          />
          <div className="actions">
            <Button
              type="submit"
              disabled={state.busy || (!file && !paste.trim())}
            >
              {m.runAudit}
            </Button>
          </div>
          <Activity {...state} />
        </form>
      </Card>
      {result &&
        (result.status === "pass" ? (
          <Card className="stack">
            <Badge tone="good">{m.bundleVerified}</Badge>
            <p>{m.outcomeCount(result.outcomes.length)}</p>
            {result.organizer === "unconfirmed" && <p>{m.trustUnconfirmed}</p>}
          </Card>
        ) : (
          <Flash tone="bad">{finding(result.code, result.path)}</Flash>
        ))}
    </div>
  );
}
