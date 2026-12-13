// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Vassel Goleyu

package main

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"

	"veriflow/core/bundle"
)

type output struct {
	OK         bool            `json:"ok"`
	Code       string          `json:"code,omitempty"`
	Provenance string          `json:"provenance,omitempty"`
	Online     bool            `json:"online_compared"`
	Summary    *bundle.Summary `json:"summary,omitempty"`
}
type options struct {
	path, receipt, rulesHash string
	json, online             bool
}

const usage = "veriflow-verify [--json] [--online] [--rules-hash HASH] [--receipt FILE] bundle.json"

func main() { os.Exit(run(context.Background(), os.Args[1:], os.Stdout)) }

func run(ctx context.Context, args []string, out io.Writer) int {
	opt, valid := arguments(args)
	report := output{Code: "usage"}
	status := 2
	if valid {
		report = verify(ctx, opt)
		status = 1
		if report.OK {
			status = 0
		}
	}
	if opt.json {
		if err := json.NewEncoder(out).Encode(report); err != nil {
			return 1
		}
	} else {
		printText(out, report)
	}
	return status
}

func arguments(args []string) (options, bool) {
	var opt options
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--json":
			opt.json = true
		case "--online":
			opt.online = true
		case "--receipt", "--rules-hash":
			name := args[i]
			i++
			if i >= len(args) || args[i] == "" || strings.HasPrefix(args[i], "--") {
				return opt, false
			}
			if name == "--receipt" {
				opt.receipt = args[i]
			} else {
				opt.rulesHash = args[i]
			}
		default:
			if opt.path != "" || args[i] == "" || strings.HasPrefix(args[i], "-") {
				return opt, false
			}
			opt.path = args[i]
		}
	}
	if opt.rulesHash != "" {
		raw, err := hex.DecodeString(opt.rulesHash)
		if err != nil || len(raw) != 32 || hex.EncodeToString(raw) != opt.rulesHash {
			return opt, false
		}
	}
	return opt, opt.path != ""
}

func verify(ctx context.Context, opt options) output {
	data, code := readBounded(opt.path, "bundle", 256<<20)
	if code != "" {
		return output{Code: code}
	}
	var receipt []byte
	if opt.receipt != "" {
		receipt, code = readBounded(opt.receipt, "receipt", 64<<10)
		if code != "" {
			return output{Code: code}
		}
	}
	summary, err := bundle.Verify(data, receipt, opt.rulesHash)
	if err != nil {
		return output{Code: err.Error()}
	}
	if opt.online {
		if code := compareRounds(ctx, summary.Rounds); code != "" {
			return output{Code: code}
		}
	}
	provenance := "unconfirmed"
	if opt.rulesHash != "" {
		provenance = "pinned"
	}
	return output{OK: true, Provenance: provenance, Online: opt.online, Summary: &summary}
}

func readBounded(path, kind string, limit int64) ([]byte, string) {
	file, err := os.Open(path)
	if err != nil {
		return nil, kind + "_unreadable"
	}
	defer func() { _ = file.Close() }()
	data, err := io.ReadAll(io.LimitReader(file, limit+1))
	if err != nil {
		return nil, kind + "_unreadable"
	}
	if int64(len(data)) > limit {
		return nil, kind + "_too_large"
	}
	return data, ""
}

func printText(out io.Writer, report output) {
	if !report.OK {
		_, _ = fmt.Fprintln(out, "FAIL", report.Code)
		if report.Code == "usage" {
			_, _ = fmt.Fprintln(out, usage)
		}
		return
	}
	s := report.Summary
	_, _ = fmt.Fprintf(out, "PASS\nSelection: %s\nEntries: %d\nDecisions: %d\nRules hash: %s\nResult hash: %s\nProvenance: %s\nQuicknet compared online: %t\n", s.Selection, s.EntryCount, s.DecisionCount, s.RulesHash, s.ResultHash, report.Provenance, report.Online)
	if s.ReceiptTicket != "" {
		_, _ = fmt.Fprintln(out, "Receipt verified for ticket:", s.ReceiptTicket)
	}
}
