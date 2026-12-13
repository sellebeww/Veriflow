# Decisions

## Phase 1 toolchain

Sources in this document were accessed on 2026-12-12, Asia/Jakarta.

| Component | Stable version selected | Official evidence |
| --- | --- | --- |
| Go | 1.27.5 | [Go downloads](https://go.dev/dl/), [release history](https://go.dev/doc/devel/release#go1.27.5) |
| Node.js | 26.15.0 LTS | [Release schedule](https://nodejs.org/en/about/previous-releases), [26.15.0 release](https://nodejs.org/en/blog/release/v26.15.0) |
| React and React DOM | 19.3.1 | [React release](https://github.com/react/react/releases/tag/v19.3.1), [React DOM npm metadata](https://registry.npmjs.org/react-dom/19.3.1) |
| Vite | 8.4.2 | [Vite release](https://github.com/vitejs/vite/releases/tag/v8.4.2) |
| TypeScript | 7.0.2 | [TypeScript releases](https://github.com/microsoft/TypeScript/releases), [npm metadata](https://registry.npmjs.org/typescript/7.0.2) |
| pgx | 5.13.0 | [pgx tag and changelog](https://github.com/jackc/pgx/releases/tag/v5.13.0), [Go module proxy metadata](https://proxy.golang.org/github.com/jackc/pgx/v5/@latest) |

Use npm and commit its lockfile. Node 27 is alpha and Node 25 is end of life. Keep tools isolated from the host's default installations where practical. TypeScript 7 uses the native compiler and its legacy JS compiler API is unavailable from the package root. The current typescript-eslint parser declares a TypeScript range below 6.1. Use ESLint with Babel's TS/JSX syntax parser and run `tsc` independently for type and unused-symbol checks. Use the existing PostgreSQL 18 series at 18.7 for the spike and CI to limit the database setup to the version already available. [typescript-eslint parser metadata](https://registry.npmjs.org/@typescript-eslint/parser/8.75.0), [Babel ESLint parser](https://babeljs.io/docs/babel-eslint-parser), [PostgreSQL releases](https://www.postgresql.org/versions.rss)

## drand network and wire format

The public League of Entropy mainnet has `default` (30 s, chained BLS12-381, keys on G1), `quicknet` (3 s, unchained BLS12-381, keys on G2), and `evmnet` (3 s, unchained BN254, keys on G2). `fastnet` is deprecated. The public relays include `api.drand.sh`, `api2.drand.sh`, `api3.drand.sh` and `drand.cloudflare.com`. Use **Quicknet** exclusively in v1 for independently verifiable short signatures on the standard BLS12-381 curve. The mainnet network list supersedes the stale `fastnet` reference in the API overview. [Mainnet network list](https://drand.love/developer), [mainnet beacon listing](https://api.drand.sh/v2/beacons), [HTTP API v2](https://docs.drand.love/developer/API-v2/drand-http-api/)

| Quicknet field | Pinned value |
| --- | --- |
| Chain hash | `52db9ba70e0cc0f6eaf7803dd07447a1f5477735fd3f661792ba94600c84e971` |
| Public key (compressed G2, 96 bytes) | `83cf0f2896adee7eb8b5f01fcad3912212c437e0073e911fb90022d3e760183c8c4b450b6a0a6c3ac6a5776a2d1064510d1fec758c921cc22b0e17e63aaf4bcb5ed66304de9cf809bd274ca73bab4af5a6e9c76a4bc09e76eae8991ef5ece45a` |
| Scheme | `bls-unchained-g1-rfc9380`, compressed G1 signatures (48 bytes) |
| Genesis, period | `1692803367`, 3 seconds |

Use the chain-scoped v1 HTTP paths `/{chainHash}/info` and `/{chainHash}/public/{round}`. The info object has `public_key`, `period`, `genesis_time`, `hash`, `groupHash`, `schemeID` and `metadata.beaconID`. A Quicknet v1 round returns a numeric `round` and hex `randomness` and `signature`. The chained network also needs `previous_signature`. V2 offers `/v2/beacons/{id}/info` and `/v2/beacons/{id}/rounds/{round}`, with equivalent chain-hash addressing under `/v2/chains/{hash}`. The observed v2 info uses `chain_hash`, `genesis_seed`, `scheme` and `beacon_id` as well as `public_key`, `period`, `genesis_time` and `group_size`. Derive randomness locally from the v2 Quicknet round, which returned `round` and `signature`. The v1 fixture preserves the relay's independent randomness value for comparison. [Quicknet info](https://api.drand.sh/52db9ba70e0cc0f6eaf7803dd07447a1f5477735fd3f661792ba94600c84e971/info), [v1 round](https://api.drand.sh/52db9ba70e0cc0f6eaf7803dd07447a1f5477735fd3f661792ba94600c84e971/public/10000000), [v2 info](https://api.drand.sh/v2/beacons/quicknet/info), [v2 round](https://api.drand.sh/v2/beacons/quicknet/rounds/10000000)

For round `r >= 1`, the scheduled Unix time is `genesis + (r - 1) * period`. At Unix time `t >= genesis`, the scheduled current round is `1 + floor((t - genesis) / period)`. The first round scheduled at or after a deadline is `1 + ceil(max(0, deadline - genesis) / period)`. Genesis is round 1. Veriflow treats earlier times as having no eligible public round, represented as 0 in the spike. Schedule and actual relay availability are distinct. The upstream Go helper `CurrentRound` reports 1 before genesis, so callers apply that boundary guard. [Go time helpers](https://github.com/drand/drand/blob/v2.1.9/common/time.go)

Verify the exact requested round under the pinned G2 key. Serialize it as unsigned 64-bit big-endian, hash those eight bytes with SHA-256, then hash the digest to G1 with the RFC 9380 tag `BLS_SIG_BLS12381G1_XMD:SHA-256_SSWU_RO_NUL_` and verify the BLS pairing. Decode the canonical hex signature, then derive `randomness = SHA256(rawSignatureBytes)`. Compare with the provided randomness whenever present. A matching SHA-256 digest alone provides no authentication. [Protocol specification](https://docs.drand.love/docs/specification/), [Go scheme source](https://github.com/drand/drand/blob/v2.1.9/crypto/schemes.go), [JS verification source](https://github.com/drand/drand-client/blob/master/lib/beacon-verification.ts)

## Client and test-library choices

- In Go, use official `github.com/drand/drand/v2@v2.1.9` packages `crypto` and `common`. Their scheme verifies the signature offline and keeps the drand digest, RFC 9380 tag, point parsing and pairing in upstream code. Thin HTTP acquisition over `net/http` can use pinned relay paths when needed in a later phase. The official transport client moved from the drand daemon repository to `github.com/drand/go-clients` and its current version is v0.3.2. It offers verified results over HTTP or GossipSub plus optional client features. Both projects are dual MIT/Apache-2.0. Swapping in the transport client later would save retry and relay failover work, while expanding the module graph and requiring pinning and offline verification to be exercised again. [drand v2.1.9](https://github.com/drand/drand/tree/v2.1.9), [official Go clients v0.3.2](https://github.com/drand/go-clients/tree/v0.3.2)
- The official `drand-client@1.4.2` supports browser and bundler environments, includes TypeScript declarations and verifies Quicknet, the requested round and the signature digest. Its verifier is internal to the published package. Its exported `fetchBeacon` verifies through the `ChainClient` interface, which can be adapted to in-memory data at the cost of maintaining that adapter. The package is dual MIT/Apache-2.0 and directly depends on `buffer`, `@noble/curves` v1, `isomorphic-fetch` and `@kevincharm/noble-bn254-drand`. Its npm archive measured 551,599 bytes compressed, and the registry reports 2,160,130 bytes unpacked. The isolated Vite build of an in-memory `fetchBeacon` adapter measured 150,949 bytes raw and 51,853 bytes gzip and verified the fixture. The package archive includes all distributed files. [Official JS client](https://github.com/drand/drand-client), [1.4.2 registry metadata](https://registry.npmjs.org/drand-client/1.4.2), [verification source](https://github.com/drand/drand-client/blob/master/lib/beacon-verification.ts)
- In the browser, use a Quicknet-only adapter over `@noble/curves` and `@noble/hashes` 2.5.0, both MIT. The public `shortSignatures` API handles compressed point decoding, hash-to-curve and pairing. The adapter owns the pinned key, framing, round binding and digest comparison and uses portable byte primitives. See [SPIKE.md](SPIKE.md) for the measured Vite bundle impact. The official client remains a viable alternate if additional chains or transport features are required, at the cost of the adapter and extra dependencies. Keeping Quicknet-only semantics and shared vectors makes the thin path smaller to review. [Noble curves v2.5.0](https://github.com/paulmillr/noble-curves/tree/2.5.0), [Noble hashes v2.5.0](https://github.com/paulmillr/noble-hashes/tree/2.5.0)
- For Go property tests, select standard-library `testing/quick` for bounded generated inputs with a fixed seed. It is frozen and does not shrink failures. Migrate to Rapid if later stateful or shrinking requirements justify the dependency and generator changes. Go fuzzing remains the separate tool for hostile inputs in later phases. [testing/quick](https://pkg.go.dev/testing/quick)

## Contract ambiguities resolved for later phases

These decisions set the direction for the specification and tests. Phase 1 code exercises only the scaffold and spikes.

| # | Ambiguity | Decision |
| --- | --- | --- |
| 1 | UTF-16 versus UTF-8 byte key order | Reject non-ASCII object keys at every level. ASCII sorts identically by unsigned bytes and UTF-16 code units. |
| 2 | String normalization and malformed Unicode | Preserve valid Unicode scalar values without normalization. Reject invalid UTF-8 on byte input and unpaired surrogate escapes or JS surrogate values. Use RFC 8785 escaping without Go's default HTML escaping. |
| 3 | Duplicate keys, negative zero and integer syntax | Reject duplicate keys after escape decoding, fractions, exponents, null and integers outside the safe range. Canonicalize the integer spelling `-0` to `0`. Validate raw number lexemes before conversion. |
| 4 | Chain selection and future migrations | Pin Quicknet hash, public key, scheme, genesis and period. Treat relay selection as a transport choice for that chain. Another chain requires an explicit protocol decision. The bundle and relay cannot set the trust root. |
| 5 | Choosing a round at the deadline | Pick the first Quicknet round scheduled at or after `verification_closes_at + 60`. Preserve the exact round on a boundary. Publish it in locked rules and validate it without consulting local time or a relay. |
| 6 | Round unavailable, invalid or late | Keep `awaiting_randomness` and retry the same round at the pinned chain through bounded retries across approved public relays. Treat availability as pending and integrity failures as failures. Allocation waits for a valid signature on that round. |
| 7 | Round proof representation in `bundle.json` | Carry one record per distinct (chain hash, round), with `chain_hash`, `round`, `signature` and `randomness`. Signed objects reference those records. Include both commitment anchors and the result round, deduplicating identical references. Reject missing, duplicate or conflicting records. |
| 8 | Semantics of commitment anchors | Bind the latest verified observed Quicknet round when signing. Freeze writes by the locked schedule, even during a relay outage, and resume unfinished commitment work idempotently once an anchor can be verified. Early-publication evidence is external. |
| 9 | Proof that an issued receipt was omitted | A signed receipt plus the complete committed list can prove an omission once counts and root agree. A missing or failed lookup provides insufficient evidence on its own. A conflicting signed receipt/commitment is independently relevant evidence. |
| 10 | Ticket format and final tie comparison | Decode exactly 32 lowercase hex characters to 16 raw bytes. Sort the SHA-256 tie keys by unsigned bytes, then compare ticket bytes. Set `tie_used` for every candidate in a primary-rank tie group, even when the cutoff lies outside that group. |
| 11 | Meaning of rank and waitlist position | Rank remains the one-based position in the sorted eligible candidates. Waitlist position is one-based among candidates after accepted seats. Disqualified and ineligible tickets have neither position. Each ineligible record identifies the first predicate that failed. |
| 12 | Enum and boolean ordering and predicates | Use declared enum value order and `false < true`. Compare numeric attributes as integers. Reject undefined attributes or values and type mismatches. Apply `>=` and `<=` to integers only. Require type-compatible values for `==` and `in`. |
| 13 | Overflow and seat conservation | Transfer only unconsumed seats to a later track. Track quota conservation as base quota equals accepted plus final unforwarded seats. Incoming seats that are forwarded contribute to final accounting once. |
| 14 | Registration and decision sequence numbers | Use separate per-selection counters, each one-based and gapless. Sequence numbers, inserts and uniqueness constraints take effect in the same transaction. Audit decisions by decision sequence rather than wall-clock order. |
| 15 | Idempotency across crashes and overlapping schedulers | Gate writes using the locked deadline and transaction time. Use selection-level transaction locking and unique commitment and result rows. External I/O occurs outside database locks. Persist transitions only after their artifacts are durable. |
| 16 | Signed object envelope and hash preimages | Canonicalize the unsigned payload, sign the domain-prefixed bytes, and carry the signature outside that payload. Hash the unprefixed canonical rules or result list where specified. Pin canonical lowercase hex and length checks in the specification. |
| 17 | Receipt URL and secret handling | Parse the browser fragment locally and keep the receipt secret out of fetches, storage and logs by default. A downloadable receipt contains the secret. Public bundle records carry only the owner hash and public fields. |
| 18 | Empty participation and result order | Empty lists still have the RFC 6962 empty root and explicit count 0. Serialize result rows by entry `seq`. Validate range and uniqueness before allocation. |
| 19 | PostgreSQL spike and image scope | Run the migration inside a disposable integration test transaction that drops its temporary table on commit. The image packages the HTTP scaffold and web build. Production boot migrations and deployment belong to later phases. |
| 20 | Browser evidence | Run Vitest in Happy DOM and bundle the verifier separately with Vite so it stays out of scaffold application assets. A future Web Worker integration needs a real-browser check for loading, isolation and performance. |

See [DEPENDENCIES.md](DEPENDENCIES.md) for direct dependency rationale and [BLOCKERS.md](BLOCKERS.md) for execution limits.


## Phase 2 wire and verification decisions

- Signed records use a `payload` and `signature` envelope. The bundle's result adds `outcomes` beside those fields. The result signs its list hash, roots and round digest. A single `rounds` table carries the BLS signature for each referenced round. A downloadable private receipt instead packages its own signed receipt, leaf and browser-held secret.
- The canonical profile caps nesting at 128 containers so parsers and encoders can reject adversarial nesting, including cyclic value graphs at the Go API. Strict decoding compares exact bytes. A formatted bundle still uses strict grammar and duplicate detection before canonicalizing individual records.
- Validate canonical Ed25519 point encodings and require a prime-order, nonidentity public key, preserving the uncofactored signature equation. Go supplies the signature equation and the Edwards25519 dependency supplies the public-point checks. A cofactored implementation must also validate the signature point's subgroup. [RFC 8032](https://www.rfc-editor.org/rfc/rfc8032#section-5.1.7)
- Use independent entry and decision sequence numbers, a zero-based proof index and failed-predicate index, and one-based rank and waitlist position. Status determines which fields are present. A proof consumes the signed count and expected index as inputs.
- Canonical encoders in `core/types` produce bytes for typed records and apply the restricted JSON profile. Complete wire-schema validation and cross-record verification belong to the consumer. The offline verification order, rules constraints and trust inputs are fixed in [SPEC.md](../spec/SPEC.md).
- The upstream Merkle reference is [transparency-dev/merkle v0.0.2](https://github.com/transparency-dev/merkle/blob/v0.0.2/testonly/constants.go), accessed 2026-12-12. The Go suite uses published roots for sizes 0 through 8 and derives a path from the published node digests. The shared v1 fixture is generated separately from the Veriflow code.


## Phase 3 allocation decisions

- Rank keys reference integer attributes, as required by the Phase 3 prompt. Enum and boolean attributes can still participate in eligibility. The v1 specification was aligned with this requirement, which supersedes the earlier consideration of enum and boolean rank ordering.
- Locked rules allow 65,536 canonical bytes and a registration's attributes allow 4,096 canonical bytes. The existing 20-track, 20-attribute and 50,000-entry limits still apply. The validator reports the first problem with a code, a JSON Pointer and the applicable track or attribute.
- The injected timer returns the first scheduled round at or after the verification close plus 60 seconds. The default Quicknet timer uses the pinned integer schedule. Allocation takes already verified 32-byte randomness as input and performs no network work.
- The highest decision sequence wins regardless of slice order. Allocation rejects duplicate or out-of-range sequences, unknown tracks and dangling decisions. It can work on a subset of entries with gaps for comparison tests. The completed bundle verifier is responsible for proving sequence completeness, validating receipt metadata and authenticating randomness.


## Phase 4 independent browser verification decisions

- The TypeScript implementation follows [SPEC.md](../spec/SPEC.md) and the hand-worked allocation examples. All shared vectors and 256 generated allocations agree with the Go outputs. The oracle uses the public Go API from `cmd/gendiff`. No protocol mismatch was found in the exercised cases.
- JavaScript's default JSON parsing loses duplicate member and numeric-lexeme evidence. The verifier parses raw UTF-8 or text with the restricted grammar. It sorts decoded ASCII keys before emitting JSON and never normalizes Unicode. The object-input convenience API snapshots input before asynchronous signature checks.
- Browser Ed25519 uses Web Crypto when available and existing Noble Ed25519 when unsupported. Both paths apply the same canonical point, subgroup and scalar checks before provider verification. A native verification failure is final. Keep Noble SHA-256 synchronous for tie and Merkle batches and Noble BLS for pinned Quicknet. The library versions were already pinned in Phase 1 and moved to the production dependency list. [Web Crypto verification and compatibility](https://developer.mozilla.org/en-US/docs/Web/API/SubtleCrypto/verify), [Noble Ed25519 options](https://github.com/paulmillr/noble-curves/blob/main/README.md)
- Receipt evidence can arrive before the result. Rules-only or proof-only evidence is passed explicitly, so a malformed completed bundle fails while absent pre-publication evidence remains pending. Passing membership and a valid local signature under unpinned rules leave organizer provenance unconfirmed. These distinctions are now explicit in the specification.
- The Worker accepts raw bundle/receipt text or byte arrays and correlates progress and terminal replies by request ID. Phase 8 can transfer the underlying buffers to avoid cloning large documents. Verification results and error locations omit private receipt contents.

## Phase 5 PostgreSQL store decisions

- Use the dedicated `veriflow` schema with an installer-owned migration and a separate `veriflow_app` group role. Public readers explicitly project public columns. The runtime role cannot read names, contacts, or ID HMACs and can read only the private row's replay columns. It has no direct UPDATE, DELETE, or TRUNCATE grants on the two public logs. Statement triggers reject those operations for ordinary SQL even under the schema owner. A database administrator who can alter or disable protections remains inside the trust boundary. [PostgreSQL trigger behavior](https://www.postgresql.org/docs/18/trigger-definition.html), [PostgreSQL privileges](https://www.postgresql.org/docs/18/ddl-priv.html)
- Both append paths take the selection row lock before using either counter. A narrow security-definer function takes the lock without granting updates on the row to the runtime role. The database checks the write window with wall-clock time after acquiring the lock, and an AFTER INSERT trigger advances the matching counter only when a row was inserted. The private row is required by a deferred foreign key. Rejected, skipped, or rolled-back writes leave the counters unchanged. The assigned sequence follows database commit order for a selection, even if goroutines report completion in a different order. [PostgreSQL explicit locking](https://www.postgresql.org/docs/18/explicit-locking.html), [PostgreSQL trigger behavior](https://www.postgresql.org/docs/18/trigger-definition.html)
- The runtime verifies locked rule bytes, hash and signature and checks that the database window and reason columns agree with them. PostgreSQL `jsonb` cannot store U+0000. Attribute strings are reversibly escaped at the database boundary by doubling literal backslashes and representing NUL as a backslash followed by `0`. Hashes, receipts, and public reads use the original string. Scheduling columns keep database window checks independent of PostgreSQL decoding the signed JSON. [PostgreSQL JSON types](https://www.postgresql.org/docs/18/datatype-json.html)
- A selection gets an independent Ed25519 key pair. Persist the seed as versioned AES-256-GCM ciphertext with a random nonce and associated data that binds it to the selection ID. Use a separate derived HMAC key with domain and selection separation for unique IDs and retry material. Trim surrounding whitespace from the unique ID and preserve all other bytes. Plaintext names and contacts occupy only the restricted private table.
- Optional retry keys contain 1 to 128 ASCII letters, digits, underscores or hyphens. A matching request replays its original signed receipt and leaf after closure or when full. Reuse with a changed payload fails. New requests enforce status, windows, 50,000 entries, the canonical attribute limit, and private field byte limits. Application errors carry stable codes and exclude database row details.
- Paginated reads use an exclusive sequence cursor and a maximum page of 500. An audit proof takes its ticket, count and root from one repeatable-read snapshot. Cache up to eight frozen trees by selection and count. An open proof describes a snapshot. Public anchoring requires its own signed commitment.

## Phase 6 lifecycle and API decisions

- PostgreSQL is the runtime clock. The state function takes Unix seconds explicitly. An elapsed window can be latched before the first network attempt. The registration and decision inserts still resample database time under the selection lock. A write inserted in time may commit while the scheduler waits for that lock and belongs to the committed list. Once a cutoff is latched, clock rollback cannot reopen the window.
- The scheduler fetches the beacon outside database transactions. A per-selection transaction advisory lock coordinates competing schedulers before they acquire the same row lock as appenders. The owning transaction recomputes due status, writes the artifact and its verified round, and advances the phase atomically. A failed or already completed attempt is safe to retry. Recovery preserves arrival-independent sequence order and the original scheduled execution round. [PostgreSQL advisory locks](https://www.postgresql.org/docs/18/functions-admin.html#FUNCTIONS-ADVISORY-LOCKS)
- An anchor must be a verified round no more than two seconds before its deadline or later, within database time. A decision anchor cannot precede the entry anchor. A late anchor still establishes only its lower bound. The scheduler retries with capped exponential backoff. Production tries two pinned HTTPS relays, and an exact result round must verify before any allocation runs. Development simulation can replay authentic historical BLS signatures. Production rejects a simulation configuration at startup. [Quicknet relays](https://docs.drand.love/developer/), [drand HTTP API v1](https://docs.drand.love/developer/API-v1/drand-http-api/)
- Publish rules at lock, leave entry and proof reads pending until the entry commitment exists, expose the decision list after its commitment, and expose the executed result and complete bundle together. Publish one ordered stored record per referenced Quicknet round. Serialize each download deterministically from a repeatable-read snapshot. The Go CLI bundle command supports the Phase 6 acceptance test. Receipt CLI options belong to the auditor phase.
- Accounts use Argon2id with 19 MiB, two iterations, parallelism one and a fresh 16-byte salt. Session tokens and CSRF tokens are independent 32-byte values with digests stored in PostgreSQL. Production uses a Secure host-only session cookie. Mutations require the custom CSRF header. Per-IP limits are process-local. The server accepts forwarded client addresses only from configured trusted proxy networks and uses the first untrusted hop. Deploy behind TLS. [OWASP password storage](https://cheatsheetseries.owasp.org/cheatsheets/Password_Storage_Cheat_Sheet.html), [OWASP session management](https://cheatsheetseries.owasp.org/cheatsheets/Session_Management_Cheat_Sheet.html)

Phase 6 sources were accessed on 2026-12-13, Asia/Jakarta.

## Phase 7 organizer console decisions

- Keep selection name and time zone in display metadata. The rules still sign explicit Unix seconds. The editor offers WIB, WITA, WIT and UTC, and displays the scheduled Quicknet round in the chosen zone. Existing selections display their slug and Jakarta zone. Schema v3 adds the metadata and an index for latest ticket decisions.
- The editor confirms the canonical rules hash and submits it with the lock request. PostgreSQL serializes the write on the selection row and the store compares the expected hash under that lock. A stale confirmation fails, including a retry against differently locked rules. The ticket lookup is owner scoped and returns only the public leaf and latest decision during the verification window.
- The console keeps the CSRF token in session storage for reloads in the same tab. Session authentication remains in the HttpOnly cookie. The simulation uses an isolated selection identifier and test key with browser-generated sample attributes and randomness. It does not call selection, registration, or execution APIs.
- The nine contract colors keep their exact values. The contrast script reports all 36 distinct color pairs and enforces AA on the 12 foreground/background combinations used for text. The line token serves decorative separators. Form boundaries use muted ink and focus uses accent ink.

## Phase 8 public applicant flow decisions

- Serve only the five specified public selection paths and the standalone auditor route through the frontend shell. Use real paths so receipt fragments are reserved for local input. The proof page accepts an escaped JSON file or base64url JSON after `#receipt=`, then removes the fragment from the location. Public HTTP fetches omit credentials and referrers.
- Generate the receipt secret and idempotency token in the browser. A retry after an ambiguous response reuses the exact request and token from memory. Registration is confirmed only after the Worker validates the signed receipt, compares its owner commitment and verifies that the returned track and attributes match the submitted data. The success screen requires an explicit download action and acknowledgement before offering the proof link. The browser cannot attest to the file's retention.
- Display the same scaled values that applicants entered, using exact integer arithmetic. V1 always requires the private unique ID because the existing store uses it for per-selection uniqueness. Exact ticket lookups and result attribute lookups are served by the existing public list with bounded ticket filters and the original publication gates.
- Pin the signed rules to the selection page's observed key and hash. A standalone audit can optionally take an independently obtained rules hash. With neither independent source nor pin, consistency of the supplied bundle does not confirm organizer identity. The browser can authenticate an issued receipt independently of malformed later public data.
- Mark missing proof or outcome evidence as pending. Removing a leaf from a valid bundle breaks its signed count or root and shows a list mismatch. Stronger omission evidence requires a valid signed receipt and an authenticated conflicting list, including an exact-index proof or a signed count that excludes the receipt's sequence. Redacted summaries include public signature material and authenticated evidence only. A decision shown from the published API before execution is explicitly marked pending full verification.

## Phase 9 release audit decisions

- Go CLI verification is in the pure core. Its optional online adapter uses
  the standard HTTP library and compares all distinct signed Quicknet rounds
  with official relays. CLI text and JSON outputs disclose provenance and
  print the public ticket only on successful receipt verification.
- The release audit found that both verifiers accepted a signed anchor older
  than the server accepted. The shared specification now states the existing
  server cutoff and monotonic anchor policy. Go and TypeScript reject stale
  anchors. Genuine historic pulses were used for the regression.
- The Compose stack uses an isolated database network and a one-shot migration
  service. The final scratch app image uses the restricted database role,
  a non-root user and a built-in liveness probe. Docker Postgres 18 mounts its
  versioned data under the named volume at `/var/lib/postgresql`.
  [Compose startup conditions](https://docs.docker.com/reference/compose-file/workload-spec/#depends_on),
  [Docker Postgres](https://hub.docker.com/_/postgres)
- The HTTP audit compares route registration against the audited inventory,
  checks unchanged SQL state after denied requests, and scans public response
  structures recursively. It measures process-local throttling and models
  a possible HTTP failure during database reconnection with an idempotent
  retry. Security guidance was checked on 2026-12-13.
  [OWASP Password Storage Cheat Sheet](https://cheatsheetseries.owasp.org/cheatsheets/Password_Storage_Cheat_Sheet.html)

## Phase 10 independent audit decisions

- Use a Python standard-library oracle independent of the Go and TS
  implementations. It checks full canonical inputs, Merkle values, protocol
  hashes and domain framing, and generates five additional allocation
  fixtures. The inputs and method are documented beside the artifacts.
  The RFC 6962 tree and RFC 8785 string serialization were reviewed on
  2026-12-13. The reference roots came from transparency-dev Merkle v0.0.2.
  [RFC 6962 §2.1](https://www.rfc-editor.org/rfc/rfc6962.html#section-2.1),
  [RFC 8785 §3.2.2.2](https://www.rfc-editor.org/rfc/rfc8785.html#section-3.2.2.2),
  [reference fixtures](https://github.com/transparency-dev/merkle/blob/v0.0.2/testonly/constants.go).
- Authenticate signed counts before inspecting the entry or decision records
  in the CLI. Distinguish counts and roots and keep the separate authenticated
  omitted-receipt finding. A corrupt download establishes an inconsistency
  with the commitment. Authenticated conflicting evidence is needed to
  demonstrate omission.
- Use the supplied logo as a local WebP derivative sized for a 192 px
  layout at up to 3× device density. Preserve the palette for UI elements.
  Keep token contrast unchanged and add focus-within for internal native
  date/time fields where Chrome moves between segments.
- Separate an emulated viewport from physical-device and independent
  publication evidence. The pilot requires the latter checks, as recorded
  in BLOCKERS.md.
