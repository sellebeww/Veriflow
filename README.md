# Veriflow

Veriflow is a publicly auditable quota allocation engine. The repository currently contains the Phase 1 scaffold and technical spikes.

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

For the isolated PostgreSQL spike, use a disposable test database and set
`VERIFLOW_TEST_DATABASE_URL` as shown in [.env.example](.env.example). Run
`make test-postgres` to require a real connection. Run `make spike-bundle` to
measure the browser verifier separately from the application.

See [the phase report](docs/PROGRESS.md), [technical evidence](docs/SPIKE.md)
and [decisions](docs/DECISIONS.md).
