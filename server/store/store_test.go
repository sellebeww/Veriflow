// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Vassel Goleyu

package store

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	json "encoding/json/v2"
	"errors"
	"fmt"
	"os"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"veriflow/core/merkle"
	"veriflow/core/rules"
	"veriflow/core/sign"
	"veriflow/core/types"
)

type harness struct {
	admin *pgxpool.Pool
	app   *pgxpool.Pool
	store *Store
}

func fixture(t *testing.T) harness {
	t.Helper()
	dsn := os.Getenv("VERIFLOW_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("VERIFLOW_TEST_DATABASE_URL is unset")
	}
	ctx := t.Context()
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal("invalid test PostgreSQL configuration")
	}
	db := "veriflow_f5_" + hex.EncodeToString(randomBytes(t, 8))
	parent, err := pgxpool.NewWithConfig(ctx, cfg)
	must(t, err)
	t.Cleanup(parent.Close)
	_, err = parent.Exec(ctx, "CREATE DATABASE "+pgx.Identifier{db}.Sanitize())
	must(t, err)
	t.Cleanup(func() {
		cleanup, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if _, err := parent.Exec(cleanup, "DROP DATABASE "+pgx.Identifier{db}.Sanitize()); err != nil {
			t.Error(err)
		}
	})
	dbCfg := cfg.Copy()
	dbCfg.ConnConfig.Database = db
	admin, err := pgxpool.NewWithConfig(ctx, dbCfg)
	must(t, err)
	t.Cleanup(admin.Close)
	must(t, MigrateUp(ctx, admin))
	appCfg := dbCfg.Copy()
	appCfg.MaxConns = 16
	appCfg.MinConns = 8
	appCfg.AfterConnect = func(ctx context.Context, conn *pgx.Conn) error {
		_, err := conn.Exec(ctx, "SET ROLE veriflow_app")
		return err
	}
	app, err := pgxpool.NewWithConfig(ctx, appCfg)
	must(t, err)
	t.Cleanup(app.Close)
	must(t, app.Ping(ctx))
	store, err := New(app, bytes.Repeat([]byte{0x42}, 32))
	must(t, err)
	_, err = admin.Exec(ctx, `INSERT INTO veriflow.organizers(id,email,password_hash) VALUES
		('organizer','organizer@example.invalid','test-password-hash'),
		('other','other@example.invalid','test-password-hash')`)
	must(t, err)
	return harness{admin, app, store}
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func randomBytes(t *testing.T, n int) []byte {
	t.Helper()
	out := make([]byte, n)
	_, err := rand.Read(out)
	must(t, err)
	return out
}

func lockedSelection(t *testing.T, h harness, id, status string, open, close, review int64, customize ...func(*types.Rules)) Selection {
	t.Helper()
	ctx := t.Context()
	sel, err := h.store.CreateSelection(ctx, NewSelection{ID: id, OrganizerID: "organizer", Slug: id})
	must(t, err)
	var encrypted []byte
	must(t, h.admin.QueryRow(ctx, "SELECT encrypted_private_key FROM veriflow.selections WHERE id=$1", id).Scan(&encrypted))
	private, err := h.store.keys.open(id, encrypted)
	must(t, err)
	defer clear(private)
	round, ok := (rules.QuicknetTimer{}).RoundAtOrAfter(rules.QuicknetChainHash, review+60)
	if !ok {
		t.Fatal("could not schedule the fixture")
	}
	min, maximum, scale := int64(0), int64(100), int64(1)
	r := types.Rules{
		V: 1, Selection: id, PublicKey: sel.PublicKey, Tracks: []types.Track{{ID: "a", Name: "Umum", Quota: 1}},
		Order: []string{"a"}, Attributes: []types.Attribute{{Key: "score", Type: "int", Min: &min, Max: &maximum, Scale: &scale}},
		Eligibility: map[string][]types.Predicate{"a": {}}, Ranking: map[string][]types.RankKey{"a": {{Attr: "score", Dir: "desc"}}},
		Reasons: []string{"syarat"}, OpensAt: open, ClosesAt: close, VerificationClosesAt: review,
		Randomness: types.RoundRef{ChainHash: rules.QuicknetChainHash, Round: round},
	}
	for _, apply := range customize {
		apply(&r)
	}
	canonical, err := r.Canonical()
	must(t, err)
	hash, err := types.RulesHash(r)
	must(t, err)
	sig, err := sign.Sign(sign.Rules, private, canonical)
	must(t, err)
	_, err = h.admin.Exec(ctx, `INSERT INTO veriflow.rules_versions
		(selection_id,version,canonical,rules_hash,signature,locked_at,opens_at,closes_at,verification_closes_at,reason_codes)
		VALUES($1,1,$2,$3,$4,$5,$6,$7,$8,$9)`,
		id, canonical, hash[:], sig, max(0, open-1), open, close, review, r.Reasons)
	must(t, err)
	_, err = h.admin.Exec(ctx, "UPDATE veriflow.selections SET status=$2 WHERE id=$1", id, status)
	must(t, err)
	return sel
}

