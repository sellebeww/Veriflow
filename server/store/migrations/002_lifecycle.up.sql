-- SPDX-License-Identifier: MIT
-- Copyright (c) 2026 Vassel Goleyu

ALTER TABLE veriflow.schema_version DROP CONSTRAINT schema_version_version_check;
UPDATE veriflow.schema_version SET version=2;
ALTER TABLE veriflow.schema_version ADD CHECK (version=2);

ALTER TABLE veriflow.selections ADD COLUMN entries_frozen boolean NOT NULL DEFAULT false,
    ADD COLUMN decisions_frozen boolean NOT NULL DEFAULT false;

CREATE TABLE veriflow.beacon_rounds (
    selection_id text NOT NULL REFERENCES veriflow.selections(id),
    round bigint NOT NULL CHECK (round BETWEEN 1 AND 9007199254740991),
    randomness bytea NOT NULL CHECK (octet_length(randomness)=32),
    signature bytea NOT NULL CHECK (octet_length(signature)=48),
    PRIMARY KEY (selection_id,round)
);
CREATE TABLE veriflow.sessions (
    token_hash bytea PRIMARY KEY CHECK (octet_length(token_hash)=32),
    organizer_id text NOT NULL REFERENCES veriflow.organizers(id),
    csrf_hash bytea NOT NULL CHECK (octet_length(csrf_hash)=32),
    expires_at timestamptz NOT NULL
);
CREATE INDEX sessions_expiration ON veriflow.sessions(expires_at);
CREATE INDEX selections_scheduler ON veriflow.selections(id) WHERE status IN ('locked','open','verifying','awaiting_randomness');
CREATE INDEX selections_ownership ON veriflow.selections(organizer_id,id);

CREATE FUNCTION veriflow.current_second() RETURNS bigint
LANGUAGE sql VOLATILE SET search_path = pg_catalog, pg_temp AS $$
    SELECT floor(extract(epoch FROM clock_timestamp()))::bigint
$$;

-- Latch elapsed windows before an external beacon observation. A later
-- clock correction cannot reopen a cutoff already observed by a worker.
CREATE FUNCTION veriflow.freeze_due(target text, previous text) RETURNS boolean
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
DECLARE
    cutoff bigint;
BEGIN
    PERFORM 1 FROM veriflow.selections WHERE id=target AND status=previous FOR UPDATE;
    IF NOT FOUND OR previous NOT IN ('open','verifying') THEN RETURN false; END IF;
    SELECT CASE WHEN previous='open' THEN closes_at ELSE verification_closes_at END
    INTO cutoff FROM veriflow.rules_versions WHERE selection_id=target AND locked_at IS NOT NULL;
    IF NOT FOUND OR veriflow.current_second()<cutoff THEN RETURN false; END IF;
    IF previous='open' THEN
        UPDATE veriflow.selections SET entries_frozen=true WHERE id=target AND NOT entries_frozen;
    ELSE
        UPDATE veriflow.selections SET decisions_frozen=true WHERE id=target AND NOT decisions_frozen;
    END IF;
    RETURN true;
END
$$;

-- All phase writers share the selection row lock. Only this guarded function
-- can change a phase on behalf of the runtime.
CREATE FUNCTION veriflow.advance_phase(target text, previous text, following text) RETURNS boolean
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
DECLARE
    r veriflow.rules_versions%ROWTYPE;
    observed bigint;
BEGIN
    PERFORM 1 FROM veriflow.selections WHERE id=target AND status=previous FOR UPDATE;
    IF NOT FOUND THEN RETURN false; END IF;
    SELECT * INTO r FROM veriflow.rules_versions WHERE selection_id=target AND locked_at IS NOT NULL;
    IF NOT FOUND THEN RETURN false; END IF;
    observed := veriflow.current_second();
    IF NOT (CASE
        WHEN previous='draft' AND following='locked' THEN observed < r.opens_at
        WHEN previous='locked' AND following='open' THEN observed >= r.opens_at
        WHEN previous='open' AND following='verifying' THEN observed >= r.closes_at
            AND EXISTS (SELECT 1 FROM veriflow.selections WHERE id=target AND entries_frozen)
            AND EXISTS (SELECT 1 FROM veriflow.commitments WHERE selection_id=target AND kind='entries')
        WHEN previous='verifying' AND following='awaiting_randomness' THEN observed >= r.verification_closes_at
            AND EXISTS (SELECT 1 FROM veriflow.selections WHERE id=target AND decisions_frozen)
            AND EXISTS (SELECT 1 FROM veriflow.commitments WHERE selection_id=target AND kind='decisions')
        WHEN previous='awaiting_randomness' AND following='executed' THEN observed >= r.verification_closes_at + 60 AND EXISTS
            (SELECT 1 FROM veriflow.results WHERE selection_id=target)
        ELSE false
    END) THEN
        RETURN false;
    END IF;
    UPDATE veriflow.selections SET status=following WHERE id=target;
    RETURN true;
