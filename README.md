# Veriflow

Quota selections can be hard to challenge after results are published.
Veriflow gives each applicant a signed receipt and publishes the rules,
committed logs, and result in a bundle. An applicant or auditor can check
whether a ticket was recorded and reproduce the allocation. Public Quicknet
randomness breaks ties after the declared ranking criteria.

## Honest statement

1. Veriflow proves **the integrity of the list and the computation** by showing that the list has remained unchanged since commitment, that issued receipts can be proven, and that results follow the published rules. Veriflow **does not** prove that applicant data is true, that applicants are eligible, or that the organizer did not add fake applicants before registration closed.
2. An organizer who refuses to issue receipts or prevents people from registering cannot be detected by this system.
3. Proof that a commitment was published **before** the random round appeared depends on external timestamp evidence, such as a public link created by the organizer. The system only provides a drand "no earlier than" anchor, with no proof of "no later than."
4. The organizer's server stores the signing keys. If the server is compromised, forged receipts can be created. This is a limitation of the first version.
5. Veriflow makes no claim of being "fraud-proof" or "100 percent secure." The claim is that certain kinds of fraud become detectable.

## How it works

```mermaid
flowchart LR
    A[Lock and publish signed rules] --> B[Register and issue signed receipts]
    B --> C[Freeze entries and publish signed Merkle root]
    C --> D[Record verification decisions]
    D --> E[Freeze decisions and publish linked root]
    E --> F[Verify the locked Quicknet round]
    F --> G[Compute and sign results]
    G --> H[Download the public bundle]
    H --> I[Recompute with browser or Go CLI]
    B --> J[Applicant keeps private receipt]
    J --> I
```

Both closing commitments contain Quicknet anchors. Save the commitments on
a separate publication channel if the order relative to the random round
matters. Browser and CLI verification use the same [v1 specification](spec/SPEC.md)
and independent Go and TypeScript allocation implementations.

## Run locally

Use Go 1.27.5, Node 26.15.0, npm and PostgreSQL 18.7. Provision a migration
login and a separate runtime login with membership in the `veriflow_app`
group. The migration creates the group when its login can create roles.

```sh
npm ci --prefix web
make build
VERIFLOW_DATABASE_URL="$INSTALLER_DSN" ./bin/veriflow-server migrate
VERIFLOW_DATABASE_URL="$RUNTIME_DSN" VERIFLOW_ENV=development ./bin/veriflow-server
```

Set `VERIFLOW_MASTER_KEY` in the runtime environment using a securely
generated 32-byte key encoded in standard base64. Back it up securely. Set
`VERIFLOW_ENV=production` for a TLS-terminated deployment. That mode uses a
Secure cookie and refuses simulation and invalid or missing keys.
`VERIFLOW_HTTP_ADDR` defaults to `:8080`. `GET /healthz` is the liveness probe.

Open the console at `/`, create and lock a selection, then use `/s/{slug}`
for applicant registration, receipt proof, the public list, and results.
Standalone bundle verification is at `/verify`.

Development can use `VERIFLOW_MODE=simulation` with `VERIFLOW_REPLAY`
pointing to a file of signed Quicknet v1 relay objects, one per line.
Historical replays need the disposable database clock used by the test
harness. The console also has an independent browser-only simulation.
The down migrations in `server/store/migrations` are destructive and
reserved for disposable development databases.

## Run with Docker Compose

Copy [the environment template](.env.example) to `.env`. Replace the two
database password placeholders with distinct random values and set the
master key. Restrict the file to its owner with `chmod 600 .env`. Use
`VERIFLOW_ENV=development` for loopback HTTP rehearsals
or `production` behind TLS.

```sh
docker compose up --build --wait app
curl --fail http://127.0.0.1:8080/healthz
```

