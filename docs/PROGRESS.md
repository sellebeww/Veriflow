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

## 2026-12-12 | Phase 2

| Step | Status | Evidence |
| --- | --- | --- |
| 1. English v1 specification | **TERVERIFIKASI** for Phase 2 | [SPEC.md](../spec/SPEC.md) defines the canonical bytes, signed payloads, private receipt, public bundle, Quicknet references, signing order, verification order, and failure cases. |
| 2. Canonical JSON | **TERVERIFIKASI** | Strict and permissive reads, exact encoding tests, and 100,000 fuzz executions passed. The review covered empty strings and objects, Unicode and control escapes, duplicate decoded keys, depths 128 and 129, and both safe-integer endpoints and their immediate outside values. |
| 3. Merkle RFC 6962 | **TERVERIFIKASI** | Nine published roots and one audit path from independent reference digests passed. A naive recursive implementation agreed for 300 generated lists. Every generated index was checked. The shared fixture reaches 200,000 leaves with cached tree nodes and logarithmic proof generation. |
| 4. Ed25519 | **TERVERIFIKASI** | All four domains, cross-domain rejection, canonical-payload rejection, and identity-key rejection passed. Node's Ed25519 implementation independently reproduced the valid signatures and rejected the cross-domain case. |
| 5. Protocol records and hashes | **TERVERIFIKASI** | Canonical leaf, receipt, decision, rules, commitment, and result records replayed. The owner, leaf, rules, and result hash preimages passed. A review test verified that optional `failed_predicate: 0` survives serialization. |
| 6. Shared fixtures and pipeline | **TERVERIFIKASI** | The command output matched [v1.json](../spec/vectors/v1.json) byte for byte. `make check` passed with PostgreSQL 18.7 active. |

The shared file contains 21 canonical cases, 4 leaf hashes, 2 node hashes, 47 roots, 50 proof cases, 6 signature cases, 8 wire records, and an owner commitment. The core crypto packages have no file or network I/O, and their dependency closure contains neither pgx nor `net/http`.

Final local check with Go 1.27.5 and Node 26.15.0 passed 23 top-level Go tests, one fuzz target in seed mode, 36 Go subtests including fuzz seeds, and 5 Vitest tests. A separate `FuzzCanonical` run passed 100,000 executions. Go lint reported 0 issues. Hosted CI retains the [Phase 1 verification limit](BLOCKERS.md).

Phase 2 fixed the canonical nesting limit at 128 and the Ed25519 point policy in [DECISIONS.md](DECISIONS.md). Start the next authorized phase from the pinned wire schema and replay the shared v1 vectors before extending allocation or verification.

## 2026-12-12 | Phase 3

| Step | Status | Evidence |
| --- | --- | --- |
| 1. Rule validation | **TERVERIFIKASI** | Typed JSON Pointer errors, size and integer checks, track order and overflow graph, eligibility and integer rank keys, reason codes, and the injectable Quicknet schedule. |
| 2. Deterministic allocator | **TERVERIFIKASI** | All statuses, ranks, waitlist positions, tie flags, overflow transfers, and sequence order matched the hand-worked outcomes. The canonical result hashes also matched. |
| 3. Registration validation | **TERVERIFIKASI** | Unknown tracks and attributes, missing values, range/type mismatches, oversized attributes, and inclusive safe-integer boundaries were exercised. |
| 4. Worked examples | **TERVERIFIKASI** | All 18 numbered examples are in [ALLOCATION.md](ALLOCATION.md) and replayed by `TestWorkedExamples`. |
| 5. Shared vectors | **TERVERIFIKASI** in Go | [allocation-v1.json](../spec/vectors/allocation-v1.json) carries full rules, entries, decisions, fixed randomness, outcomes and result hashes for later TypeScript replay. |

### Clause 5.2 test map

