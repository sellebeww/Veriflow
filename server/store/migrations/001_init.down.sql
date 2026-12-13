-- SPDX-License-Identifier: MIT
-- Copyright (c) 2026 Vassel Goleyu
-- Destructive development rollback. The cluster-level runtime role is retained.

DROP TABLE veriflow.audit_events, veriflow.results, veriflow.commitments, veriflow.decisions;
ALTER TABLE veriflow.registrations DROP CONSTRAINT registrations_private_row_fk;
DROP TABLE veriflow.applicant_private, veriflow.registrations, veriflow.rules_versions;
DROP FUNCTION veriflow.lock_selection(text,text);
DROP TABLE veriflow.selections, veriflow.organizers, veriflow.schema_version;
DROP FUNCTION veriflow.advance_log_sequence(), veriflow.gate_log_append(), veriflow.keep_locked_rules(), veriflow.reject_log_mutation();
DROP SCHEMA veriflow RESTRICT;
