# Phase 1 technical spikes

Executed on 2026-12-12 using Go 1.27.5, Node 26.15.0, npm 11.21.3, Vite 8.4.2 and Vitest 5.1.2. The host was macOS arm64. PostgreSQL and the scaffold container ran on Docker Desktop's Linux arm64 engine.

## drand acquisition and verification

**TERVERIFIKASI.** Retrieved the real, historical Quicknet round **10,000,000** from the League of Entropy relay. The [raw v1 responses](../spec/vectors/drand/README.md) contain 472 bytes of chain info and 209 bytes of round data. Their SHA-256 file fingerprints are below.

| Response | SHA-256 |
| --- | --- |
| `quicknet-info.json` | `3e690bc527c8a4e78232bc06b5a3cff057c51c68f51b208a1a21b2abd6d6b194` |
| `quicknet-round-10000000.json` | `bc9246c6655ad0d3be79ac0cd2e670278e75b132775be6fb93e53cc0ab801ebf` |

- Go verified the BLS signature using drand's official scheme and locally hashed the decoded signature. TypeScript independently verified the same signature through Noble's BLS short-signature API and matched the same locally derived SHA-256 in Vitest with Happy DOM.
- Both implementations returned `5e6508f1a1f689accfc8b027dec7eb999b20b4f66582b2621231cabf9601bf57`. The test fixtures also matched the pinned public key and chain parameters.
- Both rejected a different expected round, the genuine signature reassigned to the next round, and incorrect supplied randomness.
- A v2 request for the same round returned the identical signature with only the `signature` and `round` fields. Both implementations replay from local files without network access.

## Round arithmetic and generated cases

**TERVERIFIKASI.** With genesis `1692803367` and a 3-second period, round 10,000,000 maps to `1722803364` or **2024-08-04 20:29:24 UTC**. At one second before that timestamp the scheduled round is 9,999,999, and at three seconds after it the round is 10,000,001. Both implementations exercised those boundaries and the genesis boundary. Go's standard `testing/quick` passed **1,000** generated round offsets and fast-check passed **100** in Vitest, each using seed 1.

## Browser bundle size

**TERVERIFIKASI.** `make spike-bundle` generated minified ES2022 chunks with Vite 8.4.2 and measured UTF-8 bytes plus gzip using Node's `gzipSync`.

| Entry | Raw bytes | Gzip bytes |
| --- | ---: | ---: |
| Baseline exporting the same symbols without verification | 121 | 103 |
| Quicknet adapter with Noble | 78,200 | 27,229 |
| Additional verifier and dependencies | **78,079** | **27,126** |

An isolated comparison using the same Vite/minification settings bundled the official `drand-client@1.4.2` through an offline `fetchBeacon` adapter at **150,949 raw bytes** and **51,853 gzip bytes**. Its bundled ESM also returned the fixture randomness when run under Node. The chosen Noble adapter is used in the browser-like Vitest test. The scaffold application assets exclude both verifier candidates.

## PostgreSQL migration

**TERVERIFIKASI.** `make test-postgres` used the Docker service on loopback. The reported server was `18.7 (Debian 18.7-1.pgdg13+5)`. pgx 5.13.0 connected, applied the SQL for a temporary table, inserted and read back a row, committed, and verified the table was gone. The dedicated test passed in 0.21 seconds on the measured run. The environment template uses disposable test credentials.

## Pipeline and Docker

**TERVERIFIKASI.** Local `make check` passed with the database configured. It covered seven top-level Go tests across three packages (and three Go subtests) and five Vitest tests across two files. The Go core, Go server and React scaffold smoke tests ran. Go lint reported 0 issues. Formatting, type checking, both scanners, the 12 contrast checks and both builds passed. The weakest contrast pair was 4.67:1, above the 4.5:1 threshold. Temporary source probes verified that the scanners reject U+2014 and embedded JSX text and title attributes.

**TERVERIFIKASI.** `docker build --tag veriflow:phase1 .` built a 13,036,034-byte Linux arm64 image with runtime user `65532:65532`. A container from the image returned HTTP 204 to `GET /healthz` and served the built frontend with the `Veriflow` page title.

```sh
go test -v -count=1 ./internal/spike/drand
npm --prefix web test
make spike-bundle
make test-postgres
make check
docker build --tag veriflow:phase1 .
```
