// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Vassel Goleyu

package rules

import (
	"fmt"
	"maps"
	"slices"
	"unicode/utf8"

	"veriflow/core/canonical"
	"veriflow/core/types"
)

func validateAttributes(attributes []types.Attribute) (map[string]types.Attribute, error) {
	if len(attributes) > MaxAttributes {
		return nil, field(Limit, "/attributes", "", "", "expected at most 20 attributes")
	}
	attrs := make(map[string]types.Attribute, len(attributes))
	for i, attr := range attributes {
		path := fmt.Sprintf("/attributes/%d", i)
		if !identifier(attr.Key) {
			return nil, field(Invalid, path+"/key", "", attr.Key, "invalid attribute identifier")
		}
		if _, exists := attrs[attr.Key]; exists {
			return nil, field(Duplicate, path+"/key", "", attr.Key, "attribute identifier already used")
		}
		if err := validateAttribute(attr, path); err != nil {
			return nil, err
		}
		attrs[attr.Key] = attr
	}
	return attrs, nil
}

func validateAttribute(attr types.Attribute, path string) error {
	switch attr.Type {
	case "int":
		switch {
		case attr.Min == nil || !safeInteger(*attr.Min):
			return field(Invalid, path+"/min", "", attr.Key, "expected a safe minimum")
		case attr.Max == nil || !safeInteger(*attr.Max) || *attr.Max < *attr.Min:
			return field(Invalid, path+"/max", "", attr.Key, "expected a safe maximum at or above the minimum")
		case attr.Scale == nil || !safeInteger(*attr.Scale) || *attr.Scale <= 0:
			return field(Invalid, path+"/scale", "", attr.Key, "expected a positive safe scale")
		}
	case "enum", "bool":
		switch {
		case attr.Min != nil:
			return field(Invalid, path+"/min", "", attr.Key, "only integers have a minimum")
		case attr.Max != nil:
			return field(Invalid, path+"/max", "", attr.Key, "only integers have a maximum")
		case attr.Scale != nil:
			return field(Invalid, path+"/scale", "", attr.Key, "only integers have a scale")
		}
	default:
		return field(Invalid, path+"/type", "", attr.Key, "expected int, enum or bool")
	}
	if attr.Type != "enum" {
		if len(attr.Values) != 0 {
			return field(Invalid, path+"/values", "", attr.Key, "only enums declare values")
		}
		return nil
	}
	if len(attr.Values) == 0 {
		return field(Missing, path+"/values", "", attr.Key, "expected at least one enum value")
	}
	seen := make(map[string]struct{}, len(attr.Values))
	for i, value := range attr.Values {
		if !utf8.ValidString(value) {
			return field(Invalid, fmt.Sprintf("%s/values/%d", path, i), "", attr.Key, "enum value is invalid UTF-8")
		}
		if _, exists := seen[value]; exists {
			return field(Duplicate, fmt.Sprintf("%s/values/%d", path, i), "", attr.Key, "duplicate enum value")
		}
		seen[value] = struct{}{}
	}
	return nil
}

// ValidateEntry checks a track and its attributes against validated rules.
func ValidateEntry(r Rules, track string, values map[string]any) error {
	if !slices.ContainsFunc(r.Tracks, func(candidate types.Track) bool { return candidate.ID == track }) {
		return field(Unknown, "/track", track, "", "unknown track")
	}
	if len(values) > MaxEntryAttrsBytes {
		return field(Limit, "/attrs", track, "", "canonical attributes exceed the size limit")
	}
	for _, attr := range r.Attributes {
		value, exists := values[attr.Key]
		if !exists {
			return field(Missing, "/attrs/"+segment(attr.Key), track, attr.Key, "missing attribute")
		}
		if !allowedValue(attr, value) {
			return field(Invalid, "/attrs/"+segment(attr.Key), track, attr.Key, "value outside the attribute domain")
		}
	}
	if len(values) != len(r.Attributes) {
		for _, key := range slices.Sorted(maps.Keys(values)) {
			if !slices.ContainsFunc(r.Attributes, func(attr types.Attribute) bool { return key == attr.Key }) {
				return field(Unknown, "/attrs/"+segment(key), track, key, "undeclared attribute")
			}
		}
	}
	if len(values) == 0 {
		return nil
	}
	data, err := canonical.Marshal(values)
	if err != nil {
		return field(Invalid, "/attrs", track, "", err.Error())
	}
	if len(data) > MaxEntryAttrsBytes {
		return field(Limit, "/attrs", track, "", "canonical attributes exceed the size limit")
	}
	return nil
}

func allowedValue(attr types.Attribute, value any) bool {
	switch attr.Type {
	case "int":
		n, ok := Integer(value)
		return ok && safeInteger(n) && attr.Min != nil && attr.Max != nil && *attr.Min <= n && n <= *attr.Max
	case "enum":
		s, ok := value.(string)
		return ok && len(s) <= MaxRulesBytes && slices.Contains(attr.Values, s)
	case "bool":
		_, ok := value.(bool)
		return ok
	default:
		return false
	}
}

// Integer extracts the integer representations accepted by canonical.Marshal.
func Integer(value any) (int64, bool) {
	switch v := value.(type) {
	case int64:
		return v, true
	case int:
		return int64(v), true
	default:
		return 0, false
	}
}
