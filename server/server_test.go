// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Vassel Goleyu

package server

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/fstest"
)

func TestScaffold(t *testing.T) {
	frontend := http.FS(fstest.MapFS{"index.html": {Data: []byte("<main>Veriflow</main>")}})
	handler := NewHandler(frontend)
	for path, want := range map[string]int{
		"/healthz": http.StatusNoContent, "/": http.StatusOK, "/verify": http.StatusOK,
		"/s/uji": http.StatusOK, "/s/uji/register": http.StatusOK, "/s/uji/proof": http.StatusOK,
		"/s/uji/entries": http.StatusOK, "/s/uji/result": http.StatusOK, "/s/uji/unknown": http.StatusNotFound,
		"/verify/unknown": http.StatusNotFound,
	} {
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, path, nil))
		if got := response.Code; got != want {
			t.Errorf("GET %s returned %d, want %d", path, got, want)
		}
	}
}