func activeSelection(t *testing.T, h harness, id string) Selection {
	t.Helper()
	now := time.Now().Unix()
	return lockedSelection(t, h, id, "open", now-3600, now+3600, now+7200)
}

func candidate(i int) Entry {
	return Entry{Track: "a", Attrs: map[string]any{"score": int64(i % 101)}, Owner: fmt.Sprintf("%064x", i+1),
		Applicant: Applicant{FullName: "Synthetic private name", Contact: "private@example.invalid", UniqueID: fmt.Sprintf("synthetic-id-%d", i)}}
}

func wantCode(t *testing.T, err error, code Code) {
	t.Helper()
	var issue *Error
	if !errors.As(err, &issue) || issue.Code != code {
		t.Fatalf("got %v, want code %s", err, code)
	}
}

func register(t *testing.T, h harness, sel string, entry Entry) Registration {
	t.Helper()
	out, err := h.store.Register(t.Context(), sel, entry)
	must(t, err)
	return out
}

func TestKeyProtection(t *testing.T) {
	master := bytes.Repeat([]byte{0x42}, 32)
	protector, err := newKeyProtector(master)
	must(t, err)
	wrong, err := newKeyProtector(bytes.Repeat([]byte{0x24}, 32))
	must(t, err)
	_, private, err := ed25519.GenerateKey(nil)
	must(t, err)
	a, err := protector.seal("a", private)
	must(t, err)
	b, err := protector.seal("a", private)
	must(t, err)
	if bytes.Equal(a, b) || bytes.Contains(a, private.Seed()) {
		t.Fatal("ciphertext is deterministic or contains plaintext")
	}
	out, err := protector.open("a", a)
	must(t, err)
	if !bytes.Equal(out, private) {
		t.Fatal("decrypted key mismatch")
	}
	if _, err := wrong.open("a", a); err == nil {
		t.Fatal("wrong master key accepted")
	}
	if _, err := protector.open("b", a); err == nil {
		t.Fatal("ciphertext transplanted across selections")
	}
	a[len(a)-1] ^= 1
	if _, err := protector.open("a", a); err == nil {
		t.Fatal("tampered ciphertext accepted")
	}
	if _, err := newKeyProtector(make([]byte, 31)); err == nil {
		t.Fatal("invalid master key size accepted")
	}
}

func TestMasterKeyEnvironment(t *testing.T) {
	want := bytes.Repeat([]byte{0x17}, 32)
	t.Setenv("VERIFLOW_MASTER_KEY", base64.StdEncoding.EncodeToString(want))
	got, err := masterKeyFromEnvironment()
	must(t, err)
	if !bytes.Equal(got, want) {
		t.Fatal("loaded master key did not match")
	}
	for _, invalid := range []string{"", "invalid", base64.StdEncoding.EncodeToString(want[:31])} {
		t.Setenv("VERIFLOW_MASTER_KEY", invalid)
		_, err := masterKeyFromEnvironment()
		wantCode(t, err, InvalidMasterKey)
	}
}

