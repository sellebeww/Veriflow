// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Vassel Goleyu

// Package canonical implements the Veriflow v1 restricted JSON profile.
package canonical

import (
	"bytes"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"unicode/utf8"
)

const (
	MaxSafeInteger int64 = 1<<53 - 1
	MaxDepth             = 128
)

var (
	ErrInvalid      = errors.New("invalid restricted JSON")
	ErrNonCanonical = errors.New("non-canonical JSON")
)

// Marshal encodes a JSON value represented by string, bool, int, int64,
// non-nil []any, or non-nil map[string]any.
func Marshal(value any) ([]byte, error) {
	return appendValue(nil, value, 0)
}

// Parse reads exactly one restricted JSON value. Integers are returned as int64.
// With requireCanonical, the input must match its canonical bytes exactly.
func Parse(data []byte, requireCanonical bool) (any, error) {
	if !utf8.Valid(data) {
		return nil, fmt.Errorf("%w: invalid UTF-8", ErrInvalid)
	}
	p := parser{data: data}
	value, err := p.value(0)
	if err != nil {
		return nil, err
	}
	p.skipSpace()
	if p.i != len(data) {
		return nil, p.invalid("trailing data")
	}
	if requireCanonical {
		encoded, err := Marshal(value)
		if err != nil {
			return nil, err
		}
		if !bytes.Equal(data, encoded) {
			return nil, ErrNonCanonical
		}
	}
	return value, nil
}

func appendValue(out []byte, value any, depth int) ([]byte, error) {
	switch value := value.(type) {
	case string:
		if !utf8.ValidString(value) {
			return nil, fmt.Errorf("%w: invalid UTF-8", ErrInvalid)
		}
		return appendString(out, value), nil
	case bool:
		return strconv.AppendBool(out, value), nil
	case int:
		return appendInteger(out, int64(value))
	case int64:
		return appendInteger(out, value)
	case []any:
		if value == nil || depth >= MaxDepth {
			return nil, fmt.Errorf("%w: nil or excessively nested array", ErrInvalid)
		}
		out = append(out, '[')
		for i, item := range value {
			if i > 0 {
				out = append(out, ',')
			}
			var err error
			out, err = appendValue(out, item, depth+1)
			if err != nil {
				return nil, err
			}
		}
		return append(out, ']'), nil
	case map[string]any:
		if value == nil || depth >= MaxDepth {
			return nil, fmt.Errorf("%w: nil or excessively nested object", ErrInvalid)
		}
		keys := make([]string, 0, len(value))
		for key := range value {
			if !ascii(key) {
				return nil, fmt.Errorf("%w: non-ASCII object key", ErrInvalid)
			}
			keys = append(keys, key)
		}
		slices.Sort(keys)
		out = append(out, '{')
		for i, key := range keys {
			if i > 0 {
				out = append(out, ',')
			}
			out = append(appendString(out, key), ':')
			var err error
			out, err = appendValue(out, value[key], depth+1)
			if err != nil {
				return nil, err
			}
		}
		return append(out, '}'), nil
	default:
		return nil, fmt.Errorf("%w: unsupported value type %T", ErrInvalid, value)
	}
}

func appendInteger(out []byte, value int64) ([]byte, error) {
	if value < -MaxSafeInteger || value > MaxSafeInteger {
		return nil, fmt.Errorf("%w: integer outside safe range", ErrInvalid)
	}
	return strconv.AppendInt(out, value, 10), nil
}

func appendString(out []byte, value string) []byte {
	const hex = "0123456789abcdef"
	out = append(out, '"')
	for i := range len(value) {
		c := value[i]
		switch c {
		case '\b':
			out = append(out, '\\', 'b')
		case '\t':
			out = append(out, '\\', 't')
		case '\n':
			out = append(out, '\\', 'n')
		case '\f':
			out = append(out, '\\', 'f')
		case '\r':
			out = append(out, '\\', 'r')
		case '"', '\\':
			out = append(out, '\\', c)
		default:
			if c < 0x20 {
				out = append(out, '\\', 'u', '0', '0', hex[c>>4], hex[c&15])
			} else {
				out = append(out, c)
			}
		}
	}
	return append(out, '"')
}

func ascii(s string) bool {
	for i := range len(s) {
		if s[i] >= utf8.RuneSelf {
			return false
		}
	}
	return true
}