| Rule or invariant | Test |
| --- | --- |
| Unique tracks, complete order and forward-only overflow | `TestValidateRules` track/order/overflow subtests and `TestWorkedExamples/02_independent_tracks` |
| Attribute domains, predicate operators, integer rank keys, reason codes and schedule | `TestValidateRules` attribute/predicate/rank/reason/schedule subtests, `TestValidateEntry`, `TestValidateEntryInclusiveSafeRange`, `TestChainTimerInjection`, `TestQuicknetRoundBoundaries` |
| Highest decision sequence selects disqualification or reinstatement | `TestWorkedExamples/08_final_disqualification`, `TestWorkedExamples/09_reinstatement`, `TestAllocateInvalidInput/duplicate_decision_sequence` |
| Assigned track and first failed eligibility predicate | `TestWorkedExamples/02_independent_tracks`, `/10_first_failed_predicate`, `/16_membership_and_upper_bound`, `TestAllocateInvalidInput/unknown_track` |
| Ordered primary keys, public-randomness tie key, raw-ticket fallback, tie flags | `TestWorkedExamples/03_random_tie_at_cutoff`, `/12_mixed_desc_asc`, `/14_all_tied_empty_ranking`, `/18_tied_group_above_cutoff`, `TestCompareCandidatesUsesTicketForEqualDigests` |
| Seats, rank and waitlist position | `TestWorkedExamples/07_zero_quota`, `/11_waitlist_positions`, `/13_terminal_surplus` |
| Unused seats forwarded once, including branching inputs and a chain | `TestWorkedExamples/04_one_overflow_destination`, `/05_chain_two_destinations`, `/06_empty_track_forwards_seats`, `/15_two_overflow_sources`, `/17_no_applicants` |
| Outcomes by entry sequence, stable canonical result hash | `TestWorkedExamples/01_single_track`, all worked-case hash checks, and `TestResultHashEmpty` |
| Independent of input slice order | `TestAllocationProperties/input_order_independent` |
| Deterministic results and hashes | `TestAllocationProperties/deterministic` |
| Exactly one outcome per ticket | `TestAllocationProperties/one_status_per_ticket` |
| Accepted count fits effective track capacity | `TestAllocationProperties/track_capacity` |
| Base seats equal accepted plus terminal unused seats | `TestAllocationProperties/seat_conservation` |
| Removing a lower candidate preserves higher outcomes | `TestAllocationProperties/removing_lower_preserves_higher` |
| Adding below the cutoff preserves higher outcomes | `TestAllocationProperties/adding_below_cutoff_preserves_higher` |

All seven properties passed 400 generated cases each (2,800 checks), using `testing/quick` with seed **5203** for each property. `FuzzAllocate` passed 100,000 executions from a 13-input seed corpus. Review covered all ties, quotas larger than the candidate pool, chained overflow, unknown entry tracks, repeated ticket decisions, and large shared membership lists.

**SINTETIS** on an Apple M1 (Darwin arm64, Go 1.27.5). `BenchmarkAllocate50000` timed 50,000 entries with five tracks, ties, overflow routes, and a decision log. Three runs of five iterations took **53.24, 57.17, and 52.01 ms per operation**, with about 27.6 MB allocated per operation. Setup was outside the timed loop.

The final local `make check` passed with PostgreSQL 18.7 active and Go lint reported zero issues. It covered **35 top-level Go tests, 174 subtests, two fuzz targets in seed mode, and 5 Vitest tests**. The 69 `TestValidateRules` rejection cases are included in those subtests. The dedicated PostgreSQL migration test passed. Production imports under the two new core packages include no database or HTTP client.

The next authorized phase can reuse the v1 rules and allocation APIs together with the shared vectors. Use already verified randomness and preserve the signed logs' sequence and metadata checks at the bundle boundary.

## 2026-12-13 | Phase 4

| Step | Status | Evidence |
| --- | --- | --- |
| 1. Independent TypeScript cryptography | **TERVERIFIKASI** | Restricted JSON in both parser modes, SHA-256, Merkle RFC 6962, strict Ed25519 domains, record and owner hashes replay the shared corpus. Chrome used native Ed25519. Vitest exercised the Noble fallback and native rejection. |
| 2. Rule validation and allocation | **TERVERIFIKASI** | All 18 hand-worked selections and result hashes match. Seven fast-check properties passed 200 runs each with seed **9404** (1,400 checks). JS edge tests cover both safe-integer limits, Unicode normalization, UTF-16 surrogate errors, ASCII key order, and prototype-shaped keys. |
| 3. drand | **TERVERIFIKASI** | Replayed Quicknet chain metadata and public round 10,000,000, deriving the same randomness. Wrong chain, wrong round, wrong signature and incorrect digest are rejected. |
| 4. Completed bundle and receipt verification | **TERVERIFIKASI** | Checks cover closed schemas, signatures, committed counts and roots, both anchors, the exact scheduled round, result hash and recomputation. Corrupt bundles fail with stage-specific codes. Receipt tests cover independent authenticity, inclusion and outcome, including rules-only and proof-only evidence. |
| 5. Worker | **TERVERIFIKASI** | Headless Chrome 159 loaded the Vite-built module Worker, verified a complete 50,000-entry bundle in three runs with progress, and verified a receipt. The production proof page is reserved for its integration phase. |

