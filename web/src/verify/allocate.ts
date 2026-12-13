// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Vassel Goleyu

import { compareBytes, concatBytes, hexToBytes, isHex, sha256 } from "./crypto";
import { insist, integer, object } from "./issues";
import type {
  AttributeValue,
  Decision,
  Leaf,
  Outcome,
  Predicate,
  RankKey,
} from "./model";
import {
  checkAttributes,
  MAX_ENTRIES,
  prepareRules,
  type Prepared,
} from "./rules";

type Candidate = {
  entry: Leaf;
  primary: number[];
  tie?: { hash: Uint8Array; ticket: Uint8Array };
};
export type AllocationProgress = (processed: number, total: number) => void;

function passes(predicate: Predicate, value: AttributeValue): boolean {
  switch (predicate.op) {
    case "==":
      return value === predicate.value;
    case "in":
      return predicate.value.includes(value);
    case ">=":
      return typeof value === "number" && value >= predicate.value;
    case "<=":
      return typeof value === "number" && value <= predicate.value;
  }
}

function comparePrimary(
  keys: readonly RankKey[],
  left: Candidate,
  right: Candidate,
): number {
  for (let i = 0; i < keys.length; i++) {
    if (left.primary[i] !== right.primary[i]) {
      const ascending = left.primary[i] < right.primary[i] ? -1 : 1;
      return keys[i].dir === "asc" ? ascending : -ascending;
    }
  }
  return 0;
}

function tieKey(candidate: Candidate, randomness: Uint8Array) {
  if (candidate.tie === undefined) {
    const ticket = hexToBytes(candidate.entry.ticket);
    candidate.tie = { ticket, hash: sha256(concatBytes(randomness, ticket)) };
  }
  return candidate.tie;
}

export function allocatePrepared(
  prepared: Prepared,
  entries: readonly Leaf[],
  decisions: readonly Decision[],
  randomness: Uint8Array,
  progress?: AllocationProgress,
): Outcome[] {
  const { rules } = prepared;
  const last = new Map<string, Decision>();
  for (const decision of decisions) {
    if (decision.seq > (last.get(decision.ticket)?.seq ?? 0)) {
      last.set(decision.ticket, decision);
    }
  }

  const buckets = new Map<string, Candidate[]>();
  const outcomes = new Map<number, Outcome>();
  const seats = new Map(prepared.tracks);
  const ranking = new Map<string, RankKey[]>();
  for (const track of rules.order) {
    buckets.set(track, []);
    const seen = new Set<string>();
    ranking.set(
      track,
      rules.ranking[track].filter(({ attr }) => {
        if (seen.has(attr)) {
          return false;
        }
        seen.add(attr);
        return true;
      }),
    );
  }
  let processed = 0;
  progress?.(0, entries.length * 2);
  for (const entry of entries) {
    const { ticket, track } = entry;
    const decision = last.get(ticket);
    if (decision?.decision === "disqualify") {
      outcomes.set(entry.seq, {
        ticket,
        track,
        tie_used: false,
        status: "disqualified",
        reason: decision.reason,
      });
    } else {
      const failure = rules.eligibility[track].findIndex(
        (p) => !passes(p, entry.attrs[p.attr]),
      );
      if (failure >= 0) {
        outcomes.set(entry.seq, {
          ticket,
          track,
          tie_used: false,
          status: "ineligible",
          failed_predicate: failure,
        });
      } else {
        const primary = ranking
          .get(track)!
          .map(({ attr }) => entry.attrs[attr] as number);
        buckets.get(track)!.push({ entry, primary });
      }
    }
    processed++;
    if (processed % 1024 === 0) {
      progress?.(processed, entries.length * 2);
    }
  }

  for (const track of rules.order) {
    const keys = ranking.get(track)!;
    const candidates = buckets.get(track)!;
    candidates.sort((a, b) => {
      const primary = comparePrimary(keys, a, b);
      if (primary !== 0) {
        return primary;
      }
      const left = tieKey(a, randomness);
      const right = tieKey(b, randomness);
      return (
        compareBytes(left.hash, right.hash) ||
        compareBytes(left.ticket, right.ticket)
      );
    });
    const capacity = seats.get(track)!;
    const accepted = Math.min(capacity, candidates.length);
    candidates.forEach((candidate, i) => {
      const { seq, ticket } = candidate.entry;
      const rank = i + 1;
      const tie_used =
        (i > 0 && comparePrimary(keys, candidate, candidates[i - 1]) === 0) ||
        (rank < candidates.length &&
          comparePrimary(keys, candidate, candidates[rank]) === 0);
      const base = { track, ticket, rank, tie_used };
      const outcome: Outcome =
        rank <= accepted
          ? { ...base, status: "accepted" }
          : { ...base, status: "waitlist", waitlist_position: rank - accepted };
      outcomes.set(seq, outcome);
    });
    if (Object.hasOwn(rules.overflow, track)) {
      const destination = rules.overflow[track];
      seats.set(destination, seats.get(destination)! + (capacity - accepted));
    }
    processed += candidates.length;
    progress?.(processed, entries.length * 2);
  }
  progress?.(entries.length * 2, entries.length * 2);
  return [...outcomes.keys()]
    .sort((a, b) => a - b)
    .map((sequence) => outcomes.get(sequence)!);
}

export function allocate(
  rules: unknown,
  entries: readonly Leaf[],
  decisions: readonly Decision[],
  randomness: Uint8Array,
): Outcome[] {
  const prepared = prepareRules(rules);
  insist(
    randomness instanceof Uint8Array && randomness.length === 32,
    "allocation_randomness",
    "/randomness",
  );
  insist(
    Array.isArray(entries) && entries.length <= MAX_ENTRIES,
    "entry_invalid",
    "/entries",
  );
  const tickets = new Set<string>();
  const sequences = new Set<number>();
  for (const [i, entry] of entries.entries()) {
    const path = `/entries/${i}`;
    object(entry, "entry_invalid", path);
    insist(
      isHex(entry.ticket, 16) && !tickets.has(entry.ticket),
      "entry_invalid",
      path + "/ticket",
    );
    insist(
      integer(entry.seq, 1) && !sequences.has(entry.seq),
      "entry_invalid",
      path + "/seq",
    );
    checkAttributes(prepared, entry.track, entry.attrs, path);
    tickets.add(entry.ticket);
    sequences.add(entry.seq);
  }
  insist(Array.isArray(decisions), "decision_invalid", "/decisions");
  sequences.clear();
  for (const [i, decision] of decisions.entries()) {
    const path = `/decisions/${i}`;
    object(decision, "decision_invalid", path);
    insist(tickets.has(decision.ticket), "decision_invalid", path + "/ticket");
    insist(
      integer(decision.seq, 1) && !sequences.has(decision.seq),
      "decision_invalid",
      path + "/seq",
    );
    insist(
      decision.decision === "disqualify" || decision.decision === "reinstate",
      "decision_invalid",
      path + "/decision",
    );
    insist(
      prepared.reasons.has(decision.reason),
      "decision_invalid",
      path + "/reason",
    );
    sequences.add(decision.seq);
  }
  return allocatePrepared(prepared, entries, decisions, randomness);
}
