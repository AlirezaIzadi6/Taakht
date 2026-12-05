# Swap design

## 1. Purpose and boundaries

Swap is the second module inside the **Deal** Modular Monolith ([ADR 0016](../adr/0016-structure-deal-as-modular-monolith.md)). It owns the definite, physical, and logistical phase of a Deal: claiming the exclusive Ad lock when the parties agree, freezing the agreed snapshot in the **Audit Vault**, running the physical-handover **Saga** ([ADR 0018](../adr/0018-run-the-swap-lifecycle-as-a-saga.md)), relaying locker-fee payments through `DeliveryProvider`, enforcing the one-hour payment deadline, and driving completion or compensating cancellation.

Swap does **not** own:

- **Negotiation, proposals, or approvals:** owned by Negotiation. Swap reacts to `AgreementReached` and reports the lock outcome back to Negotiation.
- **Ad content, versions, or the lock:** owned by Ad. Swap claims, releases and closes the Ads through the Ad service, and reads their current versions when the lock is refused.
- **Money movement for the price difference:** Taakht holds no wallet or escrow; the agreed price difference is only recorded in the Audit Vault and settled directly between the parties outside the system.
- **Locker partner state:** owned by the external locker partner, reached through `DeliveryProvider`. The anti-corruption layer belongs to Swap, and the partner is a separate service mocked in Phase 1.
- **Trust scores, penalties, or post-deal reviews:** owned by Reputation, which reacts to the Swap outcome.
- **Notifications or chat:** owned by Communication, which reacts to the Swap outcome.

## 2. Terms

The terms follow [ubiquitous-language.md](ubiquitous-language.md): **Deal**, **Negotiation**, **Swap**, **Ad**, **Proposal**, **Terms**, **Agreement** (`AgreementReached`), **Audit Vault**, **Penalty**.

Swap publishes `SwapCreated`, `LockerFeePaid`, `PaymentTimedOut`, `SwapCancelled` and `SwapCompleted`.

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
  state: Locking | AwaitingLockerPayment | Completed | Cancelled
  auditVault: AuditVault
  lockerLegs: LockerLeg[]                 // 0, 1, or 2 legs (one per Locker delivery method)
  paymentDeadline?: Instant               // set when the Swap enters AwaitingLockerPayment
  sagaSteps: SagaStepState                // tracks the external actions still to be confirmed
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
  reservationId?: string                  // assigned when the payment session is created
  paymentUrl?: string                     // partner payment link for the user
  paymentStatus: Pending | Paid | TimedOut | Cancelled
  paidAt?: Instant

SagaStepState (value object inside Swap, for crash-safe retries)
  adCloseStatus: NotNeeded | Pending | Completed
  adReleaseStatus: NotNeeded | Pending | Completed
  lockerCancelStatus: NotNeeded | Pending | Completed
  latePaymentRefundStatus: NotNeeded | Pending | Completed
