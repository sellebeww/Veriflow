# Independent release audit

Audit date: 2026-12-13, Asia/Jakarta. Baseline: clean checkout of `99c2a33`.
Status reflects the evidence available at each pass. An initial FAIL can mean
that a required check was absent or incomplete. The counted unit is a row in
the release matrix. The clause maps below provide detail for the same rows.

## Release matrix

| ID | Check | Initial | Final | Evidence |
| --- | --- | --- | --- | --- |
| A1 | Clean build, migrations and test suite | PASS | PASS | Fresh checkout and PostgreSQL 18.7, locked npm install, `make check`, and `make cli-release` built both native binaries, the web app, Worker and six CLI targets. See the [execution record](PROGRESS.md#2026-12-13--phase-10). |
| A2 | Compose selection through execution | FAIL | PASS | Baseline release evidence stopped at health checks. Fresh Compose migration and historical replay reached draft → locked → open → verifying → awaiting_randomness → executed. The archive contained one entry, one decision and verified rounds 9,999,979, 9,999,980 and 10,000,000. CLI exited 0 with the receipt and TypeScript accepted the same archive. |
| B1 | Traceability for Wajib 1–9 and clauses 5.1, 5.2, 5.3 and 5.7 | FAIL | PASS | Baseline had API and UI maps. The maps below cover the required clauses and identify the regression tests. |
| B2 | Scope and outbound requests | PASS | PASS | [HTTP routing](../server/api.go#L36), [production relay](../server/lifecycle/scheduler.go#L144), [CLI options](../cmd/veriflow-verify/main.go#L48) and `check-local-html`. Routes and dependencies stayed within scope. All 117 captured browser requests were same-origin. |
| B3 | Independent crypto and cross-domain signatures | FAIL | PASS | [Python oracle](../scripts/audit_oracle.py#L104), [published Go RFC vectors](../core/merkle/merkle_test.go#L18), [Go vector replay](../cmd/genvectors/main_test.go#L44), [TS vector replay](../web/src/verify/vectors.test.ts#L32) and [domain test](../core/sign/sign_test.go#L14). |
| B4 | Independent allocation and expanded properties/differential | FAIL | PASS | [Independent oracle and fixtures](../scripts/audit_oracle.py), [Go trial suite](../core/allocate/properties_test.go#L59), [TS trial suite](../web/src/verify/properties.test.ts#L63) and [differential test](../web/src/verify/diff.test.ts#L13). |
| B5 | Lifecycle, cutoff ordering and crash recovery | PASS | PASS | [Database gates](../server/store/migrations/002_lifecycle.up.sql#L35), [stage and round checks](../server/store/advance.go#L66), [restart and two processes](../server/release_restart_test.go#L33), and [production beacon outage](../server/lifecycle/scheduler_test.go#L46). |
| B6 | Append-only, gapless sequences and duplicates | PASS | PASS | Six direct SQL statements as `veriflow_runtime` returned permission denied. [Store suite](../server/store/store_test.go#L242) checks duplicate ID/owner, rollback, privileged trigger behavior and 2,000 concurrent signed receipts and audit paths. |
| B7 | Private payloads, receipt file and logs | PASS | PASS | [Public scan](../server/public_privacy_test.go#L27), [credential logs](../server/security_audit_test.go#L202), [restart output](../server/release_restart_test.go#L33), and [Chrome receipt/network assertions](../web/scripts/public-browser.mjs). |
| B8 | Admin access, expired sessions and CSRF | FAIL | PASS | [Inventory and authorization tests](../server/security_audit_test.go#L46) prove 12 actions, ten expired-session replays and six cross-owner endpoints. [Lifecycle API test](../server/lifecycle_api_test.go#L154) refuses rule edits after locking and decisions outside verification. |
| B9 | Missing-name evidence and altered artifacts | FAIL | PASS | [Chrome and CLI mutation suite](../server/applicant_browser_test.go#L30), [redacted signed-conflict evidence](../web/src/public/public.test.tsx#L144) and [Go receipt omission test](../core/bundle/verify_test.go#L20). See the mutation table. |
| B10 | Honest copy, pending verdict and simulation | PASS | PASS | [README](../README.md#honest-statement), [Indonesian catalog](../web/src/i18n.ts#L330), [verdict](../web/src/public/verification.ts#L82), [pending verdict test](../web/src/public/public.test.tsx#L68), [simulation gate](../server/lifecycle/scheduler_test.go#L16) and [synthetic measurements](PROGRESS.md#2026-12-13--phase-10). |
| B11 | Tokens, keyboard, targets and Indonesian UI | FAIL | PASS | Audit exposed a missing focus ring inside native date/time fields. [Token CSS](../web/src/styles/tokens.css), [focus rule](../web/src/styles/console.css#L20) and [360 px Chrome walker](../web/scripts/public-browser.mjs) exercise desktop browser rendering at mobile width, focus, touch-target dimensions, names, and keyboard dialog recovery. [Chrome captures](screenshots/README.md#phase-10-independent-capture) show the supplied logo and proof. Physical devices are accounted for in B13. |
| B12 | Ownership, secrets and history | PASS | PASS | [MIT](../LICENSE), [Go module](../go.mod), [npm metadata](../web/package.json#L6), source headers and README. Git history path and message scans found only `.env.example`, no attribution trailers and no committed private-key files. Secret-pattern scan returned no hits. |
| B13 | Physical phones and assistive technology | FAIL | FAIL | Real iOS Safari and Android TalkBack, file saving/reopening and live touch behavior need owner devices. [BLOCKERS.md](BLOCKERS.md#phase-10-owner-verification) records the test boundary. |

Initial audit: **7 PASS, 8 FAIL**. Final audit: **14 PASS, 1 FAIL**.

## Wajib traceability

| Wajib | Final | Implementation | Executed checks |
| --- | --- | --- | --- |
| 1. Canonical encoding, Merkle, signatures | PASS | [canonical](../core/canonical/canonical.go#L28), [Merkle](../core/merkle/merkle.go#L19), [Ed25519](../core/sign/sign.go#L38) | `TestVectorReplay`, `TestRFC6962Reference`, `TestSigningDomains`, oracle and TS vectors. |
| 2. Rules editor and lock before registration | PASS | [console](../web/src/App.tsx), [rule validation](../core/rules/rules.go#L63), [transactional lock](../server/store/manage.go#L67) | `TestValidateRules`, `TestLifecycleAPIAndOfflineVerifiers` and `TestApplicantBrowser` editor/error/hash lock flow. |
| 3. Public registration and signed receipt under load | PASS | [registration form](../web/src/public/registration.tsx#L104), [register transaction](../server/store/register.go#L72) | `TestRegistrationBurst`, `TestConcurrentIdempotentReplay`, `TestReleaseLoad`, Chrome lost-response retry/download. |
| 4. Committed append-only disqualification and recovery | PASS | [decision write](../server/store/decisions.go#L24), [append-only trigger](../server/store/migrations/001_init.up.sql#L139), [decision commitment](../server/store/advance.go#L146) | `TestDecisionAppendOnlyAndProofCache`, worked cases 08–09, and the Chrome decision flow. |
| 5. Signed entry and decision roots with drand anchors | PASS | [lifecycle transitions](../server/store/advance.go#L66), [bundle commitments](../core/bundle/verify.go#L112) | `TestLifecycleAPIAndOfflineVerifiers`, `TestCommitmentRejectsAnchorBeforeCutoff`, TS anchor and empty-root tests. |
| 6. Deterministic execution on the locked round | PASS | [Go allocation](../core/allocate/allocate.go#L45), [TS allocation](../web/src/verify/allocate.ts#L178), [round verification and persistence](../server/store/advance.go#L66) | `TestProductionHasNoFallback`, `TestAllocationProperties`, fast-check, 1,000 differential selections and Compose. |
| 7. Applicant proof in browser | PASS | [proof flow](../web/src/public/proof.tsx#L140), [Worker](../web/src/verify/worker.ts), [verdict](../web/src/public/verification.ts#L82) | `TestApplicantBrowser`, TS verdict, conflict, receipt and worker tests. |
| 8. Downloadable bundle and offline CLI | PASS | [public bundle](../server/store/bundle.go#L118), [CLI](../cmd/veriflow-verify/main.go#L34) | `TestLifecycleAPIAndOfflineVerifiers`, full Compose with CLI receipt, CLI mutation cases and `TestReleaseLoad`. |
| 9. Organizer account and selection console | PASS | [console](../web/src/App.tsx), [admin endpoints](../server/admin.go#L48), [route registration](../server/api.go#L45) | `TestAdminAuthorizationAudit`, lifecycle API suite and Chrome sign-in, creation, editor, lock and decision lookup. |

## Protocol and control traceability

| Clause | Rule and implementation | Executed evidence | Final |
| --- | --- | --- | --- |
| 5.1 encoding | [Restricted JSON](../core/canonical/canonical.go#L28), [separate TS parser](../web/src/verify/canonical.ts). Sorted ASCII keys, minimal escaping, no duplicates, safe integers. | 21 independently recomputed cases, `TestVectorReplay`, TS canonical cases and `FuzzCanonical`. | PASS |
| 5.1 entries | [Exact leaf fields, hash, owner prefix](../core/types/types.go#L109), [ordered public validation](../core/bundle/verify.go#L201), [RFC 6962 tree](../core/merkle/merkle.go#L19). | `TestLeafCanonicalAndHash`, `TestOwnerCommitment`, `TestRegistrationBurst`, oracle roots at 1, 2, 3, 7, 8 and 9 and a 200,000-leaf vector. | PASS |
| 5.1 receipts | [Signed leaf binding and owner check](../core/bundle/receipt.go#L16); [local file](../web/src/public/registration.tsx#L210). | `TestReceiptMembershipAndFailureCodes`, Chrome signature/leaf/owner failures and authenticated conflict fixture. | PASS |
| 5.1 decisions | [Append-only sequence and reason](../server/store/decisions.go#L24); [last decision](../core/allocate/allocate.go#L45); separate Merkle root. | `TestDecisionAppendOnlyAndProofCache`, examples 08–10 and mutation of first decision. | PASS |
| 5.1 commitments | [Exact shape, count, phase, BLS anchor and cross-link](../core/bundle/verify.go#L246), [server signing](../server/store/advance.go#L146). | `TestCommitmentRejectsAnchorBeforeCutoff`, `TestLifecycleAPIAndOfflineVerifiers`, TS commitment tests. | PASS |
| 5.1 rules | [Signed canonical settings, schedule and Quicknet](../server/store/manage.go#L79), [rules hash](../core/types/rules.go#L83). | `TestRulesAndResultHashes`, rule vectors, lock/expected-hash tests and oracle. | PASS |
| 5.1 results and bundle | [Result hash](../core/types/types.go#L133), [exact offline schema, linked roots, Quicknet and full recomputation](../core/bundle/verify.go#L85); [domain-prefixed signing](../core/sign/sign.go#L38). | `TestSigningDomains`, `TestVectorReplay`, TS bundle tests, 50,000-entry verification and real CLI exit codes. | PASS |
| 5.2 input | [Track IDs, order, forward overflow, constrained attributes, AND predicate operators, ranking and reason codes](../core/rules/rules.go#L63); [entry schema](../core/rules/attributes.go#L83). | `TestValidateRules`, `TestValidateEntry`, TS JS-integer/key edge cases, invalid-input tests. | PASS |
| 5.2 algorithm 1–2 | [Latest decision by sequence takes priority and failed predicate index is retained](../core/allocate/allocate.go#L45). | Worked cases 08–10 and 16, independent reinstated-ticket and no-eligible fixtures. | PASS |
| 5.2 algorithm 3 | [Primary ordering, byte digest, ticket fallback and tie groups](../core/allocate/allocate.go#L45). | Worked cases 03, 12, 14, 18, audit three-way tie and `TestCompareCandidatesUsesTicketForEqualDigests`. | PASS |
| 5.2 algorithm 4–6 | [Effective seats, accepted/waitlist ranks, forward surplus and sequence order](../core/allocate/allocate.go#L45). | Worked cases 01–07, 11, 13 and 15–17, audit overflow chain and zero-quota fixtures. | PASS |
| 5.2 invariants | [Pure Go engine](../core/allocate/allocate.go#L45) and [independent TS engine](../web/src/verify/allocate.ts#L178). | Seven properties in both languages: input permutation, determinism, one outcome per ticket, track capacity, seat conservation, lower removal and lower addition. `TestAllocationProperties` and [fast-check tests](../web/src/verify/properties.test.ts#L63). | PASS |
| 5.3 phase order | [Pure next state](../core/lifecycle/state.go#L21); [latch, anchor and write gates](../server/store/advance.go#L60). | `TestDue`, lifecycle API race, clock rollback, cutoffs and no post-closure admission, plus Compose. | PASS |
| 5.3 lock and schedule | [Immutable database lock](../server/store/migrations/001_init.up.sql#L158); [validation](../core/rules/rules.go#L63) requires first permitted round at least 60 seconds after review. | `TestQuicknetRoundBoundaries`, invalid schedule subtests, wrong hash, post-lock edit and early cutoff cases. | PASS |
| 5.3 retries and verified round | [Advisory lock, row lock, signed schedule, BLS verification before allocation and atomic artifacts](../server/store/advance.go#L66). | Phase API crash injection at write steps, process restarts at boundaries, simultaneous schedulers and relay 404, future/wrong round and bad-signature checks. | PASS |
| 5.7 public data | [Public DTOs](../server/store/bundle.go#L50), [private insert](../server/store/register.go#L258), [public endpoints](../server/api.go#L36). | All seven successful public endpoint responses plus reached errors, recursive bundle scan, downloaded receipt and captured requests. | PASS |
| 5.7 ownership | [Actor-scoped SQL](../server/store/manage.go#L40), [admin handler](../server/admin.go#L124). | Inventory, foreign vs absent responses, expired/anonymous rejection, and unchanged selection snapshot in `TestAdminAuthorizationAudit`. | PASS |
| 5.7 auth and bounds | [Argon2id, cookie and constant-time CSRF](../server/admin.go#L23), [CSP, limits, decoder](../server/api.go#L36) and [schema gates](../server/store/register.go#L215). | `TestSecurityHTTPPolicy`, credential check, registration fuzz, UI raw-HTML rejection, limit and schema tests. | PASS |
| 5.7 secrets | [Encrypted signing keys](../server/store/keys.go), [constant-time checks](../server/admin.go#L104), and [receipt commitment comparison](../core/bundle/receipt.go#L56). | `TestKeyProtection`, `TestCredentialLoggingAndStorage`, `TestReleaseRestart` log scan and Chrome HTTP capture. | PASS |
| 5.7 simulation | [Production mode gate](../server/lifecycle/scheduler.go#L27), [startup master-key gate](../cmd/veriflow-server/main.go#L40), [shared simulation banner](../web/src/ui/layout.tsx). | `TestSimulationConfiguration`, `TestProductionHasNoFallback`, startup tests and Chrome plus Compose SIMULASI. | PASS |

## Independent recomputation and discrepancy evidence

The Python oracle imports only standard-library modules. It independently
serialized 21 canonical cases, hashed 4 raw leaves and 2 nodes, built 47
roots, checked 50 paths, verified 8 record encodings, and reconstructed 5
domain frames and the owner commitment. It additionally verified 3 known
reference roots. Go runs the full reference tree and proof. TS runs the
same 3 reference roots and all shared vectors. Go and TS both reject
signatures verified under a different record domain.

Sources accessed 2026-12-13. RFC 6962 supplies the tree and path algorithms.
The published fixture supplies expected hash values. RFC 8785 supplies the
minimal string-escaping rules used in the restricted encoding.
[RFC 6962 §2.1](https://www.rfc-editor.org/rfc/rfc6962.html#section-2.1),
[transparency-dev Merkle reference vectors](https://github.com/transparency-dev/merkle/blob/v0.0.2/testonly/constants.go),
[RFC 8785 §3.2.2.2](https://www.rfc-editor.org/rfc/rfc8785.html#section-3.2.2.2).

The oracle reproduced all 18 worked examples and emitted 5 independently
calculated cases using different tickets, quotas, and randomness. Both engines
consume the committed audit fixture and compare outcomes and result hashes.

| New scenario | Oracle check |
| --- | --- |
| Three-way tie | Tickets 16, 17 and 18 have the same primary score. Exactly one receives a seat and all three carry the tie flag. |
| Chained overflow | A sends three of four seats to B, B uses one and sends two to C. C ranks three applicants for its two resulting seats. |
| Zero quota | Both A tickets are waitlisted in order. B allocates its own seats. |
| Disqualify then reinstate | A reversed log still uses the greater decision sequence. The reinstated top-ranked ticket receives the seat. |
| Everyone ineligible | Both fail predicate zero and there is no rank or allocated seat. |

| Mutation of an executed archive | Chrome | CLI |
| --- | --- | --- |
| Remove entry and retain the signed commitment | Entry-list discrepancy. A separately authenticated receipt still passes. | `entries_count`, exit 1. |
| Change one valid public attribute | Entry-list discrepancy. | `entries_root`, exit 1. |
| Change a valid decision action | Decision-log discrepancy. | `decisions_root`, exit 1. |
| Replace the last beacon round number | Round discrepancy. | `round_reference`, exit 1. |

The baseline CLI rejected these four copies. It reported `decision_invalid`
for the removed entry because the associated decision had lost its ticket.
It reported generic commitment errors for a changed entry attribute and
changed decision. The updated CLI authenticates counts before validating
dependent records and reports the affected root when the count still matches.

A signed receipt and an independently authenticated conflicting list or
committed leaf support an omission finding. Removing a leaf from an unsigned
copy without changing its commitment demonstrates a broken download.
The proof UI keeps the original signature result and can export a redacted
summary without the receipt secret.

## Administrator route inventory

These paths are relative to `/api/v1/admin`. Go's GET handlers also answer
HEAD with the same authorization. The inventory test compares this matrix
with registered routes. Authentication uses a session cookie. Mutations use
the custom CSRF header. Account and login use a bootstrap header.

| Method and path | Action | Boundary and evidence |
| --- | --- | --- |
| POST `/accounts` | Create account | Public bootstrap action. Argon2id storage. No selector for an existing owner's records. |
| POST `/login` | Start session | Public bootstrap action with password verification and per-peer limit. |
| GET `/session` | Read session | Resolves only the actor's cookie. Anonymous request denied. |
| DELETE `/session` | End session | Resolves only the actor's cookie and token. A different account's CSRF token fails. Logout leaves the other session active. |
| GET `/selections` | List selections | Queries only the actor's records. |
| POST `/selections` | Create selection | Server supplies the owner from the session. A submitted organizer field is rejected. |
| GET `/selections/{id}` | Read status and metadata | Cross-owner and nonexistent IDs return identical 404 responses. |
| GET `/selections/{id}/rules` | Read draft rules | Same ownership and error boundary. |
| PUT `/selections/{id}/rules` | Save draft rules | Same ownership and error boundary, plus lock and schema checks. |
| POST `/selections/{id}/lock` | Sign and lock | Same ownership and error boundary, plus transaction, hash and status guards. |
| POST `/selections/{id}/decisions` | Append decision | Same ownership and error boundary, plus verification window and reason checks. |
| GET `/selections/{id}/tickets/{ticket}` | Look up ticket and latest decision | Same ownership and error boundary, plus verification window. |

The cross-owner checks compare selection status, counters, key material,
rules versions, decisions and commitments before and after denial.
Session checks verify that foreign logout attempts leave the original session.
See `TestAdminAuditInventory` and `TestAdminAuthorizationAudit`.

## Public payloads and deployment controls

Every registered public selection endpoint has a successful response in the
lifecycle test's privacy scan. The scan also observes error responses reached
during the same cycle. It checks registered receipts, summaries, lists,
proofs, decisions, results and the HTTP bundle recursively for private schema
columns and synthetic private marker values. Public rule attributes have
rule-defined keys, so the scanner checks their values separately from private
column names. Names in private fixture fields, password hashes, ID HMACs,
CSRF and session tokens, and selection private keys are outside public schemas.

`TestCredentialLoggingAndStorage` checks HTTP error logs and stored password
format. The subprocess restart test inspects runtime output for the master
key, database credentials, and private input markers. The browser flow
captures HTTP request URLs, headers and bodies for the receipt secret,
including registration replay and navigation with a local fragment.

| Control | Implementation and audit |
| --- | --- |
| CSP and response headers | Same-origin default and forms, no embedding, object loading or base override. Nosniff, no referrer and JSON no-store. Terminate TLS and apply HSTS at the HTTPS edge. |
| Sessions | Production host-only, Secure, HttpOnly, SameSite=Strict cookie and server-side token digests. |
| CSRF | Bootstrap header for credentials. Separate per-session secret and constant-time verification for authenticated changes. |
| Passwords | Argon2id with 19 MiB, two iterations, parallelism one, random 16-byte salt. Auth work is bounded separately. |
| Request limits | Per-peer rate groups for credentials (8/minute), registrations (30/minute), and artifact downloads (12/minute). Limits are per process. Registration bodies are capped at 16 KiB. Rules and account routes have their own body limits. |
| Schema and rendering | Strict restricted JSON, closed request objects, typed rules and attribute validation, and no raw-HTML React injection. Registration handler fuzzing exercises the HTTP boundary. |
| Startup | Production refuses simulation and an invalid or absent master key before contacting the database. Runtime login has restricted PostgreSQL grants. |

The trusted proxy CIDR list must contain only controlled proxies which append
their immediate peer to the forwarding chain. Keep direct backend access
private. See [the threat model](THREAT_MODEL.md) for residual risks.
