# Quicknet round fixture

The JSON files are unmodified v1 response bodies fetched on 2026-12-12 from the League of Entropy relay `api.drand.sh`.

- [quicknet-info.json](quicknet-info.json) is the [chain-scoped info response](https://api.drand.sh/52db9ba70e0cc0f6eaf7803dd07447a1f5477735fd3f661792ba94600c84e971/info).
- [quicknet-round-10000000.json](quicknet-round-10000000.json) is the [public response for round 10,000,000](https://api.drand.sh/52db9ba70e0cc0f6eaf7803dd07447a1f5477735fd3f661792ba94600c84e971/public/10000000).

The round was scheduled for 2024-08-04 20:29:24 UTC. The verifiers use an independently pinned chain key. The fixture metadata is checked against that key and does not establish trust.

The Phase 6 PostgreSQL lifecycle test replays two additional public Quicknet
rounds, fetched on 2026-12-13. The registration and decision commitments use
rounds [9,999,979](https://api.drand.sh/52db9ba70e0cc0f6eaf7803dd07447a1f5477735fd3f661792ba94600c84e971/public/9999979)
and [9,999,980](https://api.drand.sh/52db9ba70e0cc0f6eaf7803dd07447a1f5477735fd3f661792ba94600c84e971/public/9999980).
The result uses the existing round 10,000,000 fixture.