The replay covered 21 canonical cases, 4 leaf and 2 node hashes, 47 roots, 50 inclusion proofs, 6 signatures, 8 canonical records, 1 owner commitment, 18 hand-worked allocations, plus the Quicknet chain metadata and live-round fixture. The Go oracle from `cmd/gendiff` produced **256 selections and 6,322 entries** with seed **74021**, including 2,292 tied outcomes, 1,003 disqualifications and 56 track runs that used incoming seats. Every outcome and result hash matched TypeScript. Phase 4 decisions and browser-only input handling are in [DECISIONS.md](DECISIONS.md).

**SINTETIS** on Darwin arm64 with headless Chrome 159. The complete bundle was 17,429,688 bytes and was posted by transferring its byte buffer. The three Worker round trips took **1,268.9 ms, 1,159.4 ms, and 1,218.0 ms**. Each emitted 113 progress messages and returned 50,000 verified outcomes. A 5 ms interval on the page fired 229 to 249 times per run. The largest observed interval gap was 10.1 ms. Fixture creation was outside the timing. The receipt smoke check passed in 82.4 ms.

| Vite output | Bytes | Gzip bytes |
| --- | ---: | ---: |
| Worker client | 212 | 191 |
| Verifier Worker | 114,297 | 39,546 |
| Separately built verifier total | **114,509** | **39,737** |

Final `make check` passed with PostgreSQL 18.7 active, covering 35 Go tests, 174 subtests, two Go fuzz targets in seed mode, and 102 Vitest tests. Go lint reported zero issues. The app scaffold build reported 219.07 kB JS and 68.50 kB gzip. The hosted workflow has the limits recorded in [BLOCKERS.md](BLOCKERS.md).

For later proof-page integration, pass the raw receipt and bundle to the Worker with an external trust pin when available. Use the request ID to correlate progress and display each receipt check independently.

## 2026-12-13 | Phase 5

| Step | Status | Evidence |
| --- | --- | --- |
| 1. Database schema and privileges | **TERVERIFIKASI** | The nine application tables migrated up, down in a disposable database, and up again on PostgreSQL 18.7. Direct `UPDATE`, `DELETE`, and `TRUNCATE` were rejected for the public logs. Raw inserts that skipped a conflict or omitted the private row left the entry counter intact. |
| 2. Selection keys | **TERVERIFIKASI** | Per-selection Ed25519 keys, versioned AES-256-GCM encryption, random nonces, selection binding, and master key loading. Tests rejected an incorrect key, a tampered ciphertext, and reuse of a ciphertext under another selection. |
| 3. Transactional registration | **TERVERIFIKASI** | Tests exercised signed receipts, typed duplicate and capacity errors, closed windows, a deadline crossed while waiting for a lock, rollback after the public insert, and replay after closing. Concurrent retries returned one identical receipt. |
| 4. Decision log | **TERVERIFIKASI** | Twenty-four concurrent decision writes used a separate gapless counter. Tests covered wrong organizer, status, window, reason code, and target ticket, plus immutability and both decision kinds. |
| 5. Public reads and proofs | **TERVERIFIKASI** | Sequence pagination and ticket lookup returned the stored leaves. Every burst-test ticket had a valid receipt and Merkle proof. A frozen tree was reused, while open proofs used consistent snapshots. |
| 6. Public and private data | **TERVERIFIKASI** at the store boundary | Reflected and serialized public return types contain no private fields. The application role cannot select names, contacts, or unique-ID HMACs. Unicode, literal backslashes, and NUL survived storage with the original canonical hash. |

The local `make check` passed with PostgreSQL 18.7 on Go 1.27.5 and Node 26.15.0. It ran **46 top-level Go tests**, two fuzz targets in seed mode, and **102 Vitest tests**. Go lint reported zero issues. The dedicated `make test-postgres` run passed all 11 store tests and both server tests. The race detector passed the 2,000-registration burst, concurrent replay, the decision log and proof cache, and the deadline-after-lock test.

**SINTETIS** on Darwin arm64 with 2,000 goroutines, one selection, and a pool capped at 16 PostgreSQL connections. The burst took **4.484 s** wall time, with per-request latency **p50 2.190 s**, **p95 4.280 s**, and **max 4.479 s**. Latency includes the pool and selection-row queues. The committed entry sequences were exactly 1 through 2,000. All 2,000 stored receipts and Merkle proofs verified. The timing excludes the subsequent readback and proof verification.

