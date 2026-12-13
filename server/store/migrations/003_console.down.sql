-- SPDX-License-Identifier: MIT
-- Copyright (c) 2026 Vassel Goleyu

DROP INDEX veriflow.decisions_ticket_history;
ALTER TABLE veriflow.selections DROP COLUMN name, DROP COLUMN time_zone;
ALTER TABLE veriflow.schema_version DROP CONSTRAINT schema_version_version_check;
UPDATE veriflow.schema_version SET version=2;
ALTER TABLE veriflow.schema_version ADD CHECK (version=2);
