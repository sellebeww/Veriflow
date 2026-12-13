// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Vassel Goleyu

import { useEffect, useMemo, useState, type FormEvent } from "react";
import { messages as m } from "../i18n";
import type { Summary } from "../console/api";
import { Button, Card, Flash, Input, Select, Table } from "../ui/components";
import type { Leaf, Outcome } from "../verify/model";
import { PublicAPI, errorText } from "./api";
import {
  attrText,
  Heading,
  OutcomeTable,
  trackLabel,
  url,
} from "./presentation";

export function EntriesPage({
  summary,
  api,
}: {
  summary: Summary;
  api: PublicAPI;
}) {
  const [rows, setRows] = useState<Leaf[]>();
  const [cursor, setCursor] = useState([0]);
  const [next, setNext] = useState<number>();
  const [input, setInput] = useState("");
  const [ticket, setTicket] = useState("");
  const [failure, setFailure] = useState("");
  const [invalid, setInvalid] = useState(false);
  const [generation, reload] = useState(0);
  const ready = Boolean(summary.entries_commitment);
  const after = cursor.at(-1)!;
  useEffect(() => {
    if (!ready) {
      return;
    }
    let alive = true;
    void api
      .entries(summary.slug, after, ticket || undefined)
      .then((data) => {
        if (alive) {
          setRows(data.items);
          setNext(data.next_after);
        }
      })
      .catch((e) => {
        if (alive) {
          setFailure(errorText(e));
        }
      });
    return () => {
      alive = false;
    };
  }, [api, summary.slug, ready, after, ticket, generation]);
  function load() {
    setRows(undefined);
    setFailure("");
    setNext(undefined);
    reload((n) => n + 1);
  }
  function search(e: FormEvent) {
    e.preventDefault();
    const value = input.trim().toLowerCase();
    if (!/^[a-f0-9]{32}$/.test(value)) {
      setInvalid(true);
      return;
    }
    setInvalid(false);
    setCursor([0]);
    setTicket(value);
    load();
  }
  const r = summary.rules.payload;
  return (
    <div className="stack">
      <Heading summary={summary} title={m.publicEntries} />
      {!ready ? (
        <Flash tone="wait">{m.entriesWaiting}</Flash>
      ) : (
        <Card className="stack">
          <form className="inline-form" onSubmit={search}>
            <Input
              label={m.ticket}
              value={input}
              maxLength={40}
              error={invalid ? m.ticketInvalid : undefined}
              onChange={(e) => {
                setInput(e.target.value);
                setInvalid(false);
              }}
            />
            <Button type="submit">{m.search}</Button>
            {ticket && (
              <Button
                variant="secondary"
                onClick={() => {
                  setTicket("");
                  setInput("");
                  setCursor([0]);
                  load();
                }}
              >
                {m.clearSearch}
              </Button>
            )}
          </form>
          {failure ? (
            <Flash tone="bad">
              {failure}
              <Button variant="ghost" onClick={load}>
                {m.retry}
              </Button>
            </Flash>
          ) : !rows ? (
            <p role="status">{m.loading}</p>
          ) : rows.length === 0 ? (
            <p>{m.noEntries}</p>
          ) : (
            <Table
              label={m.publicEntries}
              headers={[
                m.ticket,
                m.trackName,
                ...r.attributes.map((attr) => attr.key),
              ]}
            >
              {rows.map((leaf) => (
                <tr key={leaf.ticket}>
                  <td>
                    <code>{leaf.ticket}</code>
                  </td>
                  <td>{trackLabel(r, leaf.track)}</td>
                  {r.attributes.map((attr) => (
                    <td key={attr.key}>
                      {attrText(leaf.attrs[attr.key], attr)}
                    </td>
                  ))}
                </tr>
              ))}
            </Table>
          )}
          {!ticket && (
            <div className="actions">
              {cursor.length > 1 && (
                <Button
                  variant="secondary"
                  onClick={() => {
                    setCursor(cursor.slice(0, -1));
                    load();
                  }}
                >
                  {m.pageBefore}
                </Button>
              )}
              {next !== undefined && (
                <Button
                  variant="secondary"
                  onClick={() => {
                    setCursor([...cursor, next]);
                    load();
                  }}
                >
                  {m.pageAfter}
                </Button>
              )}
            </div>
          )}
        </Card>
      )}
    </div>
  );
}