The review checked lock ordering, sequence assignment against commit order, counter rollback, and private projections. Both append paths acquire the selection lock first and retain it until commit. A skipped or rolled-back insert leaves its sequence reusable. Public reads use explicit column projections and the replay lookup exposes only its restricted columns to the application role. The database privileges and storage encoding are documented in [DECISIONS.md](DECISIONS.md).

Wajib 3 is **TERVERIFIKASI** at the store boundary. The public registration endpoint remains for its integration phase. Wajib 4 is **TERVERIFIKASI** for the append-only store and **SEBAGIAN** end to end, with signed commitment publication pending. No Phase 5 execution blockers remain. In the next authorized phase, start with tests for lifecycle transitions and coordinate them on the same selection row lock before persisting signed commitments.

## 2026-12-13 | Phase 6

| Step | Status | Evidence |
| --- | --- | --- |
| 1. State machine and locked rules | **TERVERIFIKASI** | Fourteen clock and state cases cover exact boundaries, late workers, terminal states, and refusing to open or close early. The API signs and locks validated rules in one transaction. An attempted edit after lock is rejected. |
| 2. Scheduler and recovery | **TERVERIFIKASI** | A PostgreSQL integration test starts the scheduler goroutine and observes it open a selection. Two schedulers race at registration close and exactly one commits. PostgreSQL terminates the writing connection during each of the entry, decision, and result transitions. Each retry persists a single complete artifact. |
| 3. Entry freeze and commitment | **TERVERIFIKASI** | An attempted registration racing the cutoff fails. A correction of the database clock after the cutoff is latched does not reopen registrations. An exact idempotency replay returns its original receipt. The published proof is tied to the signed entry commitment and its verified anchor. |
| 4. Decision commitment | **TERVERIFIKASI** | Only an owned selection in the verification window accepts a decision. The commitment binds the entry root and a separately verified anchor. The complete log becomes public after this commitment. |
| 5. Execution | **TERVERIFIKASI** | The result round is the one signed in the rules. Wrong round, bad BLS signature, and a missing round are rejected. Both production relays returning 404 stop execution before allocation. The replay covers one disqualification and two tied candidates with accepted and waitlist outcomes. |
| 6. Public and admin API | **TERVERIFIKASI** | Account creation, Argon2id login, cookie and CSRF protection, rules editing, locking, decision writes, typed errors, pagination, status gates, and logout exercised. Cross-owner requests match nonexistent-selection errors. Public responses were scanned for private fields and fixture identity values. A production image smoke test returned 204 for health and 401 for an unauthenticated admin request under the restricted database role. |
| 7. Deterministic bundle | **TERVERIFIKASI** | Two HTTP downloads and an execution replay returned identical bytes. The generated bundle passed both the Go CLI and the independent TypeScript verifier, including signatures, two roots, the signed results, and all three real Quicknet round proofs. |

The PostgreSQL integration sequence used a disposable PostgreSQL 18.7 database with an injected historical clock and **SINTETIS** applicants. It replayed genuine Quicknet rounds **9,999,979**, **9,999,980**, and **10,000,000**. The active schema preserved a preexisting selection during the v1-to-v2 upgrade, and development rollback followed by reinstall passed. The Docker entrypoint rejected simulation in production. The [threat model](THREAT_MODEL.md) documents the limits of signatures, clocks, identity, and timestamp evidence.

The final local `make check` passed with PostgreSQL enabled. It covered **53 top-level Go tests**, two fuzz targets in seed mode, and **102 standard Vitest tests**. The PostgreSQL integration ran the additional TypeScript verifier test on the real HTTP response. The dedicated PostgreSQL suite and targeted Go race detector passed. Go lint reported zero issues. The server and CLI built locally, and the Docker build passed.

The isolated **SINTETIS** rerun of the inherited store test passed for 2,000 concurrent registrations and 16 pooled connections. Wall time was **6.411 s**, with per-request latency **p50 3.179 s**, **p95 6.132 s**, and **max 6.407 s**. All sequence numbers, signed receipts, and Merkle proof checks passed.

Wajib 2, 5, 6, and 9 are **TERVERIFIKASI** for their server requirements. External publication timestamps and the UI remain pending. The review covered transaction and row-lock order, durable cutoffs across clock correction, Unix-second boundaries, receipt replay, private projections, and forwarding headers at the rate-limit boundary. The decisions are in [DECISIONS.md](DECISIONS.md). In the next authorized phase, start with offline CLI receipt verification against the saved bundle and the shared vectors.

