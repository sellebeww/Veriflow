// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Vassel Goleyu

// Package rules validates the v1 locked rules and registration attributes.
package rules

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"unicode/utf8"

	"veriflow/core/canonical"
	"veriflow/core/types"
)

// Rules shares the signed wire representation used by core/types.
type Rules = types.Rules

const (
	MaxTracks          = 20
	MaxAttributes      = 20
	MaxEntries         = 50_000
	MaxRulesBytes      = 64 * 1024
	MaxEntryAttrsBytes = 4 * 1024
)

type Code string

const (
	Invalid   Code = "invalid"
	Missing   Code = "missing"
	Duplicate Code = "duplicate"
	Unknown   Code = "unknown"
	Limit     Code = "limit"
	Schedule  Code = "schedule"
)

// ValidationError locates a problem with a JSON Pointer. Track and Attribute
// identify the editor context when a failure concerns either of them.
type ValidationError struct {
	Code      Code
	Path      string
	Track     string
	Attribute string
	Message   string
}

func (e *ValidationError) Error() string {
	if e.Path == "" {
		return e.Message
	}
	return e.Path + ": " + e.Message
}

func field(code Code, path, track, attr, message string) *ValidationError {
	return &ValidationError{Code: code, Path: path, Track: track, Attribute: attr, Message: message}
}

// Validate checks the structure, attribute domains, and locked schedule.
// It returns the first problem in deterministic field order.
func Validate(r Rules, timer ChainTimer) error {
	switch {
	case r.V != 1:
		return field(Invalid, "/v", "", "", "expected version 1")
	case !identifier(r.Selection):
		return field(Invalid, "/sel", "", "", "invalid selection identifier")
	case !lowerHex(r.PublicKey, 64):
		return field(Invalid, "/public_key", "", "", "expected a 32-byte Ed25519 public key in lowercase hex")
	}

	positions, err := validateTracks(r)
	if err != nil {
		return err
	}
	if !fitsBeforeEncoding(r) {
		return field(Limit, "", "", "", "canonical rules exceed the size limit")
	}
	if err := validateOverflow(r.Overflow, positions); err != nil {
		return err
	}
	attrs, err := validateAttributes(r.Attributes)
	if err != nil {
		return err
	}
	if err := validatePredicates(r, positions, attrs); err != nil {
		return err
	}
	if err := validateRankKeys(r, positions, attrs); err != nil {
		return err
	}
	if err := validateReasons(r.Reasons); err != nil {
		return err
	}
	if err := validateSchedule(r, timer); err != nil {
		return err
	}

	data, err := r.Canonical()
	if err != nil {
		return field(Invalid, "", "", "", err.Error())
	}
	if len(data) > MaxRulesBytes {
		return field(Limit, "", "", "", "canonical rules exceed the size limit")
	}
	return nil
}

func validateTracks(r Rules) (map[string]int, error) {
	if len(r.Tracks) == 0 || len(r.Tracks) > MaxTracks {
		return nil, field(Limit, "/tracks", "", "", "expected 1 to 20 tracks")
	}
	trackIDs := make(map[string]struct{}, len(r.Tracks))
	var quota int64
	for i, track := range r.Tracks {
		path := fmt.Sprintf("/tracks/%d", i)
		if !identifier(track.ID) {
			return nil, field(Invalid, path+"/id", track.ID, "", "invalid track identifier")
		}
		if _, exists := trackIDs[track.ID]; exists {
			return nil, field(Duplicate, path+"/id", track.ID, "", "track identifier already used")
		}
		trackIDs[track.ID] = struct{}{}
		if len(track.Name) > MaxRulesBytes {
			return nil, field(Limit, path+"/name", track.ID, "", "track name exceeds the rules size limit")
		}
		if track.Name == "" || !utf8.ValidString(track.Name) {
			return nil, field(Invalid, path+"/name", track.ID, "", "expected a nonempty UTF-8 name")
		}
		if track.Quota < 0 || track.Quota > canonical.MaxSafeInteger-quota {
			return nil, field(Invalid, path+"/quota", track.ID, "", "quota or total quota outside the safe range")
		}
		quota += track.Quota
	}
	if len(r.Order) != len(r.Tracks) {
		return nil, field(Invalid, "/order", "", "", "order must cover every track exactly once")
	}
	positions := make(map[string]int, len(r.Order))
	for i, track := range r.Order {
		if _, exists := trackIDs[track]; !exists {
			return nil, field(Unknown, fmt.Sprintf("/order/%d", i), track, "", "unknown track")
		}
		if _, duplicate := positions[track]; duplicate {
			return nil, field(Duplicate, fmt.Sprintf("/order/%d", i), track, "", "track occurs twice in order")
		}
		positions[track] = i
	}
	return positions, nil
}