```

### Relationships

- A `Swap` is uniquely keyed by `(negotiationId, proposalId)`, so repeated `AgreementReached` deliveries reuse the same `id` and never start a second lock.
- The Audit Vault is an immutable snapshot captured from the agreed Proposal and is never modified after creation. It is the evidence of exactly which Ad versions, delivery methods and price difference the parties approved.
- A `LockerLeg` exists only for legs where the agreed delivery method is `Locker`: no leg when both are `InPersonOrCourier`, one leg when the methods differ, two legs when both are `Locker`.
- `SagaStepState` records whether closing the Ads, releasing the lock, cancelling the reservations and refunding a late payment have been confirmed, so a crash between a Swap transition and the external action that follows it is recovered by retrying that action.

### Invariants

1. **Birth only after the lock:** in `Locking` the agreement is still tentative and `SwapCreated` is not yet emitted. `SwapCreated` is emitted if and only if the lock is granted.
2. **One Swap per agreement:** exactly one Swap exists per `(negotiationId, proposalId)`, and every lock attempt for that agreement carries the same Swap id.
3. **Write-ahead record:** the Swap is recorded in `Locking` before the lock is requested. A refused lock removes the record; a crash or a retry resumes the same Swap.
4. **Immutable Audit Vault:** once frozen, the Ad refs, the delivery methods and the price difference never change.
5. **No voluntary withdrawal:** after `SwapCreated` neither party can withdraw or cancel. Only full payment or the payment deadline leaves `AwaitingLockerPayment`.
6. **All locker legs paid:** a Swap with locker legs completes if and only if every `LockerLeg` is `Paid`.
7. **Terminal states never reopen:** `Completed` and `Cancelled` are terminal. A late payment after `Cancelled` does not change the state and is refunded; a late payment after `Completed` changes nothing.
8. **Participant-only reads:** only the requester or the target may read a Swap. Anyone else learns nothing about whether it exists.

## 4. States and transitions

### States

| State | Public (`SwapStatus`) | Meaning |
|---|---|---|
| `Locking` | `LOCKING` | The lock has been requested from Ad and is not answered yet; `SwapCreated` is not emitted and the Swap is not binding. |
| `AwaitingLockerPayment` | `AWAITING_LOCKER_PAYMENT` | The lock was granted, `SwapCreated` is emitted, and one or two locker legs await payment before the deadline. |
| `Completed` | `COMPLETED` | Every locker leg is paid, or both legs are in person/courier; `SwapCompleted` is emitted and the Ads are closed. |
| `Cancelled` | `CANCELLED` | The payment deadline passed with at least one leg unpaid; `PaymentTimedOut` and `SwapCancelled` are emitted and the compensations run. |

### Transition table

| From | Trigger | Guard | To | Side effects and events |
|---|---|---|---|---|
| — | `AgreementReached` | no Swap for `(negotiationId, proposalId)` | `Locking` | Record the Swap with the Audit Vault and the locker legs; request the lock from Ad. |
| `Locking` | lock granted | both legs `InPersonOrCourier` | `Completed` | Emit `SwapCreated` and `SwapCompleted`; report the lock success to Negotiation; ask Ad to close both Ads. |
| `Locking` | lock granted | at least one leg `Locker` | `AwaitingLockerPayment` | Set the payment deadline; emit `SwapCreated`; report the lock success to Negotiation; request a payment session per locker leg. |
| `Locking` | lock refused, already locked | — | — (record removed) | Report the refusal to Negotiation, which closes the negotiation as transferred. No Swap event. |
| `Locking` | lock refused, version changed | — | — (record removed) | Read the current version of both Ads; report the refusal and the versions to Negotiation, which rebases to an open negotiation. No Swap event. |
| `AwaitingLockerPayment` | `RecordLockerPayment(party)` | the leg is `Pending` | `AwaitingLockerPayment`, or `Completed` when every leg is paid | Mark the leg `Paid`; emit `LockerFeePaid`; on the last leg emit `SwapCompleted` and ask Ad to close both Ads. |
| `AwaitingLockerPayment` | `RecordLockerPayment(party)` | the leg is already `Paid` | unchanged | Idempotent no-op; no second event. |
| `AwaitingLockerPayment` | `TimeOutPayment` | the deadline has passed and at least one leg is `Pending` | `Cancelled` | Mark the unpaid legs `TimedOut` and the paid legs `Cancelled`; emit `PaymentTimedOut` and `SwapCancelled`; run the compensations. |
| `Cancelled` | `RecordLockerPayment(party)` | the leg is not `Paid` | unchanged | No state change; the payment is refunded. |
| `Completed` | `RecordLockerPayment(party)` | the leg is `Paid` | unchanged | Idempotent no-op. |

### Trigger and action map

This is the complete current trigger set. A trigger outside this table does not change a Swap.

| Trigger | Kind | Valid state or input | Action | Otherwise |
|---|---|---|---|---|
| `AgreementReached` | Negotiation event | no Swap for the agreement | record the Swap in `Locking` with the Audit Vault and locker legs; request the lock | a live Swap exists: no second Swap and no second lock; a terminal Swap exists: ignore |
| lock granted | Ad result | `Locking` | complete immediately, or open the payment window; report the success to Negotiation | any other state: ignore |
| lock refused, already locked | Ad result | `Locking` | report the refusal to Negotiation; remove the Swap | any other state: ignore |
| lock refused, version changed | Ad result | `Locking` | read both current Ad versions; report the refusal and the versions; remove the Swap | any other state: ignore |
| lock call fails or times out | Ad outage | `Locking` | retry with the same Swap; never treated as a refusal | — |
| `RecordLockerPayment(party)` | delivery provider | `AwaitingLockerPayment`; a leg for that party is `Pending` | mark it `Paid`; emit `LockerFeePaid`; complete on the last leg | unknown party or no such leg: reject, no change; leg already `Paid`: idempotent no-op |
| `RecordLockerPayment(party)` | delivery provider | `Cancelled` | no state change; refund the payment | already refunded: no-op |
| `RecordLockerPayment(party)` | delivery provider | `Completed` | no-op | — |
| `RecordLockerPayment(party)` | delivery provider | `Locking` | reject; nothing was reserved yet | — |
| payment session requested | Swap, per locker leg | `AwaitingLockerPayment`; the leg has no reservation | store the reservation and the payment link | already reserved: no-op |
| payment session unavailable | delivery provider outage | `AwaitingLockerPayment`; the leg has no reservation | retry until the leg is reserved; the deadline still applies | — |
| payment status queried | Swap, reconciliation | `AwaitingLockerPayment`; the deadline has passed and a leg is `Pending` | ask the provider for the leg status; a paid result is handled as `RecordLockerPayment` | the provider cannot answer: the retry continues |
| `TimeOutPayment` | system, time | `AwaitingLockerPayment`; the deadline has passed; at least one leg still `Pending` after reconciliation | `Cancelled`; emit `PaymentTimedOut` and `SwapCancelled`; run the compensations | every leg `Paid`: the Swap completes instead; deadline not passed: ignore |
| Ad closure unconfirmed | retry | `Completed`; the Ads not yet closed | ask Ad to close both Ads again | confirmed: no-op |
| Ad release unconfirmed | retry | `Cancelled`; the lock not yet released | ask Ad to release the lock again | confirmed: no-op |
| reservation cancellation unconfirmed | retry | `Cancelled`; a reserved leg not yet cancelled | ask the provider to cancel the reservation again | confirmed: no-op |
| refund unconfirmed | retry | `Cancelled`; a late payment not yet refunded | ask the provider to refund again | confirmed: no-op |
| `GetSwap` | user query | the caller is a participant | return the Swap with its Audit Vault and locker legs | a non-participant learns nothing about whether it exists |
| `ListSwaps` | user query | any user | the caller's Swaps | — |

## 5. Claiming the lock (ADR 0017)

1. When Negotiation reaches `AgreementReached` for `(negotiationId, proposalId)`, Swap records the Swap in `Locking` with a stable id and the Audit Vault, then asks Ad to claim both Ads at the versions fixed in the Proposal.
2. The record exists before the request, not after it. A crash between the two therefore leaves a `Locking` Swap that a retry resumes, and two concurrent deliveries of the same `AgreementReached` still produce one Swap and one lock.
3. **Outage and timeout are never a refusal:** an unanswered or failed lock call is retried with the same Swap id. Because Ad grants the claim idempotently by Swap id, a retry after Ad has already committed the claim returns the same success.
4. **A refusal removes the Swap.** A refusal means nothing was locked, no event was emitted and no compensation is owed, so the record is removed once Negotiation has been told. The agreement is single-use: a version change makes Negotiation rebase into a new Proposal with a new id, so the removed Swap can never be needed again. A repeated `AgreementReached` for the same agreement simply attempts the lock again.
5. **Fencing:** the outcome is reported with `negotiationId` and `proposalId`, so a result for an earlier Proposal is ignored by Negotiation.

## 6. The Saga and its compensations (ADR 0018)

Every step is a local transaction in Deal that moves the Swap and records the event it emits, followed by an external action that is retried until it is confirmed and tracked in `SagaStepState`.

### Forward steps (completion)

1. `SwapCompleted` is recorded with the transition to `Completed`.
2. **Ad closure:** Swap asks Ad to close both Ads of the Swap. Ad closes them permanently and emits `AdClosed` for each.
3. **Negotiation closure:** Negotiation reacts to `SwapCompleted` and to `AdClosed` and closes as agreed.
4. **Reputation:** Reputation reacts to `SwapCompleted` and opens the post-deal review question.

### Compensating steps (cancellation)

1. `PaymentTimedOut` and `SwapCancelled` are recorded in the same transaction that moves the Swap to `Cancelled`.
2. **Ad release:** Swap asks Ad to release the lock. Ad restores both Ads to the state they held before the lock and emits `ExclusiveLockReleased`.
3. **Reservation cancellation:** Swap asks the provider to cancel every reservation that a locker leg still holds.
4. **Negotiation closure:** Negotiation reacts to `SwapCancelled` and closes as cancelled, emitting `NegotiationCancelled`.
5. **Reputation penalty:** Reputation reacts to `PaymentTimedOut` and applies a penalty to each party who did not pay: the full penalty when one party missed the deadline, half each when both did.

### Crash recovery

A Swap that reached `Completed` or `Cancelled` while an external action was still unconfirmed is picked up again and the action is retried until it is confirmed. A Swap waiting for payment whose locker leg has no reservation is treated the same way, so a lost payment session is requested again instead of leaving the leg pending until the deadline.

## 7. The delivery provider and the locker fee

The locker partner sits behind `DeliveryProvider`, an anti-corruption layer owned by Swap and implemented in Phase 1 as a separate mock service. Its operations are `CheckEligibility`, `CreatePaymentSession`, `RecordLockerPayment`, `GetPaymentStatus`, `CancelReservation` and `RefundPayment`; the contract itself lives with the code that defines it.

The partner reports a payment to Swap rather than Swap asking about it: the mock calls `RecordLockerPayment`, which is the direction the real partner's webhook will take. `GetPaymentStatus` is the reconciliation path for a notification that never arrived, not the primary one.

- `CheckEligibility` answers whether a user may use the locker service for a leg. It is advisory: the agreed Terms are the authority for which legs exist, and a user who is not eligible cannot be given a locker leg.
- `CreatePaymentSession` opens one reservation per locker leg and returns the reservation id and the payment link. It is idempotent per leg, so a retry after a lost response returns the same reservation.
- `RecordLockerPayment` reports that one party has paid their own leg.
- `GetPaymentStatus` answers whether a reservation was paid and when. It is used when the deadline passes, and whenever a notification may have been missed, before a leg is treated as unpaid.
- `CancelReservation` withdraws a reservation when the Swap is cancelled.
- `RefundPayment` returns a payment that arrived after the Swap was already cancelled.

The provider never learns about the agreement or the Terms: it receives one leg at a time and answers about that reservation only.

## 8. The payment deadline, completion and cancellation

- **Payment deadline:** set when the Swap enters `AwaitingLockerPayment`, one hour later. It exists only when at least one leg uses a locker.
- **Deadline check:** when the deadline passes, every leg still `Pending` is checked with the provider first. A leg that was paid but never reported completes the Swap instead of cancelling it.
- **No voluntary cancellation:** there is no user action that cancels a Swap. Once the lock is granted the only exits are `Completed` and `Cancelled`.
- **In person and courier:** when both legs are in person/courier there is no locker leg and no deadline; `SwapCreated` and `SwapCompleted` are emitted together once the lock is granted, and the Ads are closed.

## 9. Reads

`GetSwap` returns a Swap with its Audit Vault and its locker legs, including the payment link and the payment status, to the requester or the target. Anyone else learns nothing about whether the Swap exists.

`ListSwaps` returns the Swaps the caller participates in, without pagination, filters or sorting in Phase 1.

Neither read changes a Swap.

## 10. Phase 2

The following are deliberately deferred and recorded in [parked-ideas.md](../product/parked-ideas.md):

- pagination, status filters and sorting on the swap list;
- real `KYCProvider` identity verification before a locker reservation;
- tracking locker drop-off, pick-up and disputes beyond the fee payment;
- an optional handover time window for in-person and courier legs;
- administrative reads and administrative cancellation of Swaps.
