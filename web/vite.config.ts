// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Vassel Goleyu

import react from "@vitejs/plugin-react";
import { defineConfig } from "vitest/config";
import { messages } from "./src/i18n.ts";

export default defineConfig({
  plugins: [
    react(),
    {
      name: "veriflow-page-title",
      transformIndexHtml() {
        return [
          { tag: "title", children: messages.appTitle, injectTo: "head" },
        ];
      },
    },
  ],
  test: { environment: "happy-dom" },
});
