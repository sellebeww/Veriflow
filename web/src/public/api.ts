// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Vassel Goleyu

import { messages as m } from "../i18n";
import type { Summary } from "../console/api";
import { authenticateRules } from "../verify/bundle";
import { parseCanonical } from "../verify/canonical";
import type {
  Decision,
  InclusionProof,
  Leaf,
  Outcome,
  Result,
  Signature,
  Commitment,
  ReceiptFile,
  Attributes,
} from "../verify/model";

type Page<T> = { items: T[]; next_after?: number };
type Proof = InclusionProof & {
  root: string;
  commitment: Signature<Commitment>;
};
export type RegistrationBody = {
  track: string;
  attrs: Attributes;
  owner: string;
  full_name: string;
  contact: string;
  unique_id: string;
};
export type Registration = Pick<ReceiptFile, "receipt" | "leaf">;
export class PublicError extends Error {
  constructor(readonly code: string) {
    super(code);
  }
}

export function errorText(error: unknown) {
  switch (error instanceof PublicError ? error.code : "connection") {
    case "registration_closed":
      return m.registrationClosed;
    case "duplicate_identity":
      return m.duplicateIdentity;
    case "duplicate_owner":
      return m.duplicateOwner;
    case "entry_limit":
      return m.entryLimit;
    case "rate_limited":
      return m.throttled;
    case "not_found":
      return m.selectionMissing;
    case "invalid_input":
      return m.formRejected;
    case "invalid_receipt":
      return m.invalidNewReceipt;
    case "invalid_rules":
      return m.wrongRules;
    case "connection":
      return m.connection;
    default:
      return m.unknownError;
  }
}
export const bundleURL = (slug: string) =>
  `/api/v1/s/${encodeURIComponent(slug)}/bundle`;
const limitBundle = 256 * 1024 * 1024;
export const limitReceipt = 64 * 1024;
export class PublicAPI {
  simulation = false;
  constructor(private transport: typeof fetch = (...args) => fetch(...args)) {}
  private async request(path: string, options?: RequestInit) {
    let reply: Response;
    try {
      reply = await this.transport(path, {
        ...options,
        credentials: "omit",
        redirect: "error",
        referrerPolicy: "no-referrer",
      });
    } catch {
      throw new PublicError("connection");
    }
    this.simulation = reply.headers.get("X-Veriflow-Mode") === "SIMULASI";
    if (!reply.ok) {
      const body = (await reply.json().catch(() => null)) as {
        error?: { code?: string };
      } | null;
      throw new PublicError(body?.error?.code ?? "unexpected");
    }
    return reply;
  }
  private path(slug: string) {
    return `/api/v1/s/${encodeURIComponent(slug)}`;
  }
  private async json<T>(path: string) {
    return (await (await this.request(path)).json()) as T;
  }
  async summary(slug: string) {
    let info: Summary;
    try {
      info = parseCanonical(
        await (await this.request(this.path(slug))).text(),
      ) as Summary;
      if (info.slug !== slug) {
        throw new Error("Unexpected selection");
      }
      await authenticateRules(info.rules, info.id, {
        trustedPublicKey: info.public_key,
      });
    } catch (e) {
      throw e instanceof PublicError ? e : new PublicError("invalid_rules");
    }
    return info;
  }
  async register(
    slug: string,
    { track, attrs, owner, full_name, contact, unique_id }: RegistrationBody,
    key: string,
  ) {
    const res = await this.request(this.path(slug) + "/register", {
      method: "POST",
      headers: { "Content-Type": "application/json", "Idempotency-Key": key },
      body: JSON.stringify({
        track,
        attrs,
        owner,
        full_name,
        contact,
        unique_id,
      }),
    });
    try {
      return parseCanonical(await res.text()) as Registration;
    } catch {
      throw new PublicError("invalid_receipt");
    }
  }
  entries(slug: string, after: number, ticket?: string) {
    const query = ticket
      ? new URLSearchParams({ ticket })
      : new URLSearchParams({ after: String(after), limit: "30" });
    return this.json<Page<Leaf>>(this.path(slug) + "/entries?" + query);
  }
  proof(slug: string, ticket: string) {
    return this.json<Proof>(
      this.path(slug) + "/entries/" + encodeURIComponent(ticket) + "/proof",
    );
  }
  entriesForTickets(slug: string, tickets: string[]) {
    const query = new URLSearchParams(
      tickets.map((ticket) => ["ticket", ticket]),
    );
    return this.json<Page<Leaf>>(this.path(slug) + "/entries?" + query);
  }
  async latestDecision(slug: string, ticket: string) {
    const list = await this.json<Page<Decision>>(
      this.path(slug) + "/decisions?" + new URLSearchParams({ ticket }),
    );
    return list.items[0];
  }
  result(slug: string) {
    return this.json<Signature<Result> & { outcomes: Outcome[] }>(
      this.path(slug) + "/result",
    );
  }
  async bundle(slug: string) {
    const res = await this.request(bundleURL(slug));
    if (Number(res.headers.get("Content-Length")) > limitBundle) {
      throw new PublicError("body_limit");
    }
    const reader = res.body?.getReader();
    if (!reader) {
      throw new PublicError("connection");
    }
    const chunks: Uint8Array[] = [];
    let length = 0;
    try {
      for (;;) {
        const { done, value } = await reader.read();
        if (done) {
          break;
        }
        length += value.byteLength;
        if (length > limitBundle) {
          await reader.cancel();
          throw new PublicError("body_limit");
        }
        chunks.push(value);
      }
    } finally {
      reader.releaseLock();
    }
    const bytes = new Uint8Array(length);
    let offset = 0;
    for (const chunk of chunks) {
      bytes.set(chunk, offset);
      offset += chunk.byteLength;
    }
    return bytes;
  }
}

export async function localFile(file: File, kind: "receipt" | "bundle") {
  const limit = kind === "receipt" ? limitReceipt : limitBundle;
  if (file.size > limit) {
    throw new PublicError("body_limit");
  }
  try {
    return new Uint8Array(await file.arrayBuffer());
  } catch {
    throw new PublicError("file_unreadable");
  }
}
