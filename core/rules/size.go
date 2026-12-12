// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Vassel Goleyu

package rules

// fitsBeforeEncoding counts a lower bound on the encoded size. It stops early
// on oversized typed input, including shared slices that would expand when
// serialized. Validate still checks the exact canonical bytes afterward.
func fitsBeforeEncoding(r Rules) bool {
	left := MaxRulesBytes
	take := func(n int) bool {
		if n > left {
			return false
		}
		left -= n
		return true
	}
	takeString := func(value any) bool {
		text, ok := value.(string)
		return !ok || take(len(text))
	}
	for _, track := range r.Tracks {
		if !take(len(track.Name)) {
			return false
		}
	}
	for key, value := range r.Overflow {
		if !take(1) || !take(len(key)) || !take(len(value)) {
			return false
		}
	}
	if !take(len(r.Attributes)) {
		return false
	}
	for _, attr := range r.Attributes {
		if !take(len(attr.Values)) || !take(len(attr.Key)) {
			return false
		}
		for _, v := range attr.Values {
			if !take(len(v)) {
				return false
			}
		}
	}
	for track, predicates := range r.Eligibility {
		if !take(1) || !take(len(track)) || !take(len(predicates)) {
			return false
		}
		for _, p := range predicates {
			if !take(len(p.Attr)) || !take(len(p.Op)) || !takeString(p.Value) {
				return false
			}
			if list, ok := p.Value.([]any); ok {
				if !take(len(list)) {
					return false
				}
				for _, item := range list {
					if !takeString(item) {
						return false
					}
				}
			}
		}
	}
	for track, ranking := range r.Ranking {
		if !take(1) || !take(len(track)) || !take(len(ranking)) {
			return false
		}
		for _, key := range ranking {
			if !take(len(key.Attr)) || !take(len(key.Dir)) {
				return false
			}
		}
	}
	if !take(len(r.Reasons)) {
		return false
	}
	for _, reason := range r.Reasons {
		if !take(len(reason)) {
			return false
		}
	}
	return true
}