func TestStoreMigrationRoundTrip(t *testing.T) {
	h := fixture(t)
	ctx := t.Context()
	must(t, MigrateUp(ctx, h.admin))
	var n int
	must(t, h.admin.QueryRow(ctx, `SELECT count(*) FROM information_schema.tables
		WHERE table_schema='veriflow' AND table_name IN ('organizers','selections','rules_versions','registrations',
		'applicant_private','decisions','commitments','results','audit_events')`).Scan(&n))
	if n != 9 {
		t.Fatalf("found %d of 9 tables", n)
	}
	must(t, MigrateDownDevelopment(ctx, h.admin))
	var schemaGone bool
	must(t, h.admin.QueryRow(ctx, "SELECT to_regnamespace('veriflow') IS NULL").Scan(&schemaGone))
	if !schemaGone {
		t.Fatal("dev down left Phase 5 schema")
	}
	must(t, MigrateUp(ctx, h.admin))
}

func TestRegistrationRejectionsAndRetry(t *testing.T) {
	h := fixture(t)
	now := time.Now().Unix()
	for _, tc := range []struct {
		id, status string
		start, end int64
	}{
		{"early", "open", now + 60, now + 300},
		{"late", "open", now - 300, now - 60},
		{"locked", "locked", now - 60, now + 300},
	} {
		t.Run(tc.id, func(t *testing.T) {
			lockedSelection(t, h, tc.id, tc.status, tc.start, tc.end, now+600)
			_, err := h.store.Register(t.Context(), tc.id, candidate(0))
			wantCode(t, err, RegistrationClosed)
		})
	}
	a := activeSelection(t, h, "active")
	second := activeSelection(t, h, "another")
	if second.PublicKey == a.PublicKey {
		t.Fatal("selection reused the signing key")
	}
	entry := candidate(1)
	entry.IdempotencyKey = "test-retry-1"
	result := register(t, h, a.ID, entry)
	if result.Leaf.Seq != 1 {
		t.Fatalf("first sequence is %d", result.Leaf.Seq)
	}
	if got := register(t, h, a.ID, entry); !reflect.DeepEqual(got, result) {
		t.Fatal("idempotent replay changed receipt")
	}
	entry.Attrs = map[string]any{"score": int(1)}
	if got := register(t, h, a.ID, entry); !reflect.DeepEqual(got, result) {
		t.Fatal("idempotent replay distinguished equivalent integer representations")
	}
	entry.Applicant.Contact = "different@example.invalid"
	_, err := h.store.Register(t.Context(), a.ID, entry)
	wantCode(t, err, IdempotencyConflict)
	duplicate := candidate(2)
	duplicate.Applicant.UniqueID = "  " + entry.Applicant.UniqueID + "  "
	_, err = h.store.Register(t.Context(), a.ID, duplicate)
	wantCode(t, err, DuplicateIdentity)
	duplicate = candidate(3)
	duplicate.Owner = entry.Owner
	_, err = h.store.Register(t.Context(), a.ID, duplicate)
	wantCode(t, err, DuplicateOwner)
	invalid := candidate(4)
	invalid.Attrs["score"] = 101
	_, err = h.store.Register(t.Context(), a.ID, invalid)
	wantCode(t, err, InvalidInput)
	invalid = candidate(4)
	invalid.Applicant.Contact = strings.Repeat("x", 257)
	_, err = h.store.Register(t.Context(), a.ID, invalid)
	wantCode(t, err, InvalidInput)
	if got := register(t, h, a.ID, candidate(4)); got.Leaf.Seq != 2 {
		t.Fatalf("failed requests consumed sequence numbers: %d", got.Leaf.Seq)
	}
	if got := register(t, h, second.ID, candidate(1)); got.Leaf.Seq != 1 {
		t.Fatal("unique ID was incorrectly shared across selections")
	}
	_, err = h.admin.Exec(t.Context(), "UPDATE veriflow.selections SET next_seq=$2 WHERE id=$1", a.ID, rules.MaxEntries+1)
	must(t, err)
	_, err = h.store.Register(t.Context(), a.ID, candidate(5))
	wantCode(t, err, EntryLimit)
	_, err = h.admin.Exec(t.Context(), "UPDATE veriflow.selections SET status='verifying' WHERE id=$1", a.ID)
	must(t, err)
	entry.Applicant.Contact = candidate(1).Applicant.Contact
	if got := register(t, h, a.ID, entry); !reflect.DeepEqual(got, result) {
		t.Fatal("retry after closure or capacity changed receipt")
	}
}

