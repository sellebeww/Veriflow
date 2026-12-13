// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Vassel Goleyu

package server

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	"veriflow/core/rules"
	"veriflow/core/types"
	"veriflow/server/store"
)

type auditedRoute struct {
	method, path, action string
	scoped               bool
}

var adminRoutes = []auditedRoute{
	{"POST", "/accounts", "signup", false},
	{"POST", "/login", "login", false},
	{"GET", "/session", "session", false},
	{"DELETE", "/session", "logout", false},
	{"GET", "/selections", "list", false},
	{"POST", "/selections", "create", false},
	{"GET", "/selections/{id}", "selection", true},
	{"GET", "/selections/{id}/rules", "rules", true},
	{"PUT", "/selections/{id}/rules", "save_rules", true},
	{"POST", "/selections/{id}/lock", "lock_rules", true},
	{"POST", "/selections/{id}/decisions", "record_decision", true},
	{"GET", "/selections/{id}/tickets/{ticket}", "ticket", true},
}

func TestAdminAuditInventory(t *testing.T) {
	source, err := os.ReadFile("api.go")
	requireOK(t, err)
	pattern := regexp.MustCompile(`mux.HandleFunc\("([A-Z]+) /api/v1/admin([^"]+)"`)
	actual := []string{}
	for _, match := range pattern.FindAllStringSubmatch(string(source), -1) {
		actual = append(actual, match[1]+" "+match[2])
	}
	expected := []string{}
	for _, route := range adminRoutes {
		expected = append(expected, route.method+" "+route.path)
	}
	slices.Sort(actual)
	slices.Sort(expected)
	if !slices.Equal(actual, expected) {
		t.Fatalf("audited routes differ: actual %v expected %v", actual, expected)
	}
}

func TestAdminAuthorizationAudit(t *testing.T) {
	db, s := lifecycleStore(t)
	ctx := t.Context()
	h := NewAPI(http.Dir("../web/dist"), s, APIConfig{})
	owner := loginForTest(t, h, "audit-owner@example.invalid")
	other := loginForTest(t, h, "audit-other@example.invalid")
	anonymous := apiClient{handler: h, csrf: "bootstrap"}
	api := "/api/v1/admin"
	var selection store.Selection
	requireOK(t, json.Unmarshal(owner.expect(t, "POST", api+"/selections", `{"slug":"audit-owner"}`, 201).Body.Bytes(), &selection))
	snapshot := func() string {
		var state string
		requireOK(t, db.QueryRow(ctx, `SELECT json_build_array(status, public_key, encrypted_private_key, next_seq, next_decision_seq,
    (SELECT count(*) FROM veriflow.rules_versions WHERE selection_id=s.id),
    (SELECT count(*) FROM veriflow.decisions WHERE selection_id=s.id),
    (SELECT count(*) FROM veriflow.commitments WHERE selection_id=s.id))::text
    FROM veriflow.selections s WHERE id=$1`, selection.ID).Scan(&state))
		return state
	}
	initial := snapshot()
	for _, route := range adminRoutes {
		t.Run(route.action, func(t *testing.T) {
			path := strings.ReplaceAll(strings.ReplaceAll(route.path, "{id}", selection.ID), "{ticket}", strings.Repeat("a", 32))
			if route.scoped {
				reject := other.expect(t, route.method, api+path, `{}`, 404)
				absent := other.expect(t, route.method, api+strings.Replace(path, selection.ID, "absent", 1), `{}`, 404)
				if reject.Body.String() != absent.Body.String() {
					t.Fatal("ownership changes the public error")
				}
				anonymous.expect(t, route.method, api+path, `{}`, 401)
				if route.method != "GET" {
					forged := owner
					forged.csrf = other.csrf
					forged.expect(t, route.method, api+path, `{}`, 403)
				}
				if snapshot() != initial {
					t.Fatal("denied operation changed selection")
				}
				return
			}
			switch route.action {
			case "signup", "login":
				forged := anonymous
				forged.csrf = ""
				forged.expect(t, route.method, api+path, `{}`, 403)
			case "session":
				anonymous.expect(t, route.method, api+path, "", 401)
				who := other.expect(t, route.method, api+path, "", 200).Body.String()
				first := owner.expect(t, route.method, api+path, "", 200).Body.String()
				if first == who {
					t.Fatal("response crossed session boundary")
				}
			case "logout":
				anonymous.expect(t, route.method, api+path, "", 401)
				forged := other
				forged.csrf = owner.csrf
				forged.expect(t, route.method, api+path, "", 403)
			case "list":
				anonymous.expect(t, route.method, api+path, "", 401)
				if strings.Contains(other.expect(t, route.method, api+path, "", 200).Body.String(), selection.ID) {
					t.Fatal("list leaked a selection")
				}
			case "create":
				anonymous.expect(t, route.method, api+path, `{}`, 401)
				other.expect(t, route.method, api+path, `{"slug":"forged","organizer_id":"other"}`, 400)
				var theirs store.Selection
				requireOK(t, json.Unmarshal(other.expect(t, route.method, api+path, `{"slug":"audit-other"}`, 201).Body.Bytes(), &theirs))
				owner.expect(t, "GET", api+"/selections/"+theirs.ID, "", 404)
			}
		})
	}
	other.expect(t, "DELETE", api+"/session", "", 204)
	other.expect(t, "GET", api+"/session", "", 401)
	owner.expect(t, "GET", api+"/session", "", 200)

	// Replay the original cookie with its valid CSRF token after expiry.
	token := sha256.Sum256([]byte(owner.cookie.Value))
	changed, err := db.Exec(ctx, `UPDATE veriflow.sessions SET expires_at=clock_timestamp()-interval '1 second' WHERE token_hash=$1`, token[:])
	requireOK(t, err)
	if changed.RowsAffected() != 1 {
		t.Fatal("test session was not expired")
	}
	for _, route := range adminRoutes {
		if route.action == "signup" || route.action == "login" {
			continue
		}
		path := strings.ReplaceAll(strings.ReplaceAll(route.path, "{id}", selection.ID), "{ticket}", strings.Repeat("a", 32))
		t.Run("expired_"+route.action, func(t *testing.T) {
			owner.expect(t, route.method, api+path, `{}`, 401)
		})
	}
	if snapshot() != initial {
		t.Fatal("a denied request changed the selection")
	}
}