func validateOverflow(overflow map[string]string, positions map[string]int) error {
	for _, from := range slices.Sorted(maps.Keys(overflow)) {
		to := overflow[from]
		path := "/overflow/" + segment(from)
		fromIndex, fromOK := positions[from]
		toIndex, toOK := positions[to]
		if !fromOK || !toOK {
			return field(Unknown, path, from, "", "overflow references an unknown track")
		}
		if fromIndex >= toIndex {
			return field(Invalid, path, from, "", "overflow must go to a later track")
		}
	}
	return nil
}

func validatePredicates(r Rules, tracks map[string]int, attrs map[string]types.Attribute) error {
	if err := validateTrackKeys("/eligibility", r.Eligibility, tracks); err != nil {
		return err
	}
	for _, track := range r.Order {
		predicates := r.Eligibility[track]
		base := "/eligibility/" + segment(track)
		for i, predicate := range predicates {
			path := fmt.Sprintf("%s/%d", base, i)
			attr, exists := attrs[predicate.Attr]
			if !exists {
				return field(Unknown, path+"/attr", track, predicate.Attr, "unknown attribute")
			}
			if err := validatePredicate(path, track, attr, predicate); err != nil {
				return err
			}
		}
	}
	return nil
}

func validatePredicate(path, track string, attr types.Attribute, predicate types.Predicate) error {
	switch predicate.Op {
	case ">=", "<=":
		if attr.Type != "int" {
			return field(Invalid, path+"/op", track, attr.Key, "ordered predicates require an integer attribute")
		}
	case "==":
	case "in":
		list, ok := predicate.Value.([]any)
		if !ok || len(list) == 0 {
			return field(Invalid, path+"/value", track, attr.Key, "membership requires a nonempty array")
		}
		for i, item := range list {
			if !allowedValue(attr, item) {
				return field(Invalid, fmt.Sprintf("%s/value/%d", path, i), track, attr.Key, "value outside the attribute domain")
			}
		}
		return nil
	default:
		return field(Invalid, path+"/op", track, attr.Key, "unsupported predicate operator")
	}
	if !allowedValue(attr, predicate.Value) {
		return field(Invalid, path+"/value", track, attr.Key, "value outside the attribute domain")
	}
	return nil
}

func validateRankKeys(r Rules, tracks map[string]int, attrs map[string]types.Attribute) error {
	if err := validateTrackKeys("/ranking", r.Ranking, tracks); err != nil {
		return err
	}
	for _, track := range r.Order {
		keys := r.Ranking[track]
		base := "/ranking/" + segment(track)
		for i, key := range keys {
			path := fmt.Sprintf("%s/%d", base, i)
			attr, exists := attrs[key.Attr]
			if !exists {
				return field(Unknown, path+"/attr", track, key.Attr, "unknown attribute")
			}
			if attr.Type != "int" {
				return field(Invalid, path+"/attr", track, key.Attr, "ranking requires an integer attribute")
			}
			if key.Dir != "asc" && key.Dir != "desc" {
				return field(Invalid, path+"/dir", track, key.Attr, "expected asc or desc")
			}
		}
	}
	return nil
}

func validateTrackKeys[T any](path string, values map[string]T, tracks map[string]int) error {
	for _, track := range slices.Sorted(maps.Keys(values)) {
		if _, ok := tracks[track]; !ok {
			return field(Unknown, path+"/"+segment(track), track, "", "unknown track")
		}
	}
	for _, track := range slices.Sorted(maps.Keys(tracks)) {
		if _, ok := values[track]; !ok {
			return field(Missing, path+"/"+segment(track), track, "", "missing track configuration")
		}
	}
	return nil
}

func validateReasons(reasons []string) error {
	seen := make(map[string]struct{}, len(reasons))
	for i, reason := range reasons {
		if !identifier(reason) {
			return field(Invalid, fmt.Sprintf("/reasons/%d", i), "", "", "invalid reason code")
		}
		if _, exists := seen[reason]; exists {
			return field(Duplicate, fmt.Sprintf("/reasons/%d", i), "", "", "duplicate reason code")
		}
		seen[reason] = struct{}{}
	}
	return nil
}

func safeInteger(n int64) bool {
	return -canonical.MaxSafeInteger <= n && n <= canonical.MaxSafeInteger
}

func identifier(s string) bool {
	if len(s) == 0 || len(s) > 64 {
		return false
	}
	for i := range len(s) {
		c := s[i]
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9', c == '_', c == '-':
		default:
			return false
		}
	}
	return true
}

func lowerHex(s string, length int) bool {
	if len(s) != length {
		return false
	}
	for i := range len(s) {
		c := s[i]
		switch {
		case c >= '0' && c <= '9', c >= 'a' && c <= 'f':
		default:
			return false
		}
	}
	return true
}

var escapePointer = strings.NewReplacer("~", "~0", "/", "~1")

func segment(s string) string { return escapePointer.Replace(s) }
