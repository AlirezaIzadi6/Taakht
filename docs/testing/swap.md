# Swap test matrix

Design-level unit matrix for the Swap module. It is the durable team list of scenarios and expected behaviour; executable unit tests are written with the implementation. The design is [swap.md](../domain/swap.md); see [README.md](README.md) for the overall testing approach.

Every row is a unit test against the Swap model / Saga orchestrator with test doubles for `AdService` and `DeliveryProvider`.

| ID | Scenario | Given | When | Then | Level |
|---|---|---|---|---|---|
| S-H01 | In-person / courier immediate completion | `AgreementReached` with both legs `InPersonOrCourier` | `ClaimLock` succeeds | `SwapCreated` then `SwapCompleted`; `Completed` state; no `LockerLeg`s; `paymentDeadline` unset; `adCloseStatus = Pending` -> `Ad.CloseAd` called | Unit |
| S-H02 | Both-locker legs happy path | `AgreementReached` with both legs `Locker` | `ClaimLock` succeeds, sessions created, both legs paid before deadline | `AwaitingLockerPayment` (`paymentDeadline = +1h`), two `LockerLeg`s, `LockerFeePaid` x2, then `Completed` + `SwapCompleted` + `Ad.CloseAd` | Unit |
| S-H03 | Mixed delivery (one locker, one in-person) | `AgreementReached` with one `Locker` leg and one `InPersonOrCourier` leg | `ClaimLock` succeeds, then the single locker leg is paid | Only 1 `LockerLeg` created; `Completed` + `SwapCompleted` as soon as that 1 leg is paid | Unit |
| S-H04 | Audit Vault immutability | Swap created from Proposal `(AdA@v2, AdB@v5, Terms)` | Swap progresses through payments/completion/cancellation | `AuditVault` preserves exact `proposalId`, `AdRef` versions, delivery methods, and `priceDifference` | Unit |
| S-H05 | Participant-only reads | Swap exists between U1 and U2 | U1/U2 call `GetSwap` / `ListSwaps`; U3 calls `GetSwap` | U1/U2 see Swap + `AuditVault` + `LockerLeg`s; U3 receives `NOT_FOUND` | Unit |
| S-E01 | Idempotent `AgreementReached` | Swap already in `Locking` or `AwaitingLockerPayment` for `(negotiationId, proposalId)` | Duplicate `AgreementReached` arrives | Same `swapId` reused; no duplicate `Swap` row or `SwapCreated` | Unit |
| S-E02 | `ClaimLock` timeout retry | `Swap` in `Locking` | `ClaimLock` times out twice, then succeeds on 3rd attempt | Retried with same `swapId` and exponential backoff; succeeds without rejecting Negotiation | Unit |
| S-E03 | `ClaimLock` `AlreadyLocked` | `Swap` in `Locking` | `ClaimLock` returns `AlreadyLocked` | `LockRefused`; Negotiation notified (`AlreadyLocked`); no `SwapCreated` or `SwapCancelled` emitted | Unit |
| S-E04 | `ClaimLock` `VersionChanged` | `Swap` in `Locking` | `ClaimLock` returns `VersionChanged` | `Ad.GetAd` called for both Ads; `LockRefused`; Negotiation notified (`VersionChanged` + current versions); no `SwapCreated` | Unit |
| S-E05 | Duplicate `RecordLockerPayment` | `AwaitingLockerPayment`, Requester leg already `Paid` | `RecordLockerPayment(Requester)` arrives again | Idempotent no-op (`already_recorded = true`); no duplicate `LockerFeePaid`; Target leg unaffected | Unit |
| S-E06 | Payment timeout (one unpaid) | `AwaitingLockerPayment`, Requester `Paid`, Target `Pending`, `now >= paymentDeadline` | `TimeOutPayment` runs | `Cancelled`; `PaymentTimedOut(unpaidParties=[Target])`; `SwapCancelled`; `Ad.ReleaseLock` and `DeliveryProvider.CancelReservation` called | Unit |
| S-E07 | Payment timeout (both unpaid) | `AwaitingLockerPayment`, both legs `Pending`, `now >= paymentDeadline` | `TimeOutPayment` runs | `Cancelled`; `PaymentTimedOut(unpaidParties=[Requester, Target])`; `SwapCancelled`; `ReleaseLock` and `CancelReservation` x2 called | Unit |
| S-E08 | Late payment after cancellation | `Swap` in `Cancelled`, Target leg `TimedOut` | `RecordLockerPayment(Target)` arrives | State stays `Cancelled`; `DeliveryProvider.RefundPayment` called (`late_payment_refund_triggered = true`) | Unit |
| S-E09 | Crash recovery for Saga side effects | `Swap` in `Completed` (`adCloseStatus = Pending`) or `Cancelled` (`adReleaseStatus = Pending`, `lockerCancelStatus = Pending`) | Saga recovery sweeper runs | Idempotent `CloseAd` / `ReleaseLock` / `CancelReservation` retried until marked `Completed` | Unit |
| S-E10 | No voluntary cancellation after lock | `Swap` in `AwaitingLockerPayment` | Attempt to withdraw or cancel before `paymentDeadline` | No RPC exists; only `RecordLockerPayment` or `TimeOutPayment` transitions state | Unit |