func TestSecurityHTTPPolicy(t *testing.T) {
	db, s := lifecycleStore(t)
	requireOK(t, s.CreateOrganizer(t.Context(), "audit-policy", "policy@example.invalid", "test-password-hash"))
	selection, err := s.CreateSelection(t.Context(), store.NewSelection{ID: "policy", OrganizerID: "audit-policy", Slug: "policy"})
	requireOK(t, err)
	// This test checks request controls before registration admission.
	_, err = db.Exec(t.Context(), `UPDATE veriflow.selections SET status='locked' WHERE id=$1`, selection.ID)
	requireOK(t, err)
	handler := NewAPI(http.Dir("../web/dist"), s, APIConfig{})
	public := apiClient{handler: handler, csrf: "bootstrap"}
	big := `{"full_name":"` + strings.Repeat("x", 17<<10) + `"}`
	w := public.expect(t, "POST", "/api/v1/s/policy/register", big, 413)
	for key, value := range map[string]string{
		"Content-Security-Policy": "form-action 'self'",
		"X-Content-Type-Options":  "nosniff", "Referrer-Policy": "no-referrer", "Cache-Control": "no-store",
	} {
		if !strings.Contains(w.Header().Get(key), value) {
			t.Fatalf("missing %s policy", key)
		}
	}
	for _, raw := range []string{`{"secret":"private-test"}`, `{"track":"a","track":"b"}`, `{"attrs":{"score":1.1}}`, `{"attrs":null}`} {
		public.expect(t, "POST", "/api/v1/s/policy/register", raw, 400)
	}
	for _, group := range []struct {
		method, path        string
		count, status, used int
	}{
		{"POST", "/api/v1/admin/login", 8, 400, 0},
		{"POST", "/api/v1/s/policy/register", 30, 400, 5},
		{"GET", "/api/v1/s/policy/bundle", 12, 409, 0},
	} {
		for i := group.used; i < group.count; i++ {
			public.expect(t, group.method, group.path, "{}", group.status)
		}
		denial := public.expect(t, group.method, group.path, "{}", 429)
		if denial.Header().Get("Retry-After") == "" {
			t.Fatal("rate limit missing retry header")
		}
	}
}

