-- SPDX-License-Identifier: MIT
-- Copyright (c) 2026 Vassel Goleyu

ALTER TABLE veriflow.selections
    ADD COLUMN name text NOT NULL DEFAULT '' CHECK (octet_length(name)<=256),
    ADD COLUMN time_zone text NOT NULL DEFAULT 'Asia/Jakarta'
        CHECK (time_zone IN ('Asia/Jakarta','Asia/Makassar','Asia/Jayapura','UTC'));
GRANT INSERT (name,time_zone), SELECT (name,time_zone) ON veriflow.selections TO veriflow_app;
CREATE INDEX decisions_ticket_history ON veriflow.decisions(selection_id,ticket,seq DESC);
ALTER TABLE veriflow.schema_version DROP CONSTRAINT schema_version_version_check;
UPDATE veriflow.schema_version SET version=3;
ALTER TABLE veriflow.schema_version ADD CHECK (version=3);
