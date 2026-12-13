// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Vassel Goleyu

// Package bundle defines the complete v1 wire artifact.
package bundle

import (
	"encoding/json/jsontext"
	"veriflow/core/types"
)

type Envelope struct {
	Payload   jsontext.Value `json:"payload"`
	Signature string         `json:"signature"`
}
type Result struct {
	Envelope
	Outcomes jsontext.Value `json:"outcomes"`
}
type Commitments struct {
	Entries   Envelope `json:"entries"`
	Decisions Envelope `json:"decisions"`
}
type Round struct {
	types.RoundValue
	Signature string `json:"signature"`
}
type Bundle struct {
	V           int64            `json:"v"`
	Selection   string           `json:"sel"`
	Rules       Envelope         `json:"rules"`
	Entries     []types.Leaf     `json:"entries"`
	Decisions   []types.Decision `json:"decisions"`
	Commitments Commitments      `json:"commitments"`
	Result      Result           `json:"result"`
	Rounds      []Round          `json:"rounds"`
}