func TestRegistrationRollbackAndPrivateProjection(t *testing.T) {
	h := fixture(t)
	sel := activeSelection(t, h, "rollback")
	_, err := h.admin.Exec(t.Context(), `
		CREATE FUNCTION veriflow.test_fail_private() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN
			IF NEW.full_name='Synthetic failure' THEN
				RAISE EXCEPTION 'synthetic failure' USING DETAIL = NEW.contact;
			END IF;
			RETURN NEW;
		END
		$$;
		CREATE TRIGGER test_fail_private BEFORE INSERT ON veriflow.applicant_private
		FOR EACH ROW EXECUTE FUNCTION veriflow.test_fail_private();`)
	must(t, err)
	bad := candidate(0)
	bad.Applicant.FullName = "Synthetic failure"
	bad.IdempotencyKey = "rolled-back"
	_, err = h.store.Register(t.Context(), sel.ID, bad)
	wantCode(t, err, StorageFailure)
	if strings.Contains(err.Error(), bad.Applicant.Contact) {
		t.Fatal("database private detail surfaced in error")
	}
	registered := register(t, h, sel.ID, candidate(0))
	if registered.Leaf.Seq != 1 {
		t.Fatalf("rollback left gap before %d", registered.Leaf.Seq)
	}

	got, err := h.store.EntryByTicket(t.Context(), sel.ID, registered.Leaf.Ticket)
	must(t, err)
	entries, err := h.store.ListEntries(t.Context(), sel.ID, 0, 10)
	must(t, err)
	proof, err := h.store.AuditProof(t.Context(), sel.ID, registered.Leaf.Ticket)
	must(t, err)
	for _, data := range []any{registered, got, entries, proof, []types.Decision{}} {
		raw, err := json.Marshal(data)
		must(t, err)
		for _, private := range []string{bad.Applicant.Contact, "Synthetic private name", bad.Applicant.UniqueID, "id_hmac",
			"request_hmac", "encrypted_private_key", "idempotency", "secret", "applicant", "contact", "full_name"} {
			if bytes.Contains(raw, []byte(private)) {
				t.Fatalf("public projection of %T contained private data", data)
			}
		}
		checkPublicType(t, reflect.TypeOf(data))
	}
	var idHash []byte
	must(t, h.admin.QueryRow(t.Context(), "SELECT id_hmac FROM veriflow.applicant_private WHERE selection_id=$1", sel.ID).Scan(&idHash))
	if len(idHash) != 32 || bytes.Contains(idHash, []byte(bad.Applicant.UniqueID)) {
		t.Fatal("unique ID was not persisted as a digest")
	}
	_, err = h.app.Exec(t.Context(), "SELECT full_name,contact,id_hmac FROM veriflow.applicant_private")
	requireSQLState(t, err, "42501")
}

func checkPublicType(t *testing.T, typ reflect.Type) {
	t.Helper()
	switch typ.Kind() {
	case reflect.Slice, reflect.Array, reflect.Pointer:
		checkPublicType(t, typ.Elem())
	case reflect.Struct:
		for i := range typ.NumField() {
			field := typ.Field(i)
			if slices.Contains([]string{"FullName", "Contact", "UniqueID", "IDHMAC", "Applicant", "IdempotencyKey",
				"EncryptedPrivateKey", "Secret"}, field.Name) {
				t.Fatalf("public type %s contains %s", typ, field.Name)
			}
			checkPublicType(t, field.Type)
		}
	}
}

