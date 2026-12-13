# Threat model

## Assets and assumptions

The protected assets are signed rules, the ordered public entry and decision
logs, their commitments, computed outcomes, applicant identity, receipt
secrets, signing keys, and organizer credentials. A verifier needs an
independently authenticated rules hash to establish organizer provenance.
Quicknet uses a separately pinned chain and BLS public key. PostgreSQL's
runtime role is distinct from its schema owner. The signed outputs bind
the rules and records. The authorized process, master key, database clock,
trusted proxy, and independent publication channel have distinct roles.

| Misconduct or failure | Status | Evidence or residual risk |
| --- | --- | --- |
| Alter a signed rule, entry, decision, commitment, result or BLS record | **Detected** | Canonical encoding, signatures, counts, roots, links, the scheduled round, and complete recomputation are checked. |
| Remove a ticket whose holder has a valid signed receipt | **Detected with evidence** | Compare its signed sequence and leaf to an authenticated complete list or to a conflicting committed leaf at that index. A failed lookup or a corrupt download alone is inconclusive. |
| Refuse to issue a receipt, block an applicant before registration, or decline to publish | **Not detected as fraud** | The verifier can show missing evidence. It cannot establish the event or the organizer's intent. |
| Add fictional applicants before cutoff, enter false data, or apply eligibility dishonestly | **Not detected** | The verifier binds what was recorded and checks computation. It has no independent identity or eligibility evidence. |
| Alter a decision or its order after commitment | **Detected** | The decision root and exact sequence are recomputed. The factual justification for a logged decision remains external. |
| Present a later or different drand round as the execution round, or replay an old closing anchor | **Detected** | The signed rules pin execution. Both verifiers check BLS and require anchors compatible with the applicable cutoffs and their order. |
| Publish a commitment only after learning the result round | **Partly mitigated** | The anchor gives a lower bound. An independent timestamp or witness is needed to establish publication before the result round. |
| Show different signed histories to disconnected audiences | **Partly mitigated** | Comparing independently retained artifacts can expose conflict. One self-contained bundle cannot show competing history. |
| Impersonate an organizer via a self-contained bundle or compromised origin | **Partly mitigated** | Pin a separately authenticated rules hash. A self-contained key establishes internal consistency. |
| Steal the server, database owner, or master key | **Partly mitigated** | Encryption at rest and role separation limit ordinary database access. An attacker with decrypted signing keys can forge receipts and commitments. Previously authenticated artifacts retain independent evidentiary value. |
| Leak private identity through public APIs or browser receipt requests | **Partly mitigated** | Public DTOs are projected and audited. Receipt secrets stay local. Organizers must avoid asking for personal information in rule-defined public attributes. |
| Guess passwords, forge cross-owner requests or misuse cookies | **Partly mitigated** | Argon2id, bounded hashing, Secure/HttpOnly/SameSite cookies, per-session CSRF, and owner predicates. Credential theft, XSS in a compromised deployment, and distributed attacks remain possible. |
| Crash the app, race two schedulers, disconnect the DB or roll back time | **Partly mitigated** | Row and advisory locks, atomic commits, durable cutoffs and idempotency. Clock faults before a cutoff is observed, hardware loss, and service outages remain operational risks. |
| Exhaust signup, login or download resources | **Partly mitigated** | Per-process quotas, timeouts and payload bounds. Use a trusted TLS edge and capacity appropriate for the pilot. A relay outage can delay verification and publication. |

Under a failure, retain the bundle, independent publication evidence and the
privacy-safe discrepancy report. Keep the secret and full receipt local to
the holder. See the [honest statement](../README.md#honest-statement).

## Highest residual risks for the pilot

1. The organizer controls enrollment and the accuracy of recorded facts.
   A valid computation can include fictional applicants or reflect wrong
   eligibility decisions. Applicants blocked before receipt issuance cannot
   establish that event using Veriflow.
2. Disconnected audiences can receive different signed histories, and
   publication can occur after the locked result round. Preserve the same
   rules hash and both signed commitments through independent public records
   with reliable timestamps.
3. An attacker with the running server and signing keys can issue false
   receipts and commitments. Segregate and back up the master key. Keep prior
   independently authenticated copies of public artifacts.
