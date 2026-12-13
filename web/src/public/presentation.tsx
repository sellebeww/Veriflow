// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Vassel Goleyu

import { messages as m } from "../i18n";
import { Badge, Card, Hash, Table } from "../ui/components";
import { dateText } from "../console/time";
import type { Summary } from "../console/api";
import { rulesHash } from "../verify/crypto";
import type {
  Attribute,
  Attributes,
  Leaf,
  Outcome,
  Rules,
} from "../verify/model";
import { bundleURL } from "./api";

export function url(slug: string, view = "") {
  return `/s/${encodeURIComponent(slug)}${view ? "/" + view : ""}`;
}

export function HonestStatement({ limits = false }: { limits?: boolean }) {
  return (
    <Card className="stack">
      <h2>{limits ? m.notProven : m.honest}</h2>
      <ol className="copy-list">
        {m.honestItems.map((item) => (
          <li key={item}>{item}</li>
        ))}
      </ol>
    </Card>
  );
}
export function Heading({
  summary,
  title,
}: {
  summary: Summary;
  title?: string;
}) {
  return (
    <header className="workspace-heading">
      <div>
        {title && <p className="overline">{summary.name}</p>}
        <h1>{title ?? summary.name}</h1>
      </div>
      <Badge tone={summary.status === "executed" ? "good" : "wait"}>
        {m[summary.status]}
      </Badge>
    </header>
  );
}

export function SelectionPage({ summary }: { summary: Summary }) {
  const r = summary.rules.payload;
  return (
    <div className="stack">
      <Heading summary={summary} />
      <p>{m.tagline}</p>
      <div className="actions">
        {summary.status === "open" && (
          <a
            className="button button-primary"
            href={url(summary.slug, "register")}
          >
            {m.publicRegister}
          </a>
        )}
        <a
          className="button button-secondary"
          href={url(summary.slug, "proof")}
        >
          {m.publicProof}
        </a>
        {summary.entries_commitment && (
          <a
            className="button button-ghost"
            href={url(summary.slug, "entries")}
          >
            {m.publicEntries}
          </a>
        )}
        {summary.status === "executed" && (
          <>
            <a
              className="button button-ghost"
              href={url(summary.slug, "result")}
            >
              {m.publicResult}
            </a>
            <a
              className="button button-ghost"
              href={bundleURL(summary.slug)}
              download
            >
              {m.downloadBundle}
            </a>
          </>
        )}
      </div>
      <Card className="stack">
        <h2>{m.schedule}</h2>
        <dl className="definition-grid">
          {(
            [
              [m.opens, r.opens_at],
              [m.closes, r.closes_at],
              [m.reviewEnds, r.verification_closes_at],
            ] as const
          ).map(([key, at]) => (
            <div key={key}>
              <dt>{key}</dt>
              <dd>{dateText(at, summary.time_zone)}</dd>
            </div>
          ))}
          <div>
            <dt>{m.zone}</dt>
            <dd>{m.zones[summary.time_zone]}</dd>
          </div>
        </dl>
      </Card>
      <Card className="stack">
        <h2>{m.plainRules}</h2>
        {r.order.map((id) => {
          const track = r.tracks.find((t) => t.id === id)!;
          const next = r.tracks.find((t) => t.id === r.overflow[id]);
          return (
            <div className="track stack" key={id}>
              <div className="section-head">
                <h3>{track.name}</h3>
                <span>{m.plainQuota(track.quota)}</span>
              </div>
              {r.ranking[id].length > 0 ? (
                <div>
                  <p>{m.ranking}</p>
                  <ol className="copy-list">
                    {r.ranking[id].map(({ attr, dir }) => (
                      <li key={attr}>{m.rankingRule(attr, m[dir])}</li>
                    ))}
                  </ol>
                </div>
              ) : (
                <p>{m.noRank}</p>
              )}
              {next && <p>{m.forwards(next.name)}</p>}
            </div>
          );
        })}
        <p>{m.roundExplanation}</p>
        <details>
          <summary>{m.technical}</summary>
          <div className="stack inset">
            <strong>{m.rulesHash}</strong>
            <Hash value={rulesHash(r)} />
            <strong>{m.publicKey}</strong>
            <Hash value={r.public_key} />
            <pre>{JSON.stringify(r, null, 2)}</pre>
          </div>
        </details>
      </Card>
      <Card className="stack">
        <h2>{m.publicEvidence}</h2>
        {!summary.entries_commitment && <p>{m.commitPending}</p>}
        {(
          [
            [m.entriesCommit, summary.entries_commitment],
            [m.decisionsCommit, summary.decisions_commitment],
          ] as const
        ).map(
          ([label, commit]) =>
            commit && (
              <details key={label}>
                <summary>{label}</summary>
                <div className="stack inset">
                  <Hash value={commit.payload.root} />
                  <pre>{JSON.stringify(commit, null, 2)}</pre>
                </div>
              </details>
            ),
        )}
      </Card>
      <HonestStatement />
    </div>
  );
}

export function scaledText(value: number, scale: number): string {
  const denominator = BigInt(scale);
  const n = BigInt(value),
    absolute = n < 0n ? -n : n;
  let remainder = absolute % denominator;
  let fraction = "";
  for (let i = 0; remainder !== 0n && i < 20; i++) {
    remainder *= 10n;
    fraction += (remainder / denominator).toString();
    remainder %= denominator;
  }
  if (remainder !== 0n) {
    return value + "/" + scale;
  }
  const integral = (n < 0n ? "-" : "") + (absolute / denominator).toString();
  return fraction ? integral + "," + fraction : integral;
}

export function attrText(value: Attributes[string], definition: Attribute) {
  if (typeof value === "number" && definition.type === "int") {
    return scaledText(value, definition.scale);
  }
  return typeof value === "boolean" ? (value ? m.yes : m.no) : String(value);
}
export function trackLabel(rules: Rules, id: string) {
  return rules.tracks.find((track) => track.id === id)?.name ?? id;
}
export function outcomeTone(outcome: Outcome) {
  return outcome.status === "accepted"
    ? "good"
    : outcome.status === "waitlist"
      ? "wait"
      : "neutral";
}
export function OutcomeTable({
  outcomes,
  attributes,
  leaves,
}: {
  outcomes: Outcome[];
  attributes: Rules["attributes"];
  leaves: Record<string, Leaf>;
}) {
  return (
    <Table
      label={m.publicResult}
      headers={[
        m.ticket,
        m.rank,
        m.decision,
        ...attributes.map((attr) => attr.key),
      ]}
    >
      {outcomes.map((o) => (
        <tr key={o.ticket}>
          <td>
            <code>{o.ticket}</code>
          </td>
          <td>{"rank" in o ? o.rank : m.rankUnavailable}</td>
          <td>
            <Badge tone={outcomeTone(o)}>{m[o.status]}</Badge>
          </td>
          {attributes.map((attr) => (
            <td key={attr.key}>
              {leaves[o.ticket] &&
                attrText(leaves[o.ticket].attrs[attr.key], attr)}
            </td>
          ))}
        </tr>
      ))}
    </Table>
  );
}
