// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Vassel Goleyu

import { useEffect, useState } from "react";
import type { Summary } from "../console/api";
import { messages as m } from "../i18n";
import { Button, Flash } from "../ui/components";
import { Layout } from "../ui/layout";
import { PublicAPI, errorText } from "./api";
import { EntriesPage, ResultsPage } from "./listings";
import { SelectionPage, url } from "./presentation";
import { AuditPage, ProofPage } from "./proof";
import { RegistrationPage } from "./registration";
import { workerVerification, type RunVerification } from "./verification";

type View = "register" | "proof" | "entries" | "result";
export type PublicRoute = { slug: string; view?: View } | { audit: true };
export function publicRoute(path: string): PublicRoute | undefined {
  if (path === "/verify") {
    return { audit: true };
  }
  const match =
    /^\/s\/([a-z0-9-]{1,64})(?:\/(register|proof|entries|result))?$/.exec(path);
  return match
    ? { slug: match[1], view: match[2] as View | undefined }
    : undefined;
}

export function PublicApp({
  route,
  client,
  run = workerVerification,
}: {
  route: PublicRoute;
  client?: PublicAPI;
  run?: RunVerification;
}) {
  const [api] = useState(() => client ?? new PublicAPI());
  const slug = "slug" in route ? route.slug : undefined;
  const view = "slug" in route ? route.view : undefined;
  const [summary, setSummary] = useState<Summary>();
  const [failure, setFailure] = useState("");
  const [simulation, setSimulation] = useState(false);
  const [seq, reload] = useState(0);
  useEffect(() => {
    if (!slug) {
      return;
    }
    let active = true;
    void api
      .summary(slug)
      .then((info) => {
        if (active) {
          setSummary(info);
          setFailure("");
        }
      })
      .catch((e) => {
        if (active) {
          setFailure(errorText(e));
        }
      })
      .finally(() => {
        if (active) {
          setSimulation(api.simulation);
        }
      });
    return () => {
      active = false;
    };
  }, [api, slug, seq]);
  return (
    <Layout
      admin={false}
      publicHome={slug ? url(slug) : undefined}
      audit={"audit" in route}
      simulation={simulation}
    >
      <div className="stack">
        {view && slug && (
          <a className="back-link" href={url(slug)}>
            {m.publicHome}
          </a>
        )}
        {"audit" in route ? (
          <AuditPage run={run} />
        ) : failure ? (
          <Flash tone="bad">
            {failure}
            <Button variant="ghost" onClick={() => reload((n) => n + 1)}>
              {m.retry}
            </Button>
          </Flash>
        ) : !summary ? (
          <p role="status">{m.loading}</p>
        ) : view === "register" ? (
          <RegistrationPage summary={summary} api={api} run={run} />
        ) : view === "proof" ? (
          <ProofPage summary={summary} api={api} run={run} />
        ) : view === "entries" ? (
          <EntriesPage summary={summary} api={api} />
        ) : view === "result" ? (
          <ResultsPage summary={summary} api={api} />
        ) : (
          <SelectionPage summary={summary} />
        )}
      </div>
    </Layout>
  );
}
