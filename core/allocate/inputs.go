// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Vassel Goleyu

package allocate

import (
	"slices"
	"strconv"

	"veriflow/core/canonical"
	"veriflow/core/rules"
	"veriflow/core/types"
)

func inputError(code rules.Code, path, track, message string) *rules.ValidationError {
	return &rules.ValidationError{Code: code, Path: path, Track: track, Message: message}
}

func indexPath(base string, index int) string {
	return base + "/" + strconv.Itoa(index)
}

func validSequence(n int64) bool {
	return n > 0 && n <= canonical.MaxSafeInteger
}

func lastDecisions(r rules.Rules, tickets map[string]struct{}, decisions []types.Decision) (map[string]types.Decision, error) {
	allowedReasons := make(map[string]struct{}, len(r.Reasons))
	for _, reason := range r.Reasons {
		allowedReasons[reason] = struct{}{}
	}
	latest := make(map[string]types.Decision, min(len(tickets), len(decisions)))
	sequences := make(map[int64]struct{}, len(decisions))
	for i, decision := range decisions {
		if !validSequence(decision.Seq) {
			return nil, inputError(rules.Invalid, indexPath("/decisions", i)+"/seq", "", "expected a positive safe sequence")
		}
		if _, exists := sequences[decision.Seq]; exists {
			return nil, inputError(rules.Duplicate, indexPath("/decisions", i)+"/seq", "", "duplicate decision sequence")
		}
		if _, exists := tickets[decision.Ticket]; !exists {
			return nil, inputError(rules.Unknown, indexPath("/decisions", i)+"/ticket", "", "decision references an unknown ticket")
		}
		if _, exists := allowedReasons[decision.Reason]; !exists {
			return nil, inputError(rules.Unknown, indexPath("/decisions", i)+"/reason", "", "unknown reason code")
		}
		if decision.Decision != "disqualify" && decision.Decision != "reinstate" {
			return nil, inputError(rules.Invalid, indexPath("/decisions", i)+"/decision", "", "expected disqualify or reinstate")
		}
		sequences[decision.Seq] = struct{}{}
		if decision.Seq > latest[decision.Ticket].Seq {
			latest[decision.Ticket] = decision
		}
	}
	return latest, nil
}

func firstFailure(predicates []types.Predicate, attrs map[string]any) (int64, bool) {
	for index, predicate := range predicates {
		if !matches(predicate, attrs[predicate.Attr]) {
			return int64(index), true
		}
	}
	return 0, false
}

func matches(predicate types.Predicate, value any) bool {
	switch predicate.Op {
	case ">=", "<=":
		actual, _ := rules.Integer(value)
		expected, _ := rules.Integer(predicate.Value)
		if predicate.Op == ">=" {
			return actual >= expected
		}
		return actual <= expected
	case "in":
		items, _ := predicate.Value.([]any)
		return slices.ContainsFunc(items, func(item any) bool { return equalValues(value, item) })
	case "==":
		return equalValues(value, predicate.Value)
	default:
		return false
	}
}

func equalValues(actual, expected any) bool {
	switch v := actual.(type) {
	case string:
		s, ok := expected.(string)
		return ok && v == s
	case bool:
		b, ok := expected.(bool)
		return ok && v == b
	default:
		a, aOK := rules.Integer(actual)
		b, bOK := rules.Integer(expected)
		return aOK && bOK && a == b
	}
}
