// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Vassel Goleyu

package server

import (
	json "encoding/json/v2"
	"errors"
	"io"
	"net"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"sync"
	"time"

	"veriflow/core/canonical"
	"veriflow/core/rules"
	"veriflow/server/store"
)

type APIConfig struct {
	Development, Simulation bool
	TrustedProxies          []netip.Prefix
}

type api struct {
	store         *store.Store
	config        APIConfig
	rates         rateLimiter
	passwordSlots chan struct{}
	downloads     chan struct{}
}

func NewAPI(frontend http.FileSystem, s *store.Store, c APIConfig) http.Handler {
	a := api{store: s, config: c, passwordSlots: make(chan struct{}, 4), downloads: make(chan struct{}, 4), rates: rateLimiter{proxies: c.TrustedProxies}}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/s/{slug}", a.summary)
	mux.HandleFunc("GET /api/v1/s/{slug}/entries", a.entries)
	mux.HandleFunc("GET /api/v1/s/{slug}/entries/{ticket}/proof", a.proof)
	mux.HandleFunc("GET /api/v1/s/{slug}/decisions", a.decisions)
	mux.HandleFunc("GET /api/v1/s/{slug}/result", a.result)
	mux.HandleFunc("GET /api/v1/s/{slug}/bundle", a.bundle)
	mux.HandleFunc("POST /api/v1/s/{slug}/register", a.register)
	mux.HandleFunc("POST /api/v1/admin/accounts", a.credentials(false))
	mux.HandleFunc("POST /api/v1/admin/login", a.credentials(true))
	mux.HandleFunc("GET /api/v1/admin/session", a.admin(a.session))
	mux.HandleFunc("DELETE /api/v1/admin/session", a.admin(a.logout))
	mux.HandleFunc("GET /api/v1/admin/selections", a.admin(a.adminList))
	mux.HandleFunc("POST /api/v1/admin/selections", a.admin(a.adminCreate))
	mux.HandleFunc("GET /api/v1/admin/selections/{id}", a.admin(a.adminSelection))
	mux.HandleFunc("GET /api/v1/admin/selections/{id}/rules", a.admin(a.adminRules))
	mux.HandleFunc("PUT /api/v1/admin/selections/{id}/rules", a.admin(a.adminSave))
	mux.HandleFunc("POST /api/v1/admin/selections/{id}/lock", a.admin(a.adminLock))
	mux.HandleFunc("POST /api/v1/admin/selections/{id}/decisions", a.admin(a.adminDecision))
	mux.HandleFunc("GET /api/v1/admin/selections/{id}/tickets/{ticket}", a.admin(a.adminTicket))
	mux.HandleFunc("/api/", func(w http.ResponseWriter, _ *http.Request) { writeIssue(w, http.StatusNotFound, "not_found", "") })
	mux.Handle("/", NewHandler(frontend))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Security-Policy", "default-src 'self'; object-src 'none'; frame-ancestors 'none'; base-uri 'none'; form-action 'self'")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		if c.Simulation {
			w.Header().Set("X-Veriflow-Mode", "SIMULASI")
		}
		mux.ServeHTTP(w, r)
	})
}

type issue struct {
	Code string `json:"code"`
	Path string `json:"path,omitempty"`
}

func writeIssue(w http.ResponseWriter, status int, code, path string) {
	reply(w, status, struct {
		Error issue `json:"error"`
	}{issue{code, path}})
}
func reply(w http.ResponseWriter, status int, v any) {
	raw, err := json.Marshal(v)
	if err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	sendJSON(w, status, raw)
}
func sendJSON(w http.ResponseWriter, status int, raw []byte) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_, _ = w.Write(raw)
}
func fail(w http.ResponseWriter, err error) {
	var validation *rules.ValidationError
	var e *store.Error
	if errors.As(err, &validation) {
		writeIssue(w, 422, string(validation.Code), validation.Path)
		return
	}
	if !errors.As(err, &e) {
		writeIssue(w, 500, "storage_failure", "")
		return
	}
	status := http.StatusConflict
	switch e.Code {
	case store.InvalidInput:
		status = 400
	case store.NotFound:
		status = 404
	case store.StorageFailure:
		status = 500
	}
	writeIssue(w, status, string(e.Code), "")
}

