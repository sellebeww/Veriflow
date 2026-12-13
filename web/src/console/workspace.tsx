// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Vassel Goleyu

import { useEffect, useState, type FormEvent } from "react";
import { messages as m } from "../i18n";
import {
  Badge,
  Banner,
  Button,
  Card,
  Confirm,
  Copy,
  Flash,
  Hash,
  Input,
  Select,
  Steps,
  Table,
  Textarea,
} from "../ui/components";
import { allocate } from "../verify/allocate";
import { bytesToHex, rulesHash } from "../verify/crypto";
import { VerificationError } from "../verify/issues";
import type {
  Attribute,
  Commitment,
  Decision,
  Leaf,
  Outcome,
  Rules,
  Signature,
} from "../verify/model";
import {
  APIError,
  ConsoleAPI,
  type Selection,
  type Status,
  type Summary,
  type Ticket,
} from "./api";
import { emptyDraft, toDraft, validated, type Draft } from "./draft";
import {
  AttributeFields,
  ScheduleFields,
  TrackFields,
  type FieldError,
} from "./editor-fields";
import { countdown, dateText, defaultSchedule, roundTime } from "./time";

const stages: Status[] = [
  "draft",
  "locked",
  "open",
  "verifying",
  "awaiting_randomness",
  "executed",
];
function StagePanel({
  selection,
  rules,
}: {
  selection: Selection;
  rules?: Rules;
}) {
  const [now, setNow] = useState(() => Math.floor(Date.now() / 1000));
  useEffect(() => {
    const timer = setInterval(
      () => setNow(Math.floor(Date.now() / 1000)),
      1000,
    );
    return () => clearInterval(timer);
  }, []);
  const next =
    rules &&
    (
      {
        locked: rules.opens_at,
        open: rules.closes_at,
        verifying: rules.verification_closes_at,
        awaiting_randomness: roundTime(rules.randomness.round),
      } as Partial<Record<Status, number>>
    )[selection.status];
  return (
    <Card className="stack status-card">
      <h2>{m.stages}</h2>
      <Steps
        items={stages.map((s) => m[s])}
        current={stages.indexOf(selection.status)}
      />
      {next && (
        <div className="next-stage">
          <span>{m.scheduled}</span>
          <strong>{next > now ? countdown(next - now) : m.overdue}</strong>
          <small>{dateText(next, selection.time_zone)}</small>
        </div>
      )}
      {selection.status === "draft" && <p>{m.draftNote}</p>}
    </Card>
  );
}

export function Workspace({
  id,
  api,
  report,
}: {
  id: string;
  api: ConsoleAPI;
  report: (e: unknown) => string;
}) {
  const [selection, setSelection] = useState<Selection>();
  const [draft, setDraft] = useState<Draft>();
  const [published, setPublished] = useState<Summary>();
  const [error, setError] = useState("");
  const [revision, reload] = useState(0);
  useEffect(() => {
    let active = true;
    const load = async () => {
      try {
        const selection = await api.selection(id);
        const rules =
          selection.status === "draft"
            ? await api.rules(id).catch((e) => {
                if (e instanceof APIError && e.code === "not_found") {
                  return undefined;
                }
                throw e;
              })
            : undefined;
        if (active) {
          setSelection(selection);
          setError("");
          if (selection.status === "draft") {
            setDraft(
              rules
                ? toDraft(rules, selection)
                : emptyDraft(defaultSchedule(selection.time_zone)),
            );
          }
        }
      } catch (e) {
        if (active) {
          setError(report(e));
        }
      }
    };
    void load();
    return () => {
      active = false;
    };
  }, [id, api, report, revision]);
  const status = selection?.status;
  useEffect(() => {
    if (!selection || !status || status === "draft") {
      return;
    }
    let active = true;
    let busy = false;
    const refresh = async () => {
      if (busy) {
        return;
      }
      busy = true;
      try {
        const info = await api.summary(selection.slug);
        if (active) {
          setPublished(info);
          setSelection(info);
          setError("");
        }
      } catch (e) {
        if (active) {
          setError(report(e));
        }
      } finally {
        busy = false;
      }
    };
    void refresh();
    const timer = setInterval(() => void refresh(), 4000);
    return () => {
      active = false;
      clearInterval(timer);
    };
  }, [id, api, report, selection?.slug, status]);
  if (!selection) {
    return error ? (
      <Flash tone="bad">
        {error}
        <Button variant="ghost" onClick={() => reload((n) => n + 1)}>
          {m.retry}
        </Button>
      </Flash>
    ) : (
      <p role="status">{m.loading}</p>
    );
  }
  return (
    <div className="stack">
      <a href="#/" className="back-link">
        {m.back}
      </a>
      <header className="workspace-heading">
        <div>
          <h1>{selection.name}</h1>
          <p>{selection.slug}</p>
        </div>
        <Banner>{m[selection.status]}</Banner>
      </header>
      {error && <Flash tone="bad">{error}</Flash>}
      <div className="workspace-grid">
        <div className="stack">
          {selection.status === "draft" && draft && (
            <RulesEditor
              selection={selection}
              draft={draft}
              setDraft={setDraft}
              api={api}
              report={report}
              onLocked={() => {
                setSelection({ ...selection, status: "locked" });
                reload((n) => n + 1);
                requestAnimationFrame(() =>
                  document.getElementById("main-content")?.focus(),
                );
              }}
            />
          )}
          {selection.status !== "draft" && published && (
            <LockedRules
              rules={published.rules.payload}
              selection={selection}
            />
          )}
          {selection.status !== "draft" && published && (
            <DecisionPanel
              key={selection.status}
              selection={selection}
              rules={published.rules.payload}
              api={api}
              report={report}
            />
          )}
          {selection.status !== "draft" && <External summary={published} />}
        </div>
        <aside className="stack workspace-aside">
          <StagePanel selection={selection} rules={published?.rules.payload} />
        </aside>
      </div>
    </div>
  );
}

