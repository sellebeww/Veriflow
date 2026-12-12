# Blockers and execution limits

## Environment constraints resolved in Phase 1

- **TERVERIFIKASI** via the approved execution context. The default sandbox returned `curl: (6) Could not resolve host: api.drand.sh` and likewise blocked the Go module mirror. The approved context reached the public relay and downloaded the official fixtures and dependencies. Offline fixture verification does not require relay connectivity.
- **TERVERIFIKASI** after locating the existing Homebrew libpq client outside `PATH` and starting Docker Desktop. The default sandbox rejected access to the Docker socket and loopback PostgreSQL. The approved context reached the local daemon, ran the PostgreSQL server and migration, and built and ran the scaffold image. No system-wide PostgreSQL installation was needed.

## Remaining verification limits

- **DITULIS-BELUM-DIJALANKAN** on GitHub Actions. This phase parsed the workflow YAML and verified equivalent commands locally. No hosted run or push occurred.
- The Phase 1 browser result is **TERVERIFIKASI** in Happy DOM. Loading the verifier in a real browser Web Worker is a later integration check.
