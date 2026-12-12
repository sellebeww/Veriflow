# Deterministic allocation

Validate the locked rules and each registration's assigned track and attributes. Use the highest decision sequence per ticket. A final `disqualify` sets the outcome and reason before any eligibility check. A final `reinstate` lets the ticket enter eligibility as usual.

Process tracks in the declared `order`. Evaluate each active ticket's predicates from first to last. Record the zero-based index of the first false predicate. Rank the eligible tickets assigned to this track by the declared integer keys, using the stated direction for each. For equal primary rankings, compare `SHA256(randomness_bytes || ticket_bytes)` as unsigned bytes, then compare raw ticket bytes ascending. Mark all members of a primary tie group, including groups entirely above or below the cutoff.

Add incoming seats to the track's quota. Accept the first candidates up to that capacity, then assign a one-based waitlist position to the rest. Rank remains one-based across the full eligible group. Forward any unused seats in one transfer to the track's declared later destination, if present. A destination can receive from several earlier tracks and forward its own unused seats. Tickets stay in their assigned tracks. Emit one outcome per ticket in entry sequence order.

## Hand-worked cases

Numbers in the headings match the Go subtests under `TestWorkedExamples` and the full records in [allocation-v1.json](../spec/vectors/allocation-v1.json). `Tn` is ticket number `n` encoded as 16 big-endian bytes. Ticket order in the input descriptions is entry sequence order unless the input list is explicitly reversed. Quotas and attributes are scaled integers. The default primary key is `score desc`. Default fixture randomness is 32 zero bytes. All examples are synthetic.

### 01. Single track

A has one seat. T1 scores 60 and T2 scores 90. The supplied array is reversed. Sorting by score accepts T2 at rank 1 and waitlists T1 at rank 2, position 1. The result array is T1, T2 by sequence.

### 02. Independent tracks

A and B each have one seat, with processing order A then B. The track definitions appear B then A. A has T1 (70) and T3 (60), while B has T2 (50). A accepts T1 at rank 1 and waitlists T3 at rank 2, position 1. B accepts T2 at rank 1. The lower-scoring T2 keeps B's seat.

### 03. Random tie at the cutoff

A has one seat and both T1 and T4 score 90. Their tie digests start with `86f77354` and `6dcace03`, respectively. Unsigned byte comparison puts T4 first even though its raw ticket value is larger. T4 is accepted at rank 1 and T1 is waitlisted at rank 2, position 1. Both have `tie_used=true`.

### 04. One overflow destination

A has two seats and accepts its only ticket T1 at rank 1. It forwards one unused seat to B, which has base quota zero. B accepts T2 (70) at rank 1 and waitlists T3 (60) at rank 2, position 1. Two base seats yield two accepted tickets.

### 05. Chain with two destinations

Quotas for A, B, C are 3, 1, 0. A accepts T1 and forwards 2 to B. B now has 3 seats, accepts T2 and forwards 2 to C. C accepts T3 (70) and T4 (60) at ranks 1 and 2. T5 (50) is waitlisted at rank 3, position 1. Each edge has one destination and the chain visits B and C. All four base seats are used.

### 06. Empty track forwards seats

A has two seats and no tickets. B has one base seat and receives both A seats. B sorts T2 (80), T3 (40), T1 (30), then accepts all three at ranks 1, 2, 3. The array remains T1, T2, T3.

### 07. Zero quota

A has zero seats and admits nobody. T2 (20) takes rank 1 and waitlist position 1. T1 (10) takes rank 2 and waitlist position 2.

### 08. Final disqualification

A has one seat. The log has decisions at sequences 1 (`disqualify/dokumen`) and 2 (`disqualify/syarat`) for T1 (99). The supplied log order is 2 then 1. T1 is disqualified with reason `syarat` and has no rank. T2 (70) is accepted at rank 1.

### 09. Reinstatement

A has one seat. T1 (99) is disqualified at sequence 1 and reinstated at sequence 2, with the records supplied in reverse order. T1 is active and is accepted at rank 1. T2 (70) is waitlisted at rank 2, position 1.

### 10. First failed predicate

A has two seats. Predicates are `score >= 70`, then `ready == true`. T1 (80, false) fails index 1. T2 (10, false) fails index 0 even though both predicates are false. T3 (75, true) is accepted at rank 1. T1 and T2 have no rank, and one seat is unused.

### 11. Rank and waitlist positions

A has two seats. The sorted tickets are T4 (95), T2 (80), T3 (60), T1 (40). T4 and T2 are accepted at ranks 1 and 2. T3 and T1 have ranks 3 and 4 and waitlist positions 1 and 2, respectively.

### 12. Mixed descending and ascending keys

A has two seats. The rank keys are `score desc`, then `bonus asc`. T1 is (90, 7), T2 (90, 3), T3 (80, 0). T2 outranks T1 on bonus, and both outrank T3 on score. T2 and T1 are accepted at ranks 1 and 2. T3 is waitlisted at rank 3, position 1. No ticket needs the random tie key.

### 13. Terminal surplus

A has five seats, no overflow destination, and two tickets. T2 (20) and T1 (10) take ranks 1 and 2 and are accepted. Three seats remain unused, giving a total of five.

### 14. All candidates tied with empty ranking

A has two seats and an empty rank-key list. The raw scores 10, 50, 90 do not participate. Randomness is 32 bytes of `ff`. The digests of T1, T2 and T3 start with `3a7de0cd`, `d551ffae`, and `4398a52b`. T1 and T3 are accepted at ranks 1 and 2. T2 is waitlisted at rank 3, position 1. All three have `tie_used=true`.

### 15. Two sources forward to one destination

A has two seats and uses one for T1, giving one to C. B has one seat and no tickets, so it gives one to C. C combines both with its base seat, giving capacity three. It ranks T4 (80), T2 (60), T3 (50), T5 (30) in that order. T4, T2 and T3 are accepted. T5 is waitlisted at rank 4, position 1. Four seats were accepted across all tracks.

### 16. Membership and upper bound

A has two seats. Predicates are `zone in [utara, selatan]`, `score <= 90`, and `ready == true`. All four tickets are ready. T1 (99, utara) fails index 1 and T2 (90, timur) fails index 0. T3 (80, selatan) and T4 (70, utara) are accepted at ranks 1 and 2.

### 17. No applicants

A and B have quotas 2 and 3 and no tickets. A forwards 2 seats to B. B has no destination, so all five seats remain unused. The outcome array is empty.

### 18. Tied group entirely above the cutoff

A has two seats. T1 and T4 score 95 and share the tie digests from example 03. T4 is accepted at rank 1 and T1 at rank 2. Both have `tie_used=true`. T3 (50) is waitlisted at rank 3, position 1, with `tie_used=false`.
