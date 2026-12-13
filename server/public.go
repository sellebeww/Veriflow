// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Vassel Goleyu

package server

import (
	"context"
	"errors"
	"net/http"

	"veriflow/core/bundle"
	"veriflow/core/types"
	"veriflow/server/store"
)

func (a *api) summary(w http.ResponseWriter, r *http.Request) {
	v, err := a.store.PublicSummary(r.Context(), r.PathValue("slug"))
	if err != nil {
		fail(w, err)
		return
	}
	reply(w, 200, v)
}

func (a *api) publicSelection(w http.ResponseWriter, r *http.Request) (store.Selection, bool) {
	s, err := a.store.BySlug(r.Context(), r.PathValue("slug"))
	if err != nil {
		fail(w, err)
		return s, false
	}
	return s, true
}

func ready(w http.ResponseWriter, condition bool) bool {
	if !condition {
		writeIssue(w, 409, "not_ready", "")
	}
	return condition
}

type page[T any] struct {
	Items     []T    `json:"items"`
	NextAfter *int64 `json:"next_after,omitzero"`
}

func (a *api) entries(w http.ResponseWriter, r *http.Request) {
	if !a.rates.allow(w, r, "pages", 180) {
		return
	}
	sel, ok := a.publicSelection(w, r)
	if !ok || !ready(w, store.EntriesPublished(sel.Status)) {
		return
	}
	if q := r.URL.Query(); q.Has("ticket") {
		if q.Has("after") || q.Has("limit") {
			writeIssue(w, 400, "invalid_input", "")
			return
		}
		entries, err := a.store.EntriesByTickets(r.Context(), sel.ID, q["ticket"])
		if err != nil {
			fail(w, err)
			return
		}
		reply(w, 200, page[types.Leaf]{Items: entries})
		return
	}

	after, limit, ok := pagination(w, r)
	if !ok {
		return
	}
	list, err := a.store.ListEntries(r.Context(), sel.ID, after, limit)
	if err != nil {
		fail(w, err)
		return
	}
	out := page[types.Leaf]{Items: list}
	if len(list) == limit {
		out.NextAfter = &list[len(list)-1].Seq
	}
	reply(w, 200, out)
}
func (a *api) proof(w http.ResponseWriter, r *http.Request) {
	if !a.rates.allow(w, r, "pages", 180) {
		return
	}
	s, err := a.store.PublicSummary(r.Context(), r.PathValue("slug"))
	if err != nil {
		fail(w, err)
		return
	}
	if !ready(w, s.Entries != nil) {
		return
	}
	p, err := a.store.AuditProof(r.Context(), s.ID, r.PathValue("ticket"))
	if err != nil {
		fail(w, err)
		return
	}
	reply(w, 200, struct {
		store.AuditProof
		Commitment bundle.Envelope `json:"commitment"`
	}{p, *s.Entries})
}
func (a *api) decisions(w http.ResponseWriter, r *http.Request) {
	if !a.rates.allow(w, r, "pages", 180) {
		return
	}
	sel, ok := a.publicSelection(w, r)
	if !ok || !ready(w, store.DecisionsPublished(sel.Status)) {
		return
	}
	if q := r.URL.Query(); q.Has("ticket") {
		if q.Has("after") || q.Has("limit") || len(q["ticket"]) != 1 {
			writeIssue(w, 400, "invalid_input", "")
			return
		}
		d, err := a.store.LatestDecision(r.Context(), sel.ID, q.Get("ticket"))
		var issue *store.Error
		if errors.As(err, &issue) && issue.Code == store.NotFound {
			reply(w, 200, page[types.Decision]{Items: []types.Decision{}})
			return
		}
		if err != nil {
			fail(w, err)
			return
		}
		reply(w, 200, page[types.Decision]{Items: []types.Decision{d}})
		return
	}
	after, limit, ok := pagination(w, r)
	if !ok {
		return
	}
	list, err := a.store.ListDecisions(r.Context(), sel.ID, after, limit)
	if err != nil {
		fail(w, err)
		return
	}
	out := page[types.Decision]{Items: list}
	if len(list) == limit {
		out.NextAfter = &list[len(list)-1].Seq
	}
	reply(w, 200, out)
}
func (a *api) result(w http.ResponseWriter, r *http.Request) {
	if !a.rates.allow(w, r, "download", 12) {
		return
	}
	sel, ok := a.publicSelection(w, r)
	if !ok {
		return
	}
	result, err := a.store.PublicResult(r.Context(), sel)
	if err != nil {
		fail(w, err)
		return
	}
	reply(w, 200, result)
}
func (a *api) bundle(w http.ResponseWriter, r *http.Request) {
	if !a.rates.allow(w, r, "download", 12) {
		return
	}
	sel, ok := a.publicSelection(w, r)
	if !ok {
		return
	}
	select {
	case a.downloads <- struct{}{}:
		defer func() { <-a.downloads }()
	default:
		w.Header().Set("Retry-After", "1")
		writeIssue(w, 429, "rate_limited", "")
		return
	}

	raw, err := a.store.Bundle(r.Context(), sel)
	if err != nil {
		fail(w, err)
		return
	}
	w.Header().Set("Content-Disposition", `attachment; filename="bundle.json"`)
	sendJSON(w, 200, raw)
}

type registrationStore interface {
	BySlug(context.Context, string) (store.Selection, error)
	Register(context.Context, string, store.Entry) (store.Registration, error)
}

func (a *api) register(w http.ResponseWriter, r *http.Request) {
	a.registerWith(w, r, a.store)
}

func (a *api) registerWith(w http.ResponseWriter, r *http.Request, registrations registrationStore) {
	if !a.rates.allow(w, r, "register", 30) {
		return
	}
	sel, err := registrations.BySlug(r.Context(), r.PathValue("slug"))
	if err != nil {
		fail(w, err)
		return
	}
	var input struct {
		Track    string         `json:"track"`
		Attrs    map[string]any `json:"attrs"`
		Owner    string         `json:"owner"`
		FullName string         `json:"full_name"`
		Contact  string         `json:"contact"`
		UniqueID string         `json:"unique_id"`
	}
	if !decode(w, r, 16<<10, &input) {
		return
	}
	reg, err := registrations.Register(r.Context(), sel.ID, store.Entry{Track: input.Track, Attrs: input.Attrs, Owner: input.Owner,
		Applicant:      store.Applicant{FullName: input.FullName, Contact: input.Contact, UniqueID: input.UniqueID},
		IdempotencyKey: r.Header.Get("Idempotency-Key")})
	if err != nil {
		fail(w, err)
		return
	}
	reply(w, 200, reg)
}
