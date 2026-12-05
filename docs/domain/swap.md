# Swap design

## 1. Purpose and boundaries

Swap is the second module inside the **Deal** Modular Monolith ([ADR 0016](../adr/0016-structure-deal-as-modular-monolith.md)). It owns the definite, physical, and logistical phase of a Deal: orchestrating the exclusive Ad lock upon `AgreementReached`, freezing the agreed snapshot in the **Audit Vault**, running the physical-handover **Saga** ([ADR 0018](../adr/0018-run-the-swap-lifecycle-as-a-saga.md)), relaying locker-fee payments through `DeliveryProvider`, enforcing the one-hour payment deadline, and driving completion or compensating cancellation.

Swap does **not** own:

- **Negotiation, proposals, approvals, or request rights:** owned by Negotiation. Swap consumes `AgreementReached` (or is handed the frozen agreement inside Deal) and reports the lock outcome back to Negotiation.
- **Ad content, versions, or the lock table:** owned by Ad. Swap calls `ClaimLock`, `ReleaseLock`, `CloseAd`, and `GetAd` (on `VersionChanged`) over gRPC.
- **Money movement for `price_difference`:** Taakht holds no wallet or escrow; the agreed price difference is only recorded in the Audit Vault and settled directly between the parties outside the system.
- **Locker partner state:** owned by the external locker partner behind the `DeliveryProvider` Anti-Corruption Layer (ACL) and mocked in Phase 1.
- **Trust scores, penalties, or post-deal reviews:** owned by Reputation, which consumes `SwapCompleted` and `PaymentTimedOut` / `SwapCancelled` from `deal.events`.
- **Notifications or chat:** owned by Communication, which consumes `deal.events`.

## 2. Terms

All terms align with [ubiquitous-language.md](ubiquitous-language.md): **Deal**, **Negotiation**, **Swap**, **Ad**, **Proposal**, **Terms**, **Agreement** (`AgreementReached`), **Audit Vault**, **Penalty**.

Events published by Swap on `deal.events` (partition key `swap_id`): `SwapCreated`, `LockerFeePaid`, `PaymentTimedOut`, `SwapCancelled`, `SwapCompleted`.

There is no `DealCreated` event, no `WalletProvider`, and no voluntary withdrawal (`Withdraw`) once a Swap is created.

## 3. Domain model

Use this shape as the implementation model. It is pseudocode, not a programming language.

```text
Swap (aggregate root)
  id: SwapId
  negotiationId: NegotiationId
  proposalId: ProposalId                  // fences ClaimLock and ties to AuditVault
  requesterUserId: UserId
  targetUserId: UserId
  state: Locking | LockRefused | AwaitingLockerPayment | Completed | Cancelled
  auditVault: AuditVault
  lockerLegs: LockerLeg[]                 // 0, 1, or 2 legs (one per Locker delivery method)
  paymentDeadline?: Instant               // set when AwaitingLockerPayment (createdAt + 1 hour)
  sagaSteps: SagaStepState                // tracks idempotent external side effects
  createdAt: Instant
  updatedAt: Instant
  completedAt?: Instant
  cancelledAt?: Instant
```

```text
AuditVault (immutable value object inside Swap)
  proposalId: ProposalId
  requesterAd: AdRef { adId; version }
  targetAd: AdRef { adId; version }
  requesterDelivery: Locker | InPersonOrCourier
  targetDelivery: Locker | InPersonOrCourier
  priceDifference: PriceDifference { amount; currency: IRT }
  frozenAt: Instant

LockerLeg (entity inside Swap)
  identity: (swapId, party)
  party: Requester | Target
  userId: UserId
  reservationId?: string                  // assigned by DeliveryProvider.CreatePaymentSession
  paymentUrl?: string                     // partner payment link for the user
  paymentStatus: Pending | Paid | TimedOut | Cancelled
  paidAt?: Instant

SagaStepState (value object inside Swap, for crash-safe sweeper retries)
  adCloseStatus: NotNeeded | Pending | Completed
  adReleaseStatus: NotNeeded | Pending | Completed
  lockerCancelStatus: NotNeeded | Pending | Completed
```

### Relationships

