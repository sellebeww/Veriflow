// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Vassel Goleyu

import { messages as m } from "../i18n";
import type {
  Attribute,
  AttributeValue,
  Predicate,
  RankKey,
  Rules,
} from "../verify/model";
import { validateRules } from "../verify/rules";
import type { Selection } from "./api";
import { local, scheduleFields, type Schedule } from "./time";

export type Track = Rules["tracks"][number] & {
  to: string;
  checks: Check[];
  ranks: RankKey[];
};
type Check = { attr: string; op: Predicate["op"]; value: string };
export type DraftAttribute =
  | Exclude<Attribute, { type: "enum" }>
  | { key: string; type: "enum"; valuesText: string };
export const alternatives = (text: string) =>
  text.split("\n").filter((line) => line.length > 0);

export type Draft = {
  tracks: Track[];
  attributes: DraftAttribute[];
  reasons: string;
  schedule: Schedule;
};
export const lines = (value: string) =>
  value
    .split("\n")
    .map((v) => v.trim())
    .filter(Boolean);
export const newTrack = (name = ""): Track => ({
  id: "",
  name,
  quota: 1,
  to: "",
  checks: [],
  ranks: [],
});
export const emptyDraft = (schedule: Schedule): Draft => ({
  tracks: [{ ...newTrack(m.demoTrack), id: "umum" }],
  attributes: [],
  reasons: "",
  schedule,
});
const scalar = (value: string, attr?: DraftAttribute): AttributeValue => {
  if (attr?.type === "int") {
    return value.trim() === "" ? NaN : Number(value);
  }
  if (attr?.type === "bool") {
    return value === "true" ? true : value === "false" ? false : value;
  }
  return value;
};
export function change<T>(list: T[], index: number, value: T) {
  return list.map((item, i) => (i === index ? value : item));
}
export function remove<T>(list: T[], index: number) {
  return list.filter((_, i) => i !== index);
}
export function move<T>(list: T[], index: number, delta: number) {
  const result = list.slice(),
    next = index + delta;
  if (next >= 0 && next < result.length) {
    [result[index], result[next]] = [result[next], result[index]];
  }
  return result;
}
export function toDraft(r: Rules, s: Selection): Draft {
  return {
    tracks: r.order.map((id) => {
      const t = r.tracks.find((t) => t.id === id)!;
      return {
        ...t,
        to: r.overflow[id] ?? "",
        checks: r.eligibility[id].map((p) => ({
          ...p,
          value: Array.isArray(p.value) ? p.value.join("\n") : String(p.value),
        })),
        ranks: r.ranking[id],
      };
    }),
    attributes: r.attributes.map((a) =>
      a.type === "enum"
        ? { type: a.type, key: a.key, valuesText: a.values.join("\n") }
        : a,
    ),
    reasons: r.reasons.join("\n"),
    schedule: {
      opens_at: local(r.opens_at, s.time_zone),
      closes_at: local(r.closes_at, s.time_zone),
      verification_closes_at: local(r.verification_closes_at, s.time_zone),
    },
  };
}
export function rulesFrom(d: Draft, s: Selection) {
  return {
    v: 1,
    sel: s.id,
    public_key: s.public_key,
    tracks: d.tracks.map(({ id, name, quota }) => ({ id, name, quota })),
    order: d.tracks.map((t) => t.id),
    overflow: Object.fromEntries(
      d.tracks.filter((t) => t.to).map((t) => [t.id, t.to]),
    ),
    attributes: d.attributes.map((a) =>
      a.type === "enum"
        ? { type: a.type, key: a.key, values: alternatives(a.valuesText) }
        : a,
    ),
    eligibility: Object.fromEntries(
      d.tracks.map((t) => [
        t.id,
        t.checks.map((p) => {
          const attr = d.attributes.find((a) => a.key === p.attr);
          return {
            ...p,
            value:
              p.op === "in"
                ? (attr?.type === "enum"
                    ? alternatives(p.value)
                    : lines(p.value)
                  ).map((v) => scalar(v, attr))
                : scalar(p.value, attr),
          };
        }),
      ]),
    ),
    ranking: Object.fromEntries(d.tracks.map((t) => [t.id, t.ranks])),
    reasons: lines(d.reasons),
    ...scheduleFields(d.schedule, s.time_zone),
  };
}
export function validated(
  d: Draft,
  s: Selection,
): { rules?: Rules; error?: unknown } {
  try {
    return { rules: validateRules(rulesFrom(d, s)) };
  } catch (error) {
    return { error };
  }
}
