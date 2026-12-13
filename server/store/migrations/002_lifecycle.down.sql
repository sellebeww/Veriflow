-- SPDX-License-Identifier: MIT
-- Copyright (c) 2026 Vassel Goleyu
-- Development only. Phase 6 artifacts are discarded.

CREATE OR REPLACE TRIGGER registrations_gate BEFORE INSERT ON veriflow.registrations
FOR EACH ROW EXECUTE FUNCTION veriflow.gate_log_append_v1();
CREATE OR REPLACE TRIGGER decisions_gate BEFORE INSERT ON veriflow.decisions
FOR EACH ROW EXECUTE FUNCTION veriflow.gate_log_append_v1();
DROP FUNCTION veriflow.gate_log_append();
ALTER FUNCTION veriflow.gate_log_append_v1() RENAME TO gate_log_append;

DROP TRIGGER commitments_append_only ON veriflow.commitments;
DROP TRIGGER results_append_only ON veriflow.results;
DROP FUNCTION veriflow.advance_phase(text,text,text), veriflow.freeze_due(text,text), veriflow.current_second();
DROP TABLE veriflow.sessions, veriflow.beacon_rounds;
DROP INDEX veriflow.selections_scheduler, veriflow.selections_ownership;
ALTER TABLE veriflow.selections DROP COLUMN entries_frozen, DROP COLUMN decisions_frozen;

REVOKE SELECT ON veriflow.schema_version FROM veriflow_app;
REVOKE SELECT (slug, public_key, organizer_id, next_decision_seq) ON veriflow.selections FROM veriflow_app;
REVOKE INSERT ON veriflow.rules_versions FROM veriflow_app;
REVOKE SELECT, INSERT ON veriflow.commitments, veriflow.results FROM veriflow_app;
REVOKE SELECT (id,email,password_hash), INSERT (id,email,password_hash) ON veriflow.organizers FROM veriflow_app;

-- This migration is intended to be applied with 001_init.down.sql. An
-- already active database cannot safely resume Phase 5 after losing artifacts.
ALTER TABLE veriflow.schema_version DROP CONSTRAINT schema_version_version_check;
UPDATE veriflow.schema_version SET version=1;
ALTER TABLE veriflow.schema_version ADD CHECK (version=1);