function RulesEditor({
  selection,
  draft,
  setDraft,
  api,
  report,
  onLocked,
}: {
  selection: Selection;
  draft: Draft;
  setDraft: (d: Draft) => void;
  api: ConsoleAPI;
  report: (e: unknown) => string;
  onLocked: () => void;
}) {
  const { rules, error } = validated(draft, selection);
  const [notice, setNotice] = useState("");
  const [failure, setFailure] = useState("");
  const [serverPath, setServerPath] = useState("");
  const [busy, setBusy] = useState(false);
  const [confirm, setConfirm] = useState<{ rules: Rules; hash: string }>();
  const update = (next: Draft) => {
    setDraft(next);
    setNotice("");
    setFailure("");
    setServerPath("");
  };
  const tsPath =
    error instanceof VerificationError
      ? error.path.replace(/^\/rules/, "")
      : "";
  const path = serverPath || tsPath;
  const pathError: FieldError = (field) => {
    if (!path || !(path === field || path.startsWith(field + "/"))) {
      return undefined;
    }
    if (field.endsWith("_at")) {
      return m.scheduleInvalid;
    }
    if (/\/(?:min|max|scale)$/.test(field)) {
      return m.rangeInvalid;
    }
    return m.fieldInvalid;
  };
  const save = async () => {
    if (!rules) {
      return;
    }
    setBusy(true);
    setFailure("");
    try {
      await api.save(selection.id, rules);
      setNotice(m.saved);
    } catch (e) {
      setFailure(report(e));
      if (e instanceof APIError) {
        setServerPath(e.path ?? "");
      }
    } finally {
      setBusy(false);
    }
  };
  const lock = async () => {
    if (!confirm) {
      return;
    }
    setBusy(true);
    setFailure("");
    try {
      await api.save(selection.id, confirm.rules);
      await api.lock(selection.id, confirm.hash);
      onLocked();
    } catch (e) {
      setFailure(report(e));
      if (e instanceof APIError) {
        setServerPath(e.path ?? "");
      }
    } finally {
      setBusy(false);
      setConfirm(undefined);
    }
  };
  return (
    <div className="stack">
      <Card className="stack editor-intro">
        <h2>{m.editor}</h2>
        <p>{m.editorIntro}</p>
      </Card>
      <Card className="stack">
        <header className="section-head">
          <h2>{m.schedule}</h2>
          <Badge>{m.zones[selection.time_zone]}</Badge>
        </header>
        <ScheduleFields
          schedule={draft.schedule}
          zone={selection.time_zone}
          update={(schedule) => update({ ...draft, schedule })}
          error={pathError}
        />
      </Card>
      <AttributeFields
        attrs={draft.attributes}
        update={(attributes) => update({ ...draft, attributes })}
        error={pathError}
      />
      <TrackFields
        draft={draft}
        update={(tracks) => update({ ...draft, tracks })}
        error={pathError}
      />
      <Card className="stack">
        <h2>{m.reasons}</h2>
        <Textarea
          label={m.reasons}
          hint={m.reasonHint}
          error={pathError("/reasons")}
          value={draft.reasons}
          onChange={(e) => update({ ...draft, reasons: e.target.value })}
        />
      </Card>
      <Simulation rules={rules} />
      <Card className="stack">
        {!rules && <Flash tone="bad">{m.invalid}</Flash>}
        {notice && <Flash>{notice}</Flash>}
        {failure && <Flash tone="bad">{failure}</Flash>}
        <div className="actions">
          <Button
            variant="secondary"
            disabled={!rules || busy}
            onClick={() => void save()}
          >
            {m.save}
          </Button>
          <Button
            disabled={!rules || busy}
            onClick={() => {
              if (rules) {
                setConfirm({ rules, hash: rulesHash(rules) });
              }
            }}
          >
            {m.lock}
          </Button>
        </div>
      </Card>
      {confirm && (
        <Confirm
          title={m.lockTitle}
          confirm={m.lockConfirm}
          busy={busy}
          close={() => setConfirm(undefined)}
          run={() => void lock()}
        >
          <p>{m.lockBody}</p>
          <strong>{m.rulesHash}</strong>
          <Hash value={confirm.hash} />
        </Confirm>
      )}
    </div>
  );
}