export function ResultsPage({
  summary,
  api,
}: {
  summary: Summary;
  api: PublicAPI;
}) {
  const [rows, setRows] = useState<Outcome[]>();
  const [error, setError] = useState("");
  const [track, setTrack] = useState(summary.rules.payload.order[0]);
  const [page, setPage] = useState(0);
  const [generation, reload] = useState(0);
  const published = summary.status === "executed";
  useEffect(() => {
    if (!published) {
      return;
    }
    let alive = true;
    void api
      .result(summary.slug)
      .then((result) => {
        if (alive) {
          setRows(result.outcomes);
        }
      })
      .catch((e) => {
        if (alive) {
          setError(errorText(e));
        }
      });
    return () => {
      alive = false;
    };
  }, [published, api, summary.slug, generation]);
  const limit = 50;
  const trackRows = useMemo(
    () =>
      rows
        ?.filter((row) => row.track === track)
        .sort(
          (a, b) =>
            ("rank" in a ? a.rank : Infinity) -
            ("rank" in b ? b.rank : Infinity),
        ),
    [rows, track],
  );
  const shown = useMemo(
    () => trackRows?.slice(page * limit, (page + 1) * limit),
    [trackRows, page],
  );
  const [leaves, setLeaves] = useState<Record<string, Leaf>>({});
  const [attributesError, setAttributesError] = useState("");
  useEffect(() => {
    if (!shown?.length || !summary.rules.payload.attributes.length) {
      return;
    }
    let active = true;
    setLeaves({});
    setAttributesError("");
    void api
      .entriesForTickets(
        summary.slug,
        shown.map((row) => row.ticket),
      )
      .then((data) => {
        if (active) {
          setLeaves(
            Object.fromEntries(data.items.map((leaf) => [leaf.ticket, leaf])),
          );
        }
      })
      .catch((e) => {
        if (active) {
          setAttributesError(errorText(e));
        }
      });
    return () => {
      active = false;
    };
  }, [api, summary.slug, summary.rules.payload.attributes.length, shown]);
  return (
    <div className="stack">
      <Heading summary={summary} title={m.publicResult} />
      {!published ? (
        <Flash tone="wait">{m.resultWaiting}</Flash>
      ) : (
        <Card className="stack">
          <Select
            label={m.selectTrack}
            value={track}
            onChange={(e) => {
              setTrack(e.target.value);
              setPage(0);
            }}
          >
            {summary.rules.payload.tracks.map((t) => (
              <option key={t.id} value={t.id}>
                {t.name}
              </option>
            ))}
          </Select>
          {error ? (
            <Flash tone="bad">
              {error}
              <Button
                variant="ghost"
                onClick={() => {
                  setError("");
                  reload((n) => n + 1);
                }}
              >
                {m.retry}
              </Button>
            </Flash>
          ) : !trackRows ? (
            <p role="status">{m.loading}</p>
          ) : trackRows.length === 0 ? (
            <p>{m.noEntries}</p>
          ) : (
            <OutcomeTable
              outcomes={shown ?? []}
              leaves={leaves}
              attributes={summary.rules.payload.attributes}
            />
          )}
          {attributesError && <Flash tone="wait">{attributesError}</Flash>}
          <div className="actions">
            {page > 0 && (
              <Button variant="secondary" onClick={() => setPage(page - 1)}>
                {m.pageBefore}
              </Button>
            )}
            {trackRows && trackRows.length > (page + 1) * limit && (
              <Button variant="secondary" onClick={() => setPage(page + 1)}>
                {m.pageAfter}
              </Button>
            )}
            <a
              className="button button-ghost"
              href={url(summary.slug, "proof")}
            >
              {m.publicProof}
            </a>
          </div>
        </Card>
      )}
    </div>
  );
}
