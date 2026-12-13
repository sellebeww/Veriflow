// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Vassel Goleyu

import { handleVerificationRequest } from "./worker-protocol";

globalThis.addEventListener("message", (event: MessageEvent<unknown>) => {
  void handleVerificationRequest(event.data, (response) =>
    globalThis.postMessage(response),
  );
});