function LockedRules({
  rules,
  selection,
}: {
  rules: Rules;
  selection: Selection;
}) {
  return (
    <Card className="stack">
      <div className="section-head">
        <div>
          <h2>{m.editor}</h2>
          <p>{m.lockedNote}</p>
        </div>
        <Badge tone="good">{m.locked}</Badge>
      </div>
      <dl className="definition-grid">
        {(
          [
            [m.opens, rules.opens_at],
            [m.closes, rules.closes_at],
            [m.reviewEnds, rules.verification_closes_at],
          ] as const
        ).map(([label, at]) => (
          <div key={label}>
            <dt>{label}</dt>
            <dd>{dateText(at, selection.time_zone)}</dd>
          </div>
        ))}
        <div>
          <dt>{m.round}</dt>
          <dd>
            {m.pair(
              rules.randomness.round,
              dateText(roundTime(rules.randomness.round), selection.time_zone),
            )}
          </dd>
        </div>
      </dl>
      <Table label={m.tracks} headers={[m.trackName, m.quota]}>
        {rules.tracks.map((t) => (
          <tr key={t.id}>
            <td>{t.name}</td>
            <td>{t.quota}</td>
          </tr>
        ))}
      </Table>
      <details>
        <summary>{m.technical}</summary>
        <div className="stack inset">
          <Hash value={rulesHash(rules)} />
          <pre>{JSON.stringify(rules, null, 2)}</pre>
        </div>
      </details>
    </Card>
  );
}

function DecisionPanel({
  selection,
  rules,
  api,
  report,
}: {
  selection: Selection;
  rules: Rules;
  api: ConsoleAPI;
  report: (e: unknown) => string;
}) {
  const [ticket, setTicket] = useState("");
  const [found, setFound] = useState<Ticket>();
  const [reason, setReason] = useState("");
  const [failure, setFailure] = useState("");
  const [notice, setNotice] = useState("");
  const [busy, setBusy] = useState(false);
  const enabled = selection.status === "verifying";
  async function search(e: FormEvent) {
    e.preventDefault();
    setBusy(true);
    setFailure("");
    setFound(undefined);
    setNotice("");
    try {
      setFound(await api.ticket(selection.id, ticket.trim().toLowerCase()));
    } catch (error) {
      setFailure(report(error));
    } finally {
      setBusy(false);
    }
  }
  async function decide(decision: Decision["decision"]) {
    if (!found || !reason) {
      return;
    }
    setBusy(true);
    setFailure("");
    setNotice("");
    try {
      const d = await api.decide(selection.id, {
        ticket: found.leaf.ticket,
        decision,
        reason,
      });
      setFound({ ...found, decision: d });
      setNotice(m.decisionSaved);
    } catch (error) {
      setFailure(report(error));
    } finally {
      setBusy(false);
    }
  }
  return (
    <Card className="stack">
      <h2>{m.decisions}</h2>
      {!enabled ? (
        <p>{m.decisionGate}</p>
      ) : (
        <>
          <p>{m.decisionsHint}</p>
          <form className="inline-form" onSubmit={search}>
            <Input
              label={m.ticket}
              value={ticket}
              pattern="[a-fA-F0-9]{32}"
              required
              onChange={(e) => {
                setTicket(e.target.value);
                setFound(undefined);
                setNotice("");
              }}
            />
            <Button type="submit" disabled={busy}>
              {m.search}
            </Button>
          </form>
          {found && (
            <div className="stack">
              <Hash value={found.leaf.ticket} />
              <p>{m.pair(m.trackName, found.leaf.track)}</p>
              <Badge
                tone={
                  found.decision?.decision === "disqualify"
                    ? "bad"
                    : found.decision
                      ? "good"
                      : "neutral"
                }
              >
                {found.decision
                  ? m.pair(
                      found.decision.decision === "disqualify"
                        ? m.disqualified
                        : m.reinstated,
                      found.decision.reason,
                    )
                  : m.noDecision}
              </Badge>
              <Select
                label={m.reason}
                value={reason}
                onChange={(e) => setReason(e.target.value)}
              >
                <option value="">{m.choose}</option>
                {rules.reasons.map((r) => (
                  <option key={r} value={r}>
                    {r}
                  </option>
                ))}
              </Select>
              <div className="actions">
                <Button
                  variant="danger"
                  disabled={
                    busy || !reason || found.decision?.decision === "disqualify"
                  }
                  onClick={() => void decide("disqualify")}
                >
                  {m.disqualify}
                </Button>
                <Button
                  variant="secondary"
                  disabled={
                    busy || !reason || found.decision?.decision !== "disqualify"
                  }
                  onClick={() => void decide("reinstate")}
                >
                  {m.reinstate}
                </Button>
              </div>
            </div>
          )}
          {failure && <Flash tone="bad">{failure}</Flash>}
          {notice && <Flash>{notice}</Flash>}
        </>
      )}
    </Card>
  );
}
function External({ summary }: { summary?: Summary }) {
  const artifact = (label: string, commit?: Signature<Commitment>) =>
    commit && (
      <div className="subgroup stack">
        <h3>{label}</h3>
        <Hash value={commit.payload.root} />
        <details>
          <summary>{m.technical}</summary>
          <pre>{JSON.stringify(commit, null, 2)}</pre>
        </details>
        <div className="actions">
          <Copy label={m.copyCommit} value={JSON.stringify(commit)} />
        </div>
      </div>
    );
  return (
    <Card className="stack">
      <h2>{m.external}</h2>
      <p>{m.externalHint}</p>
      {artifact(m.entriesCommit, summary?.entries_commitment)}
      {artifact(m.decisionsCommit, summary?.decisions_commitment)}
      {!summary?.entries_commitment && (
        <Badge tone="wait">{m.commitPending}</Badge>
      )}
    </Card>
  );
}