func requireSQLState(t *testing.T, err error, state string) {
	t.Helper()
	var pg *pgconn.PgError
	if !errors.As(err, &pg) || pg.Code != state {
		t.Fatalf("got %v, expected SQLSTATE %s", err, state)
	}
}

func TestDecisionAppendOnlyAndProofCache(t *testing.T) {
	h := fixture(t)
	now := time.Now().Unix()
	closeAt := now + 3
	sel := lockedSelection(t, h, "review", "open", now-60, closeAt, now+600)
	a := register(t, h, sel.ID, candidate(0))
	b := register(t, h, sel.ID, candidate(1))
	input := DecisionInput{Ticket: a.Leaf.Ticket, Decision: "disqualify", Reason: "syarat"}
	_, err := h.store.RecordDecision(t.Context(), "organizer", sel.ID, input)
	wantCode(t, err, DecisionClosed)
	initial, err := h.store.AuditProof(t.Context(), sel.ID, a.Leaf.Ticket)
	must(t, err)
	if h.store.trees.get(sel.ID, 2) != nil {
		t.Fatal("an open tree was cached")
	}

	waitForClose(closeAt)
	_, err = h.admin.Exec(t.Context(), "UPDATE veriflow.selections SET status='verifying' WHERE id=$1", sel.ID)
	must(t, err)
	_, err = h.store.RecordDecision(t.Context(), "other", sel.ID, input)
	wantCode(t, err, NotFound)
	bad := input
	bad.Reason = "missing"
	_, err = h.store.RecordDecision(t.Context(), "organizer", sel.ID, bad)
	wantCode(t, err, InvalidInput)
	bad = input
	bad.Ticket = strings.Repeat("f", 32)
	_, err = h.store.RecordDecision(t.Context(), "organizer", sel.ID, bad)
	wantCode(t, err, NotFound)
	first, err := h.store.RecordDecision(t.Context(), "organizer", sel.ID, input)
	must(t, err)
	input.Decision = "reinstate"
	second, err := h.store.RecordDecision(t.Context(), "organizer", sel.ID, input)
	must(t, err)
	if first.Seq != 1 || second.Seq != 2 {
		t.Fatalf("decision sequence: %d, %d", first.Seq, second.Seq)
	}
	log, err := h.store.ListDecisions(t.Context(), sel.ID, 1, 1)
	must(t, err)
	if !reflect.DeepEqual(log, []types.Decision{second}) {
		t.Fatalf("unexpected decision page: %+v", log)
	}
	proof, err := h.store.AuditProof(t.Context(), sel.ID, b.Leaf.Ticket)
	must(t, err)
	cache := h.store.trees.get(sel.ID, 2)
	if cache == nil || proof.Root != initial.Root || proof.Index != 1 {
		t.Fatal("closed snapshot was not cached with the same root")
	}
	verifyProof(t, b.Leaf, proof)
	_, err = h.store.AuditProof(t.Context(), sel.ID, a.Leaf.Ticket)
	must(t, err)
	if h.store.trees.get(sel.ID, 2) != cache {
		t.Fatal("immutable tree was rebuilt instead of reused")
	}
	for _, table := range []string{"registrations", "decisions"} {
		for _, operation := range []string{"UPDATE veriflow.%s SET at=at", "DELETE FROM veriflow.%s", "TRUNCATE veriflow.%s CASCADE"} {
			statement := fmt.Sprintf(operation, table)
			_, err := h.admin.Exec(t.Context(), statement)
			requireSQLState(t, err, "55000")
			_, err = h.app.Exec(t.Context(), statement)
			requireSQLState(t, err, "42501")
		}
	}
	_, err = h.app.Exec(t.Context(), "UPDATE veriflow.selections SET next_seq=1 WHERE id=$1", sel.ID)
	requireSQLState(t, err, "42501")

	const concurrent = 24
	var appended [concurrent]types.Decision
	var failures [concurrent]error
	var workers sync.WaitGroup
	for i := range appended {
		workers.Go(func() {
			appended[i], failures[i] = h.store.RecordDecision(t.Context(), "organizer", sel.ID, input)
		})
	}
	workers.Wait()
	for _, err := range failures {
		must(t, err)
	}
	slices.SortFunc(appended[:], func(a, b types.Decision) int { return int(a.Seq - b.Seq) })
	log, err = h.store.ListDecisions(t.Context(), sel.ID, 2, concurrent)
	must(t, err)
	if !reflect.DeepEqual(log, appended[:]) {
		t.Fatal("concurrent decision results differ from persisted order")
	}
	for i, decision := range log {
		if decision.Seq != int64(i+3) {
			t.Fatalf("decision sequence has a gap at %d", i+3)
		}
	}
}