Compose mounts a PostgreSQL 18 data volume and uses a one-shot migration
service before starting the runtime login. The application image runs as a
non-root user with a read-only root filesystem. PostgreSQL is not published
on the host. `docker compose down` retains the named volume. A volume
reset discards the database and must be reserved for disposable environments.
The PostgreSQL init script runs when the volume is first initialized. Rotate
existing database credentials through PostgreSQL and update the environment
together. [Docker PostgreSQL image](https://hub.docker.com/_/postgres),
[Compose startup conditions](https://docs.docker.com/reference/compose-file/workload-spec/#depends_on)

### TLS proxy

Expose the proxy's HTTPS listener and keep the backend loopback or private
binding. Enable HSTS on the HTTPS host after its TLS setup is verified.
Forward the incoming host and append the actual proxy peer chain. Set
`VERIFLOW_TRUSTED_PROXIES` only to the CIDRs of proxies you control.
The runtime addresses clients by direct peer unless that peer is trusted.
Keep the database and the application port out of public firewall rules.
The production session cookie requires HTTPS.

```nginx
location / {
    proxy_pass http://127.0.0.1:8080;
    proxy_set_header Host $host;
    proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
}
```

This snippet belongs inside the site's configured TLS server block.
[nginx proxy header reference](https://nginx.org/en/docs/http/ngx_http_proxy_module.html#proxy_set_header)

## Audit a selection

Download the executed selection's `bundle.json`. Obtain an independently
authenticated rules hash if organizer provenance matters. Use `/verify`,
or run the Go verifier offline. The CLI optionally checks a private receipt
against the authenticated entry list and compares the bundle's exact rounds
with public Quicknet relays.

```sh
./bin/veriflow-verify bundle.json
./bin/veriflow-verify bundle.json --json --receipt receipt.json --rules-hash "$RULES_HASH"
./bin/veriflow-verify --online bundle.json
```

Keep private receipts local. The browser proof page accepts a local file or
paste. A link can carry escaped JSON or base64url-encoded JSON in the
`#receipt=` fragment. See [CLI usage and exit codes](cmd/veriflow-verify/README.md).

## Release scope and evidence

| Requirement | Status | Local verification |
| --- | --- | --- |
| 1. Canonical protocol and signatures | Verified locally | Go and TS vectors, receipt and bundle verification. |
| 2. Locked rules and editor | Verified locally | PostgreSQL owner and lock tests, browser editor and lock confirmation. |
| 3. Public registration | Verified locally | Concurrent PostgreSQL writes, browser receipt download and idempotent replay. |
| 4. Decision log | Verified locally | Append-only database guards, signed result and browser decision evidence. |
| 5. Root commitments | Verified locally | Signed entry and decision roots, anchored Quicknet and lifecycle restart tests. |
| 6. Deterministic execution | Verified locally | Shared vectors, differential Go/TS cases and a synthetic full lifecycle. |
| 7. Applicant proof | Verified locally | Chrome tests for three independent checks, pending evidence and discrepancies. |
| 8. Offline auditor | Verified locally | Go CLI and TypeScript verify the executed artifact. Online comparison is optional. |
| 9. Organizer console | Verified locally | Twelve audited admin routes and the browser console flow. |

The [independent release audit](docs/AUDIT.md) maps the protocol, each
administrator route, and the tests behind these statuses. The
[progress report](docs/PROGRESS.md) records the test environment and
synthetic measurements. The [pilot checklist](docs/PILOT.md) covers the
first OSIS or campus run and the physical-device checks.

## Limits and threat model

V1 supports up to 50,000 applicants per selection, 20 tracks and 20
attributes. Applicants choose one track. Public data includes the fields
declared as public rule attributes, ticket IDs, decisions and outcomes.
Organizers should keep names and identity details in the designated private
fields. Relay outages can delay publication. The public bundle contains
signed records and BLS proofs, while independent evidence establishes early
publication and organizer provenance. The [threat model](docs/THREAT_MODEL.md)
classifies detectable and residual misconduct.

## Related work

Public documentation reviewed 2026-12-13.

- Public House documents locking and fingerprinting the eligible list,
  deriving a seed from drand and draw data, and ranking by Fisher-Yates.
  Veriflow ranks by declared criteria and uses drand for ties.
  [Public House draw documentation](https://support.public.house/lotteries/how-the-public-house-lottery-draw-works)
- TrueNorth documents how to reproduce draws from supplied input and
  Quicknet data. Veriflow applies public recomputation to signed lists
  and quota allocation.
  [TrueNorth verification guide](https://truenorth.rafflex.io/how-to-verify),
  [TrueNorth drand parameters](https://truenorth.rafflex.io/index.php/drand-info)
- RFC 3797 describes a publicly specified pool, algorithm and future
  randomness for IETF nominations committee selection.
  [RFC 3797](https://www.rfc-editor.org/rfc/rfc3797)
- RFC 6962 defines Merkle hashing and audit paths for Certificate
  Transparency. Veriflow uses its tree construction and membership
  proofs. Periodic tree heads and consistency proofs are in the backlog.
  [RFC 6962, section 2.1](https://www.rfc-editor.org/rfc/rfc6962#section-2.1)

## Testing

```sh
npm ci --prefix web
make check
make cli-release
make audit-oracle
```

Use golangci-lint 2.15.0. The independent oracle uses Python 3's standard
library. Set `VERIFLOW_TEST_DATABASE_URL` to a disposable
PostgreSQL cluster whose installer can create test databases and roles.
The tests create isolated databases and remove them after use. Set
`VERIFLOW_CHROME_BIN` to the Chrome executable for end-to-end tests. Set
`VERIFLOW_RELEASE_RESTART=1` for process restart tests. The synthetic load
case is opt-in with `VERIFLOW_RELEASE_LOAD=1` on `TestReleaseLoad`.
`VERIFLOW_TEST_ONLINE=1` enables its public relay comparison. The
[environment template](.env.example) shows development variables.

Copyright (c) 2026 Vassel Goleyu. Released under the [MIT License](LICENSE).