function randomAttribute(attr: Attribute) {
  const random = crypto.getRandomValues(new Uint32Array(2));
  if (attr.type === "bool") {
    return random[0] % 2 === 0;
  }
  if (attr.type === "enum") {
    return attr.values[random[0] % attr.values.length];
  }
  const offset =
    (BigInt(random[0]) * 4294967296n + BigInt(random[1])) %
    (BigInt(attr.max) - BigInt(attr.min) + 1n);
  return Number(BigInt(attr.min) + offset);
}
function Simulation({ rules }: { rules?: Rules }) {
  const [sample, setSample] = useState<{ hash: string; outcomes: Outcome[] }>();
  const current = rules ? rulesHash(rules) : "";
  const run = () => {
    if (!rules) {
      return;
    }
    const simulated = {
      ...rules,
      sel: "simulation",
      public_key:
        "d75a980182b10ab7d54bfed3c964073a0ee172f3daa62325af021a68f707511a",
    };
    const entries: Leaf[] = Array.from({ length: 24 }, (_, i) => ({
      v: 1,
      sel: simulated.sel,
      seq: i + 1,
      owner: bytesToHex(crypto.getRandomValues(new Uint8Array(32))),
      ticket: bytesToHex(crypto.getRandomValues(new Uint8Array(16))),
      track:
        rules.order[
          crypto.getRandomValues(new Uint32Array(1))[0] % rules.order.length
        ],
      attrs: Object.fromEntries(
        rules.attributes.map((a) => [a.key, randomAttribute(a)]),
      ),
      at: rules.opens_at,
    }));
    setSample({
      hash: current,
      outcomes: allocate(
        simulated,
        entries,
        [],
        crypto.getRandomValues(new Uint8Array(32)),
      ),
    });
  };
  return (
    <Card className="stack">
      <Banner simulation>{m.simTitle}</Banner>
      <p>{m.simIntro}</p>
      <div className="actions">
        <Button variant="secondary" onClick={run} disabled={!rules}>
          {m.simulate}
        </Button>
      </div>
      {!rules && <small>{m.simInvalid}</small>}
      {sample?.hash === current && (
        <Table
          label={m.outcomes}
          headers={[m.ticket, m.trackName, m.outcomes, m.rank]}
        >
          {sample.outcomes.map((entry) => (
            <tr key={entry.ticket}>
              <td>
                <code>{m.truncated(entry.ticket)}</code>
              </td>
              <td>
                {rules?.tracks.find((t) => t.id === entry.track)?.name ??
                  entry.track}
              </td>
              <td>
                <Badge
                  tone={
                    entry.status === "accepted"
                      ? "good"
                      : entry.status === "waitlist"
                        ? "wait"
                        : "neutral"
                  }
                >
                  {m[entry.status]}
                </Badge>
              </td>
              <td>{"rank" in entry ? entry.rank : null}</td>
            </tr>
          ))}
        </Table>
      )}
    </Card>
  );
}