- A `Swap` is uniquely keyed by `(negotiationId, proposalId)` so repeated `AgreementReached` deliveries reuse the exact same `swapId` and never start a second `ClaimLock` race.
- `AuditVault` is an immutable snapshot captured from the agreed Proposal; it is never modified after creation.
- `LockerLeg` exists only for legs where the agreed delivery method is `Locker` (0 legs if both are `InPersonOrCourier`, 1 leg if mixed, 2 legs if both are `Locker`).
- `SagaStepState` tracks whether `Ad.CloseAd`, `Ad.ReleaseLock`, and `DeliveryProvider.CancelReservation` have been acknowledged, so a crash between committing a Swap state transition and completing an external RPC is safely recovered by Deal's sweeper.

### Invariants

1. **Birth only after lock:** In `Locking`, the agreement is still tentative and `SwapCreated` has **not** been emitted. `SwapCreated` is emitted if and only if `Ad.ClaimLock` succeeds.
2. **Idempotent lock key:** Exactly one `Swap` record (and `swapId`) may exist per `(negotiationId, proposalId)`. Retries of `ClaimLock` always carry that same `swapId`.
3. **Immutable Audit Vault:** Once frozen, `requesterAd`, `targetAd`, delivery methods, and `priceDifference` never change.
4. **No voluntary withdrawal:** After `SwapCreated`, neither party can withdraw or cancel. Only full payment (completion) or `PaymentTimedOut` (one-hour deadline) exits `AwaitingLockerPayment`.
5. **All-locker-legs-paid rule:** A Swap with locker legs transitions to `Completed` if and only if every `LockerLeg` has `paymentStatus == Paid`.
6. **Terminal states never reopen:** `LockRefused`, `Completed`, and `Cancelled` are strictly terminal. Late `RecordLockerPayment` webhooks after `Cancelled` or `Completed` do not alter Swap state; a late payment after `Cancelled` triggers `DeliveryProvider.RefundPayment`.
7. **Participant-only reads:** Only `requesterUserId` or `targetUserId` may read a Swap via `GetSwap` / `ListSwaps`. Non-participants receive `NOT_FOUND`.

## 4. States and transitions

### States

| State | Public (`SwapStatus`) | Meaning |
|---|---|---|
| `Locking` | `LOCKING` | `ClaimLock` is in flight with Ad; `SwapCreated` not yet emitted; not binding. |
| `LockRefused` | *(internal only)* | `ClaimLock` returned `AlreadyLocked` or `VersionChanged`; Negotiation was notified; no `SwapCreated` or `SwapCancelled` emitted. |
| `AwaitingLockerPayment` | `AWAITING_LOCKER_PAYMENT` | `ClaimLock` succeeded, `SwapCreated` emitted, one or two `LockerLeg`s await payment before `paymentDeadline`. |
| `Completed` | `COMPLETED` | Both locker legs paid (or both legs `InPersonOrCourier`); `SwapCompleted` emitted; `Ad.CloseAd` pending/completed. |
| `Cancelled` | `CANCELLED` | One-hour `paymentDeadline` expired with at least one unpaid leg; `PaymentTimedOut` and `SwapCancelled` emitted; compensations pending/completed. |

### Transition table

