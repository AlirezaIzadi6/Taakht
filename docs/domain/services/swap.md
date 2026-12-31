# Swap design

## 1. Purpose and boundaries

Swap is the second module inside the **Deal** Modular Monolith ([ADR 0016](../../adr/0016-structure-deal-as-modular-monolith.md)). It owns the definite, physical, and logistical phase of a Deal: claiming the exclusive Ad lock when the parties agree, freezing the agreed snapshot in the **Audit Vault**, running the physical-handover **Saga** ([ADR 0018](../../adr/0018-run-the-swap-lifecycle-as-a-saga.md)), relaying locker-fee payments through `DeliveryProvider`, enforcing the one-hour payment deadline, and driving completion or compensating cancellation.

Swap does **not** own:

- **Negotiation, proposals, or approvals:** owned by Negotiation. Swap reacts to `AgreementReached` and reports the lock outcome back to Negotiation.
- **Ad content, versions, or the lock:** owned by Ad. Swap claims, releases and closes the Ads through the Ad service, and reads their current versions when the lock is refused.
- **Money movement for the price difference:** Taakht holds no wallet or escrow; the agreed price difference is only recorded in the Audit Vault and settled directly between the parties outside the system.
- **Locker partner state:** owned by the external locker partner, reached through `DeliveryProvider`. The anti-corruption layer belongs to Swap, and the partner is a separate service.
- **Trust scores, penalties, or post-deal reviews:** owned by Reputation, which reacts to the Swap outcome.
- **Notifications or chat:** owned by Communication, which reacts to the Swap outcome.

## 2. Terms

The terms follow [ubiquitous-language.md](../ubiquitous-language.md): **Deal**, **Negotiation**, **Swap**, **Ad**, **Proposal**, **Terms**, **Agreement** (`AgreementReached`), **Audit Vault**, **Locker Leg**, **Locker Fee**, **Payment Deadline**, **Penalty**.

Swap publishes `SwapCreated`, `LockerFeePaid`, `PaymentTimedOut`, `SwapCancelled` and `SwapCompleted`.

When another locker leg is still open (`all_legs_paid` is false), `LockerFeePaid` tells the other party that one leg is settled and their own leg is still open, which is what moves them to pay inside the one-hour window.

There is no `DealCreated` event, and no voluntary withdrawal (`Withdraw`) once a Swap exists.

## 3. Domain model

The domain model has this shape. It is pseudocode, not a programming language.

```text
Swap (aggregate root)
  id: SwapId
  negotiationId: NegotiationId
  proposalId: ProposalId                  // fences the lock and ties to the Audit Vault
  requesterUserId: UserId
  targetUserId: UserId
  state: Locking | LockRefused | AwaitingLockerPayment | Completed | Cancelled
  auditVault: AuditVault
  lockerLegs: LockerLeg[]                 // 0, 1, or 2 legs (one per Locker delivery method)
  paymentDeadline?: Instant               // set when the Swap enters AwaitingLockerPayment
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
  frozenAt?: Instant                      // set once the lock succeeds and the Swap becomes binding

LockerLeg (entity inside Swap)
  identity: (swapId, party)
  party: Requester | Target
  userId: UserId
  reservationId?: string                  // assigned when the payment session is created
  paymentUrl?: string                     // partner payment link for the user
  paymentStatus: Pending | Paid | TimedOut | Cancelled
  paidAt?: Instant
```

### Relationships

- A `Swap` is uniquely keyed by `(negotiationId, proposalId)`, so repeated `AgreementReached` deliveries reuse the same `id` and never start a second lock.
- The Audit Vault is an immutable snapshot captured from the agreed Proposal and is never modified after creation. Its `frozenAt` timestamp is recorded once the lock is granted and the Swap becomes binding. It is the evidence of exactly which Ad versions, delivery methods and price difference the parties approved.
- A `LockerLeg` exists only for legs where the agreed delivery method is `Locker`: no leg when both are `InPersonOrCourier`, one leg when the methods differ, two legs when both are `Locker`.

### Invariants