func TestCredentialLoggingAndStorage(t *testing.T) {
	db, s := lifecycleStore(t)
	var logs bytes.Buffer
	h := NewAPI(http.Dir("../web/dist"), s, APIConfig{})
	server := httptest.NewUnstartedServer(h)
	server.Config.ErrorLog = log.New(&logs, "", 0)
	server.Start()
	defer server.Close()
	const password = "PHASE9_PASSWORD_SENTINEL_9bfa"
	const secret = "PHASE9_SECRET_SENTINEL_221b"
	const master = "PHASE9_MASTER_SENTINEL_01d4"
	const body = `{"email":"logs@example.invalid","password":"` + password + `"}`
	request := func(path, body string) int {
		req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, server.URL+path, strings.NewReader(body))
		requireOK(t, err)
		req.Header.Set("X-Veriflow-CSRF", "bootstrap")
		res, err := server.Client().Do(req)
		requireOK(t, err)
		defer func() { _ = res.Body.Close() }()
		return res.StatusCode
	}
	if status := request("/api/v1/admin/accounts", body); status != 202 {
		t.Fatalf("signup returned %d", status)
	}
	if status := request("/api/v1/admin/login", body); status != 200 {
		t.Fatalf("login returned %d", status)
	}
	var encoded string
	requireOK(t, db.QueryRow(t.Context(), `SELECT password_hash FROM veriflow.organizers WHERE email='logs@example.invalid'`).Scan(&encoded))
	if !strings.HasPrefix(encoded, "argon2id-v1$") || strings.Contains(encoded, password) {
		t.Fatal("invalid password storage")
	}
	for _, test := range []string{secret, master} {
		_ = request("/api/v1/s/unknown/register", fmt.Sprintf(`{"secret":%q}`, test))
	}
	server.Close()
	for _, value := range []string{password, secret, master, encoded} {
		if strings.Contains(logs.String(), value) {
			t.Fatal("sensitive value reached HTTP error logs")
		}
	}
}

type fuzzRegistrations struct{}

func (fuzzRegistrations) BySlug(context.Context, string) (store.Selection, error) {
	return store.Selection{ID: "fuzz", Status: "open"}, nil
}
func (fuzzRegistrations) Register(_ context.Context, _ string, in store.Entry) (store.Registration, error) {
	r := rules.Rules{Tracks: []types.Track{{ID: "a"}}}
	if rules.ValidateEntry(r, in.Track, in.Attrs) != nil || in.Owner == "" || in.Applicant.FullName == "" ||
		in.Applicant.Contact == "" || in.Applicant.UniqueID == "" {
		return store.Registration{}, &store.Error{Code: store.InvalidInput}
	}
	return store.Registration{}, nil
}

func FuzzRegistrationEndpoint(f *testing.F) {
	f.Add([]byte(`{"track":"a","attrs":{},"owner":"digest","full_name":"sample","contact":"example.invalid","unique_id":"sample"}`))
	f.Add([]byte(`{"track":"a","track":"b","attrs":null,"secret":"forbidden"}`))
	f.Add([]byte(strings.Repeat("x", 17<<10)))
	f.Fuzz(func(t *testing.T, raw []byte) {
		a := api{}
		mux := http.NewServeMux()
		mux.HandleFunc("POST /api/v1/s/{slug}/register", func(w http.ResponseWriter, r *http.Request) { a.registerWith(w, r, fuzzRegistrations{}) })
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/v1/s/fuzz/register", bytes.NewReader(raw)))
		if !slices.Contains([]int{200, 400, 413}, w.Code) {
			t.Fatalf("unbounded error %d", w.Code)
		}
		if !json.Valid(w.Body.Bytes()) || strings.Contains(w.Body.String(), `"secret"`) {
			t.Fatal("unexpected response")
		}
	})
}
