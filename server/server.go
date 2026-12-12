// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Vassel Goleyu

// Package server contains the HTTP scaffold.
package server

import "net/http"

// NewHandler serves the infrastructure probe and the built frontend.
func NewHandler(frontend http.FileSystem) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	mux.Handle("GET /", http.FileServer(frontend))
	return mux
}
