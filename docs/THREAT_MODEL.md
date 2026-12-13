# Threat model

## Assets and trust boundaries

| Asset | Boundary |
| --- | --- |
| Locked rules, selection key and published round | Hold an independently authenticated rules hash or public key to confirm who issued a bundle. Quicknet BLS verification pins the network key separately. |
| Entry and decision lists, signed commitments and results | The runtime role can append to the public logs. Triggers reject mutation of committed rows. A complete bundle carries the ordered rows, signed counts and roots, the referenced BLS records and the result. |
| Applicant identity and receipt secret | The store keeps names, contacts and the unique-ID HMAC in a separate table. The receipt secret originates in the browser. Public requests carry only its owner commitment. Declared rule attributes are public data. |
| Passwords, sessions and selection signing keys | Argon2id protects password hashes. PostgreSQL stores session and CSRF digests. TLS protects the session in transit and the production cookie is Secure, HttpOnly and SameSite=Strict. The store encrypts each selection seed with AES-GCM under the deployment's master key. |

## Threats and evidence

| Actor or failure | Evidence and limits |
| --- | --- |
| A relay returns a corrupt signature, a different round or no round | The server checks the chain, round, canonical BLS signature and signature digest. Network failure leaves the transition pending. Execution uses the round locked in the rules. |
| A downloader changes an entry, decision, commitment or result | A verifier recomputes both root hashes and the allocation, then checks the signatures and cross-links. A valid receipt and authenticated complete list can establish a conflicting leaf or omission. An unsuccessful proof lookup alone provides insufficient evidence. |
| An organizer refuses enrollment, enters false applicants before closing, or issues eligibility decisions based on false evidence | The protocol can verify the signed record and calculation. It has no independent evidence about denied submissions, identity data, eligibility, or the factual basis of a logged decision. |
| A process crashes, two schedulers run, or the database clock is corrected | Both append paths and phase writers serialize on the selection row. Each signed artifact and phase update share a transaction. A durable cutoff latch protects a window already observed as closed. Writes also use the database clock, so a clock error before a cutoff is observed remains an operational risk. |
| An organizer delays publishing a commitment, or a relay delays access | The Quicknet anchor supplies a lower time bound. The bundle cannot establish prompt publication, the latest globally available round, or publication before the result round. Establishing that requires independent timestamp evidence. |
| An attacker controls the server, master key, database administrator or signed deployment | The attacker can defeat service-side controls or forge signatures with a compromised signing key. An auditor holding prior authenticated data can detect some inconsistencies. A single self-contained bundle has no external history. |
| An unauthenticated caller or different organizer tries to access private state | Admin selection queries are owner scoped. Mutations require the session and custom CSRF token. Public payloads contain protocol fields. Rate limits constrain requests per peer IP within one process. Flooding, distributed callers and denial of service remain possible. |

The [honest statement](../README.md#honest-statement) defines the claims made to applicants and auditors.