## 2026-12-13 | Phase 7

| Step | Status | Evidence |
| --- | --- | --- |
| 1. Design tokens and contrast | **TERVERIFIKASI** | The token scan and contrast check passed. All 36 distinct color pairs were measured. The 12 pairs used for text scored 4.67:1 to 17.79:1. The exact contract token values were retained. |
| 2. Components and accessibility | **TERVERIFIKASI** | Components expose input labels, inline errors, icon and text statuses, dialog semantics, and hash actions. Chrome focused Cancel, dismissed with Escape, and restored the Lock button. |
| 3. Indonesian catalog | **TERVERIFIKASI** | The JSX and HTML copy scanner and repository em dash scanner passed. Built HTML contains only local resource references. Chrome recorded zero external HTTP requests. |
| 4. Typed API and errors | **TERVERIFIKASI** | The console uses the Phase 6 API plus schema v3 metadata, owner-scoped ticket lookup, and a compare-and-lock hash. PostgreSQL rejected a mismatched confirmation and cross-owner ticket lookup. |
| 5. Organizer console | **TERVERIFIKASI** | The frontend test registered, signed in, created a named selection, corrected an inline quota error, simulated, and locked the exact rule hash. A separate test searched by ticket, disqualified, and reinstated with a reason. |
| 6. Result simulation | **TERVERIFIKASI** | The TypeScript engine produced 24 sample outcomes in the browser under a clearly marked SIMULASI banner. The simulation is separate from persisted selections. |
| 7. Help | **TERVERIFIKASI** | The public Help page contains all five parts of the honest statement and describes the workflow. |

### Visual checklist from §5.8

- [x] Paper background, white surfaces, quiet borders, generous spacing, and no gradients. The stylesheet uses the 4 px spacing token and the two specified radii. See [rules editor](screenshots/04-editor-aturan.png).
- [x] System UI type and monospace hashes. The local-resource check and Chrome network log found no external fonts or other resources. See [confirmation](screenshots/05-konfirmasi-kunci.png).
- [x] Status icon and text, consistent success, pending and failure ink, and AA on text pairings. See [decisions and external evidence](screenshots/06-keputusan-dan-bukti-waktu.png).
- [x] 44 px touch targets, accent focus, modal keyboard behavior, and 360 px layout. Chrome measured a 360 px document in a 360 px viewport and a 44 px minimum button target. See [mobile editor](screenshots/08-editor-360px.png).
- [x] Hash truncation, copy, and expansion. The confirmation and external evidence use the same component.
- [x] Indonesian catalog with technical details behind disclosure controls. See [Help](screenshots/09-bantuan.png).

Wajib 2 and 9 are **TERVERIFIKASI** for the organizer UI. The applicant-facing registration and proof layouts are assigned to the next phase. The [browser capture index](screenshots/README.md) records nine Chrome screens with synthetic records. During review, initial dialog focus moved from Copy to Cancel. Editor values stay controlled when rows are changed, and field errors retain their labels and descriptions.

The local `make check` passed with PostgreSQL 18.7, including 53 top-level Go tests, two fuzz targets in seed mode, and 106 standard Vitest tests. The separate TypeScript bundle verification ran inside the PostgreSQL Go integration, which also passed with the Go race detector. All five console tests passed. Build output was 277.74 kB JavaScript (87.27 kB gzip) and 9.03 kB CSS (2.26 kB gzip). In the next authorized phase, start with applicant registration and receipt handling, then integrate the existing verifier Worker into the proof layout.

## 2026-12-13 | Phase 8

| Step | Status | Evidence |
| --- | --- | --- |
| 1. Public selection | **TERVERIFIKASI** | Direct routes show the selected rules, schedule, status, published commitments, stage-gated bundle link, and the full honest statement. Go rejects unknown public screen paths. |
| 2. Registration and receipt | **TERVERIFIKASI** | Chrome submitted a rules-driven form, verified the receipt from PostgreSQL in a Worker, downloaded the actual JSON file, and required acknowledgement before exposing the next action. Rapid double activation and retry after a deliberately lost successful response produced two HTTP attempts with the same key and body, one database entry, and one valid receipt. |
| 3. Receipt proof | **TERVERIFIKASI** | With genuine replayed Quicknet rounds, Chrome observed pending rules-only evidence, confirmed inclusion before execution, and reached TERBUKTI after the full signed result verified. It exercised local file, pasted data and fragment inputs, cleared the fragment, rendered the final reinstatement reason, and rejected modified signature, leaf and secret with distinct reasons. |
| 4. Public list and results | **TERVERIFIKASI** | Ticket search and track results use the public API. PostgreSQL supplies a bounded page of public attributes by ticket. Chrome found the same ticket and exact scaled value in the result. |
| 5. Auditor | **TERVERIFIKASI** | Chrome verified the full server-generated bundle from pasted input and a dropped local file. An independently supplied rules hash is optional and the display distinguishes unconfirmed provenance. |
| 6. Accessibility and privacy | **TERVERIFIKASI** | Chrome at 360 px checked focus, keyboard Tab and 44 px visible button targets. It inspected 67 HTTP requests, including registration retries. The secret and encoded receipt were absent from transmitted URLs, headers and bodies. Contrast, token, embedded-copy, em dash and local-resource checks passed. |