func waitForClose(unix int64) {
	if remaining := time.Until(time.Unix(unix, 0).Add(30 * time.Millisecond)); remaining > 0 {
		time.Sleep(remaining)
	}
}

func verifyProof(t *testing.T, leaf types.Leaf, proof AuditProof) {
	t.Helper()
	hash, err := types.LeafHash(leaf)
	must(t, err)
	root, err := hex.DecodeString(proof.Root)
	must(t, err)
	path := make([]merkle.Hash, 0, len(proof.Path))
	for _, item := range proof.Path {
		raw, err := hex.DecodeString(item)
		must(t, err)
		path = append(path, merkle.Hash(raw))
	}
	if !merkle.VerifyInclusion(hash, proof.Index, proof.Count, path, merkle.Hash(root)) {
		t.Fatal("stored inclusion proof did not verify")
	}
}

func TestRegistrationRechecksDeadlineAfterLock(t *testing.T) {
	h := fixture(t)
	now := time.Now().Unix()
	closeAt := now + 3
	sel := lockedSelection(t, h, "wait-lock", "open", now-60, closeAt, now+600)
	tx, err := h.admin.Begin(t.Context())
	must(t, err)
	t.Cleanup(func() {
		err := tx.Rollback(context.Background())
		if err != nil && !errors.Is(err, pgx.ErrTxClosed) {
			t.Error(err)
		}
	})
	var id string
	must(t, tx.QueryRow(t.Context(), "SELECT id FROM veriflow.selections WHERE id=$1 FOR UPDATE", sel.ID).Scan(&id))
	result := make(chan error, 1)
	go func() {
		_, err := h.store.Register(t.Context(), sel.ID, candidate(0))
		result <- err
	}()
	select {
	case err := <-result:
		t.Fatalf("registration completed while selection row was locked: %v", err)
	case <-time.After(50 * time.Millisecond):
	}
	waitForClose(closeAt)
	must(t, tx.Commit(t.Context()))
	wantCode(t, <-result, RegistrationClosed)
	var seq int64
	must(t, h.admin.QueryRow(t.Context(), "SELECT next_seq FROM veriflow.selections WHERE id=$1", sel.ID).Scan(&seq))
	if seq != 1 {
		t.Fatalf("rejection consumed a sequence: %d", seq)
	}
}