| From | Trigger | Guard | To | Side effects / Events |
|---|---|---|---|---|
| *(none)* | `AgreementReached` | no existing `(negotiationId, proposalId)` | `Locking` | Persist `Swap` with `AuditVault` and `LockerLeg`s; call `Ad.ClaimLock` with retry. |
| `Locking` | `ClaimLock` succeeds | both legs `InPersonOrCourier` | `Completed` | Set `adCloseStatus = Pending`; emit `SwapCreated` and `SwapCompleted`; report lock success to Negotiation; call `Ad.CloseAd`. |
| `Locking` | `ClaimLock` succeeds | at least one leg `Locker` | `AwaitingLockerPayment` | Set `paymentDeadline = now + 1 hour`; emit `SwapCreated`; report lock success to Negotiation; call `DeliveryProvider.CreatePaymentSession` per locker leg. |
| `Locking` | `ClaimLock` refused (`AlreadyLocked`) | — | `LockRefused` | Report `AlreadyLocked` to Negotiation (which closes `Closed(Cancelled(Transferred))`). No Swap event emitted. |
| `Locking` | `ClaimLock` refused (`VersionChanged`) | — | `LockRefused` | Call `Ad.GetAd` on both Ads; report `VersionChanged` + current versions to Negotiation (which rebases to `Active`). No Swap event emitted. |
| `AwaitingLockerPayment` | `RecordLockerPayment(party)` | leg exists and `paymentStatus == Pending` | `AwaitingLockerPayment` (if other leg `Pending`) or `Completed` (if all legs `Paid`) | Mark leg `Paid` + `paidAt`; emit `LockerFeePaid`. If all legs `Paid`: set `adCloseStatus = Pending`, emit `SwapCompleted`, call `Ad.CloseAd`. |
| `AwaitingLockerPayment` | `RecordLockerPayment(party)` | leg already `Paid` | `AwaitingLockerPayment` | Idempotent no-op (`already_recorded = true`). |
| `AwaitingLockerPayment` | `TimeOutPayment` (sweeper) | `now >= paymentDeadline` and ≥1 leg `Pending` | `Cancelled` | Mark unpaid legs `TimedOut`, paid legs `Cancelled`; set `adReleaseStatus = Pending` and `lockerCancelStatus = Pending`; emit `PaymentTimedOut(unpaidParties, unpaidUserIds)` and `SwapCancelled`; run compensations. |
| `Cancelled` | `RecordLockerPayment(party)` (late webhook) | `paymentStatus != Paid` | `Cancelled` | Do not change state; trigger `DeliveryProvider.RefundPayment(reservationId)` (`late_payment_refund_triggered = true`). |
| `Completed` | `RecordLockerPayment(party)` | — | `Completed` | Idempotent no-op if already `Paid`. |

## 5. `ClaimLock` with retry (ADR 0017)

1. When Negotiation emits `AgreementReached(negotiationId, proposalId, ...)`, Swap creates (or loads, if already present) the `Swap` row in `Locking` state with a stable `swapId`.
2. Swap calls `AdService.ClaimLock(swap_id, [(requester_ad_id, requester_version), (target_ad_id, target_version)])`.
3. **Outage / timeout rule:** A gRPC deadline exceeded, `UNAVAILABLE`, or transient network error is **never** a rejection. Swap retries `ClaimLock` with exponential backoff (e.g., 200 ms doubling to 5 s, with jitter) using the **same `swapId`**. Because `ClaimLock` is idempotent by `swap_id` in Ad, if Ad committed the lock before a crash or timeout, the retry receives `success = true`.
4. **Agreement-pending sweeper:** Deal's 30-second agreement-pending sweeper nudges negotiations stuck in `WaitingForLock` > 10 minutes ([outbox-and-sweepers.md](../guidelines/outbox-and-sweepers.md)). Swap handles any nudged `AgreementReached` idempotently by `(negotiationId, proposalId)`.
5. **Fencing:** Swap passes `(negotiationId, proposalId)` when reporting the lock outcome back to Negotiation so stale callbacks from an earlier Proposal are ignored ([negotiation.md](negotiation.md)).

## 6. Swap Saga and compensations (ADR 0018)

Every Saga step is a local PostgreSQL transaction in Deal that updates `Swap` state and writes events to Deal's transactional outbox (`deal.events`), followed by idempotent external RPCs tracked in `SagaStepState`:

### Forward steps (completion)

1. `SwapCompleted` is committed to the outbox.
2. **Ad closure:** Swap calls `AdService.CloseAd(swap_id)` (idempotent by `swap_id`). On success, `adCloseStatus = Completed`. Ad emits `AdClosed` for both Ads.
3. **Negotiation closure:** Negotiation consumes `SwapCompleted` (and `AdClosed` idempotently) and moves `Agreed` → `Closed(Agreed)`.
4. **Reputation:** Reputation consumes `SwapCompleted` and opens the post-deal review question (`SubmitReview`).

### Compensating steps (cancellation on `PaymentTimedOut`)

