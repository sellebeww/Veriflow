// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Vassel Goleyu

package canonical

import (
	"bytes"
	"fmt"
	"strconv"
	"unicode/utf16"
	"unicode/utf8"
)

type parser struct {
	data []byte
	i    int
}

func (p *parser) invalid(reason string) error {
	return fmt.Errorf("%w at byte %d: %s", ErrInvalid, p.i, reason)
}

func (p *parser) skipSpace() {
	for p.i < len(p.data) {
		switch p.data[p.i] {
		case ' ', '\t', '\n', '\r':
			p.i++
		default:
			return
		}
	}
}

func (p *parser) consume(c byte) bool {
	p.skipSpace()
	if p.i < len(p.data) && p.data[p.i] == c {
		p.i++
		return true
	}
	return false
}

func (p *parser) value(depth int) (any, error) {
	p.skipSpace()
	if p.i == len(p.data) {
		return nil, p.invalid("expected value")
	}
	switch c := p.data[p.i]; c {
	case '{', '[':
		if depth >= MaxDepth {
			return nil, p.invalid("maximum nesting depth exceeded")
		}
		p.i++
		if c == '{' {
			return p.object(depth + 1)
		}
		return p.array(depth + 1)
	case '"':
		p.i++
		return p.string()
	case 't', 'f':
		token := "true"
		if c == 'f' {
			token = "false"
		}
		if bytes.HasPrefix(p.data[p.i:], []byte(token)) {
			p.i += len(token)
			return c == 't', nil
		}
		return nil, p.invalid("invalid boolean")
	default:
		if c == '-' || digit(c) {
			return p.integer()
		}
		return nil, p.invalid("expected a restricted JSON value")
	}
}

func (p *parser) object(depth int) (map[string]any, error) {
	obj := make(map[string]any)
	if p.consume('}') {
		return obj, nil
	}
	for {
		if !p.consume('"') {
			return nil, p.invalid("expected object key")
		}
		key, err := p.string()
		if err != nil {
			return nil, err
		}
		if !ascii(key) {
			return nil, p.invalid("non-ASCII object key")
		}
		if _, duplicate := obj[key]; duplicate {
			return nil, p.invalid("duplicate object key")
		}
		if !p.consume(':') {
			return nil, p.invalid("expected colon")
		}
		value, err := p.value(depth)
		if err != nil {
			return nil, err
		}
		obj[key] = value
		if p.consume('}') {
			return obj, nil
		}
		if !p.consume(',') {
			return nil, p.invalid("expected comma or closing brace")
		}
	}
}

func (p *parser) array(depth int) ([]any, error) {
	items := []any{}
	if p.consume(']') {
		return items, nil
	}
	for {
		value, err := p.value(depth)
		if err != nil {
			return nil, err
		}
		items = append(items, value)
		if p.consume(']') {
			return items, nil
		}
		if !p.consume(',') {
			return nil, p.invalid("expected comma or closing bracket")
		}
	}
}

func (p *parser) integer() (int64, error) {
	start := p.i
	if p.data[p.i] == '-' {
		p.i++
	}
	signEnd := p.i
	for p.i < len(p.data) && digit(p.data[p.i]) {
		p.i++
	}
	if p.i == signEnd || (p.i-signEnd > 1 && p.data[signEnd] == '0') {
		return 0, p.invalid("invalid integer spelling")
	}
	if p.i < len(p.data) {
		switch p.data[p.i] {
		case '.', 'e', 'E':
			return 0, p.invalid("fractions and exponents are forbidden")
		}
	}
	value, err := strconv.ParseInt(string(p.data[start:p.i]), 10, 64)
	if err != nil || value < -MaxSafeInteger || value > MaxSafeInteger {
		return 0, p.invalid("integer outside safe range")
	}
	return value, nil
}

func digit(c byte) bool { return '0' <= c && c <= '9' }

// string reads a string after its opening quote. Parse has validated raw UTF-8.
func (p *parser) string() (string, error) {
	segment := p.i
	var decoded []byte
	for p.i < len(p.data) {
		c := p.data[p.i]
		p.i++
		switch c {
		case '"':
			rest := p.data[segment : p.i-1]
			if decoded == nil {
				return string(rest), nil
			}
			return string(append(decoded, rest...)), nil
		case '\\':
			decoded = append(decoded, p.data[segment:p.i-1]...)
			r, err := p.escape()
			if err != nil {
				return "", err
			}
			decoded = utf8.AppendRune(decoded, r)
			segment = p.i
		default:
			if c < 0x20 {
				return "", p.invalid("unescaped control character")
			}
		}
	}
	return "", p.invalid("unterminated string")
}

func (p *parser) escape() (rune, error) {
	if p.i == len(p.data) {
		return 0, p.invalid("incomplete escape")
	}
	c := p.data[p.i]
	p.i++
	switch c {
	case '"', '\\', '/':
		return rune(c), nil
	case 'b':
		return '\b', nil
	case 'f':
		return '\f', nil
	case 'n':
		return '\n', nil
	case 'r':
		return '\r', nil
	case 't':
		return '\t', nil
	case 'u':
		first, err := p.hexQuad()
		if err != nil || !utf16.IsSurrogate(first) {
			return first, err
		}
		if first >= 0xdc00 || !bytes.HasPrefix(p.data[p.i:], []byte("\\u")) {
			return 0, p.invalid("unpaired surrogate")
		}
		p.i += 2
		second, err := p.hexQuad()
		if err != nil {
			return 0, err
		}
		if second < 0xdc00 || second > 0xdfff {
			return 0, p.invalid("unpaired surrogate")
		}
		return utf16.DecodeRune(first, second), nil
	default:
		return 0, p.invalid("unknown string escape")
	}
}

func (p *parser) hexQuad() (rune, error) {
	if len(p.data)-p.i < 4 {
		return 0, p.invalid("incomplete Unicode escape")
	}
	var value rune
	for range 4 {
		c := p.data[p.i]
		p.i++
		value <<= 4
		switch {
		case digit(c):
			value |= rune(c - '0')
		case 'a' <= c && c <= 'f':
			value |= rune(c - 'a' + 10)
		case 'A' <= c && c <= 'F':
			value |= rune(c - 'A' + 10)
		default:
			return 0, p.invalid("invalid Unicode escape")
		}
	}
	return value, nil
}
