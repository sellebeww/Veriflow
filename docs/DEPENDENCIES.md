# Dependencies

## Go

| Name | Version | License | Use and standard-library alternative |
| --- | --- | --- | --- |
| `github.com/drand/drand/v2` | 2.1.9 | MIT OR Apache-2.0 | Official `crypto` and `common` packages verify the Quicknet beacon and expose the reference time helpers. The Go standard library lacks BLS12-381 signatures. |
| `github.com/jackc/pgx/v5` | 5.13.0 | MIT | PostgreSQL connectivity, connection pooling, transactions, and migration execution in the store. `database/sql` provides an interface and still requires a PostgreSQL driver. |
| `filippo.io/edwards25519` | 1.2.0 | BSD-3-Clause | Checks canonical point bytes and prime-order subgroup membership for public keys. The standard-library `crypto/ed25519` verifies signatures and does not expose these key checks. [Upstream package and license](https://pkg.go.dev/filippo.io/edwards25519@v1.2.0) |
| `golang.org/x/crypto` | 0.60.0 | BSD-3-Clause | Argon2id password hashing. The standard library has no Argon2id implementation. |
| `golang.org/x/sync` | 0.25.0 | BSD-3-Clause | Bounds concurrent lifecycle jobs with `errgroup`. The standard library supplies goroutines and synchronization primitives. |

Go's standard library supplies Ed25519 signing and the verification equation, SHA-256, AES-GCM, HMAC, the system CSPRNG, and `testing/quick`.

## Web

| Name | Version | License | Use and platform alternative |
| --- | --- | --- | --- |
| `react`, `react-dom` | each 19.3.1 | MIT | Project's UI framework, DOM render, and scaffold smoke test. Native DOM alone would diverge from the chosen stack. |
| `vite` | 8.4.2 | MIT | Vite dev/build pipeline and reproducible bundle measurement. Native ES modules alone do not bundle npm dependencies and TSX. |
| `@vitejs/plugin-react` | 6.3.1 | MIT | Vite's React integration for fast refresh during development. A browser has no native TSX/Fast Refresh integration. |
| `typescript` | 7.0.2 | Apache-2.0 | Static type checks for source and tests. Native Node TS stripping does not check types. |
| `@types/react`, `@types/react-dom` | 19.3.3, 19.3.0 | MIT | Type declarations for the corresponding runtime libraries. The compiler does not ship their declarations. |
| `@types/node` | 26.6.12 | MIT | Node platform typings for the Vite/Vitest configuration and tooling declarations. The standard TS libraries describe the language and DOM. |
| `eslint` | 10.17.0 | MIT | Lint rules and AST rule runner for the UI scanner. `tsc` type checks and lacks a project lint rule engine. |
| `@babel/core`, `@babel/eslint-parser` | 8.1.7 each | MIT | Parse TS/TSX for ESLint with TypeScript 7. ESLint's native Espree parser handles JS and JSX, without TS syntax. Babel core is the parser peer. |
| `prettier` | 3.10.2 | MIT | Consistent formatting for frontend source/configuration. Node provides no corresponding formatter. |
| `vitest` | 5.1.2 | MIT | Vite-aware TS/TSX tests with a browser-like environment. `node:test` would require separate transforms and DOM setup. |
| `happy-dom` | 21.0.4 | MIT | DOM environment for Vitest and static HTML UI scanner. Node has no document or HTML parser. |
| `fast-check` | 4.11.0 | MIT | Generated and shrinkable round-boundary cases in the browser spike. `Math.random` alone provides neither a seeded replay contract nor shrinking. |
| `@noble/curves`, `@noble/hashes` | 2.5.0 each | MIT | Short-signature BLS, Ed25519 point checks and fallback, and portable SHA-256/hex for the browser verifier. Web Crypto supplies Ed25519 on supported browsers. Noble handles strict point checks, fallback, and synchronous hashing of large Merkle and tie batches without scheduling a promise per digest. |

The lockfiles record resolved transitive dependencies. Noble is a runtime dependency of the separately built verifier Worker. The application scaffold does not load that Worker until the proof flow is integrated. The official HTTP transports evaluated in [DECISIONS.md](DECISIONS.md) are absent from the project's direct dependencies.

## CI tooling

| Name | Version | License | Use |
| --- | --- | --- | --- |
| golangci-lint | 2.15.0 | GPL-3.0-only | Runs configured formatters and linters together. `gofmt` and `go vet` alone do not run the configured Staticcheck and other linters. The tool is external to application builds. |
| actions/checkout, actions/setup-go, actions/setup-node | v6 each | MIT | Retrieve the repository and set up pinned runtimes on the hosted runner. Native shell would need to reproduce checkout, architecture selection and dependency caching. |
