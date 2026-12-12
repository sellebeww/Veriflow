# Progress

## 2026-12-12 | Phase 1

| Step | Status | Evidence |
| --- | --- | --- |
| 1. Toolchain and network | **TERVERIFIKASI** | Installed or located each required tool, connected to PostgreSQL 18.7 and fetched the Quicknet responses in the approved context. Exact versions are below. |
| 2. Official version and drand research | **TERVERIFIKASI** | Stable versions, network and wire formats, cryptographic framing, library alternatives and dated sources are in [DECISIONS.md](DECISIONS.md). |
| 3. Contract ambiguities | **TERVERIFIKASI** | Recorded 20 decisions in [DECISIONS.md](DECISIONS.md). |
| 4. Repository scaffold | **TERVERIFIKASI** locally | Go module, Vite/React/TypeScript, Make, lint, formatting, scanners, MIT/SPDX, environment template, docs and Docker build. The hosted GitHub Actions run is **DITULIS-BELUM-DIJALANKAN**. |
| 5a. Go drand | **TERVERIFIKASI** | Verified the public Quicknet round 10,000,000 with the official scheme and derived SHA-256 from the signature. |
| 5b. TypeScript drand | **TERVERIFIKASI** | Verified the same fixture in Vitest with Happy DOM. The added Vite bundle was 78,079 raw bytes and 27,126 gzip bytes. |
| 5c. Round and time | **TERVERIFIKASI** | Round 10,000,000 matched 2024-08-04 20:29:24 UTC and neighboring boundaries in both languages. |
| 5d. Property testing | **TERVERIFIKASI** | `testing/quick` passed 1,000 generated offsets and fast-check passed 100. |
| 5e. Database | **TERVERIFIKASI** | pgx 5.13.0 connected to PostgreSQL 18.7 and exercised the temporary SQL migration through commit and cleanup. |
| 6. Smoke tests and DoD | **TERVERIFIKASI** | `make check` passed with PostgreSQL configured. The container returned 204 for `/healthz` and served the frontend. [SPIKE.md](SPIKE.md) records the outputs. |

### Exact toolchain results

| Command | On entry | Phase 1 execution |
| --- | --- | --- |
| `go version` | `go version go1.27.4 darwin/arm64` | `go version go1.27.5 darwin/arm64` via Go automatic toolchain download |
| `node --version` | `v25.2.1` | `v26.15.0` from the official Darwin arm64 archive, SHA-256 verified and unpacked under `/tmp` |
| `npm --version` | `11.6.2` | `11.21.3`, bundled with the temporary Node 26 archive |
| `pnpm --version` | `10.34.9` | Available. npm owns the lockfile and pipeline. |
| `psql --version` | `zsh:1: command not found: psql` | `psql (PostgreSQL) 18.7` via `/opt/homebrew/opt/libpq/bin/psql` |
| `postgres --version` in the test service | Server absent from host path | `postgres (PostgreSQL) 18.7 (Debian 18.7-1.pgdg13+5)` |
| `docker --version` | `Docker version 29.8.1, build 4a63305` | Same CLI. Daemon reported `29.8.1` after Docker Desktop started. |
| `git --version` | `git version 2.39.3 (Apple Git-146)` | Same. Initialized `main` for the local Phase 1 commit. |
| `make --version` | `GNU Make 3.81` | Same. Reported `This program built for i386-apple-darwin11.3.0`. |
| `golangci-lint version` | `golangci-lint has version 2.15.0 built with go1.27.4 from 25c5369 on 2026-10-16T10:51:54Z` | Same. Reported `0 issues.` |

The temporary Node 26 installation was used through a command-local `PATH`. The repo's `.node-version` and `go.mod` record the required versions. A clean offline npm install succeeded and emitted an install-script advisory for optional Darwin dependency `fsevents@2.3.3`. Initial network and daemon restrictions and the working recovery are in [BLOCKERS.md](BLOCKERS.md).

### New decisions and next session

Quicknet is the single pinned v1 chain. Use the official drand scheme in Go, Noble's short-signature BLS in TypeScript, and `testing/quick` for initial Go property tests. The spike uses a disposable migration and the image serves only the scaffold. See [DECISIONS.md](DECISIONS.md) and [DEPENDENCIES.md](DEPENDENCIES.md).

When Phase 2 is requested, start by writing `spec/SPEC.md` and shared canonical-encoding vectors, then use those vectors to write the first protocol tests.