1. **Birth only after the lock:** in `Locking` and `LockRefused` the agreement is not binding and `SwapCreated` is not emitted. `SwapCreated` is emitted if and only if the lock is granted.
2. **One Swap per agreement:** exactly one Swap exists per `(negotiationId, proposalId)`, and every attempt to claim the lock for that agreement carries the same Swap id.
3. **Recorded before the lock:** the Swap exists in `Locking` before the lock is requested, so its id is settled before Ad can answer, and a lock attempt that is never answered resumes against that same Swap.
4. **Immutable Audit Vault:** once frozen, the Ad refs, the delivery methods and the price difference never change.
5. **No voluntary withdrawal:** after `SwapCreated` neither party can withdraw or cancel. Only full payment or the payment deadline leaves `AwaitingLockerPayment`.
6. **All locker legs paid:** a Swap with locker legs completes if and only if every `LockerLeg` is `Paid`.
7. **Terminal states never reopen:** `LockRefused`, `Completed` and `Cancelled` are terminal. A late payment for an unpaid leg after `Cancelled` does not change the state and is refunded; a repeated payment report after `Completed`, or for a leg already paid before cancellation, changes nothing.
8. **Participant-only reads:** only the requester or the target may read a Swap. Anyone else learns nothing about whether it exists.

## 4. States and transitions

### States

| State | Public (`SwapStatus`) | Meaning |
|---|---|---|
| `Locking` | `LOCKING` | The lock has been requested from Ad and is not answered yet; `SwapCreated` is not emitted and the Swap is not binding. Visible to participants while waiting for Ad. |
| `LockRefused` | *(internal only)* | The lock was refused (`AlreadyLocked` or `VersionChanged`) and Negotiation was notified; no Swap event is emitted and the record is excluded from reads. |
| `AwaitingLockerPayment` | `AWAITING_LOCKER_PAYMENT` | The lock was granted, `SwapCreated` is emitted, and one or two locker legs await payment before the deadline. |
| `Completed` | `COMPLETED` | Every locker leg is paid, or both legs are in person/courier; `SwapCompleted` is emitted and the Ads are closed. |
| `Cancelled` | `CANCELLED` | The payment deadline passed with at least one leg unpaid; `PaymentTimedOut` and `SwapCancelled` are emitted and the compensations run. |

### Transition table

| From | Trigger | Guard | To | Side effects and events |
|---|---|---|---|---|
| — | `AgreementReached` | no Swap for `(negotiationId, proposalId)` | `Locking` | Record the Swap with the Audit Vault and the locker legs; request the lock from Ad. |
| `Locking` | lock granted | both legs `InPersonOrCourier` | `Completed` | Set `frozenAt`; emit `SwapCreated` and `SwapCompleted`; report the lock success to Negotiation; ask Ad to close both Ads once Negotiation has recorded the outcome. |
| `Locking` | lock granted | at least one leg `Locker` | `AwaitingLockerPayment` | Set `frozenAt` and the payment deadline; emit `SwapCreated`; report the lock success to Negotiation; request a payment session per locker leg. |
| `Locking` | lock refused, already locked | — | `LockRefused` | Report the refusal to Negotiation, which closes the negotiation as transferred. No Swap event. |
| `Locking` | lock refused, version changed | — | `LockRefused` | Read the current version of both Ads; report the refusal and the versions to Negotiation, which rebases to an open negotiation. No Swap event. |
| `AwaitingLockerPayment` | `RecordLockerPayment(reservationId, paidAt)` | a `LockerLeg` matches `reservationId` and is `Pending` | `AwaitingLockerPayment`, or `Completed` when every leg is paid | Mark the leg `Paid` with `paidAt`; emit `LockerFeePaid` (`all_legs_paid` set when every leg is now paid); on the last leg emit `SwapCompleted` and ask Ad to close both Ads. |
| `AwaitingLockerPayment` | `RecordLockerPayment(reservationId, paidAt)` | a `LockerLeg` matches `reservationId` and is already `Paid` | unchanged | Idempotent no-op; no second event. |
| `AwaitingLockerPayment` | `TimeOutPayment` | the deadline has passed and at least one leg is `Pending` | `Cancelled` | Mark the unpaid legs `TimedOut` and the paid legs `Cancelled`; emit `PaymentTimedOut` and `SwapCancelled`; run the compensations. |
| `Cancelled` | `RecordLockerPayment(reservationId, paidAt)` | a `LockerLeg` matches `reservationId` and is `TimedOut` | unchanged | No state change; the late payment is refunded (idempotent no-op if already refunded). |
| `Cancelled` | `RecordLockerPayment(reservationId, paidAt)` | a `LockerLeg` matches `reservationId` and is `Cancelled` (paid before timeout) | unchanged | Idempotent no-op; no refund triggered. |
| `Completed` | `RecordLockerPayment(reservationId, paidAt)` | a `LockerLeg` matches `reservationId` (already `Paid`) | unchanged | Idempotent no-op. |

