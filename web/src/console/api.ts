// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Vassel Goleyu

import { messages as m } from "../i18n";
import type {
  Commitment,
  Decision,
  Leaf,
  Rules,
  Signature,
} from "../verify/model";

export type Zone = keyof typeof m.zones;
export type Status =
  | "draft"
  | "locked"
  | "open"
  | "verifying"
  | "awaiting_randomness"
  | "executed";
export type Selection = {
  id: string;
  slug: string;
  name: string;
  status: Status;
  public_key: string;
  time_zone: Zone;
};
export type Ticket = { leaf: Leaf; decision?: Decision };
export type Summary = Selection & {
  rules: Signature<Rules>;
  entries_commitment?: Signature<Commitment>;
  decisions_commitment?: Signature<Commitment>;
};
type Credentials = { email: string; password: string };

export class APIError extends Error {
  constructor(
    readonly code: string,
    readonly path?: string,
  ) {
    super(code);
  }
}
export function errorText(error: unknown): string {
  const code = error instanceof APIError ? error.code : "connection";
  switch (code) {
    case "unauthenticated":
    case "csrf":
      return m.sessionExpired;
    case "invalid_credentials":
      return m.denied;
    case "not_found":
      return m.selectionMissing;
    case "rate_limited":
      return m.throttled;
    case "selection_conflict":
    case "decision_closed":
      return m.conflict;
    case "invalid":
    case "invalid_input":
    case "missing":
    case "schedule":
    case "unknown":
    case "limit":
      return m.invalid;
    case "duplicate":
      return m.duplicate;
    case "connection":
      return m.connection;
    default:
      return m.unknownError;
  }
}
const key = "veriflow-console-csrf";
export class ConsoleAPI {
  private csrf = "";
  simulation = false;
  constructor(
    private transport: typeof fetch = (...args) => fetch(...args),
    private storage = globalThis.sessionStorage,
  ) {
    this.csrf = storage?.getItem(key) ?? "";
  }
  private token(value: string) {
    this.csrf = value;
    if (value) {
      this.storage?.setItem(key, value);
    } else {
      this.storage?.removeItem(key);
    }
  }
  private async request<T>(
    path: string,
    method = "GET",
    body?: object,
    bootstrap = false,
  ): Promise<T> {
    const headers = new Headers();
    if (body) {
      headers.set("Content-Type", "application/json");
    }
    if (method !== "GET") {
      headers.set("X-Veriflow-CSRF", bootstrap ? "bootstrap" : this.csrf);
    }
    let response: Response;
    try {
      response = await this.transport("/api/v1" + path, {
        method,
        headers,
        credentials: "same-origin",
        body: body ? JSON.stringify(body) : undefined,
      });
    } catch {
      throw new APIError("connection");
    }
    this.simulation = response.headers.get("X-Veriflow-Mode") === "SIMULASI";
    if (!response.ok) {
      const payload = (await response.json().catch(() => undefined)) as
        { error?: { code?: string; path?: string } } | undefined;
      if (payload?.error?.code === "unauthenticated") {
        this.token("");
      }
      throw new APIError(
        payload?.error?.code ?? "unexpected",
        payload?.error?.path,
      );
    }
    return response.status === 204 || response.status === 202
      ? (undefined as T)
      : ((await response.json()) as T);
  }
  async session() {
    const result = await this.request<{ organizer_id: string }>(
      "/admin/session",
    );
    if (!this.csrf) {
      throw new APIError("unauthenticated");
    }
    return result;
  }
  register(credentials: Credentials) {
    return this.request<void>("/admin/accounts", "POST", credentials, true);
  }
  async login(credentials: Credentials) {
    const { csrf } = await this.request<{ csrf: string }>(
      "/admin/login",
      "POST",
      credentials,
      true,
    );
    this.token(csrf);
  }
  async logout() {
    await this.request<void>("/admin/session", "DELETE");
    this.token("");
  }
  selections(after = "") {
    return this.request<Selection[]>(
      `/admin/selections?after=${encodeURIComponent(after)}`,
    );
  }
  create(input: { slug: string; name: string; time_zone: Zone }) {
    return this.request<Selection>("/admin/selections", "POST", input);
  }
  selection(id: string) {
    return this.request<Selection>(this.path(id));
  }
  rules(id: string) {
    return this.request<Rules>(this.path(id) + "/rules");
  }
  save(id: string, rules: Rules) {
    return this.request<void>(this.path(id) + "/rules", "PUT", rules);
  }
  lock(id: string, hash: string) {
    return this.request<void>(this.path(id) + "/lock", "POST", {
      rules_hash: hash,
    });
  }
  summary(slug: string) {
    return this.request<Summary>(`/s/${encodeURIComponent(slug)}`);
  }
  ticket(id: string, ticket: string) {
    return this.request<Ticket>(
      this.path(id) + "/tickets/" + encodeURIComponent(ticket),
    );
  }
  decide(
    id: string,
    decision: Pick<Decision, "ticket" | "decision" | "reason">,
  ) {
    return this.request<Decision>(
      this.path(id) + "/decisions",
      "POST",
      decision,
    );
  }
  private path(id: string) {
    return "/admin/selections/" + encodeURIComponent(id);
  }
}
