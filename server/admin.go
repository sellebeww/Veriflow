// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Vassel Goleyu

package server

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"net/http"
	"net/mail"
	"strings"

	"golang.org/x/crypto/argon2"
	"veriflow/server/store"
)

const csrfHeader = "X-Veriflow-CSRF"
const argonMemory = 19 * 1024

func passwordDigest(password string, salt []byte) []byte {
	return argon2.IDKey([]byte(password), salt, 2, argonMemory, 1, 32)
}

func randomBytes(n int) []byte {
	raw := make([]byte, n)
	_, _ = rand.Read(raw)
	return raw
}

func randomHex(n int) string {
	return hex.EncodeToString(randomBytes(n))
}

func (a *api) cookieName() string {
	if a.config.Development {
		return "veriflow_session"
	}
	return "__Host-veriflow_session"
}
func (a *api) setCookie(w http.ResponseWriter, token string, lifetime int) {
	http.SetCookie(w, &http.Cookie{Name: a.cookieName(), Value: token, Path: "/", MaxAge: lifetime, HttpOnly: true,
		SameSite: http.SameSiteStrictMode, Secure: !a.config.Development})
}

func (a *api) credentials(login bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !a.rates.allow(w, r, "credentials", 8) {
			return
		}
		if r.Header.Get(csrfHeader) != "bootstrap" {
			writeIssue(w, 403, "csrf", "")
			return
		}
		var input struct {
			Email    string `json:"email"`
			Password string `json:"password"`
		}
		if !decode(w, r, 4096, &input) {
			return
		}
		email := strings.ToLower(strings.TrimSpace(input.Email))
		addr, err := mail.ParseAddress(email)
		if err != nil || addr.Address != email || len(email) > 254 || len(input.Password) < 12 || len(input.Password) > 256 {
			writeIssue(w, 400, "invalid_input", "")
			return
		}
		select {
		case a.passwordSlots <- struct{}{}:
			defer func() { <-a.passwordSlots }()
		default:
			writeIssue(w, 429, "rate_limited", "")
			return
		}
		if !login {
			salt := randomBytes(16)
			digest := passwordDigest(input.Password, salt)
			err = a.store.CreateOrganizer(r.Context(), randomHex(16), email, "argon2id-v1$"+hex.EncodeToString(salt)+"$"+hex.EncodeToString(digest))
			if err != nil {
				fail(w, err)
				return
			}
			w.WriteHeader(http.StatusAccepted)
			return
		}
		id, stored, err := a.store.OrganizerCredentials(r.Context(), email)
		var issue *store.Error
		if err != nil && (!errors.As(err, &issue) || issue.Code != store.NotFound) {
			fail(w, err)
			return
		}
		salt := make([]byte, 16)
		expected := make([]byte, 32)
		parts := strings.Split(stored, "$")
		valid := len(parts) == 3 && parts[0] == "argon2id-v1"
		if valid {
			n, err1 := hex.Decode(salt, []byte(parts[1]))
			m, err2 := hex.Decode(expected, []byte(parts[2]))
			valid = err1 == nil && err2 == nil && n == 16 && m == 32
		}
		digest := passwordDigest(input.Password, salt)
		if subtle.ConstantTimeCompare(expected, digest) != 1 || !valid || id == "" {
			writeIssue(w, 401, "invalid_credentials", "")
			return
		}
		token, csrf := randomHex(32), randomHex(32)
		tokenHash, csrfHash := sha256.Sum256([]byte(token)), sha256.Sum256([]byte(csrf))
		if err = a.store.CreateSession(r.Context(), id, tokenHash[:], csrfHash[:]); err != nil {
			fail(w, err)
			return
		}
		a.setCookie(w, token, 12*3600)
		reply(w, 200, map[string]string{"csrf": csrf})
	}
}

type actor struct {
	id    string
	token [32]byte
}

