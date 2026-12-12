-- SPDX-License-Identifier: MIT
-- Copyright (c) 2026 Vassel Goleyu
CREATE TEMP TABLE veriflow_phase1_probe (
    id integer PRIMARY KEY,
    value text NOT NULL
) ON COMMIT DROP;
