// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Vassel Goleyu

import { messages as m } from "../i18n";
import { Button, Card, Input, Select, Textarea } from "../ui/components";
import type { Predicate, RankKey } from "../verify/model";
import type { Zone } from "./api";
import {
  change,
  move,
  remove,
  newTrack,
  alternatives,
  type Draft,
  type DraftAttribute,
  type Track,
} from "./draft";
import { dateText, roundTime, scheduleFields, type Schedule } from "./time";

export type FieldError = (path: string) => string | undefined;
const noError: FieldError = () => undefined;
const num = (s: string) => (s.trim() === "" ? NaN : Number(s));
const value = (n: number) => (Number.isFinite(n) ? n : "");
const scheduleLabels = {
  opens_at: m.opens,
  closes_at: m.closes,
  verification_closes_at: m.reviewEnds,
};
export function ScheduleFields({
  schedule,
  zone,
  update,
  error = noError,
}: {
  schedule: Schedule;
  zone: Zone;
  update: (s: Schedule) => void;
  error?: FieldError;
}) {
  const computed = scheduleFields(schedule, zone),
    round = computed.randomness.round;
  return (
    <div className="stack">
      <div className="grid schedule-fields">
        {(Object.keys(scheduleLabels) as (keyof Schedule)[]).map((key) => (
          <Input
            key={key}
            type="datetime-local"
            step={1}
            required
            label={scheduleLabels[key]}
            value={schedule[key]}
            error={error("/" + key)}
            onChange={(e) => update({ ...schedule, [key]: e.target.value })}
          />
        ))}
      </div>
      <div className="round-note">
        <span>{m.round}</span>
        <strong>
          {round
            ? m.pair(
                round.toLocaleString("id-ID"),
                dateText(roundTime(round), zone),
              )
            : m.pending}
        </strong>
        <small>{m.roundHint}</small>
      </div>
    </div>
  );
}
export function AttributeFields({
  attrs,
  update,
  error,
}: {
  attrs: DraftAttribute[];
  update: (a: DraftAttribute[]) => void;
  error: FieldError;
}) {
  return (
    <Card className="stack">
      <header className="section-head">
        <div>
          <h2>{m.attributes}</h2>
          <p>{m.attrIntro}</p>
        </div>
        <Button
          variant="secondary"
          disabled={attrs.length >= 20}
          onClick={() =>
            update([
              ...attrs,
              { key: "", type: "int", min: 0, max: 100, scale: 1 },
            ])
          }
        >
          {m.addAttr}
        </Button>
      </header>
      {attrs.map((a, i) => {
        const prefix = `/attributes/${i}`,
          set = (next: DraftAttribute) => update(change(attrs, i, next));
        return (
          <div className="subgroup stack" key={i}>
            <div className="grid">
              <Input
                label={m.attrCode}
                error={error(prefix + "/key")}
                value={a.key}
                onChange={(e) => set({ ...a, key: e.target.value })}
              />
              <Select
                label={m.type}
                value={a.type}
                onChange={(e) => {
                  const type = e.target.value;
                  if (type === "int") {
                    set({ key: a.key, type, min: 0, max: 100, scale: 1 });
                  } else if (type === "enum") {
                    set({ key: a.key, type, valuesText: "" });
                  } else {
                    set({ key: a.key, type: "bool" });
                  }
                }}
              >
                <option value="int">{m.int}</option>
                <option value="enum">{m.enum}</option>
                <option value="bool">{m.bool}</option>
              </Select>
            </div>
            {a.type === "int" && (
              <div className="grid three">
                {(["min", "max", "scale"] as const).map((key) => (
                  <Input
                    type="number"
                    key={key}
                    label={m[key]}
                    value={value(a[key])}
                    error={error(prefix + "/" + key) ?? error(prefix)}
                    onChange={(e) => set({ ...a, [key]: num(e.target.value) })}
                  />
                ))}
              </div>
            )}
            {a.type === "enum" && (
              <Textarea
                label={m.values}
                value={a.valuesText}
                onChange={(e) => set({ ...a, valuesText: e.target.value })}
                error={error(prefix + "/values")}
              />
            )}
            <div className="actions">
              <Button variant="ghost" onClick={() => update(remove(attrs, i))}>
                {m.remove}
              </Button>
            </div>
          </div>
        );
      })}
    </Card>
  );
}
export function TrackFields({
  draft,
  update,
  error,
}: {
  draft: Draft;
  update: (t: Track[]) => void;
  error: FieldError;
}) {
  const { tracks, attributes } = draft;
  return (
    <Card className="stack">
      <header className="section-head">
        <div>
          <h2>{m.tracks}</h2>
          <p>{m.trackIntro}</p>
        </div>
        <Button
          variant="secondary"
          disabled={tracks.length >= 20}
          onClick={() => update([...tracks, newTrack()])}
        >
          {m.addTrack}
        </Button>
      </header>
      {tracks.map((t, i) => {
        const prefix = `/tracks/${i}`,
          set = (next: Track) => update(change(tracks, i, next));
        return (
          <div className="track stack" key={i}>
            <div className="section-head">
              <h3>{t.name || m.trackTitle(i + 1)}</h3>
              <div className="actions">
                <Button
                  variant="ghost"
                  disabled={i === 0}
                  onClick={() => update(move(tracks, i, -1))}
                >
                  {m.moveUp}
                </Button>
                <Button
                  variant="ghost"
                  disabled={i === tracks.length - 1}
                  onClick={() => update(move(tracks, i, 1))}
                >
                  {m.moveDown}
                </Button>
                <Button
                  variant="ghost"
                  disabled={tracks.length <= 1}
                  onClick={() => update(remove(tracks, i))}
                >
                  {m.remove}
                </Button>
              </div>
            </div>
            <div className="grid three">
              <Input
                label={m.trackCode}
                error={error(prefix + "/id")}
                value={t.id}
                onChange={(e) => {
                  const id = e.target.value;
                  update(
                    tracks.map((track, j) =>
                      j === i
                        ? { ...t, id }
                        : track.to && track.to === t.id
                          ? { ...track, to: id }
                          : track,
                    ),
                  );
                }}
              />
              <Input
                label={m.trackName}
                error={error(prefix + "/name")}
                value={t.name}
                onChange={(e) => set({ ...t, name: e.target.value })}
              />
              <Input
                type="number"
                label={m.quota}
                error={error(prefix + "/quota")}
                value={value(t.quota)}
                onChange={(e) => set({ ...t, quota: num(e.target.value) })}
              />
            </div>
            <Select
              label={m.overflow}
              value={t.to}
              error={error("/overflow/" + t.id) ?? error("/overflow")}
              onChange={(e) => set({ ...t, to: e.target.value })}
            >
              <option value="">{m.none}</option>
              {t.to &&
                !tracks.slice(i + 1).some((track) => track.id === t.to) && (
                  <option value={t.to}>{t.to}</option>
                )}
              {tracks
                .slice(i + 1)
                .filter((track) => track.id)
                .map((track, index) => (
                  <option key={index} value={track.id}>
                    {track.name || track.id}
                  </option>
                ))}
            </Select>
            <details open={t.checks.length > 0 || undefined}>
              <summary>{m.eligibility}</summary>
              <div className="stack inset">
                {t.checks.map((check, j) => {
                  const path = `/eligibility/${t.id}/${j}`,
                    attr = attributes.find((a) => a.key === check.attr);
                  const patch = (next: typeof check) =>
                    set({ ...t, checks: change(t.checks, j, next) });
                  return (
                    <div className="subgroup stack" key={j}>
                      <div className="grid">
                        <AttributeSelect
                          attrs={attributes}
                          value={check.attr}
                          error={error(path + "/attr")}
                          update={(attr) =>
                            patch({ attr, op: "==", value: "" })
                          }
                        />
                        <Select
                          label={m.operator}
                          value={check.op}
                          error={error(path + "/op")}
                          onChange={(e) =>
                            patch({
                              ...check,
                              op: e.target.value as Predicate["op"],
                              value: "",
                            })
                          }
                        >
                          <option value="==">{m.equal}</option>
                          <option value=">=" disabled={attr?.type !== "int"}>
                            {m.greater}
                          </option>
                          <option value="<=" disabled={attr?.type !== "int"}>
                            {m.less}
                          </option>
                          <option value="in">{m.in}</option>
                        </Select>
                      </div>
                      {check.op === "in" ? (
                        <Textarea
                          label={m.values}
                          value={check.value}
                          error={error(path + "/value")}
                          onChange={(e) =>
                            patch({ ...check, value: e.target.value })
                          }
                        />
                      ) : attr?.type === "bool" || attr?.type === "enum" ? (
                        <Select
                          label={m.target}
                          value={check.value}
                          error={error(path + "/value")}
                          onChange={(e) =>
                            patch({ ...check, value: e.target.value })
                          }
                        >
                          <option value="">{m.choose}</option>
                          {attr.type === "bool" ? (
                            <>
                              <option value="true">{m.yes}</option>
                              <option value="false">{m.no}</option>
                            </>
                          ) : (
                            alternatives(attr.valuesText).map((v) => (
                              <option key={v} value={v}>
                                {v}
                              </option>
                            ))
                          )}
                        </Select>
                      ) : (
                        <Input
                          label={m.target}
                          value={check.value}
                          error={error(path + "/value")}
                          type={attr?.type === "int" ? "number" : "text"}
                          onChange={(e) =>
                            patch({ ...check, value: e.target.value })
                          }
                        />
                      )}
                      <div className="actions">
                        <Button
                          variant="ghost"
                          onClick={() =>
                            set({ ...t, checks: remove(t.checks, j) })
                          }
                        >
                          {m.remove}
                        </Button>
                      </div>
                    </div>
                  );
                })}
                <div className="actions">
                  <Button
                    variant="secondary"
                    onClick={() =>
                      set({
                        ...t,
                        checks: [
                          ...t.checks,
                          { attr: "", op: "==", value: "" },
                        ],
                      })
                    }
                  >
                    {m.addPredicate}
                  </Button>
                </div>
              </div>
            </details>
            <details open={t.ranks.length > 0 || undefined}>
              <summary>{m.ranking}</summary>
              <div className="stack inset">
                {t.ranks.map((rank, j) => {
                  const path = `/ranking/${t.id}/${j}`,
                    patch = (next: RankKey) =>
                      set({ ...t, ranks: change(t.ranks, j, next) });
                  return (
                    <div className="subgroup stack" key={j}>
                      <div className="grid">
                        <AttributeSelect
                          attrs={attributes.filter((a) => a.type === "int")}
                          value={rank.attr}
                          error={error(path + "/attr")}
                          update={(attr) => patch({ ...rank, attr })}
                        />
                        <Select
                          label={m.direction}
                          value={rank.dir}
                          error={error(path + "/dir")}
                          onChange={(e) =>
                            patch({
                              ...rank,
                              dir: e.target.value as RankKey["dir"],
                            })
                          }
                        >
                          <option value="desc">{m.desc}</option>
                          <option value="asc">{m.asc}</option>
                        </Select>
                      </div>
                      <div className="actions">
                        <Button
                          variant="ghost"
                          disabled={j === 0}
                          onClick={() =>
                            set({ ...t, ranks: move(t.ranks, j, -1) })
                          }
                        >
                          {m.moveUp}
                        </Button>
                        <Button
                          variant="ghost"
                          disabled={j === t.ranks.length - 1}
                          onClick={() =>
                            set({ ...t, ranks: move(t.ranks, j, 1) })
                          }
                        >
                          {m.moveDown}
                        </Button>
                        <Button
                          variant="ghost"
                          onClick={() =>
                            set({ ...t, ranks: remove(t.ranks, j) })
                          }
                        >
                          {m.remove}
                        </Button>
                      </div>
                    </div>
                  );
                })}
                <div className="actions">
                  <Button
                    variant="secondary"
                    onClick={() =>
                      set({
                        ...t,
                        ranks: [...t.ranks, { attr: "", dir: "desc" }],
                      })
                    }
                  >
                    {m.addRank}
                  </Button>
                </div>
              </div>
            </details>
          </div>
        );
      })}
    </Card>
  );
}
function AttributeSelect({
  attrs,
  value,
  error,
  update,
}: {
  attrs: DraftAttribute[];
  value: string;
  error?: string;
  update: (v: string) => void;
}) {
  return (
    <Select
      label={m.attrCode}
      value={value}
      error={error}
      onChange={(e) => update(e.target.value)}
    >
      <option value="">{m.choose}</option>
      {value && !attrs.some((a) => a.key === value) && (
        <option value={value}>{value}</option>
      )}
      {attrs
        .filter((a) => a.key)
        .map((a, i) => (
          <option key={i} value={a.key}>
            {a.key}
          </option>
        ))}
    </Select>
  );
}
