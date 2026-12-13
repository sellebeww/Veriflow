// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Vassel Goleyu

package main

import (
	"encoding/json"
	"io"
	"os"

	"veriflow/internal/bundleverify"
)

func main() {
	code := "usage"
	if len(os.Args) == 2 {
		code = verifyFile(os.Args[1])
	}
	output := struct {
		OK   bool   `json:"ok"`
		Code string `json:"code,omitempty"`
	}{code == "", code}
	_ = json.NewEncoder(os.Stdout).Encode(output)
	if !output.OK {
		os.Exit(1)
	}
}

func verifyFile(path string) string {
	file, err := os.Open(path)
	if err != nil {
		return "bundle_unreadable"
	}
	defer func() { _ = file.Close() }()
	const limit = 256 << 20
	data, err := io.ReadAll(io.LimitReader(file, limit+1))
	if err != nil {
		return "bundle_unreadable"
	}
	if len(data) > limit {
		return "bundle_too_large"
	}
	if err = bundleverify.Verify(data); err != nil {
		return err.Error()
	}
	return ""
}
