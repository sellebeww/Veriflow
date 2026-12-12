// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Vassel Goleyu

package types

import (
	"crypto/sha256"
	"fmt"

	"veriflow/core/merkle"
)

type Rules struct {
	V                    int64                  `json:"v"`
	Selection            string                 `json:"sel"`
	PublicKey            string                 `json:"public_key"`
	Tracks               []Track                `json:"tracks"`
	Order                []string               `json:"order"`
	Overflow             map[string]string      `json:"overflow"`
	Attributes           []Attribute            `json:"attributes"`
	Eligibility          map[string][]Predicate `json:"eligibility"`
	Ranking              map[string][]RankKey   `json:"ranking"`
	Reasons              []string               `json:"reasons"`
	OpensAt              int64                  `json:"opens_at"`
	ClosesAt             int64                  `json:"closes_at"`
	VerificationClosesAt int64                  `json:"verification_closes_at"`
	Randomness           RoundRef               `json:"randomness"`
}

type Track struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Quota int64  `json:"quota"`
}

type Attribute struct {
	Key    string   `json:"key"`
	Type   string   `json:"type"`
	Min    *int64   `json:"min,omitzero"`
	Max    *int64   `json:"max,omitzero"`
	Scale  *int64   `json:"scale,omitzero"`
	Values []string `json:"values,omitempty"`
}

type Predicate struct {
	Attr  string `json:"attr"`
	Op    string `json:"op"`
	Value any    `json:"value"`
}

type RankKey struct {
	Attr string `json:"attr"`
	Dir  string `json:"dir"`
}

func (r Rules) Canonical() ([]byte, error) {
	for track, predicates := range r.Eligibility {
		for i, predicate := range predicates {
			if !predicate.validValue() {
				return nil, fmt.Errorf("invalid eligibility value for track %q at index %d", track, i)
			}
		}
	}
	return encode(r)
}

func (p Predicate) validValue() bool {
	if p.Op != "in" {
		return scalar(p.Value)
	}
	values, ok := p.Value.([]any)
	if !ok || len(values) == 0 {
		return false
	}
	for _, value := range values {
		if !scalar(value) {
			return false
		}
	}
	return true
}

func RulesHash(rules Rules) (merkle.Hash, error) {
	data, err := rules.Canonical()
	if err != nil {
		return merkle.Hash{}, err
	}
	return sha256.Sum256(data), nil
}
