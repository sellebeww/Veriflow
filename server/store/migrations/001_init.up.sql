-- SPDX-License-Identifier: MIT
-- Copyright (c) 2026 Vassel Goleyu

DO $role$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_catalog.pg_roles WHERE rolname = 'veriflow_app') THEN
        BEGIN
            CREATE ROLE veriflow_app NOLOGIN;
        EXCEPTION WHEN duplicate_object THEN
            NULL;
        END;
    END IF;
END
$role$;

CREATE SCHEMA veriflow;
REVOKE ALL ON SCHEMA veriflow FROM PUBLIC, veriflow_app;

CREATE TABLE veriflow.schema_version (
    version integer PRIMARY KEY CHECK (version = 1)
);

CREATE TABLE veriflow.organizers (
    id text PRIMARY KEY CHECK (id ~ '^[A-Za-z0-9_-]{1,64}$'),
    email text NOT NULL CHECK (octet_length(email) BETWEEN 1 AND 320),
    password_hash text NOT NULL CHECK (octet_length(password_hash) BETWEEN 1 AND 512),
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE UNIQUE INDEX organizers_email_key ON veriflow.organizers (lower(email));

CREATE TABLE veriflow.selections (
    id text PRIMARY KEY CHECK (id ~ '^[A-Za-z0-9_-]{1,64}$'),
    organizer_id text NOT NULL REFERENCES veriflow.organizers(id),
    slug text NOT NULL UNIQUE CHECK (slug ~ '^[a-z0-9-]{1,64}$'),
    status text NOT NULL DEFAULT 'draft'
        CHECK (status IN ('draft', 'locked', 'open', 'verifying', 'awaiting_randomness', 'executed')),
    next_seq bigint NOT NULL DEFAULT 1 CHECK (next_seq BETWEEN 1 AND 50001),
    next_decision_seq bigint NOT NULL DEFAULT 1 CHECK (next_decision_seq BETWEEN 1 AND 9007199254740992),
    public_key bytea NOT NULL CHECK (octet_length(public_key) = 32),
    encrypted_private_key bytea NOT NULL CHECK (octet_length(encrypted_private_key) = 61),
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE veriflow.rules_versions (
    selection_id text NOT NULL REFERENCES veriflow.selections(id),
    version bigint NOT NULL CHECK (version BETWEEN 1 AND 9007199254740991),
    canonical bytea NOT NULL CHECK (octet_length(canonical) BETWEEN 1 AND 65536),
    rules_hash bytea NOT NULL CHECK (octet_length(rules_hash) = 32),
    signature bytea CHECK (octet_length(signature) = 64),
    locked_at bigint CHECK (locked_at BETWEEN 0 AND 9007199254740991),
    opens_at bigint NOT NULL CHECK (opens_at BETWEEN 0 AND 9007199254740991),
    closes_at bigint NOT NULL CHECK (closes_at BETWEEN 0 AND 9007199254740991),
    verification_closes_at bigint NOT NULL CHECK (verification_closes_at BETWEEN 0 AND 9007199254740991),
    reason_codes text[] NOT NULL,
    CHECK (opens_at < closes_at AND closes_at < verification_closes_at),
    PRIMARY KEY (selection_id, version),
    CHECK ((locked_at IS NULL) = (signature IS NULL))
);
CREATE UNIQUE INDEX rules_versions_locked_key ON veriflow.rules_versions (selection_id) WHERE locked_at IS NOT NULL;

CREATE TABLE veriflow.registrations (
    selection_id text NOT NULL REFERENCES veriflow.selections(id),
    seq bigint NOT NULL CHECK (seq BETWEEN 1 AND 50000),
    ticket bytea NOT NULL CHECK (octet_length(ticket) = 16),
    track text NOT NULL CHECK (track ~ '^[A-Za-z0-9_-]{1,64}$'),
    attrs jsonb NOT NULL CHECK (jsonb_typeof(attrs) = 'object'),
    owner bytea NOT NULL CHECK (octet_length(owner) = 32),
    leaf_hash bytea NOT NULL CHECK (octet_length(leaf_hash) = 32),
    receipt_sig bytea NOT NULL CHECK (octet_length(receipt_sig) = 64),
    at bigint NOT NULL CHECK (at BETWEEN 0 AND 9007199254740991),
    PRIMARY KEY (selection_id, seq),
    CONSTRAINT registrations_ticket_key UNIQUE (selection_id, ticket),
    CONSTRAINT registrations_owner_key UNIQUE (selection_id, owner)
);

CREATE TABLE veriflow.applicant_private (
    selection_id text NOT NULL,
    seq bigint NOT NULL,
    full_name text NOT NULL CHECK (octet_length(full_name) BETWEEN 1 AND 256),
    contact text NOT NULL CHECK (octet_length(contact) BETWEEN 1 AND 256),
    id_hmac bytea NOT NULL CHECK (octet_length(id_hmac) = 32),
    idempotency_key bytea CHECK (octet_length(idempotency_key) = 32),
    request_hmac bytea CHECK (octet_length(request_hmac) = 32),
    PRIMARY KEY (selection_id, seq),
    CONSTRAINT applicant_unique_id_key UNIQUE (selection_id, id_hmac),
    CONSTRAINT applicant_idempotency_key UNIQUE (selection_id, idempotency_key),
    FOREIGN KEY (selection_id, seq) REFERENCES veriflow.registrations(selection_id, seq),
    CHECK ((idempotency_key IS NULL) = (request_hmac IS NULL))
);
ALTER TABLE veriflow.registrations ADD CONSTRAINT registrations_private_row_fk
    FOREIGN KEY (selection_id, seq) REFERENCES veriflow.applicant_private(selection_id, seq)
    DEFERRABLE INITIALLY DEFERRED;

CREATE TABLE veriflow.decisions (
    selection_id text NOT NULL,
    seq bigint NOT NULL CHECK (seq BETWEEN 1 AND 9007199254740991),
    ticket bytea NOT NULL CHECK (octet_length(ticket) = 16),
    decision text NOT NULL CHECK (decision IN ('disqualify', 'reinstate')),
    reason text NOT NULL CHECK (reason ~ '^[A-Za-z0-9_-]{1,64}$'),
    at bigint NOT NULL CHECK (at BETWEEN 0 AND 9007199254740991),
    PRIMARY KEY (selection_id, seq),
    CONSTRAINT decisions_ticket_fk FOREIGN KEY (selection_id, ticket) REFERENCES veriflow.registrations(selection_id, ticket)
);

CREATE TABLE veriflow.commitments (
    selection_id text NOT NULL REFERENCES veriflow.selections(id),
    kind text NOT NULL CHECK (kind IN ('entries', 'decisions')),
    root bytea NOT NULL CHECK (octet_length(root) = 32),
    leaf_count bigint NOT NULL CHECK (leaf_count BETWEEN 0 AND 9007199254740991),
    canonical bytea NOT NULL CHECK (octet_length(canonical) BETWEEN 1 AND 8192),
    signature bytea NOT NULL CHECK (octet_length(signature) = 64),
    PRIMARY KEY (selection_id, kind)
);

CREATE TABLE veriflow.results (
    selection_id text PRIMARY KEY REFERENCES veriflow.selections(id),
    result_hash bytea NOT NULL CHECK (octet_length(result_hash) = 32),
    canonical bytea NOT NULL CHECK (octet_length(canonical) BETWEEN 1 AND 8192),
    signature bytea NOT NULL CHECK (octet_length(signature) = 64),
    outcomes bytea NOT NULL CHECK (octet_length(outcomes) > 0)
);

CREATE TABLE veriflow.audit_events (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    selection_id text NOT NULL REFERENCES veriflow.selections(id),
    organizer_id text REFERENCES veriflow.organizers(id),
    kind text NOT NULL CHECK (octet_length(kind) BETWEEN 1 AND 64),
    at bigint NOT NULL CHECK (at BETWEEN 0 AND 9007199254740991),
    details jsonb NOT NULL CHECK (jsonb_typeof(details) = 'object')
);

CREATE FUNCTION veriflow.reject_log_mutation() RETURNS trigger
LANGUAGE plpgsql SET search_path = pg_catalog, pg_temp AS $$
BEGIN
    RAISE EXCEPTION 'append-only table' USING ERRCODE = '55000';
END
$$;

CREATE TRIGGER registrations_append_only BEFORE UPDATE OR DELETE OR TRUNCATE ON veriflow.registrations
FOR EACH STATEMENT EXECUTE FUNCTION veriflow.reject_log_mutation();
CREATE TRIGGER decisions_append_only BEFORE UPDATE OR DELETE OR TRUNCATE ON veriflow.decisions
FOR EACH STATEMENT EXECUTE FUNCTION veriflow.reject_log_mutation();
CREATE TRIGGER audit_append_only BEFORE UPDATE OR DELETE OR TRUNCATE ON veriflow.audit_events
FOR EACH STATEMENT EXECUTE FUNCTION veriflow.reject_log_mutation();

CREATE FUNCTION veriflow.keep_locked_rules() RETURNS trigger
LANGUAGE plpgsql SET search_path = pg_catalog, pg_temp AS $$
BEGIN
    IF OLD.locked_at IS NOT NULL THEN
        RAISE EXCEPTION 'locked rules are immutable' USING ERRCODE = '55000';
    END IF;
    IF TG_OP = 'DELETE' THEN
        RETURN OLD;
    END IF;
    RETURN NEW;
END
$$;
CREATE TRIGGER rules_versions_locked_immutable BEFORE UPDATE OR DELETE ON veriflow.rules_versions
FOR EACH ROW EXECUTE FUNCTION veriflow.keep_locked_rules();
CREATE TRIGGER rules_versions_no_truncate BEFORE TRUNCATE ON veriflow.rules_versions
FOR EACH STATEMENT EXECUTE FUNCTION veriflow.reject_log_mutation();

-- A narrow locking API lets the runtime take a row lock without granting it
-- UPDATE on the selection status, counters or keys.
CREATE FUNCTION veriflow.lock_selection(target_id text, actor_id text)
RETURNS TABLE (status text, next_seq bigint, next_decision_seq bigint, public_key bytea, encrypted_private_key bytea)
LANGUAGE sql VOLATILE SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
    SELECT s.status, s.next_seq, s.next_decision_seq, s.public_key, s.encrypted_private_key
    FROM veriflow.selections AS s
    WHERE s.id = target_id AND (actor_id IS NULL OR s.organizer_id = actor_id)
    FOR UPDATE OF s
$$;

-- Direct inserts take the same selection lock before foreign key checks.
-- Realtime is sampled after the lock is obtained.
CREATE FUNCTION veriflow.gate_log_append() RETURNS trigger
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
DECLARE
    phase text;
    reasons text[];
    observed bigint;
    opens bigint;
    closes bigint;
    review_ends bigint;
BEGIN
    SELECT s.status INTO phase FROM veriflow.selections AS s WHERE s.id = NEW.selection_id FOR UPDATE;
    SELECT r.opens_at, r.closes_at, r.verification_closes_at, r.reason_codes
        INTO opens, closes, review_ends, reasons
        FROM veriflow.rules_versions AS r WHERE r.selection_id = NEW.selection_id AND r.locked_at IS NOT NULL;
    observed := floor(extract(epoch FROM clock_timestamp()))::bigint;
    IF TG_TABLE_NAME = 'registrations' THEN
        IF (phase = 'open' AND observed >= opens AND observed < closes AND NEW.at >= opens AND NEW.at <= observed)
            IS DISTINCT FROM true THEN
            RAISE EXCEPTION 'registration window closed' USING ERRCODE = '23514', CONSTRAINT = 'registration_window';
        END IF;
    ELSE
        IF (phase = 'verifying' AND observed >= closes AND observed < review_ends AND NEW.at >= closes AND NEW.at <= observed)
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

-- Only an inserted row consumes a sequence. ON CONFLICT DO NOTHING does not
-- fire an AFTER INSERT row trigger.
CREATE FUNCTION veriflow.advance_log_sequence() RETURNS trigger
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
BEGIN
    IF TG_TABLE_NAME = 'registrations' THEN
        UPDATE veriflow.selections SET next_seq = next_seq + 1
            WHERE id = NEW.selection_id AND next_seq = NEW.seq;
    ELSE
        UPDATE veriflow.selections SET next_decision_seq = next_decision_seq + 1
            WHERE id = NEW.selection_id AND next_decision_seq = NEW.seq;
    END IF;
    IF NOT FOUND THEN
        RAISE EXCEPTION 'non-contiguous sequence' USING ERRCODE = '23514', CONSTRAINT = 'log_sequence';
    END IF;
    RETURN NULL;
END
$$;

CREATE TRIGGER registrations_gate BEFORE INSERT ON veriflow.registrations
FOR EACH ROW EXECUTE FUNCTION veriflow.gate_log_append();
CREATE TRIGGER decisions_gate BEFORE INSERT ON veriflow.decisions
FOR EACH ROW EXECUTE FUNCTION veriflow.gate_log_append();
CREATE TRIGGER registrations_advance AFTER INSERT ON veriflow.registrations
FOR EACH ROW EXECUTE FUNCTION veriflow.advance_log_sequence();
CREATE TRIGGER decisions_advance AFTER INSERT ON veriflow.decisions
FOR EACH ROW EXECUTE FUNCTION veriflow.advance_log_sequence();

ALTER TABLE veriflow.registrations ENABLE ALWAYS TRIGGER registrations_append_only;
ALTER TABLE veriflow.decisions ENABLE ALWAYS TRIGGER decisions_append_only;

REVOKE ALL ON ALL TABLES IN SCHEMA veriflow FROM PUBLIC, veriflow_app;
REVOKE ALL ON ALL FUNCTIONS IN SCHEMA veriflow FROM PUBLIC, veriflow_app;
GRANT USAGE ON SCHEMA veriflow TO veriflow_app;
GRANT EXECUTE ON FUNCTION veriflow.lock_selection(text,text) TO veriflow_app;
GRANT INSERT (id, organizer_id, slug, public_key, encrypted_private_key) ON veriflow.selections TO veriflow_app;
GRANT SELECT (id, status, next_seq) ON veriflow.selections TO veriflow_app;
GRANT SELECT ON veriflow.rules_versions TO veriflow_app;
GRANT SELECT, INSERT ON veriflow.registrations, veriflow.decisions TO veriflow_app;
GRANT INSERT ON veriflow.applicant_private, veriflow.audit_events TO veriflow_app;
GRANT SELECT (selection_id, seq, idempotency_key, request_hmac) ON veriflow.applicant_private TO veriflow_app;

INSERT INTO veriflow.schema_version VALUES (1);