func TestRegistrationBurst(t *testing.T) {
	const n = 2_000
	h := fixture(t)
	sel := activeSelection(t, h, "burst")
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
	defer cancel()
	type response struct {
		reg     Registration
		err     error
		latency time.Duration
	}
	results := make([]response, n)
	start := make(chan struct{})
	var workers sync.WaitGroup
	for i := range results {
		workers.Go(func() {
			<-start
			begin := time.Now()
			reg, err := h.store.Register(ctx, sel.ID, candidate(i))
			results[i] = response{reg, err, time.Since(begin)}
		})
	}
	begin := time.Now()
	close(start)
	workers.Wait()
	wall := time.Since(begin)
	if h.app.Stat().TotalConns() < 2 {
		t.Fatal("burst was not exercised through multiple pooled connections")
	}
	latencies := make([]time.Duration, n)
	receipts := make(map[string]Registration, n)
	key, err := hex.DecodeString(sel.PublicKey)
	must(t, err)
	for i, result := range results {
		if result.err != nil {
			t.Fatalf("candidate %d: %v", i, result.err)
		}
		leaf := result.reg.Leaf
		if _, duplicate := receipts[leaf.Ticket]; duplicate {
			t.Fatal("duplicate ticket")
		}
		receipts[leaf.Ticket] = result.reg
		latencies[i] = result.latency
		hash, err := types.LeafHash(leaf)
		must(t, err)
		r := result.reg.Receipt.Payload
		if r.Leaf != hash.String() || r.Seq != leaf.Seq || r.Ticket != leaf.Ticket || r.Selection != leaf.Selection || r.At != leaf.At {
			t.Fatal("receipt and leaf differ")
		}
		payload, err := r.Canonical()
		must(t, err)
		signature, err := hex.DecodeString(result.reg.Receipt.Signature)
		must(t, err)
		if !sign.Verify(sign.Receipt, key, payload, signature) {
			t.Fatal("invalid issued receipt")
		}
	}
	var leaves []types.Leaf
	for len(leaves) < n {
		page, err := h.store.ListEntries(ctx, sel.ID, int64(len(leaves)), 101)
		must(t, err)
		if len(page) == 0 {
			t.Fatal("short burst entry list")
		}
		leaves = append(leaves, page...)
	}
	hashes := make([]merkle.Hash, n)
	for i, leaf := range leaves {
		r, ok := receipts[leaf.Ticket]
		if leaf.Seq != int64(i+1) || !ok || !reflect.DeepEqual(leaf, r.Leaf) {
			t.Fatalf("unexpected persisted leaf at %d", i)
		}
		hashes[i], err = types.LeafHash(leaf)
		must(t, err)
	}
	tree := merkle.NewFromLeafHashes(hashes)
	for i, leaf := range hashes {
		proof, err := tree.Proof(i)
		must(t, err)
		if !merkle.VerifyInclusion(leaf, i, n, proof, tree.Root()) {
			t.Fatalf("invalid proof at %d", i)
		}
	}
	proof, err := h.store.AuditProof(ctx, sel.ID, leaves[n/2].Ticket)
	must(t, err)
	verifyProof(t, leaves[n/2], proof)
	if proof.Root != tree.Root().String() {
		t.Fatal("database reader root differs from full log")
	}
	slices.Sort(latencies)
	t.Logf("SINTETIS registrations=%d pool_connections=%d wall=%v p50=%v p95=%v max=%v",
		n, h.app.Stat().TotalConns(), wall, latencies[n/2-1], latencies[n*95/100-1], latencies[n-1])
}

func TestDatabaseSequenceGuardWithSkippedAndIncompleteInserts(t *testing.T) {
	h := fixture(t)
	ctx := t.Context()
	sel := activeSelection(t, h, "direct-insert")
	register(t, h, sel.ID, candidate(0))
	_, err := h.app.Exec(ctx, `INSERT INTO veriflow.registrations
		(selection_id,seq,ticket,track,attrs,owner,leaf_hash,receipt_sig,at)
		SELECT selection_id,2,ticket,track,attrs,owner,leaf_hash,receipt_sig,at
		FROM veriflow.registrations WHERE selection_id=$1 AND seq=1 ON CONFLICT DO NOTHING`, sel.ID)
	must(t, err)
	insert := `INSERT INTO veriflow.registrations
		(selection_id,seq,ticket,track,attrs,owner,leaf_hash,receipt_sig,at)
		SELECT selection_id,$2,decode(repeat('ad',16),'hex'),track,attrs,decode(repeat('ad',32),'hex'),leaf_hash,receipt_sig,at
		FROM veriflow.registrations WHERE selection_id=$1 AND seq=1`
	_, err = h.app.Exec(ctx, insert, sel.ID, 3)
	requireSQLState(t, err, "23514")
	_, err = h.app.Exec(ctx, insert, sel.ID, 2)
	requireSQLState(t, err, "23503")
	if got := register(t, h, sel.ID, candidate(1)); got.Leaf.Seq != 2 {
		t.Fatalf("failed or skipped insert advanced the counter to %d", got.Leaf.Seq)
	}
}

