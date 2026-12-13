# Veriflow

Veriflow is a publicly auditable quota allocation engine. The repository contains the core protocol and allocation engines, the browser verifier, and the PostgreSQL store.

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

The store uses a separate migration owner and runtime role. The migration owner
can call `store.MigrateUp` or apply the tagged SQL directly. Provision the
`veriflow_app` group role separately when the installer cannot create roles.
Grant that group to the application's login without granting schema ownership.
`store.NewFromEnvironment` reads `VERIFLOW_MASTER_KEY` as standard base64 for
exactly 32 random bytes. Keep it outside the repository.

```sh
psql -X -1 -v ON_ERROR_STOP=1 -f server/store/migrations/001_init.up.sql
```

The down migration is **development only** and deletes the Veriflow schema
and its data. Run it only in a disposable database. It retains the shared
cluster role. `store.MigrateDownDevelopment` applies the same SQL.

```sh
psql -X -1 -v ON_ERROR_STOP=1 -f server/store/migrations/001_init.down.sql
```

Run `npm --prefix web run verify:bundle` to measure the separately built
verifier Worker.

See [the phase report](docs/PROGRESS.md), [technical evidence](docs/SPIKE.md)
and [decisions](docs/DECISIONS.md).