func (a *api) admin(next func(http.ResponseWriter, *http.Request, actor)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		cookie, err := r.Cookie(a.cookieName())
		if err != nil || len(cookie.Value) != 64 {
			writeIssue(w, 401, "unauthenticated", "")
			return
		}
		token := sha256.Sum256([]byte(cookie.Value))
		id, csrf, err := a.store.Session(r.Context(), token[:])
		if err != nil {
			var issue *store.Error
			if errors.As(err, &issue) && issue.Code == store.NotFound {
				writeIssue(w, 401, "unauthenticated", "")
				return
			}
			fail(w, err)
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			got := sha256.Sum256([]byte(r.Header.Get(csrfHeader)))
			if subtle.ConstantTimeCompare(got[:], csrf) != 1 {
				writeIssue(w, 403, "csrf", "")
				return
			}
		}
		next(w, r, actor{id, token})
	}
}
func (a *api) session(w http.ResponseWriter, _ *http.Request, who actor) {
	reply(w, 200, map[string]string{"organizer_id": who.id})
}
func (a *api) logout(w http.ResponseWriter, r *http.Request, who actor) {
	if err := a.store.DeleteSession(r.Context(), who.token[:]); err != nil {
		fail(w, err)
		return
	}
	a.setCookie(w, "", -1)
	w.WriteHeader(204)
}
func (a *api) adminList(w http.ResponseWriter, r *http.Request, who actor) {
	list, err := a.store.OwnedPage(r.Context(), who.id, r.URL.Query().Get("after"))
	if err != nil {
		fail(w, err)
		return
	}
	reply(w, 200, list)
}
func (a *api) adminCreate(w http.ResponseWriter, r *http.Request, who actor) {
	var input struct {
		Slug     string `json:"slug"`
		Name     string `json:"name"`
		TimeZone string `json:"time_zone"`
	}
	if !decode(w, r, 4096, &input) {
		return
	}
	s, err := a.store.CreateSelection(r.Context(), store.NewSelection{ID: randomHex(16), OrganizerID: who.id, Slug: input.Slug, Name: input.Name, TimeZone: input.TimeZone})
	if err != nil {
		fail(w, err)
		return
	}
	reply(w, 201, s)
}
func (a *api) adminSelection(w http.ResponseWriter, r *http.Request, who actor) {
	s, err := a.store.Owned(r.Context(), who.id, r.PathValue("id"))
	if err != nil {
		fail(w, err)
		return
	}
	reply(w, 200, s)
}
func (a *api) adminRules(w http.ResponseWriter, r *http.Request, who actor) {
	raw, err := a.store.DraftRules(r.Context(), who.id, r.PathValue("id"))
	if err != nil {
		fail(w, err)
		return
	}
	sendJSON(w, 200, raw)
}
func (a *api) adminSave(w http.ResponseWriter, r *http.Request, who actor) {
	if _, err := a.store.Owned(r.Context(), who.id, r.PathValue("id")); err != nil {
		fail(w, err)
		return
	}
	raw, ok := body(w, r, 96<<10)
	if !ok {
		return
	}
	rules, err := store.DecodeRules(raw)
	if err != nil {
		writeIssue(w, 400, "invalid_input", "")
		return
	}
	if err = a.store.SaveRules(r.Context(), who.id, r.PathValue("id"), rules); err != nil {
		fail(w, err)
		return
	}
	w.WriteHeader(204)
}
func (a *api) adminLock(w http.ResponseWriter, r *http.Request, who actor) {
	if _, err := a.store.Owned(r.Context(), who.id, r.PathValue("id")); err != nil {
		fail(w, err)
		return
	}
	var input struct {
		Hash string `json:"rules_hash"`
	}
	if r.ContentLength != 0 && !decode(w, r, 4096, &input) {
		return
	}
	if err := a.store.LockRules(r.Context(), who.id, r.PathValue("id"), input.Hash); err != nil {
		fail(w, err)
		return
	}
	w.WriteHeader(204)
}
func (a *api) adminDecision(w http.ResponseWriter, r *http.Request, who actor) {
	if _, err := a.store.Owned(r.Context(), who.id, r.PathValue("id")); err != nil {
		fail(w, err)
		return
	}
	var input struct {
		Ticket   string `json:"ticket"`
		Decision string `json:"decision"`
		Reason   string `json:"reason"`
	}
	if !decode(w, r, 4096, &input) {
		return
	}
	d, err := a.store.RecordDecision(r.Context(), who.id, r.PathValue("id"), store.DecisionInput(input))
	if err != nil {
		fail(w, err)
		return
	}
	reply(w, 201, d)
}

func (a *api) adminTicket(w http.ResponseWriter, r *http.Request, who actor) {
	result, err := a.store.VerificationTicket(r.Context(), who.id, r.PathValue("id"), r.PathValue("ticket"))
	if err != nil {
		fail(w, err)
		return
	}
	reply(w, 200, result)
}
