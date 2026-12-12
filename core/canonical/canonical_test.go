// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Vassel Goleyu

package canonical_test

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"veriflow/core/canonical"
)

func TestParseAndMarshal(t *testing.T) {
	for _, tc := range []struct{ name, input, want string }{
		{"empty string", `""`, `""`},
		{"empty containers", `{"z":[],"a":{}}`, `{"a":{},"z":[]}`},
		{"decoded key order", ` {"z":true,"\u0041":false,"a":0,"":-0} `, `{"":0,"A":false,"a":0,"z":true}`},
		{"controls and minimal escapes", `"\u0000\u001F\u0008\u0009\u000A\u000C\u000D\u0022\u005C\/"`, `"\u0000\u001f\b\t\n\f\r\"\\/"`},
		{"Unicode scalars", `["Nama José","\uD83D\uDE80","Cafe\u0301","<>&/","\u2028\u2029"]`, "[\"Nama José\",\"🚀\",\"Cafe\u0301\",\"<>&/\",\"\u2028\u2029\"]"},
		{"integer ends", `[-9007199254740991,9007199254740991]`, `[-9007199254740991,9007199254740991]`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			value, err := canonical.Parse([]byte(tc.input), false)
			if err != nil {
				t.Fatal(err)
			}
			got, err := canonical.Marshal(value)
			if err != nil || string(got) != tc.want {
				t.Fatalf("Marshal = %q, %v, want %q", got, err, tc.want)
			}
			if _, err := canonical.Parse(got, true); err != nil {
				t.Fatal(err)
			}
			if tc.input != tc.want {
				if _, err := canonical.Parse([]byte(tc.input), true); !errors.Is(err, canonical.ErrNonCanonical) {
					t.Fatalf("strict parse: %v", err)
				}
			}
		})
	}
}

func TestRejectInvalidInput(t *testing.T) {
	for _, input := range []string{
		`null`, `{"x":null}`, `1.0`, `1e0`, `01`, `-01`, `+1`, `9007199254740992`, `-9007199254740992`, `99999999999999999999`,
		`{"é":0}`, `{"\u00e9":0}`, `{"x":0,"\u0078":1}`, `"\udc00"`, `"\ud800"`, `"\ud800\ud800"`, `"\x00"`, `"\u+123"`,
		"\xef\xbb\xbf{}", "\"\xff\"", "\"\xed\xa0\x80\"", "\"\x1f\"",
		`true false`, `[]]`, `[1,]`, `[1 2]`, `{"a":1,}`, `{"a" 1}`, `"`, `-`, `[fals`,
	} {
		for _, strict := range []bool{false, true} {
			if _, err := canonical.Parse([]byte(input), strict); !errors.Is(err, canonical.ErrInvalid) {
				t.Errorf("Parse(%q, %t) = %v", input, strict, err)
			}
		}
	}
}

func TestMarshalRejectsUnsupportedValuesAndCycles(t *testing.T) {
	cycle := map[string]any{}
	cycle["self"] = cycle
	for _, value := range []any{nil, []any(nil), map[string]any(nil), 1.0, []byte{1}, "\xff", map[string]any{"é": false}, int64(1 << 53), -int64(1 << 53), cycle} {
		if _, err := canonical.Marshal(value); !errors.Is(err, canonical.ErrInvalid) {
			t.Errorf("Marshal(%T) = %v", value, err)
		}
	}
}

func TestDepthBoundary(t *testing.T) {
	nested := strings.Repeat("[", 128) + "[]" + strings.Repeat("]", 128)
	if _, err := canonical.Parse([]byte(nested), false); !errors.Is(err, canonical.ErrInvalid) {
		t.Fatalf("depth 129: %v", err)
	}
	nested = strings.Repeat("[", 128) + "0" + strings.Repeat("]", 128)
	if _, err := canonical.Parse([]byte(nested), true); err != nil {
		t.Fatalf("depth 128: %v", err)
	}
}

func FuzzCanonical(f *testing.F) {
	for _, seed := range []string{`{"z":-0,"a":"\ud83d\ude80"}`, `"\udead"`, `[{},[],9007199254740991]`, `{"a":0,"\u0061":1}`, "\xff", "", `"é"`} {
		f.Add([]byte(seed))
	}
	f.Fuzz(func(t *testing.T, raw []byte) {
		value, err := canonical.Parse(raw, false)
		if err != nil {
			if _, strictErr := canonical.Parse(raw, true); !errors.Is(strictErr, canonical.ErrInvalid) {
				t.Fatalf("strict parser disagrees: %v", strictErr)
			}
			return
		}
		data, err := canonical.Marshal(value)
		if err != nil {
			t.Fatal(err)
		}
		strictValue, err := canonical.Parse(data, true)
		if err != nil {
			t.Fatal(err)
		}
		reencoded, err := canonical.Marshal(strictValue)
		if err != nil || !bytes.Equal(data, reencoded) {
			t.Fatalf("canonical output is not idempotent: %q, %q, %v", data, reencoded, err)
		}
		if _, err := canonical.Parse(raw, true); (err == nil) != bytes.Equal(raw, data) {
			t.Fatalf("strict round trip differs for %q", raw)
		}
	})
}