END
$$;

CREATE TRIGGER commitments_append_only BEFORE UPDATE OR DELETE OR TRUNCATE ON veriflow.commitments
FOR EACH STATEMENT EXECUTE FUNCTION veriflow.reject_log_mutation();
CREATE TRIGGER results_append_only BEFORE UPDATE OR DELETE OR TRUNCATE ON veriflow.results
FOR EACH STATEMENT EXECUTE FUNCTION veriflow.reject_log_mutation();
CREATE TRIGGER beacon_rounds_append_only BEFORE UPDATE OR DELETE OR TRUNCATE ON veriflow.beacon_rounds
FOR EACH STATEMENT EXECUTE FUNCTION veriflow.reject_log_mutation();

REVOKE ALL ON FUNCTION veriflow.advance_phase(text,text,text), veriflow.current_second(), veriflow.freeze_due(text,text) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION veriflow.advance_phase(text,text,text), veriflow.current_second(), veriflow.freeze_due(text,text) TO veriflow_app;
GRANT SELECT ON veriflow.schema_version TO veriflow_app;
GRANT SELECT (slug, public_key, organizer_id, next_decision_seq) ON veriflow.selections TO veriflow_app;
GRANT INSERT ON veriflow.rules_versions TO veriflow_app;
GRANT SELECT, INSERT ON veriflow.commitments, veriflow.results, veriflow.beacon_rounds TO veriflow_app;
GRANT SELECT (id,email,password_hash), INSERT (id,email,password_hash) ON veriflow.organizers TO veriflow_app;
GRANT SELECT, INSERT, DELETE ON veriflow.sessions TO veriflow_app;

ALTER FUNCTION veriflow.gate_log_append() RENAME TO gate_log_append_v1;

CREATE FUNCTION veriflow.gate_log_append() RETURNS trigger
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
DECLARE
    phase text;
    entries_closed boolean;
    decisions_closed boolean;
    reasons text[];
    observed bigint;
    opens bigint;
    closes bigint;
    review_ends bigint;
BEGIN
    SELECT s.status, s.entries_frozen, s.decisions_frozen INTO phase, entries_closed, decisions_closed FROM veriflow.selections AS s WHERE s.id = NEW.selection_id FOR UPDATE;
    SELECT r.opens_at, r.closes_at, r.verification_closes_at, r.reason_codes
        INTO opens, closes, review_ends, reasons
        FROM veriflow.rules_versions AS r WHERE r.selection_id = NEW.selection_id AND r.locked_at IS NOT NULL;
    observed := veriflow.current_second();
    IF TG_TABLE_NAME = 'registrations' THEN
        IF (phase = 'open' AND NOT entries_closed AND observed >= opens AND observed < closes AND NEW.at >= opens AND NEW.at <= observed)
            IS DISTINCT FROM true THEN
            RAISE EXCEPTION 'registration window closed' USING ERRCODE = '23514', CONSTRAINT = 'registration_window';
        END IF;
    ELSE
        IF (phase = 'verifying' AND NOT decisions_closed AND observed >= closes AND observed < review_ends AND NEW.at >= closes AND NEW.at <= observed)
            IS DISTINCT FROM true THEN
            RAISE EXCEPTION 'decision window closed' USING ERRCODE = '23514', CONSTRAINT = 'decision_window';
        END IF;
        IF (NEW.reason = ANY(reasons)) IS DISTINCT FROM true THEN
            RAISE EXCEPTION 'unknown decision reason' USING ERRCODE = '23514', CONSTRAINT = 'decision_reason';
        END IF;
    END IF;
    RETURN NEW;
END
$$;

REVOKE ALL ON FUNCTION veriflow.gate_log_append() FROM PUBLIC;
CREATE OR REPLACE TRIGGER registrations_gate BEFORE INSERT ON veriflow.registrations
FOR EACH ROW EXECUTE FUNCTION veriflow.gate_log_append();
CREATE OR REPLACE TRIGGER decisions_gate BEFORE INSERT ON veriflow.decisions
FOR EACH ROW EXECUTE FUNCTION veriflow.gate_log_append();