func TestUnicodeAttrsRoundTrip(t *testing.T) {
	h := fixture(t)
	ctx := t.Context()
	now := time.Now().Unix()
	const value = "e\u0301\x00\\0\u2028🙂"
	tooLarge := strings.Repeat("\\", 4096)
	sel := lockedSelection(t, h, "unicode", "open", now-60, now+600, now+900, func(r *types.Rules) {
		r.Attributes = append(r.Attributes, types.Attribute{Key: "text", Type: "enum", Values: []string{value, tooLarge}})
	})
	input := candidate(1)
	input.Attrs["text"] = tooLarge
	_, err := h.store.Register(ctx, sel.ID, input)
	wantCode(t, err, InvalidInput)
	input.Attrs["text"] = value
	input.IdempotencyKey = "unicode-retry"
	receipt := register(t, h, sel.ID, input)
	replay := register(t, h, sel.ID, input)
	got, err := h.store.EntryByTicket(ctx, sel.ID, receipt.Leaf.Ticket)
	must(t, err)
	if !reflect.DeepEqual(receipt, replay) || !reflect.DeepEqual(got, receipt.Leaf) || got.Attrs["text"] != value {
		t.Fatal("JSONB storage changed canonical string data")
	}
	proof, err := h.store.AuditProof(ctx, sel.ID, receipt.Leaf.Ticket)
	must(t, err)
	verifyProof(t, got, proof)
}

func TestConcurrentIdempotentReplay(t *testing.T) {
	h := fixture(t)
	ctx := t.Context()
	sel := activeSelection(t, h, "retry-burst")
	input := candidate(1)
	input.IdempotencyKey = "same-request"
	var results [24]Registration
	var failures [24]error
	start := make(chan struct{})
	var workers sync.WaitGroup
	for i := range results {
		workers.Go(func() {
			<-start
			results[i], failures[i] = h.store.Register(ctx, sel.ID, input)
		})
	}
	close(start)
	workers.Wait()
	for i, err := range failures {
		must(t, err)
		if !reflect.DeepEqual(results[0], results[i]) {
			t.Fatal("concurrent replay issued a different receipt")
		}
	}
	list, err := h.store.ListEntries(ctx, sel.ID, 0, 24)
	must(t, err)
	if len(list) != 1 || list[0].Seq != 1 {
		t.Fatal("concurrent replay appended more than one entry")
	}
}

func TestLifecycleUpgradePreservesExistingRows(t *testing.T) {
	h := fixture(t)
	ctx := t.Context()
	_, err := h.admin.Exec(ctx, consoleDown+lifecycleDown)
	must(t, err)
	input := NewSelection{ID: "preexisting", OrganizerID: "organizer", Slug: "preexisting"}
	must(t, err)
	_, err = h.admin.Exec(ctx, `INSERT INTO veriflow.selections(id,organizer_id,slug,public_key,encrypted_private_key) VALUES($1,$2,$3,$4,$5)`, input.ID, input.OrganizerID, input.Slug, make([]byte, 32), make([]byte, 61))
	must(t, err)
	must(t, MigrateUp(ctx, h.admin))
	got, err := h.store.Owned(ctx, input.OrganizerID, input.ID)
	must(t, err)
	if got.ID != input.ID || got.Slug != input.Slug || got.Name != input.Slug || got.TimeZone != "Asia/Jakarta" {
		t.Fatalf("migration changed prior selection: %+v", got)
	}
	must(t, h.store.CheckRuntime(ctx))
}