The end-to-end run used Chrome **159.0.8154.59**, disposable PostgreSQL **18.7**,
and a **SINTETIS** selection with signed Quicknet replay rounds 9,999,979,
9,999,980 and 10,000,000 under the **SIMULASI** banner. The reported browser
case took **3.39 s**. Wajib 3 is **TERVERIFIKASI** for the applicant UI and
Wajib 7 is **TERVERIFIKASI** for the receipt proof flow.

The review distinguished an altered download from authenticated omission.
Chrome rejected a bundle whose entry was removed under its original
commitment while retaining the valid receipt check. A test with a newly signed
conflicting list proved the mismatch and exported the public receipt, signed
commitment and conflicting entry proof without the secret. A malformed public
bundle leaves a separately authenticated receipt valid. A missing artifact
stays pending, and the verdict can turn green only when all three checks pass.
See [DECISIONS.md](DECISIONS.md).

Final `make check` passed with PostgreSQL and Chrome enabled. It ran **54
top-level Go tests**, two fuzz targets in seed mode, and **116 standard Vitest
tests**. The Go integration also ran the dedicated TypeScript verifier on its
server bundle. The built app was **345.98 kB** JavaScript and the separate
verifier build was **115,589 bytes** including its client entry. No Phase 8
execution blocker remains. In the next authorized phase, start from the
remaining auditor and release requirements in the project contract.

## 2026-12-13 | Phase 9

| Step | Status | Evidence |
| --- | --- | --- |
| 1. Auditor CLI | **TERVERIFIKASI** | Go core verifies a completed bundle and optional private receipt. Text and JSON verdicts, failure exit codes, a trusted rules hash, and exact-round online comparison are supported. CLI and TypeScript accepted the same 50,000-entry archive. Public Quicknet relays agreed on all three rounds. Six Linux, macOS, and Windows binaries were cross-built for amd64 and arm64. Native CLI verification ran on macOS. |
| 2. Authorization, privacy and logs | **TERVERIFIKASI** | The inventory covers all 12 admin routes, including six selection-scoped cross-owner checks with unchanged SQL state. All seven public selection endpoints and the bundle passed recursive scanning. HTTP and subprocess logs omitted the password, master key, database credentials, and private fixture markers. Chrome inspected 100 HTTP requests and found no transmitted receipt secret. |
| 3. Security controls | **TERVERIFIKASI** | CSP includes same-origin form submission. Tests cover headers, Argon2id, session attributes, CSRF, registration payload validation, and all three rate groups. Registration endpoint fuzzing completed 10,027 executions. The production container rejected simulation and an absent key. |
| 4. Load | **SINTETIS** and **TERVERIFIKASI** | A 2,000-request HTTP burst and 48,000 additional registrations reached 50,000 committed entries. Measurements follow. |
| 5. Recovery | **TERVERIFIKASI** | Eight real server processes covered draft, locked, open, verifying, awaiting and executed states. Two PostgreSQL connections were actually terminated. A client replayed an idempotent request as needed. Two live schedulers and a restarted process returned identical bundle bytes, with exactly two commitments and one result. Earlier crash tests interrupted each of the three artifact transactions. |
| 6. Compose | **TERVERIFIKASI** | Docker Compose v5.5.1 built the scratch image, provisioned PostgreSQL 18.7 and ran schema v3 migrations before starting the restricted login. The app was read-only and ran as 65532:65532. Health returned 204 before and after restart. TLS proxy setup is documented. |
| 7. Release documentation | **TERVERIFIKASI** | The README, protocol, threat model, auditor instructions, audit matrix, pilot and backlog were reconciled. Product comparisons cite only reviewed primary documentation, accessed on 2026-12-13. The claims search returned only the two explicit honest-statement denials. |
| 8. Accessibility | **TERVERIFIKASI** | Chrome 159 checked accessible names and actual Tab focus on 14 console and public views at 360 px, including signup, rules editing, lock dialog, decisions, Help and every applicant/auditor view. The proof test checked 44 px targets. The 12 used text pairs meet AA, with a minimum ratio of 4.67:1. |

