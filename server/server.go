// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Vassel Goleyu

// Package server contains the HTTP scaffold.
package server

import (
	"net/http"
	"regexp"
)

var publicScreen = regexp.MustCompile(`^/s/[a-z0-9-]{1,64}(?:/(?:register|proof|entries|result))?$`)

// NewHandler serves the infrastructure probe and the built frontend.
func NewHandler(frontend http.FileSystem) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	files := http.FileServer(frontend)
	mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/verify" || publicScreen.MatchString(r.URL.Path) {
			r = r.Clone(r.Context())
			r.URL.Path = "/"
		}
		files.ServeHTTP(w, r)
	})
	return mux
}
