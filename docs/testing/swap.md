# Swap test matrix

Design-level unit matrix for the Swap module. It is the durable team list of scenarios and expected behaviour; executable unit tests are written with the implementation. The design is [swap.md](../domain/swap.md); see [README.md](README.md) for the overall testing approach.

Every row is a unit test against the Swap model and the Saga orchestration, with test doubles for the Ad service and `DeliveryProvider`.

| ID | Scenario | Given | When | Then | Level |
|---|---|---|---|---|---|
| S-H01 | In-person / courier immediate completion | `AgreementReached` with both legs `InPersonOrCourier` | the lock is granted | `SwapCreated` then `SwapCompleted`; `Completed`; no locker legs; no deadline; `adCloseStatus = Pending` and Ad closure requested | Unit |
| S-H02 | Both locker legs happy path | `AgreementReached` with both legs `Locker` | the lock is granted, sessions are created, both legs are paid before the deadline | `AwaitingLockerPayment` with a deadline one hour out; two locker legs; `LockerFeePaid` twice; then `Completed` + `SwapCompleted` + Ad closure | Unit |
| S-H03 | Mixed delivery, one locker leg | `AgreementReached` with one `Locker` and one `InPersonOrCourier` leg | the lock is granted, then the single locker leg is paid | one locker leg only; `SwapCompleted` as soon as that leg is paid | Unit |
| S-H04 | Audit Vault immutability | Swap created from a Proposal over `AdA@v2`, `AdB@v5` and specific Terms | the Swap proceeds through payments and completion or cancellation | the Audit Vault keeps the exact proposal id, both Ad versions, both delivery methods and the price difference | Unit |
| S-H05 | Participant-only reads | a Swap between U1 and U2 | U1 and U2 read it and list; U3 reads it | U1 and U2 see the Swap, the Audit Vault and the locker legs; U3 learns nothing about whether it exists | Unit |
| S-E01 | Repeated `AgreementReached` | a Swap already exists for the agreement | `AgreementReached` is delivered again while the Swap is `Locking` or `AwaitingLockerPayment` | the same Swap id is reused; no second Swap and no second lock | Unit |
| S-E02 | Lock timeout retry | a Swap in `Locking` | the lock call times out twice and is granted on the third attempt | retried with the same Swap id; the Swap proceeds and Negotiation is not told of a refusal | Unit |
| S-E03 | Lock refused, already locked | a Swap in `Locking` | the lock is refused as already locked | Negotiation is told of the refusal; the Swap record is removed; no `SwapCreated` and no `SwapCancelled` | Unit |
| S-E04 | Lock refused, version changed | a Swap in `Locking` | the lock is refused with a version change | both current Ad versions are read; Negotiation is told of the refusal and the versions; the Swap record is removed; no `SwapCreated` | Unit |
| S-E05 | Duplicate `RecordLockerPayment` | `AwaitingLockerPayment` with the requester leg already `Paid` | the requester payment is reported again | idempotent no-op; no second `LockerFeePaid`; the target leg is unaffected | Unit |
| S-E06 | Payment timeout, one unpaid | `AwaitingLockerPayment`; requester `Paid`, target `Pending`; the deadline has passed | the deadline check runs and reconciliation confirms the target is still unpaid | `Cancelled`; `PaymentTimedOut` naming the target; `SwapCancelled`; Ad release and reservation cancellation requested | Unit |
| S-E07 | Payment timeout, both unpaid | `AwaitingLockerPayment`; both legs `Pending`; the deadline has passed | the deadline check runs | `Cancelled`; `PaymentTimedOut` naming both parties; `SwapCancelled`; Ad release and both reservation cancellations requested | Unit |
| S-E08 | Late payment after cancellation | a Swap in `Cancelled` with the target leg `TimedOut` | the target payment is reported | the state stays `Cancelled`; the payment is refunded; `latePaymentRefundStatus = Pending` then `Completed` | Unit |
| S-E09 | Crash recovery of external actions | a Swap in `Completed` with Ad closure unconfirmed, or in `Cancelled` with release or cancellation unconfirmed | the retry runs | each unconfirmed action is retried until it is confirmed | Unit |
| S-E10 | No voluntary cancellation after the lock | a Swap in `AwaitingLockerPayment` | a user attempts to withdraw or cancel before the deadline | no such action exists; only a payment report or the deadline moves the Swap | Unit |
| S-E11 | Payment session retried | `AwaitingLockerPayment` and a locker leg without a reservation | the session request fails, then succeeds on the retry | the leg is reserved and the payment link stored; no duplicate reservation is created | Unit |
| S-E12 | Reconciliation rescues a paid leg | `AwaitingLockerPayment`; a leg still `Pending`; the deadline has passed; the provider reports it as paid | the deadline check runs | the Swap completes instead of cancelling; `LockerFeePaid` and `SwapCompleted` are emitted | Unit |
| S-E13 | Unknown party or missing leg | `AwaitingLockerPayment` | a payment is reported for a party with no locker leg, or for a Swap in `Locking` | rejected without a state change and without an event | Unit |
| S-E14 | Refused lock leaves no trace for a repeat | a Swap was removed after a refused lock | the same agreement is delivered again | a fresh Swap is recorded in `Locking` and the lock is attempted again; no stale state is reused | Unit |
