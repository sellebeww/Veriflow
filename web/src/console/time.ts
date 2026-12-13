// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Vassel Goleyu

import { messages as m } from "../i18n";
import { quicknet, roundAtOrAfter } from "../verify/drand";
import type { Zone } from "./api";

const offset = {
  "Asia/Jakarta": 7,
  "Asia/Makassar": 8,
  "Asia/Jayapura": 9,
  UTC: 0,
};
export const zones = Object.keys(offset) as Zone[];
export type Schedule = {
  opens_at: string;
  closes_at: string;
  verification_closes_at: string;
};
export function unix(value: string, zone: Zone): number {
  if (!/^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}(?::\d{2})?$/.test(value)) {
    return NaN;
  }
  const utc = Date.parse(value + "Z");
  if (
    !Number.isFinite(utc) ||
    new Date(utc).toISOString().slice(0, value.length) !== value
  ) {
    return NaN;
  }
  return utc / 1000 - offset[zone] * 3600;
}
export function local(seconds: number, zone: Zone): string {
  return new Date((seconds + offset[zone] * 3600) * 1000)
    .toISOString()
    .slice(0, seconds % 60 === 0 ? 16 : 19);
}
export function dateText(seconds: number, zone: Zone): string {
  return new Intl.DateTimeFormat("id-ID", {
    dateStyle: "medium",
    timeStyle: "medium",
    timeZone: zone,
  }).format(seconds * 1000);
}
export function defaultSchedule(zone: Zone, now = Date.now()): Schedule {
  const open = Math.ceil(now / 3600000) * 3600 + 3600;
  return {
    opens_at: local(open, zone),
    closes_at: local(open + 86400, zone),
    verification_closes_at: local(open + 172800, zone),
  };
}
export function scheduleFields(schedule: Schedule, zone: Zone) {
  const ends = unix(schedule.verification_closes_at, zone);
  return {
    opens_at: unix(schedule.opens_at, zone),
    closes_at: unix(schedule.closes_at, zone),
    verification_closes_at: ends,
    randomness: {
      chain_hash: quicknet.chainHash,
      round: roundAtOrAfter(ends + 60) ?? 0,
    },
  };
}
export function roundTime(round: number) {
  return quicknet.genesis + (round - 1) * quicknet.period;
}
export function countdown(seconds: number) {
  const left = Math.max(0, seconds);
  return m.countdown(
    Math.floor(left / 86400),
    Math.floor(left / 3600) % 24,
    Math.floor(left / 60) % 60,
    left % 60,
  );
}
