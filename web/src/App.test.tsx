// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Vassel Goleyu

import { renderToStaticMarkup } from "react-dom/server";
import { expect, test } from "vitest";
import { App } from "./App";
import { messages } from "./i18n";

test("renders the catalog title", () => {
  const container = document.createElement("div");
  container.innerHTML = renderToStaticMarkup(<App />);
  expect(container.querySelector("main > h1")?.textContent).toBe(
    messages.appTitle,
  );
});
