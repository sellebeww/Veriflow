# Blockers and execution limits

## Environment constraints resolved in Phase 1

- **TERVERIFIKASI** via the approved execution context. The default sandbox returned `curl: (6) Could not resolve host: api.drand.sh` and likewise blocked the Go module mirror. The approved context reached the public relay and downloaded the official fixtures and dependencies. Offline fixture verification does not require relay connectivity.
- **TERVERIFIKASI** after locating the existing Homebrew libpq client outside `PATH` and starting Docker Desktop. The default sandbox rejected access to the Docker socket and loopback PostgreSQL. The approved context reached the local daemon, ran the PostgreSQL server and migration, and built and ran the scaffold image. No system-wide PostgreSQL installation was needed.

## Remaining verification limits

- **DITULIS-BELUM-DIJALANKAN** on GitHub Actions. This phase parsed the workflow YAML and verified equivalent commands locally. No hosted run or push occurred.
- The verifier Worker and proof page are **TERVERIFIKASI** locally in headless Chrome 159, including the browser download and reopen flow.

## Phase 10 owner verification

- **DITULIS-BELUM-DIJALANKAN** on physical devices. Test iOS Safari with
  VoiceOver and Android Chrome with TalkBack. Save and reopen a receipt, read
  all three proof statuses, and activate the controls by touch. The local
  test exercised Chrome with a 360 px emulated viewport and desktop keyboard.
- **DITULIS-BELUM-DIJALANKAN** for independent publication in a live pilot.
  Local Compose replay and live relay comparison ran successfully. A real
  organizer and witness must retain rules and commitments through an
  independent channel and check publication times against the future round.
  See the [pilot checklist](PILOT.md).