### Trigger and action map

This is the complete current trigger set. A trigger outside this table does not change a Swap.

| Trigger | Kind | Valid state or input | Action | Otherwise |
|---|---|---|---|---|
| `AgreementReached` | Negotiation event | no Swap for `(negotiationId, proposalId)` | record the Swap in `Locking` with the Audit Vault and locker legs; request the lock | a live or terminal Swap (including `LockRefused`) exists: ignore; no second Swap and no second lock |
| lock granted | Ad result | `Locking` | complete immediately, or open the payment window; report the success to Negotiation | any other state: ignore |
| lock refused, already locked | Ad result | `Locking` | report the refusal to Negotiation; move to `LockRefused` | any other state: ignore |
| lock refused, version changed | Ad result | `Locking` | read both current Ad versions; report the refusal and the versions; move to `LockRefused` | any other state: ignore |
| lock unanswered or failed | Ad result | `Locking` | remain `Locking`; an unanswered lock is not a refusal and Negotiation is not told of one | — |
| `RecordLockerPayment(reservationId, paidAt)` | delivery provider | `AwaitingLockerPayment`; a `LockerLeg` matches `reservationId` and is `Pending` | mark it `Paid` with `paidAt`; emit `LockerFeePaid`; complete on the last leg | unknown/mismatched `reservationId` or no such leg: reject, no change; leg already `Paid`: idempotent no-op |
| `RecordLockerPayment(reservationId, paidAt)` | delivery provider | `Cancelled`; a `LockerLeg` matches `reservationId` and is `TimedOut` | no state change; refund the late payment | leg is `Cancelled` (paid before timeout) or already refunded: idempotent no-op; unknown/mismatched `reservationId`: reject |
| `RecordLockerPayment(reservationId, paidAt)` | delivery provider | `Completed`; a `LockerLeg` matches `reservationId` | idempotent no-op | unknown/mismatched `reservationId` or no such leg: reject, no change |
| `RecordLockerPayment(reservationId, paidAt)` | delivery provider | `Locking` or `LockRefused` | reject; nothing was reserved or the lock was refused | — |
| `TimeOutPayment` | system, time | `AwaitingLockerPayment`; the deadline has passed; at least one leg is `Pending` | `Cancelled`; emit `PaymentTimedOut` and `SwapCancelled`; run the compensations | every leg `Paid`: the Swap completes instead; deadline not passed: ignore |
| `GetSwap` | user query | the caller is a participant and the Swap is not `LockRefused` | return the Swap with its Audit Vault and locker legs | `LockRefused` or non-participant: learn nothing about whether it exists |
| `ListSwaps` | user query | any user | the caller's Swaps (excluding `LockRefused`) | — |

## 5. Claiming the lock (ADR 0017)

1. When Negotiation reaches `AgreementReached` for `(negotiationId, proposalId)`, Swap records the Swap in `Locking` with a stable id and the Audit Vault, then asks Ad to claim both Ads at the versions fixed in the Proposal.
2. The record exists before the request, so the Swap id is settled before Ad can answer and every attempt for the same agreement carries it.
3. **An unanswered lock is not a refusal.** A lock that fails or is never answered leaves the Swap in `Locking` and is attempted again; it is never treated as a rejection and Negotiation is not told of one. Ad grants the claim idempotently by Swap id, so an attempt that follows a claim Ad already made receives the same success.
4. **A refusal ends in `LockRefused`.** A refusal means nothing was locked, no event was emitted and no compensation is owed. Once Negotiation has been told, the Swap moves to internal `LockRefused` and is excluded from public reads. The agreement `(negotiationId, proposalId)` is single-use: a version change makes Negotiation rebase into a new Proposal with a new id, and any repeated `AgreementReached` for the refused agreement is ignored rather than re-attempting the lock.
5. **Fencing:** the outcome is reported with `negotiationId` and `proposalId`, so a result for an earlier Proposal is ignored by Negotiation.

