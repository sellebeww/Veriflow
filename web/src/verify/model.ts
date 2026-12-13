// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Vassel Goleyu

export type AttributeValue = number | string | boolean;
export type Attributes = Record<string, AttributeValue>;
export type Attribute =
  | { key: string; type: "int"; min: number; max: number; scale: number }
  | { key: string; type: "enum"; values: string[] }
  | { key: string; type: "bool" };
export type Predicate =
  | { attr: string; op: ">=" | "<="; value: number }
  | { attr: string; op: "=="; value: AttributeValue }
  | { attr: string; op: "in"; value: AttributeValue[] };
export type RankKey = { attr: string; dir: "asc" | "desc" };
export type RoundRef = { chain_hash: string; round: number };
export type RoundValue = RoundRef & { randomness: string };
export type RoundProof = RoundValue & { signature: string };
export type Rules = {
  v: 1;
  sel: string;
  public_key: string;
  tracks: { id: string; name: string; quota: number }[];
  order: string[];
  overflow: Record<string, string>;
  attributes: Attribute[];
  eligibility: Record<string, Predicate[]>;
  ranking: Record<string, RankKey[]>;
  reasons: string[];
  opens_at: number;
  closes_at: number;
  verification_closes_at: number;
  randomness: RoundRef;
};
export type Leaf = {
  v: 1;
  sel: string;
  ticket: string;
  seq: number;
  track: string;
  attrs: Attributes;
  owner: string;
  at: number;
};
export type Decision = {
  v: 1;
  sel: string;
  seq: number;
  ticket: string;
  decision: "disqualify" | "reinstate";
  reason: string;
  at: number;
};
type Anchor = { chain: string; round: number; randomness: string };
type CommitmentBase = {
  v: 1;
  sel: string;
  root: string;
  count: number;
  rules: string;
  anchor: Anchor;
};
export type Commitment =
  | (CommitmentBase & { kind: "entries" })
  | (CommitmentBase & { kind: "decisions"; entries_root: string });
export type Result = {
  v: 1;
  sel: string;
  entries_root: string;
  decisions_root: string;
  rules_hash: string;
  result_hash: string;
  randomness: RoundValue;
};
type OutcomeBase = { ticket: string; track: string; tie_used: boolean };
export type Outcome = OutcomeBase &
  (
    | { status: "accepted"; rank: number }
    | { status: "waitlist"; rank: number; waitlist_position: number }
    | { status: "ineligible"; failed_predicate: number }
    | { status: "disqualified"; reason: string }
  );
export type Signature<T> = { payload: T; signature: string };
export type Receipt = {
  v: 1;
  sel: string;
  ticket: string;
  seq: number;
  leaf: string;
  at: number;
};
export type ReceiptFile = {
  receipt: Signature<Receipt>;
  leaf: Leaf;
  secret: string;
};
export type InclusionProof = { index: number; count: number; path: string[] };
export type Bundle = {
  v: 1;
  sel: string;
  rules: Signature<Rules>;
  entries: Leaf[];
  decisions: Decision[];
  commitments: {
    entries: Signature<Commitment>;
    decisions: Signature<Commitment>;
  };
  result: Signature<Result> & { outcomes: Outcome[] };
  rounds: RoundProof[];
};
