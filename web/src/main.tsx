// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Vassel Goleyu

import { createRoot } from "react-dom/client";
import { App } from "./App";
import "./styles/tokens.css";
import "./styles/scaffold.css";

const root = document.getElementById("root");
if (!root) {
  throw new Error("Missing React mount point");
}
createRoot(root).render(<App />);
