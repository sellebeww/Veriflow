# Release audit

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
