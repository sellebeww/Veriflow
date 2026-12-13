// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Vassel Goleyu

package server

import (
	"bytes"
	"context"
	"encoding/hex"
	stdjson "encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	corestate "veriflow/core/lifecycle"
	"veriflow/core/quicknet"
	"veriflow/core/rules"
	"veriflow/core/types"
	"veriflow/server/lifecycle"
	"veriflow/server/store"
)

func requireOK(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func lifecycleStore(t *testing.T) (*pgxpool.Pool, *store.Store) {
	t.Helper()
	dsn := os.Getenv("VERIFLOW_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("VERIFLOW_TEST_DATABASE_URL is unset")
	}
	ctx := t.Context()
	cfg, err := pgxpool.ParseConfig(dsn)
	requireOK(t, err)
	parent, err := pgxpool.NewWithConfig(ctx, cfg)
	requireOK(t, err)
	t.Cleanup(parent.Close)
	db := "veriflow_f6_" + randomHex(8)
	ident := pgx.Identifier{db}.Sanitize()
	_, err = parent.Exec(ctx, "CREATE DATABASE "+ident)
	requireOK(t, err)
	t.Cleanup(func() {
		cleanup, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if _, err := parent.Exec(cleanup, "DROP DATABASE "+ident); err != nil {
			t.Error(err)
		}
	})
	cfg = cfg.Copy()
	cfg.ConnConfig.Database = db
	owner, err := pgxpool.NewWithConfig(ctx, cfg)
	requireOK(t, err)
	t.Cleanup(owner.Close)
	requireOK(t, store.MigrateUp(ctx, owner))
	for _, stmt := range []string{
		`CREATE TABLE public.test_clock(second bigint)`,
		`INSERT INTO public.test_clock VALUES (0)`,
		`CREATE OR REPLACE FUNCTION veriflow.current_second() RETURNS bigint LANGUAGE sql VOLATILE
       AS 'SELECT second FROM public.test_clock'`,
		`GRANT SELECT ON public.test_clock TO veriflow_app`,
	} {
		_, err = owner.Exec(ctx, stmt)
		requireOK(t, err)
	}
	cfg = cfg.Copy()
	cfg.AfterConnect = func(ctx context.Context, c *pgx.Conn) error {
		_, err := c.Exec(ctx, "SET ROLE veriflow_app")
		return err
	}
	app, err := pgxpool.NewWithConfig(ctx, cfg)
	requireOK(t, err)
	t.Cleanup(app.Close)
	s, err := store.New(app, bytes.Repeat([]byte{42}, 32))
	requireOK(t, err)
	requireOK(t, s.CheckRuntime(ctx))
	privileged, err := store.New(owner, bytes.Repeat([]byte{42}, 32))
	requireOK(t, err)
	if privileged.CheckRuntime(ctx) == nil {
		t.Fatal("privileged runtime connection accepted")
	}
	return owner, s
}

type apiClient struct {
	handler http.Handler
	cookie  *http.Cookie
	csrf    string
	idem    string
}

func (c apiClient) request(method, path, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set(csrfHeader, c.csrf)
	req.Header.Set("Idempotency-Key", c.idem)
	if c.cookie != nil {
		req.AddCookie(c.cookie)
	}
	w := httptest.NewRecorder()
	c.handler.ServeHTTP(w, req)
	return w
}

func (c apiClient) expect(t *testing.T, method, path, body string, status int) *httptest.ResponseRecorder {
	t.Helper()
	w := c.request(method, path, body)
	if w.Code != status {
		t.Fatalf("%s %s got %d want %d: %s", method, path, w.Code, status, w.Body)
	}
	return w
}

func loginForTest(t *testing.T, h http.Handler, email string) apiClient {
	t.Helper()
	c := apiClient{handler: h, csrf: "bootstrap"}
	body := fmt.Sprintf(`{"email":%q,"password":"synthetic-test-passphrase"}`, email)
	c.expect(t, "POST", "/api/v1/admin/accounts", body, 202)
	w := c.expect(t, "POST", "/api/v1/admin/login", body, 200)
	var session struct {
		CSRF string `json:"csrf"`
	}
	requireOK(t, stdjson.Unmarshal(w.Body.Bytes(), &session))
	cookies := w.Result().Cookies()
	if len(cookies) != 1 || !cookies[0].HttpOnly || cookies[0].SameSite != http.SameSiteStrictMode || !cookies[0].Secure {
		t.Fatal("incorrect session cookie")
	}
	c.cookie, c.csrf = cookies[0], session.CSRF
	return c
}

func replayFixture(t *testing.T) lifecycle.Replay {
	t.Helper()
	var replay lifecycle.Replay
	for _, round := range []int64{9999979, 9999980, 10000000} {
		raw, err := os.ReadFile(fmt.Sprintf("../spec/vectors/drand/quicknet-round-%d.json", round))
		requireOK(t, err)
		requireOK(t, replay.Add(raw))
	}
	return replay
}

func TestLifecycleAPIAndOfflineVerifiers(t *testing.T) {
	db, s := lifecycleStore(t)
	ctx := t.Context()
	setClock := func(at int64) {
		_, err := db.Exec(ctx, "UPDATE public.test_clock SET second=$1", at)
		requireOK(t, err)
	}
	public := apiClient{handler: publicPrivacyAudit(t, NewAPI(http.Dir("../web/dist"), s, APIConfig{Simulation: true})), idem: "phase6-retry"}
	organizer := loginForTest(t, public.handler, "owner@example.invalid")
	other := loginForTest(t, public.handler, "other@example.invalid")
	badCSRF := organizer
	badCSRF.csrf = "wrong"
	badCSRF.expect(t, "POST", "/api/v1/admin/selections", `{"slug":"phase-six"}`, 403)
	var sel store.Selection
	create := organizer.expect(t, "POST", "/api/v1/admin/selections", `{"slug":"phase-six","name":"Seleksi Enam","time_zone":"Asia/Makassar"}`, 201)
	requireOK(t, stdjson.Unmarshal(create.Body.Bytes(), &sel))
	if sel.Name != "Seleksi Enam" || sel.TimeZone != "Asia/Makassar" {
		t.Fatal("console metadata was not persisted")
	}
	adminPath := "/api/v1/admin/selections/" + sel.ID
	url := "/api/v1/s/phase-six"
	public.expect(t, "GET", url, "", 404)
	for _, test := range []struct{ method, path, body string }{
		{"GET", "", ""}, {"GET", "/rules", ""}, {"PUT", "/rules", "{}"}, {"POST", "/lock", ""}, {"POST", "/decisions", "{}"},
	} {
		got := other.expect(t, test.method, adminPath+test.path, test.body, 404)
		absent := other.expect(t, test.method, "/api/v1/admin/selections/nonexistent"+test.path, test.body, 404)
		if got.Body.String() != absent.Body.String() {
			t.Fatal("cross-owner response differs from absent selection")
		}
	}
	if got := other.expect(t, "GET", "/api/v1/admin/selections", "", 200); strings.Contains(got.Body.String(), sel.ID) {
		t.Fatal("list leaked a selection")
	}
	replay := replayFixture(t)
	newScheduler := func(anchor int64) *lifecycle.Scheduler {
		fake := replay
		fake.LatestRound = fake.Rounds[anchor]
		runner, err := lifecycle.New(s, lifecycle.Config{Environment: "development", Mode: "simulation"}, fake)
		requireOK(t, err)
		return runner
	}
	closeAt, _ := quicknet.TimeOf(9999979)
	reviewAt, _ := quicknet.TimeOf(9999980)
	resultAt, _ := quicknet.TimeOf(10000000)
	openAt := closeAt - 30
	setClock(openAt - 1)
	r := types.Rules{V: 1, Selection: sel.ID, PublicKey: sel.PublicKey, Tracks: []types.Track{{ID: "a", Name: "Umum", Quota: 1}},
		Order: []string{"a"}, Eligibility: map[string][]types.Predicate{"a": {}}, Ranking: map[string][]types.RankKey{"a": {}}, Reasons: []string{"syarat"},
		OpensAt: openAt, ClosesAt: closeAt, VerificationClosesAt: reviewAt, Randomness: types.RoundRef{ChainHash: rules.QuicknetChainHash, Round: 10000000}}
	raw, err := r.Canonical()
	requireOK(t, err)
	organizer.expect(t, "PUT", adminPath+"/rules", string(raw), 204)
	wrongHash := fmt.Sprintf(`{"rules_hash":%q}`, strings.Repeat("0", 64))
	organizer.expect(t, "POST", adminPath+"/lock", wrongHash, 409)
	digest, err := types.RulesHash(r)
	requireOK(t, err)
	lockPayload := fmt.Sprintf(`{"rules_hash":%q}`, digest.String())
	organizer.expect(t, "POST", adminPath+"/lock", lockPayload, 204)
	organizer.expect(t, "POST", adminPath+"/lock", lockPayload, 204)
	organizer.expect(t, "POST", adminPath+"/lock", wrongHash, 409)
	organizer.expect(t, "PUT", adminPath+"/rules", string(raw), 409)
	public.expect(t, "GET", url+"/entries", "", 409)
	public.expect(t, "GET", url+"/bundle", "", 409)
	due := func(to string) store.Work {
		t.Helper()
		list, err := s.Due(ctx)
		requireOK(t, err)
		if len(list) != 1 || list[0].To != to {
			t.Fatalf("unexpected due work: %+v wanted %s", list, to)
		}
		return list[0]
	}
	step := func(runner *lifecycle.Scheduler, w store.Work) {
		t.Helper()
		changed, err := runner.Step(ctx, w)
		requireOK(t, err)
		if !changed {
			t.Fatal("due transition did not commit")
		}
	}
	setClock(openAt)
	due(corestate.Open)
	runCtx, cancel := context.WithCancel(ctx)
	stopped := make(chan struct{})
	reported := make(chan error, 1)
	runner := newScheduler(9999979)
	go func() {
		defer close(stopped)
		runner.Run(runCtx, func(err error) {
			select {
			case reported <- err:
			default:
			}
		})
	}()
	t.Cleanup(func() { cancel(); <-stopped })
	var phase store.Selection
	for until := time.Now().Add(3 * time.Second); time.Now().Before(until); {
		phase, err = s.BySlug(ctx, "phase-six")
		requireOK(t, err)
		if phase.Status == corestate.Open {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	cancel()
	<-stopped
	select {
	case err := <-reported:
		t.Fatal(err)
	default:
	}
	if phase.Status != corestate.Open {
		t.Fatal("scheduler goroutine did not open the selection")
	}
	submit := fmt.Sprintf(`{"track":"a","attrs":{},"owner":"%s","full_name":"Private Fixture","contact":"private@example.invalid","unique_id":"private-id"}`, strings.Repeat("a", 64))
	first := public.expect(t, "POST", url+"/register", submit, 200)
	var registration store.Registration
	requireOK(t, stdjson.Unmarshal(first.Body.Bytes(), &registration))
	more := public
	for i, letter := range []string{"c", "d"} {
		more.idem = "phase6-" + letter
		next := strings.Replace(submit, strings.Repeat("a", 64), strings.Repeat(letter, 64), 1)
		next = strings.Replace(next, "private-id", fmt.Sprintf("private-id-%d", i), 1)
		more.expect(t, "POST", url+"/register", next, 200)
	}
	decision := fmt.Sprintf(`{"ticket":%q,"decision":"disqualify","reason":"syarat"}`, registration.Leaf.Ticket)
	organizer.expect(t, "POST", adminPath+"/decisions", decision, 409)
	ticketPath := adminPath + "/tickets/" + registration.Leaf.Ticket
	organizer.expect(t, "GET", ticketPath, "", 409)
	other.expect(t, "GET", ticketPath, "", 404)

	// Fail after artifact insertion and force a new scheduler process to retry.
	_, err = db.Exec(ctx, `CREATE FUNCTION public.interrupt_transition() RETURNS trigger LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog,pg_temp AS $$
 BEGIN IF NEW.status IN ('verifying','awaiting_randomness','executed') THEN PERFORM pg_terminate_backend(pg_backend_pid()); END IF; RETURN NEW; END $$;
 CREATE TRIGGER interrupt_transition BEFORE UPDATE OF status ON veriflow.selections
 FOR EACH ROW EXECUTE FUNCTION public.interrupt_transition()`)
	requireOK(t, err)
	setClock(closeAt)
	opening := due(corestate.Verifying)
	changed, err := newScheduler(9999979).Step(ctx, opening)
	if changed || err == nil {
		t.Fatal("failure did not roll back the entry commitment")
	}
	var count int
	requireOK(t, db.QueryRow(ctx, "SELECT count(*) FROM veriflow.commitments").Scan(&count))
	if count != 0 {
		t.Fatal("partially published entries commitment")
	}
	setClock(closeAt - 1)
	changedRequest := strings.ReplaceAll(submit, "private-id", "other-id")
	changedRequest = strings.ReplaceAll(changedRequest, strings.Repeat("a", 64), strings.Repeat("b", 64))
	reversed := httptest.NewRecorder()
	public.handler.ServeHTTP(reversed, httptest.NewRequest("POST", url+"/register", strings.NewReader(changedRequest)))
	if reversed.Code != 409 {
		t.Fatalf("clock rollback reopened a frozen log: %d", reversed.Code)
	}
	setClock(closeAt)
	_, err = db.Exec(ctx, `ALTER TABLE veriflow.selections DISABLE TRIGGER interrupt_transition`)
	requireOK(t, err)

	var wg sync.WaitGroup
	answers := make(chan bool, 2)
	errs := make(chan error, 2)
	for range 2 {
		runner := newScheduler(9999979)
		wg.Go(func() { ok, err := runner.Step(ctx, opening); answers <- ok; errs <- err })
	}
	racingRegistration := make(chan int, 1)
	wg.Go(func() {
		changedRequest := strings.Replace(submit, strings.Repeat("a", 64), strings.Repeat("b", 64), 1)
		req := httptest.NewRequest("POST", url+"/register", strings.NewReader(changedRequest))
		w := httptest.NewRecorder()
		public.handler.ServeHTTP(w, req)
		racingRegistration <- w.Code
	})
	wg.Wait()
	firstAdvance, secondAdvance := <-answers, <-answers
	if firstAdvance == secondAdvance {
		t.Fatal("exactly one scheduler must commit")
	}
	requireOK(t, <-errs)
	requireOK(t, <-errs)
	if got := <-racingRegistration; got != 409 {
		t.Fatalf("registration crossed the cutoff: %d", got)
	}
	again := public.expect(t, "POST", url+"/register", submit, 200)
	if first.Body.String() != again.Body.String() {
		t.Fatal("receipt replay differs")
	}
	summaries := []string{public.expect(t, "GET", url, "", 200).Body.String(), again.Body.String()}
	page := public.expect(t, "GET", url+"/entries?limit=1", "", 200)
	summaries = append(summaries, page.Body.String())
	if !strings.Contains(page.Body.String(), `"next_after":1`) {
		t.Fatal("invalid pagination")
	}
	continued := public.expect(t, "GET", url+"/entries?after=1&limit=1", "", 200)
	if !strings.Contains(continued.Body.String(), `"next_after":2`) {
		t.Fatal("invalid next-page cursor")
	}
	public.expect(t, "GET", url+"/entries?limit=501", "", 400)
	proof := public.expect(t, "GET", url+"/entries/"+registration.Leaf.Ticket+"/proof", "", 200)
	summaries = append(summaries, proof.Body.String())
	if !strings.Contains(proof.Body.String(), `"round":9999979`) {
		t.Fatal("proof lacks signed entry anchor")
	}
	beforeDecision := organizer.expect(t, "GET", ticketPath, "", 200)
	if strings.Contains(beforeDecision.Body.String(), `"decision"`) {
		t.Fatal("unexpected decision")
	}
	organizer.expect(t, "POST", adminPath+"/decisions", decision, 201)
	ticketResponse := organizer.expect(t, "GET", ticketPath, "", 200)
	if !strings.Contains(ticketResponse.Body.String(), `"decision":"disqualify"`) {
		t.Fatal("ticket lookup did not return its latest decision")
	}
	setClock(reviewAt)
	organizer.expect(t, "GET", ticketPath, "", 409)
	reviewWork := due(corestate.Awaiting)
	_, err = db.Exec(ctx, `ALTER TABLE veriflow.selections ENABLE TRIGGER interrupt_transition`)
	requireOK(t, err)
	if ok, err := newScheduler(9999980).Step(ctx, reviewWork); ok || err == nil {
		t.Fatal("partial decision commitment failure did not roll back")
	}
	requireOK(t, db.QueryRow(ctx, "SELECT count(*) FROM veriflow.commitments").Scan(&count))
	if count != 1 {
		t.Fatal("partially published decision commitment")
	}
	_, err = db.Exec(ctx, `ALTER TABLE veriflow.selections DISABLE TRIGGER interrupt_transition`)
	requireOK(t, err)
	step(newScheduler(9999980), reviewWork)
	summaries = append(summaries, public.expect(t, "GET", url+"/decisions", "", 200).Body.String())
	public.expect(t, "GET", url+"/result", "", 409)
	setClock(resultAt)
	execution := due(corestate.Executed)
	if ok, err := s.Advance(ctx, execution, replay.Rounds[9999980]); ok || err != quicknet.ErrInvalid {
		t.Fatalf("wrong round: %v %v", ok, err)
	}
	bad := replay.Rounds[10000000]
	signature, err := hex.DecodeString(bad.Signature)
	requireOK(t, err)
	signature[47] ^= 1
	bad.Signature = hex.EncodeToString(signature)
	if ok, err := s.Advance(ctx, execution, bad); ok || err != quicknet.ErrInvalid {
		t.Fatalf("bad BLS: %v %v", ok, err)
	}
	missing, err := lifecycle.New(s, lifecycle.Config{Environment: "development", Mode: "simulation"}, lifecycle.Replay{})
	requireOK(t, err)
	if ok, err := missing.Step(ctx, execution); ok || err != lifecycle.ErrUnavailable {
		t.Fatalf("fallback occurred: %v %v", ok, err)
	}
	_, err = db.Exec(ctx, `ALTER TABLE veriflow.selections ENABLE TRIGGER interrupt_transition`)
	requireOK(t, err)
	if ok, err := newScheduler(9999980).Step(ctx, execution); ok || err == nil {
		t.Fatal("partial result failure did not roll back")
	}
	requireOK(t, db.QueryRow(ctx, "SELECT count(*) FROM veriflow.results").Scan(&count))
	if count != 0 {
		t.Fatal("partially published result")
	}
	_, err = db.Exec(ctx, `ALTER TABLE veriflow.selections DISABLE TRIGGER interrupt_transition`)
	requireOK(t, err)
	step(newScheduler(9999980), execution)
	summaries = append(summaries, public.expect(t, "GET", url+"/result", "", 200).Body.String())
	download := public.expect(t, "GET", url+"/bundle", "", 200)
	repeat := public.expect(t, "GET", url+"/bundle", "", 200)
	if download.Body.String() != repeat.Body.String() {
		t.Fatal("bundle bytes changed")
	}
	summaries = append(summaries, download.Body.String())
	for _, response := range summaries {
		for _, secret := range []string{"Private Fixture", "private@example.invalid", "private-id", "full_name", "contact", "unique_id", "id_hmac", "password_hash", "encrypted_private_key", "request_hmac", "secret"} {
			if strings.Contains(response, secret) {
				t.Fatalf("public response leaks %s", secret)
			}
		}
	}
	requireOK(t, db.QueryRow(ctx, "SELECT count(*) FROM veriflow.commitments").Scan(&count))
	if count != 2 {
		t.Fatalf("expected two commitments, got %d", count)
	}
	verifyThroughTools(t, download.Body.Bytes())
	if changed, err := newScheduler(9999980).Step(ctx, execution); changed || err != nil {
		t.Fatalf("executed selection changed on replay: %v %v", changed, err)
	}
	fresh := public.expect(t, "GET", url+"/bundle", "", 200)
	if fresh.Body.String() != download.Body.String() {
		t.Fatal("bundle changed after a restarted execution replay")
	}
	organizer.expect(t, "DELETE", "/api/v1/admin/session", "", 204)
	organizer.expect(t, "GET", adminPath, "", 401)
}

func verifyThroughTools(t *testing.T, raw []byte) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "bundle.json")
	requireOK(t, os.WriteFile(path, raw, 0600))
	commands := []*exec.Cmd{
		exec.CommandContext(t.Context(), "go", "run", "./cmd/veriflow-verify", path),
		exec.CommandContext(t.Context(), "npm", "--prefix", "web", "test", "--", "server-bundle.test.ts"),
	}
	for _, cmd := range commands {
		cmd.Dir = ".."
		cmd.Env = append(os.Environ(), "VERIFLOW_SERVER_BUNDLE="+path)
		output, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%s: %v\n%s", cmd.Args[0], err, output)
		}
		t.Logf("%s: %s", cmd.Args[0], output)
	}
}
