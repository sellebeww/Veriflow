// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Vassel Goleyu

import { canonicalBytes, CanonicalError } from "./canonical";
import { isHex } from "./crypto";
import { quicknet, roundAtOrAfter } from "./drand";
import {
  array,
  fields,
  identifier,
  insist,
  integer,
  object,
  pointer,
  type Code,
} from "./issues";
import type { Attribute, AttributeValue, Rules } from "./model";

export const MAX_ENTRIES = 50_000;

export type Prepared = {
  rules: Rules;
  tracks: ReadonlyMap<string, number>;
  attributes: ReadonlyMap<string, Attribute>;
  enumValues: ReadonlyMap<string, ReadonlySet<string>>;
  reasons: ReadonlySet<string>;
};

function rulesCheck(condition: unknown, path: string): asserts condition {
  insist(condition, "rules_invalid", path);
}

function readAttributes(value: unknown, path: string) {
  const definitions = array(value, "rules_invalid", path);
  rulesCheck(definitions.length <= 20, path);
  const attributes = new Map<string, Attribute>();
  const enumValues = new Map<string, ReadonlySet<string>>();
  definitions.forEach((definition, i) => {
    const where = `${path}/${i}`;
    const a = object(definition, "rules_invalid", where);
    rulesCheck(identifier(a.key) && !attributes.has(a.key), where + "/key");
    switch (a.type) {
      case "int":
        fields(
          a,
          ["key", "type", "min", "max", "scale"],
          "rules_invalid",
          where,
        );
        rulesCheck(integer(a.min, -Number.MAX_SAFE_INTEGER), where + "/min");
        rulesCheck(integer(a.max, a.min), where + "/max");
        rulesCheck(integer(a.scale, 1), where + "/scale");
        break;
      case "enum": {
        fields(a, ["key", "type", "values"], "rules_invalid", where);
        const items = array(a.values, "rules_invalid", where + "/values");
        const options = new Set<string>();
        rulesCheck(items.length > 0, where + "/values");
        items.forEach((item, j) => {
          rulesCheck(
            typeof item === "string" && !options.has(item),
            `${where}/values/${j}`,
          );
          options.add(item);
        });
        enumValues.set(a.key, options);
        break;
      }
      case "bool":
        fields(a, ["key", "type"], "rules_invalid", where);
        break;
      default:
        rulesCheck(false, where + "/type");
    }
    attributes.set(a.key, a as Attribute);
  });
  return { attributes, enumValues };
}

function allowed(
  value: unknown,
  definition: Attribute,
  enumValues: Prepared["enumValues"],
): value is AttributeValue {
  switch (definition.type) {
    case "int":
      return integer(value, definition.min) && value <= definition.max;
    case "bool":
      return typeof value === "boolean";
    case "enum":
      return (
        typeof value === "string" &&
        enumValues.get(definition.key)?.has(value) === true
      );
  }
}

function readTracks(value: unknown, path: string) {
  const input = array(value, "rules_invalid", path);
  rulesCheck(input.length > 0 && input.length <= 20, path);
  const tracks = new Map<string, number>();
  let total = 0;
  input.forEach((value, i) => {
    const where = `${path}/${i}`;
    const { id, name, quota } = fields(
      value,
      ["id", "name", "quota"],
      "rules_invalid",
      where,
    );
    rulesCheck(identifier(id) && !tracks.has(id), where + "/id");
    rulesCheck(typeof name === "string" && name.length > 0, where + "/name");
    rulesCheck(
      integer(quota) && quota <= Number.MAX_SAFE_INTEGER - total,
      where + "/quota",
    );
    total += quota;
    tracks.set(id, quota);
  });
  return tracks;
}

function trackOrder(
  order: unknown,
  overflow: unknown,
  tracks: Prepared["tracks"],
  path: string,
) {
  const list = array(order, "rules_invalid", path + "/order");
  rulesCheck(list.length === tracks.size, path + "/order");
  const position = new Map<string, number>();
  list.forEach((id, i) => {
    rulesCheck(
      typeof id === "string" && tracks.has(id) && !position.has(id),
      `${path}/order/${i}`,
    );
    position.set(id, i);
  });
  for (const [from, to] of Object.entries(
    object(overflow, "rules_invalid", path + "/overflow"),
  )) {
    const source = position.get(from);
    const destination = typeof to === "string" ? position.get(to) : undefined;
    rulesCheck(
      source !== undefined && destination !== undefined && source < destination,
      `${path}/overflow/${pointer(from)}`,
    );
  }
}