### Synthetic release measurements

Darwin arm64 with PostgreSQL 18.7 in Docker and a single selection. The
HTTP burst used distinct synthetic peer addresses and the in-process HTTP
handler. The remaining registrations used 32 store workers. This fixture
used one numeric attribute, two tracks, ties and 20 decisions. It is a
synthetic capacity observation for that data shape.

| Measure | Result |
| --- | --- |
| 2,000 concurrent HTTP registrations | 6.948 s wall, p50 3.638 s, p95 6.617 s, max 6.917 s |
| Go heap during burst | 15,528,240 bytes sampled peak |
| Remaining 48,000 registrations | 2 min 49.178 s |
| Close entries, close decisions, execute | 85.8 ms, 9.8 ms, 539.9 ms |
| Generate and return public bundle | 217.8 ms for 16,553,153 bytes |
| Go heap during closing through bundle | 106,924,320 bytes sampled peak |
| Go CLI with receipt | 4.024 s wall, 1.03 s user CPU, 259,358,720 bytes peak RSS |
| TypeScript verifier under Node / Happy DOM | 1.892 s, 357,952 KiB peak Node process RSS including test harness |

The first load run recorded 1.314 s CLI wall time and 1.04 s user CPU. The
repeat coincided with other release checks. CLI CPU stayed comparable. The
standard pipeline separately repeated the original gapless registration suite
with all receipts and audit paths checked.

The self-review enforced the server's existing anchor cutoff and monotonic
ordering in both verifiers, narrowed startup errors to sanitized messages,
and released the rate-limit mutex before sending a rejection. Fault-injection
SQL now scopes terminated PostgreSQL connections to the named disposable
process, and test pools keep independent connection configuration.

Final local `make check` passed with PostgreSQL, the Chrome journey and the
restart test enabled. It covered **63 standard Go tests**, three fuzz targets
in seed mode, and **117 standard Vitest tests**. The separate load case and
bundle verifier passed in their integration runs. No Phase 9 execution
blocker remains. The [pilot](PILOT.md) and [audit matrix](AUDIT.md) record
the operational and evidentiary boundaries for an independent reviewer.

## 2026-12-13 | Phase 10

The release audit began from the clean Phase 9 commit `99c2a33`. It used
a fresh clone, cold Go and lint caches, `npm ci`, and disposable PostgreSQL
18.7 databases with migrations applied from zero. The toolchain was Go
1.27.5, golangci-lint 2.15.0, Node 26.15.0, npm 11.21.3, Python 3.15.2,
Docker 29.8.1, Compose v5.5.1, and Chrome 159.0.8154.59 on macOS arm64.

