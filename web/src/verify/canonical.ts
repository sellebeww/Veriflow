// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Vassel Goleyu

export type Json = string | number | boolean | Json[] | { [key: string]: Json };
export const utf8 = new TextEncoder();
const decoder = new TextDecoder("utf-8", { fatal: true, ignoreBOM: true });
const maxDepth = 128;

export class CanonicalError extends Error {
  constructor(readonly code: "invalid_json" | "noncanonical_json") {
    super(code);
  }
}

function invalid(): never {
  throw new CanonicalError("invalid_json");
}

export function isObject(value: unknown): value is Record<string, unknown> {
  if (typeof value !== "object" || value === null) {
    return false;
  }
  const prototype = Object.getPrototypeOf(value);
  return prototype === null || prototype === Object.prototype;
}

function scalarString(value: string): string {
  // Unicode mode treats valid surrogate pairs as one astral code point.
  if (/[\ud800-\udfff]/u.test(value)) {
    invalid();
  }
  return value;
}

function asciiKey(key: string): boolean {
  return !/[^\x00-\x7f]/.test(key);
}

export function canonicalString(value: unknown): string {
  function write(item: unknown, depth: number): string {
    switch (typeof item) {
      case "string":
        return JSON.stringify(scalarString(item));
      case "boolean":
        return item ? "true" : "false";
      case "number":
        return Number.isSafeInteger(item) ? String(item) : invalid();
    }
    if (depth === maxDepth) {
      invalid();
    }
    if (Array.isArray(item)) {
      const parts: string[] = [];
      for (const element of item) {
        parts.push(write(element, depth + 1));
      }
      return "[" + parts.join(",") + "]";
    }
    if (!isObject(item)) {
      invalid();
    }
    const parts: string[] = [];
    for (const key of Object.keys(item).sort()) {
      if (!asciiKey(key)) {
        invalid();
      }
      parts.push(JSON.stringify(key) + ":" + write(item[key], depth + 1));
    }
    return "{" + parts.join(",") + "}";
  }
  return write(value, 0);
}

export function canonicalBytes(value: unknown): Uint8Array<ArrayBuffer> {
  return utf8.encode(canonicalString(value));
}

export function parseCanonical(
  input: string | Uint8Array,
  strict = false,
): Json {
  let source: string;
  try {
    source = typeof input === "string" ? input : decoder.decode(input);
  } catch {
    invalid();
  }
  let pos = 0;
  const integer = /-?(?:0|[1-9][0-9]*)/y;
  const largest = String(Number.MAX_SAFE_INTEGER);

  function space() {
    while (pos < source.length && " \t\r\n".includes(source[pos])) {
      pos++;
    }
  }

  function take(char: string): boolean {
    space();
    if (source[pos] === char) {
      pos++;
      return true;
    }
    return false;
  }

  function readString(): string {
    const start = pos++;
    while (pos < source.length) {
      const char = source[pos++];
      if (char === "\\") {
        pos++;
      } else if (char === '"') {
        let decoded: string;
        try {
          decoded = JSON.parse(source.slice(start, pos)) as string;
        } catch {
          invalid();
        }
        return scalarString(decoded);
      }
    }
    return invalid();
  }

  function value(depth: number): Json {
    space();
    const char = source[pos];
    if (char === '"') {
      return readString();
    }
    if (char === "{" || char === "[") {
      if (depth === maxDepth) {
        invalid();
      }
      pos++;
      if (char === "[") {
        const out: Json[] = [];
        if (!take("]")) {
          do {
            out.push(value(depth + 1));
          } while (take(","));
          if (!take("]")) {
            invalid();
          }
        }
        return out;
      }
      const out: Record<string, Json> = Object.create(null);
      if (!take("}")) {
        do {
          space();
          if (source[pos] !== '"') {
            invalid();
          }
          const key = readString();
          if (!asciiKey(key) || Object.hasOwn(out, key) || !take(":")) {
            invalid();
          }
          out[key] = value(depth + 1);
        } while (take(","));
        if (!take("}")) {
          invalid();
        }
      }
      return out;
    }
    if (source.startsWith("true", pos)) {
      pos += 4;
      return true;
    }
    if (source.startsWith("false", pos)) {
      pos += 5;
      return false;
    }
    integer.lastIndex = pos;
    const lexeme = integer.exec(source)?.[0];
    if (lexeme === undefined) {
      return invalid();
    }
    const absolute = lexeme[0] === "-" ? lexeme.slice(1) : lexeme;
    if (
      absolute.length > largest.length ||
      (absolute.length === largest.length && absolute > largest)
    ) {
      invalid();
    }
    pos = integer.lastIndex;
    return Number(lexeme) || 0;
  }

  const result = value(0);
  space();
  if (pos !== source.length) {
    invalid();
  }
  if (strict && canonicalString(result) !== source) {
    throw new CanonicalError("noncanonical_json");
  }
  return result;
}