func body(w http.ResponseWriter, r *http.Request, maxSize int64) ([]byte, bool) {
	defer func() { _ = r.Body.Close() }()
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxSize))
	var large *http.MaxBytesError
	switch {
	case errors.As(err, &large):
		writeIssue(w, 413, "body_limit", "")
	case err != nil:
		writeIssue(w, 400, "invalid_input", "")
	default:
		if _, err = canonical.Parse(raw, false); err == nil {
			return raw, true
		}
		writeIssue(w, 400, "invalid_input", "")
	}
	return nil, false
}

var inputValues = json.WithUnmarshalers(json.UnmarshalFunc(func(raw []byte, dst *any) error {
	value, err := canonical.Parse(raw, false)
	if err == nil {
		*dst = value
	}
	return err
}))

func decode(w http.ResponseWriter, r *http.Request, limit int64, target any) bool {
	raw, ok := body(w, r, limit)
	if !ok {
		return false
	}
	if err := json.Unmarshal(raw, target, inputValues, json.RejectUnknownMembers(true)); err != nil {
		writeIssue(w, 400, "invalid_input", "")
		return false
	}
	return true
}

type rateBucket struct {
	until time.Time
	count int
}
type rateLimiter struct {
	mu      sync.Mutex
	buckets map[string]rateBucket
	cleanAt time.Time
	proxies []netip.Prefix
}

func (l *rateLimiter) allow(w http.ResponseWriter, r *http.Request, group string, maxRequests int) bool {
	ip := peerIP(r, l.proxies)
	now := time.Now()
	key := group + " " + ip
	l.mu.Lock()
	if l.buckets == nil {
		l.buckets = make(map[string]rateBucket)
	}
	if !now.Before(l.cleanAt) {
		for k, b := range l.buckets {
			if !now.Before(b.until) {
				delete(l.buckets, k)
			}
		}
		l.cleanAt = now.Add(time.Minute)
	}
	b, exists := l.buckets[key]
	if !now.Before(b.until) {
		b = rateBucket{until: now.Add(time.Minute)}
	}
	if (!exists && len(l.buckets) >= 16384) || b.count >= maxRequests {
		l.mu.Unlock()
		w.Header().Set("Retry-After", "60")
		writeIssue(w, 429, "rate_limited", "")
		return false
	}
	b.count++
	l.buckets[key] = b
	l.mu.Unlock()
	return true
}

// peerIP trusts forwarded hops only when the immediate peer belongs to the
// configured proxy network. Every trusted proxy must append its actual peer.
func peerIP(r *http.Request, trusted []netip.Prefix) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	peer, err := netip.ParseAddr(host)
	if err != nil {
		return host
	}
	peer = peer.Unmap().WithZone("")
	if !trustedIP(peer, trusted) {
		return peer.String()
	}
	forwarded := strings.Join(r.Header.Values("X-Forwarded-For"), ",")
	if len(forwarded) > 2048 || strings.Count(forwarded, ",") >= 16 {
		return peer.String()
	}
	chain := strings.Split(forwarded, ",")
	for i := len(chain) - 1; i >= 0; i-- {
		addr, err := netip.ParseAddr(strings.TrimSpace(chain[i]))
		if err != nil || addr.Zone() != "" {
			return peer.String()
		}
		addr = addr.Unmap()
		if !trustedIP(addr, trusted) || i == 0 {
			return addr.String()
		}
	}
	return peer.String()
}

func trustedIP(ip netip.Addr, trusted []netip.Prefix) bool {
	for _, prefix := range trusted {
		if prefix.Contains(ip) {
			return true
		}
	}
	return false
}

func pagination(w http.ResponseWriter, r *http.Request) (int64, int, bool) {
	q := r.URL.Query()
	after, limit := int64(0), 100
	var err error
	if q.Has("after") {
		after, err = strconv.ParseInt(q.Get("after"), 10, 64)
	}
	if err == nil && q.Has("limit") {
		limit, err = strconv.Atoi(q.Get("limit"))
	}
	if err != nil || after < 0 || after > canonical.MaxSafeInteger || limit < 1 || limit > store.MaxPageSize {
		writeIssue(w, 400, "invalid_input", "")
		return 0, 0, false
	}
	return after, limit, true
}