| Area | Status | Evidence |
| --- | --- | --- |
| Audit and traceability | **TERVERIFIKASI** | Initial 7 PASS / 8 FAIL. Final 14 PASS / 1 FAIL. The [audit](AUDIT.md) maps Wajib 1–9 and clauses 5.1, 5.2, 5.3 and 5.7 to implementations and tested evidence. |
| Independent cryptography | **TERVERIFIKASI** | Python, Go and TS matched on the shared corpus. Python checked 21 canonical cases, four raw leaf hashes, two nodes, 47 roots, 50 audit paths, eight records, the owner commitment and five signature frames. Go and TS rejected cross-domain signatures. The Go reference suite and the Python and TS independent RFC root checks passed. |
| Allocation | **TERVERIFIKASI** | Python independently reproduced 18 worked examples and generated five new cases verified by both engines. Go ran 1,200 trials for each of seven properties with seed 101213. TS ran 800 per property with seed 101214. The 1,000 differential cases at seed 101215 matched all 25,891 entries and result hashes, with 9,311 tie flags, 4,345 disqualifications, and 220 tracks that used overflow. |
| Release and Compose | **TERVERIFIKASI, SINTETIS** | A fresh Compose volume migrated and the application moved through all six phases with one entry and one decision. Replayed Quicknet rounds 9,999,979, 9,999,980 and 10,000,000 passed BLS verification. The generated archive and receipt passed the offline CLI and the same archive passed TS. |
| Lifecycle, privacy and authorization | **TERVERIFIKASI** | Restarts, lost DB connections, concurrent schedulers, cutoffs and production fail-closed checks ran. Direct SQL denied UPDATE, DELETE and TRUNCATE on each append-only log with the Compose runtime login. The route inventory covered 12 admin actions, six owner-scoped endpoints and ten expired-session checks. Public outputs, logs and downloaded receipts were checked for private fields and fixture values. Chrome observed 117 same-origin requests and two attempts with the same registration body and key. Neither request contained the local secret. |
| Tampering and UI | **TERVERIFIKASI** | Browser and CLI rejected removal of an entry, changes to one attribute or decision, and substitution of a round. The authenticated-conflict fixture preserved the signed receipt and redacted its secret in the shareable summary. Chrome exercised 14 screen states at 360 px. The focus ring now follows native date/time control focus. The supplied logo is a 26,426-byte local WebP. See the [Chrome captures](screenshots/README.md#phase-10-independent-capture). |
| Physical devices and operational pilot | **DITULIS-BELUM-DIJALANKAN** | Real iPhone and Android receipt handling with assistive technology, and publication witnessed outside Veriflow in a live pilot. See [BLOCKERS.md](BLOCKERS.md#phase-10-owner-verification). |

Active fuzz runs passed with 26,587 canonical inputs, 13,784 allocation
inputs, and 34,295 registration requests executed. The contrast script
measured 36 token pairs, with the 12 supported text pairings meeting AA.
The scans also covered local HTML resources, UI catalog, em dash, package
ownership and secret patterns in the Git tree. The product research
and protocol references are dated in [README.md](../README.md#related-work)
and [AUDIT.md](AUDIT.md).

### Phase 10 synthetic baseline rerun

The first Phase 10 load rerun used 2,000 concurrent HTTP requests, then
48,000 store registrations with 32 workers. The result used one numeric
attribute, two tracks, ties and 20 decisions. Performance is **SINTETIS**.

| Measure | Result |
| --- | --- |
| 2,000 HTTP registrations | Wall 7.711 s, p50 4.395 s, p95 7.290 s, max 7.708 s |
| Sampled Go heap during burst | 16,036,656 bytes |
| Remaining 48,000 registrations | 2 min 55.206 s |
| Close entries, close decisions, execute | 81.4 ms, 19.2 ms, 679.9 ms |
| Bundle generation | 604.2 ms for 16,553,157 bytes |
| Sampled Go heap during close through bundle | 113,016,848 bytes |
| CLI receipt and bundle verification | 2.153 s wall, 254,345,216 bytes max RSS |
| TS verifier under Node / Happy DOM | 2.316 s, 338,224 KiB peak process RSS including the test harness |

### Clean final run

`make check` passed in the clean release snapshot with **65 top-level Go
tests**, three fuzz targets in seed mode, and **123 regular Vitest tests**.
The fixture-gated TypeScript test passed separately on the real PostgreSQL
HTTP bundle, the Compose bundle, and the synthetic 50,000-entry bundle.
The working tree then passed `make check` with the final receipt privacy
assertions, Chrome and restart enabled. This run had 64 Go tests because
the synthetic load case ran in the clean snapshot. The restart suite killed
eight processes, terminated two PostgreSQL connections, and compared
identical persisted results after recovery.

The final **SINTETIS** repeat served 2,000 concurrent registrations in
8.189 s wall time, with p50 3.940 s, p95 7.884 s, max 8.184 s and a
16,352,208-byte sampled Go heap peak. The remaining 48,000 inserts took
3 min 30.245 s. Closing entries, closing decisions, and execution took
93.3 ms, 11.0 ms and 560.8 ms. Bundle generation took 226.5 ms and produced
16,553,159 bytes. The sampled Go heap peak from closing through serving the
bundle was 107,402,664 bytes. Offline verification took 1.287 s with
253,526,016 bytes max RSS in the Go CLI, and 1.705 s with 363,728 KiB
peak process RSS in Node. Real Quicknet relays agreed with the archive.

The CLI release targets built for amd64 and arm64 on Linux, macOS and
Windows. The Linux arm64 binary also verified the Compose archive and
receipt in a network-disabled container. The production image ran as
UID/GID 65532 and refused simulation and an absent master key at startup.

The production build measured 345.86 kB of application JavaScript and
9.85 kB of CSS. The separate verifier entry and Worker together measured
115,860 bytes, or 40,172 bytes gzip. For the first authorized pilot, start
with the device checks and master-key restore rehearsal in [PILOT.md](PILOT.md).
