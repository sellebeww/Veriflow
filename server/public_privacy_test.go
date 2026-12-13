// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Vassel Goleyu

package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"sync"
	"testing"
)

const forbiddenPublicValues = "Private Fixture|private@example.invalid|private-id|test-password-hash|PHASE9_SECRET_SENTINEL"

var privateValue = regexp.MustCompile(forbiddenPublicValues)

var privateColumns = map[string]bool{
	"full_name": true, "contact": true, "unique_id": true, "id_hmac": true, "password": true, "password_hash": true,
	"encrypted_private_key": true, "private_key": true, "applicant_private": true, "idempotency_key": true,
	"request_hmac": true, "secret": true, "csrf": true, "csrf_hash": true, "token_hash": true, "session": true,
}

func publicPrivacyAudit(t *testing.T, h http.Handler) http.Handler {
	t.Helper()
	pattern := regexp.MustCompile(`mux.HandleFunc\("([A-Z]+) /api/v1/s/\{slug\}([^"]*)"`)
	source, err := os.ReadFile("api.go")
	requireOK(t, err)
	wanted := make(map[string]bool)
	for _, m := range pattern.FindAllStringSubmatch(string(source), -1) {
		wanted[m[1]+" "+m[2]] = false
	}
	var mu sync.Mutex
	t.Cleanup(func() {
		mu.Lock()
		defer mu.Unlock()
		for route, hit := range wanted {
			if !hit {
				t.Errorf("public response has no successful privacy coverage: %s", route)
			}
		}
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := strings.Split(strings.TrimPrefix(r.URL.Path, "/api/v1/s/"), "/")
		if !strings.HasPrefix(r.URL.Path, "/api/v1/s/") {
			h.ServeHTTP(w, r)
			return
		}
		suffix := ""
		if len(path) > 1 {
			suffix = "/" + strings.Join(path[1:], "/")
		}
		if strings.HasSuffix(suffix, "/proof") {
			suffix = "/entries/{ticket}/proof"
		}
		recorder := httptest.NewRecorder()
		h.ServeHTTP(recorder, r)
		raw := recorder.Body.Bytes()
		if r.Method != "HEAD" {
			var value any
			if err := json.Unmarshal(raw, &value); err != nil {
				t.Errorf("public route %s returned invalid JSON: %v", suffix, err)
			}
			inspectPublic(t, value, false)
		}
		if recorder.Header().Get("Set-Cookie") != "" {
			t.Errorf("public route %s set an authentication cookie", suffix)
		}
		if recorder.Code == 200 {
			mu.Lock()
			wanted[r.Method+" "+suffix] = true
			mu.Unlock()
		}
		for key, values := range recorder.Header() {
			for _, value := range values {
				w.Header().Add(key, value)
			}
		}
		w.WriteHeader(recorder.Code)
		_, _ = w.Write(raw)
	})
}

func inspectPublic(t *testing.T, value any, attributes bool) {
	t.Helper()
	switch v := value.(type) {
	case map[string]any:
		for name, child := range v {
			// The keys of a deliberately public attrs object are rule-defined names.
			if !attributes && privateColumns[name] {
				t.Errorf("public body leaked column %s", name)
			}
			inspectPublic(t, child, name == "attrs")
		}
	case []any:
		for _, child := range v {
			inspectPublic(t, child, false)
		}
	case string:
		if privateValue.MatchString(v) {
			t.Error("public body leaked a private fixture value")
		}
	}
}
