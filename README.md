# Veriflow

Veriflow is a publicly auditable quota allocation engine. The repository contains the core protocol and allocation engines, the browser verifier, and the PostgreSQL-backed selection API.

Copyright (c) 2026 Vassel Goleyu. Licensed under [MIT](LICENSE).

## Honest statement

1. Veriflow proves **the integrity of the list and the computation** by showing that the list has remained unchanged since commitment, that issued receipts can be proven, and that results follow the published rules. Veriflow **does not** prove that applicant data is true, that applicants are eligible, or that the organizer did not add fake applicants before registration closed.
2. An organizer who refuses to issue receipts or prevents people from registering cannot be detected by this system.
3. Proof that a commitment was published **before** the random round appeared depends on external timestamp evidence, such as a public link created by the organizer. The system only provides a drand "no earlier than" anchor, with no proof of "no later than."
4. The organizer's server stores the signing keys. If the server is compromised, forged receipts can be created. This is a limitation of the first version.
5. Veriflow makes no claim of being "fraud-proof" or "100 percent secure." The claim is that certain kinds of fraud become detectable.

## Development

Use Go 1.27.5, Node 26.15.0, npm and golangci-lint 2.15.0.

```sh
npm ci --prefix web
make check
```

For PostgreSQL integration tests, set `VERIFLOW_TEST_DATABASE_URL` as shown in
[.env.example](.env.example). The tests connect as the installer, create random
disposable databases, run store operations as `veriflow_app`, then drop the test
databases. Use a disposable PostgreSQL instance with an installer account that
can create databases and provision or assume the test role. Run
`make test-postgres` to require the integration suite.

## Running the API

Run `make build`, then install or upgrade the schema using the migration
owner's database URL.

```sh
VERIFLOW_DATABASE_URL="$INSTALLER_DSN" ./bin/veriflow-server migrate
```

Provision the `veriflow_app` group role separately if the installer cannot
create roles. Grant the group to the application's login without granting
schema ownership. Start the server with the restricted login, the standard
base64 encoding of a 32-byte `VERIFLOW_MASTER_KEY`, and `VERIFLOW_ENV=production`.
Terminate TLS before forwarding traffic to port 8080. Set
`VERIFLOW_TRUSTED_PROXIES` to the CIDRs of controlled reverse proxies, separated
by commas. Each proxy must append its actual peer to `X-Forwarded-For`.
Requests from other peers are rate-limited by their socket address.

Set `VERIFLOW_ENV=development` for a local HTTP session. Simulation requires
that environment plus `VERIFLOW_MODE=simulation` and a `VERIFLOW_REPLAY` file
containing one signed Quicknet v1 relay object per line. The replay still
verifies BLS and uses the locked schedule. PostgreSQL provides time during
normal operation. Integration tests replace its clock in disposable test
databases to run historical rounds.

### JSON API

- `GET /healthz` reports server liveness.
- `GET /api/v1/s/{slug}` returns the selection, signed rules and available
  commitments. `/entries` and `/decisions` support exclusive `after` and
  `limit` parameters. `/entries/{ticket}/proof` returns the inclusion proof
  and signed entry commitment. `/result` and `/bundle` unlock at execution.
- `POST /api/v1/s/{slug}/register` accepts `track`, `attrs`, `owner`,
  `full_name`, `contact` and `unique_id`. Its response contains the leaf
  and signed receipt. An optional `Idempotency-Key` replays the original
  receipt for the same request.
- Under `/api/v1/admin`, POST to `/accounts` and `/login` with `email` and
  `password` and the custom header `X-Veriflow-CSRF: bootstrap`. Login returns
  a CSRF token for authenticated mutations. GET or DELETE `/session` to
  inspect or end the session.
- Under `/api/v1/admin/selections`, GET lists owned selections and POST
  creates a draft from `slug`, `name` and `time_zone`. GET `/{id}` reads selection status,
  GET or PUT `/{id}/rules` reads or saves the rules payload,
  POST `/{id}/lock` locks the draft matching the supplied `rules_hash`, and POST `/{id}/decisions` appends a decision
  from `ticket`, `decision` and `reason`. GET `/{id}/tickets/{ticket}` looks up a public entry and its latest decision during verification.
- API errors use `{"error":{"code":"..."}}` with a validation path when
  applicable. Pending artifacts return `409 not_ready`.

Open a published selection at `/s/{slug}` for registration, the public
list, results and private receipt verification. The browser creates and keeps
the receipt secret locally. A receipt link can put escaped JSON or base64url
JSON in the `#receipt=` fragment on `/s/{slug}/proof`. The auditor page at
`/verify` reads a local `bundle.json` and accepts an optional externally
obtained rules hash.

To run the Chrome applicant integration, set `VERIFLOW_CHROME_BIN` to the
Chrome executable and configure the disposable PostgreSQL test database as
above. The test builds the site, runs the real HTTP API, advances the
selection via a replay of signed Quicknet rounds, and checks the browser
flow and its outgoing requests.

```sh
go test -v -count=1 ./server -run '^TestApplicantBrowser$'
```

Verify a downloaded executed artifact offline with
`./bin/veriflow-verify bundle.json`. An unpinned bundle proves internal
consistency under the advertised key.

The down migration is **development only** and deletes the Veriflow schema
and its data. Run it only in a disposable database. It retains the shared
cluster role. `store.MigrateDownDevelopment` applies the same SQL.

```sh
psql -X -1 -v ON_ERROR_STOP=1 \
  -f server/store/migrations/003_console.down.sql \
  -f server/store/migrations/002_lifecycle.down.sql \
  -f server/store/migrations/001_init.down.sql
```

Run `npm --prefix web run verify:bundle` to measure the separately built
verifier Worker.

See [the phase report](docs/PROGRESS.md), [technical evidence](docs/SPIKE.md)
and [decisions](docs/DECISIONS.md).
