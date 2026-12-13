# Veriflow auditor CLI

Use `make cli-release` to build Linux, macOS, and Windows binaries for amd64
and arm64 in `bin/`. The Windows filenames end in `.exe`. A local build is
`go build -o bin/veriflow-verify ./cmd/veriflow-verify`.

1. Save `bundle.json` from the published selection. Obtain the organizer's
   rules hash independently if you need to establish provenance.
2. Verify offline, optionally adding a private receipt to check its signature,
   leaf, owner commitment, exact sequence membership, and recomputed outcome.
3. Use online comparison separately if you want to compare every referenced
   BLS round with a public Quicknet relay.

```sh
veriflow-verify bundle.json
veriflow-verify --json --rules-hash "$TRUSTED_RULES_HASH" --receipt receipt.json bundle.json
veriflow-verify --online --json bundle.json
```

Exit 0 means every requested check passed. Exit 1 means an input, validation,
or requested relay check failed. Exit 2 means invalid command-line usage.
JSON emits one verdict with `ok`, a stable `code` on failure, and a successful
summary with counts, rules hash, result hash, and optional verified ticket.
The text report uses the same verdicts. `provenance: unconfirmed` denotes
consistency under the key carried by the bundle. A matching independent rules
hash produces `provenance: pinned`.

The verifier reads local files. With `--online` it sends round numbers to the
pinned Quicknet relays. Keep the private receipt and secret off public
channels. A signed receipt alone shows that a ticket was issued. Assess a
missing ticket against an authenticated list or conflicting inclusion proof.
An anchor establishes a lower time bound. Evidence of publication before the
result round must come from an independent source.