function predicatesByTrack(
  eligibility: unknown,
  tracks: Prepared["tracks"],
  attributes: Prepared["attributes"],
  enumValues: Prepared["enumValues"],
  path: string,
) {
  const all = fields(eligibility, [...tracks.keys()], "rules_invalid", path);
  for (const [id, list] of Object.entries(all)) {
    const where = `${path}/${pointer(id)}`;
    array(list, "rules_invalid", where).forEach((value, i) => {
      const location = `${where}/${i}`;
      const {
        attr,
        op,
        value: operand,
      } = fields(value, ["attr", "op", "value"], "rules_invalid", location);
      const definition =
        typeof attr === "string" ? attributes.get(attr) : undefined;
      rulesCheck(definition, location + "/attr");
      if (op === "in") {
        const items = array(operand, "rules_invalid", location + "/value");
        rulesCheck(items.length > 0, location + "/value");
        items.forEach((item, j) =>
          rulesCheck(
            allowed(item, definition, enumValues),
            `${location}/value/${j}`,
          ),
        );
        return;
      }
      rulesCheck(
        op === "==" ||
          ((op === ">=" || op === "<=") && definition.type === "int"),
        location + "/op",
      );
      rulesCheck(allowed(operand, definition, enumValues), location + "/value");
    });
  }
}

function rankingByTrack(
  ranking: unknown,
  tracks: Prepared["tracks"],
  attributes: Prepared["attributes"],
  path: string,
) {
  const all = fields(ranking, [...tracks.keys()], "rules_invalid", path);
  for (const [id, list] of Object.entries(all)) {
    const where = `${path}/${pointer(id)}`;
    array(list, "rules_invalid", where).forEach((value, i) => {
      const location = `${where}/${i}`;
      const { attr, dir } = fields(
        value,
        ["attr", "dir"],
        "rules_invalid",
        location,
      );
      rulesCheck(
        typeof attr === "string" && attributes.get(attr)?.type === "int",
        location + "/attr",
      );
      rulesCheck(dir === "asc" || dir === "desc", location + "/dir");
    });
  }
}

function canonicalSize(value: unknown, limit: number): boolean {
  try {
    return canonicalBytes(value).length <= limit;
  } catch (error) {
    if (error instanceof CanonicalError) {
      return false;
    }
    throw error;
  }
}

export function prepareRules(value: unknown, path = "/rules"): Prepared {
  const r = fields(
    value,
    [
      "v",
      "sel",
      "public_key",
      "tracks",
      "order",
      "overflow",
      "attributes",
      "eligibility",
      "ranking",
      "reasons",
      "opens_at",
      "closes_at",
      "verification_closes_at",
      "randomness",
    ],
    "rules_invalid",
    path,
  );
  rulesCheck(r.v === 1, path + "/v");
  rulesCheck(identifier(r.sel), path + "/sel");
  rulesCheck(isHex(r.public_key, 32), path + "/public_key");
  rulesCheck(canonicalSize(r, 65_536), path);
  const tracks = readTracks(r.tracks, path + "/tracks");
  trackOrder(r.order, r.overflow, tracks, path);
  const { attributes, enumValues } = readAttributes(
    r.attributes,
    path + "/attributes",
  );
  predicatesByTrack(
    r.eligibility,
    tracks,
    attributes,
    enumValues,
    path + "/eligibility",
  );
  rankingByTrack(r.ranking, tracks, attributes, path + "/ranking");
  const reasons = new Set<string>();
  array(r.reasons, "rules_invalid", path + "/reasons").forEach((reason, i) => {
    rulesCheck(
      identifier(reason) && !reasons.has(reason),
      `${path}/reasons/${i}`,
    );
    reasons.add(reason);
  });
  rulesCheck(integer(r.opens_at), path + "/opens_at");
  rulesCheck(
    integer(r.closes_at) && r.closes_at > r.opens_at,
    path + "/closes_at",
  );
  rulesCheck(
    integer(r.verification_closes_at) &&
      r.verification_closes_at > r.closes_at &&
      r.verification_closes_at <= Number.MAX_SAFE_INTEGER - 60,
    path + "/verification_closes_at",
  );
  const { chain_hash, round } = fields(
    r.randomness,
    ["chain_hash", "round"],
    "rules_invalid",
    path + "/randomness",
  );
  rulesCheck(
    chain_hash === quicknet.chainHash,
    path + "/randomness/chain_hash",
  );
  rulesCheck(
    integer(round, 1) &&
      round === roundAtOrAfter(r.verification_closes_at + 60),
    path + "/randomness/round",
  );
  return { rules: r as Rules, tracks, attributes, enumValues, reasons };
}

export const validateRules = (value: unknown): Rules =>
  prepareRules(value).rules;

export function checkAttributes(
  prepared: Prepared,
  track: unknown,
  value: unknown,
  path: string,
  code: Code = "entry_invalid",
) {
  insist(
    typeof track === "string" && prepared.tracks.has(track),
    code,
    path + "/track",
  );
  const attrs = object(value, code, path + "/attrs");
  for (const [key, definition] of prepared.attributes) {
    insist(
      Object.hasOwn(attrs, key) &&
        allowed(attrs[key], definition, prepared.enumValues),
      "entry_invalid",
      `${path}/attrs/${pointer(key)}`,
    );
  }
  const unknown = Object.keys(attrs).find(
    (key) => !prepared.attributes.has(key),
  );
  insist(
    unknown === undefined,
    code,
    `${path}/attrs/${pointer(unknown ?? "")}`,
  );
  insist(canonicalSize(attrs, 4096), code, path + "/attrs");
}

export function validateEntry(
  rules: unknown,
  track: unknown,
  attrs: unknown,
): void {
  checkAttributes(prepareRules(rules), track, attrs, "");
}
