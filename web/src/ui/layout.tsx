// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Vassel Goleyu

import type { ReactNode } from "react";
import { messages as m } from "../i18n";
import { Banner, Button } from "./components";

export function Layout({
  children,
  admin,
  simulation = false,
  help = false,
  logout,
  publicHome,
  audit = false,
}: {
  children: ReactNode;
  admin: boolean;
  simulation?: boolean;
  help?: boolean;
  logout?: () => void;
  publicHome?: string;
  audit?: boolean;
}) {
  return (
    <>
      <a
        className="skip"
        href="#main-content"
        onClick={(e) => {
          e.preventDefault();
          document.getElementById("main-content")?.focus();
        }}
      >
        {m.skip}
      </a>
      <header className="site-header">
        <div className="header-inner">
          <a href={publicHome ?? (audit ? "/verify" : "#/")} className="brand">
            <svg
              aria-hidden="true"
              viewBox="0 0 32 32"
              className="brand-mark"
              fill="none"
              stroke="currentColor"
              strokeWidth="1.6"
            >
              <path d="M8 5h12l4 4v18H8zM19 5v6h5M12 18l3 3 6-7" />
            </svg>
            {m.appTitle}
          </a>
          <nav className="top-nav">
            {!audit && (
              <a
                className="nav-link"
                href={publicHome ?? "#/"}
                aria-current={help ? undefined : "page"}
              >
                {publicHome ? m.publicHome : admin ? m.selections : m.console}
              </a>
            )}
            <a
              className="nav-link"
              href={publicHome || audit ? "/#/bantuan" : "#/bantuan"}
              aria-current={help ? "page" : undefined}
            >
              {m.help}
            </a>
            {(publicHome || audit) && (
              <a
                className="nav-link"
                href="/verify"
                aria-current={audit ? "page" : undefined}
              >
                {m.auditor}
              </a>
            )}
            {logout && (
              <Button variant="ghost" onClick={logout}>
                {m.signOut}
              </Button>
            )}
          </nav>
        </div>
      </header>
      <main
        tabIndex={-1}
        id="main-content"
        className={admin && !help ? "main admin" : "main public"}
      >
        {simulation && <Banner simulation>{m.demoServer}</Banner>}
        {children}
      </main>
    </>
  );
}
export function Help() {
  return (
    <div className="help-page stack">
      <header className="page-title">
        <h1>{m.help}</h1>
        <p>{m.helpIntro}</p>
      </header>
      <section className="card stack">
        <h2>{m.how}</h2>
        <ol className="copy-list">
          {m.howSteps.map((step) => (
            <li key={step}>{step}</li>
          ))}
        </ol>
      </section>
      <section className="card stack">
        <h2>{m.honest}</h2>
        <ol className="copy-list">
          {m.honestItems.map((step) => (
            <li key={step}>{step}</li>
          ))}
        </ol>
      </section>
    </div>
  );
}