## 6. The Saga and its compensations (ADR 0018)

The Swap lifecycle spans Swap, Ad, the delivery provider, Negotiation and Reputation, and no single transaction covers them, so it runs as a Saga. Every step has one owner and a stated outcome, and every step that can be undone has a compensating action.

### Forward steps (completion)

1. The Swap reaches `Completed` and emits `SwapCompleted`.
2. **Ad closure:** once Negotiation has recorded the lock outcome, Ad closes both Ads permanently and emits `AdClosed` for each.
3. **Negotiation closure:** Negotiation reacts to `SwapCompleted` and to `AdClosed` and closes as agreed.
4. **Reputation:** Reputation reacts to `SwapCompleted` and opens the post-deal review question.

### Compensating steps (cancellation)

1. The Swap reaches `Cancelled` and emits `PaymentTimedOut` and `SwapCancelled` together.
2. **Ad release:** Ad releases the lock, restores both Ads to the state they held before the lock, and emits `ExclusiveLockReleased`.
3. **Reservation cancellation:** every reservation still held by a locker leg is cancelled with the delivery provider (refunding any leg that was already paid prior to the timeout).
4. **Negotiation closure:** Negotiation reacts to `SwapCancelled` and closes as cancelled, emitting `NegotiationCancelled`.
5. **Reputation penalty:** Reputation reacts to `PaymentTimedOut` and applies a penalty to each party who did not pay: the full penalty when one party missed the deadline, half each when both did.

A cancellation is complete only when the Ads are free, the reservations are cancelled, the negotiation is closed and the penalties are recorded. A completed Swap is complete only when the Ads are closed. A Swap that holds one of these outcomes carries the steps that follow from it until they are done. How that is achieved is a matter for the implementation, not the domain.

## 7. The delivery provider

The locker partner sits behind `DeliveryProvider`, an anti-corruption layer owned by Swap and implemented as a separate service. Swap depends on that contract; the partner's own model never reaches the Swap domain.

Two things about the boundary belong to this design:

- **Payment is reported to Swap, not polled from the partner.** The provider reports that a leg was paid, which is the same direction the real partner's webhook takes. Asking the provider about a leg is the reconciliation path for a report that never arrived, not how a Swap normally learns that a leg was paid.
- **Swap deals in one leg at a time.** The provider receives a leg, its user and the reservation, and answers about that reservation only. Payment callbacks identify the leg by `(swap_id, reservation_id)` so the provider never learns about the agreement, the Swap-side party roles or the Terms.

The operations themselves, their inputs and their idempotency belong to the contract and are documented with the code that defines them.

## 8. The payment deadline, completion and cancellation

- **Payment deadline:** set when the Swap enters `AwaitingLockerPayment`, one hour later. It exists only when at least one leg uses a locker.
- **Deadline check:** when the deadline passes, a leg that is still `Pending` is not treated as unpaid until the provider has been asked. Any leg the provider reports as paid is marked `Paid` and emits `LockerFeePaid`; if every locker leg is now `Paid`, the Swap completes instead of cancelling, while if another leg remains unpaid, the Swap cancels with only the still-unpaid leg(s) named in `PaymentTimedOut`.
- **No voluntary cancellation:** there is no user action that cancels a Swap. Once the lock is granted the only exits are `Completed` and `Cancelled`.
- **In person and courier:** when both legs are in person/courier there is no locker leg and no deadline; `SwapCreated` and `SwapCompleted` are emitted together once the lock is granted, and the Ads are closed.

## 9. Reads

`GetSwap` returns a Swap (`Locking`, `AwaitingLockerPayment`, `Completed`, or `Cancelled`) with its Audit Vault and its locker legs, including the payment link and the payment status, to the requester or the target. Internal `LockRefused` Swaps are excluded; anyone else learns nothing about whether any Swap exists.

`ListSwaps` returns the caller's Swaps (excluding `LockRefused`).

Neither read changes a Swap.

## 10. Phase 2

The following are deliberately deferred and recorded in [parked-ideas.md](../../product/parked-ideas.md):

- pagination, status filters and sorting on the swap list;
- tracking locker drop-off, pick-up and disputes beyond the fee payment;
- an optional handover time window for in-person and courier legs;
- administrative reads and administrative cancellation of Swaps.
