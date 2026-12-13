# Pilot for an OSIS election or campus selection

Use the pilot for a quota-based process with published eligibility and rank
rules. For OSIS, agree on the qualifying roles, eligible applicants and seat
count before opening. For campus selection, agree on tracks, quotas, ranking
and how document review decisions will be recorded. Choose a small first run
with an identified organizer and an independent auditor.

## Before opening

- [ ] Assign an organizer, a separate auditor, a publication owner and a
  named master-key custodian. Record who can retrieve the backup. Keep the
  encrypted backup separately from PostgreSQL and verify the restore path.
  The auditor uses the public key or rules hash and never needs the master key.
- [ ] Agree on what data is public. Keep names, contacts and identity numbers
  in private fields. Review every public attribute and decision reason before
  locking. Publish the rules hash through an independently authenticated channel.
- [ ] Rehearse with fabricated applicants first. Use the console's SIMULASI
  for allocation and run the complete historical Quicknet replay test from the
  [development instructions](../README.md#testing). Rehearse both independent
  verifiers, a pre-result receipt check and a deliberate mismatch.
- [ ] Configure TLS, confirm reliable PostgreSQL time, and verify that
  production rejects simulation. Schedule staff to monitor cutoff and the
  selected round. The decision commitment and result round can be close
  together, so have the publication channel ready before closing.
- [ ] Tell applicants to download and securely keep the private receipt.
  Explain that the service cannot reconstruct its secret.
- [ ] On an iPhone and an Android phone, use the supported browser to save and
  reopen the JSON receipt. Check the three proof steps with VoiceOver or
  TalkBack, and repeat the flow using touch. Use only fabricated applicants for
  this rehearsal.

## Closing and publishing

- [ ] At registration close, retain and publish the signed entry commitment
  promptly on an independent timestamped public channel. Record its URL.
- [ ] Record disqualifications and reinstatements with reason codes while
  verification is open. Publish the signed decision commitment, linked to the
  entry root, before the locked result round where possible. Capture the
  timestamp evidence and record any missed deadline honestly.
- [ ] Download the completed bundle. Verify it offline with the pinned rules
  hash and independently in `/verify`. Archive the bundle hash, public links,
  CLI output and observed round. Keep public artifacts apart from private data.

## Missing-name rehearsal

Use a synthetic receipt. First remove an entry from a copy of the bundle
without changing the signed commitment. The browser should report a damaged
list and the CLI should exit 1 with `entries_count`. Then run the automated authenticated-conflict fixture
`signed list with the receipt omitted` in the frontend tests. It demonstrates
what a real discrepancy looks like when the signed receipt and authenticated
list disagree. A real applicant can open **Ini bukti saya bila nama saya
hilang** and share only the redacted summary with the verifier or auditor.
Compare the signed sequence to the authenticated list. Distinguish an
unavailable proof from an established discrepancy.

Record the number of participants, receipt downloads, unresolved cases,
server errors, publication times, independent verification results and whether
participants understood the honest statement. Stop and review unexplained
signature or count failures before relying on the selection result.