1. `PaymentTimedOut` and `SwapCancelled` are committed to the outbox in the same local transaction that transitions `Swap` to `Cancelled`.
2. **Ad lock release:** Swap calls `AdService.ReleaseLock(swap_id)` (idempotent by `swap_id`). On success, `adReleaseStatus = Completed`. Ad restores both Ads to their `previous_state` (`Published` or `Hidden`) and emits `ExclusiveLockReleased`.
3. **Locker reservation cancellation:** For every `LockerLeg` that has a `reservationId`, Swap calls `DeliveryProvider.CancelReservation(reservation_id)` (idempotent). On success across all legs, `lockerCancelStatus = Completed`.
4. **Negotiation closure:** Negotiation consumes `SwapCancelled` and moves `Agreed` → `Closed(Cancelled(SWAP_CANCELLED))`, emitting `NegotiationCancelled`.
5. **Reputation penalty:** Reputation consumes `PaymentTimedOut` (carrying `unpaid_user_ids`) and issues `ApplyPenalty` for each non-paying party (full penalty when one party missed the deadline; half the penalty each when both missed it).

### Crash recovery

If Deal crashes after committing `Completed` or `Cancelled` before an external RPC finishes, Deal's Saga recovery sweeper scans for Swaps with `adCloseStatus == Pending`, `adReleaseStatus == Pending`, or `lockerCancelStatus == Pending` (and `AwaitingLockerPayment` legs missing `reservationId`) and retries the idempotent calls until all reach `Completed`.

## 7. Contract with the delivery mock (`DeliveryProvider` ACL)

The external locker partner sits behind `DeliveryProvider`, defined in [delivery_service.proto](../../api/taakht/delivery/v1/delivery_service.proto) (`taakht.delivery.v1.DeliveryService`) and mocked in Phase 1:

- `CreatePaymentSession(idempotency_key = "<swap_id>:<party>", swap_id, user_id, ad_id, expires_at)` → returns `(reservation_id, payment_url, expires_at)`. Called once per `Locker` leg when entering `AwaitingLockerPayment`.
- `RecordLockerPayment(swap_id, party, reservation_id, paid_at)` on `SwapService` → invoked by the `DeliveryProvider` webhook adapter when the partner reports payment.
- `GetPaymentStatus(reservation_id)` → reconciliation fallback if a webhook is missed before/at `paymentDeadline`.
- `CancelReservation(reservation_id, reason)` → compensating action on `SwapCancelled`.
- `RefundPayment(reservation_id, reason)` → compensating action if a late payment webhook arrives after `Swap` is already `Cancelled`.

## 8. One-hour deadline, completion, and cancellation

- **Payment deadline:** `paymentDeadline = createdAt + 1 hour` (60 minutes), set only when at least one leg uses `Locker`.
- **Sweeper:** Deal's **payment-deadline sweeper** runs every **5 seconds** ([outbox-and-sweepers.md](../guidelines/outbox-and-sweepers.md)) and triggers `TimeOutPayment` for any `AwaitingLockerPayment` Swap with `paymentDeadline <= now`.
- **No voluntary cancellation:** There is no user-facing cancel or withdraw RPC on `SwapService`. Once `ClaimLock` succeeds, the only exits are `Completed` and `Cancelled` (via `PaymentTimedOut`).
- **In-person / courier shortcut:** When both `requesterDelivery` and `targetDelivery` are `InPersonOrCourier`, no `LockerLeg` or `paymentDeadline` is created; `SwapCreated` and `SwapCompleted` are emitted immediately after `ClaimLock` succeeds, and `Ad.CloseAd` is called.

## 9. Reads

- `GetSwap(swap_id)` (`GET /v1/swaps/{swap_id}`): returns the full `Swap`, `AuditVault`, and `LockerLeg`s (including `payment_url` and `payment_status`) if the caller (`x-user-id`) is `requesterUserId` or `targetUserId`. Non-participants receive `NOT_FOUND`.
- `ListSwaps()` (`GET /v1/swaps`): returns `SwapSummary[]` for all Swaps where the caller is a participant.

## 10. Phase 2

The following are deliberately deferred:

- pagination, status filters, and sorting on `ListSwaps`;
- real `KYCProvider` identity verification before locker reservation (Phase 1 mock passes seeded users);
- tracking physical locker drop-off / pick-up / dispute states beyond fee payment;
- optional in-person / courier handover time windows in `Terms` and `AuditVault`.
