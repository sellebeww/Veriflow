// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Vassel Goleyu

package main

import (
	"log"
	"net/http"
	"time"

	"veriflow/server"
)

func main() {
	app := &http.Server{
		Addr:              ":8080",
		Handler:           server.NewHandler(http.Dir("web/dist")),
		ReadHeaderTimeout: 5 * time.Second,
	}
	log.Fatal(app.ListenAndServe())
}
