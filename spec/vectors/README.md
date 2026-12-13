# Shared Veriflow v1 vectors

[v1.json](v1.json) contains language-neutral fixtures. Its outer JSON formatting is for review. Treat fields holding canonical JSON as exact UTF-8 strings after decoding the outer JSON.

| Section | Replay instructions |
| --- | --- |
| `canonical` | Read `input` as UTF-8 or decode `input_hex` to test invalid bytes. If `canonical` is absent both modes reject. Otherwise canonicalization produces the given string, and `strict` gives the expected strict-parse result for the input bytes. |
| `merkle.leaves`, `merkle.nodes` | Decode all hex to bytes before hashing. |
| `merkle.roots` | At each count use the first `count` leaves in order, each containing its zero-based index as four unsigned big-endian bytes. |
| `merkle.proofs` | Hash `leaf_hex` as leaf data and verify the proof with its `index`, `count`, bottom-up `path`, and `root`. Compare verification with `valid`. |
| `signatures` | Derive the public key from the published **TEST ONLY** seed. For each case require the domain-prefixed canonical payload bytes to match `message_hex`. Verify the signature in the supplied domain and compare with `valid`. |
| `protocol.records` | Strict-parse the canonical records. Apply `hash_kind` when present and compare with `hash`. These records demonstrate wire serialization. |
| `protocol.owner` | Decode the **TEST ONLY** secret, compute the owner commitment, and compare the hex digest. |

Regenerate from the repository root and compare through the command's tests.

```sh
go run ./cmd/genvectors > spec/vectors/v1.json
go test ./cmd/genvectors
```

The [Quicknet fixtures](drand/README.md) come from a public relay. The independent Merkle reference values used by Go are from [transparency-dev/merkle v0.0.2](https://github.com/transparency-dev/merkle/blob/v0.0.2/testonly/constants.go).


## Allocation

[allocation-v1.json](allocation-v1.json) contains the 18 synthetic examples in [ALLOCATION.md](../../docs/ALLOCATION.md). Each case contains complete locked-rule, registration and decision payloads, a fixed 32-byte randomness value in hex, the hand-worked outcome list in entry sequence order, and its canonical SHA-256 result hash. Some input arrays are intentionally out of sequence. The fixture tests consume them as supplied. These inputs exercise deterministic allocation without requiring a live randomness service.

[audit-allocation-v1.json](audit-allocation-v1.json) adds five synthetic
selections whose expected results were generated independently. Run
`make audit-oracle` to recompute and compare the fixtures, or
`python3 scripts/audit_oracle.py --write` to regenerate them.

## Go and TypeScript differential cases

Run `go run ./cmd/gendiff -count 1000 -seed 101215` to write the deterministic synthetic corpus to stdout. Vitest uses the same command and compares each entry's entire outcome and each selection's result hash. The generator intentionally shuffles entries and decisions and includes ranking ties, overflow, disqualification and reinstatement, safe-integer extremes, and distinct Unicode scalar sequences that display similarly.
