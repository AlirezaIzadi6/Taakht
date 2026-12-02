# Negotiation design

## 1. Purpose and boundaries

Negotiation owns the bargaining phase of a Deal: requests, proposals, approvals, the negotiation state, request rights and the negotiation clocks. It starts with the first request and ends when the parties agree and the Swap outcome is known, when one party withdraws or declines, or when the system expires or cancels the negotiation.

Negotiation does not own the Ad, its content or versions, the exclusive lock, Matching, chat, notifications, payments, KYC/locker eligibility checks (`KYCProvider` / `DeliveryProvider`, left to Swap #72 or Phase 2), the locker reservation or the Swap lifecycle. The Ad is the authority for the Ad state and versions. The Swap module owns the physical exchange after the agreement. The design records the Ad ids and versions the parties approved; it does not keep a copy of the Ad.

No money moves through Taakht. The agreed price difference is recorded in the Terms and settled outside the system. Chat, viewing an Ad and notifications do not change a negotiation or extend its clock.

## 2. Terms

Use the terms in [ubiquitous-language.md](ubiquitous-language.md): **Deal**, **Negotiation**, **Proposal**, **Terms**, **Agreement**, **Request**, **Accept**, **Decline**, **Revise**, **Rebase**, **Approve**, **Retract**, **Withdraw**, **Expire**, **Cancel**. Do not introduce `DealCreated`, `NegotiationStarted`, `Offer` or a `Deal` event.

## 3. Domain model

Use this shape as the implementation model. It is pseudocode, not a programming language.

```text
Negotiation (aggregate root)
  id: NegotiationId
  requester: Participant { userId; adId }
  target: Participant { userId; adId }
  state: Pending | Active | WaitingForLock | Agreed | Closed(CloseReason)
  activeProposal: Proposal
  approvals: Approval[]              // at most two, for the active Proposal
  swapId?: SwapId                    // set when the lock succeeds
  openedAt: Instant
  lastActivityAt: Instant            // anchors the 3-day inactivity clock
  updatedAt: Instant                 // last state/proposal/approval update timestamp
  absoluteDeadline: Instant          // openedAt + 30 days
  expiresAt?: Instant                // set in Pending and Active; unset in WaitingForLock/Agreed/Closed
```

```text
Proposal (immutable snapshot entity inside the Negotiation aggregate)
  id: ProposalId
  requesterAd: AdRef { adId; version }
  targetAd: AdRef { adId; version }
  terms: Terms
  changeReason: Initial | UserRevised | AdChanged
  createdAt: Instant

Approval (entity inside the Negotiation aggregate)
  identity: (proposalId, party)
  proposalId: ProposalId
  party: Requester | Target
  userId: UserId
  approvedAt: Instant

Terms (value object inside the Proposal)
  requesterDelivery: Locker | InPersonOrCourier
  targetDelivery: Locker | InPersonOrCourier
  priceDifference: PriceDifference { amount; currency: IRT }

RequestRight (separate record, not part of the Negotiation aggregate)
  identity: (requesterAdId, targetAdId)
  requesterAdId: AdId
  targetAdId: AdId
  used: 0..3
  updatedAt: Instant

AdFacts (current input snapshot for a command; not stored)
  adId: AdId
  ownerId: UserId
  cityId: CityId
  state: Published | Hidden | Locked | Suspended | Closed
  version: int

CloseReason =
  Declined
  Withdrawn
  Expired
  Agreed
  Cancelled(reason: Transferred | SwapCancelled)
```

The `Participant` is the fixed link between a user and one Ad (without an Ad version on the root). The `AdRef` is the versioned snapshot inside a `Proposal`. The active Proposal is the only current Proposal; it is frozen when `AgreementReached` is reached.

Relationships:

- A Negotiation has exactly one active Proposal.
- A Proposal owns one Terms value object and two versioned AdRefs.
- An Approval belongs to the Negotiation aggregate, references a Proposal id and one party. At most one current Approval exists per party.
- A RequestRight record is independent and is keyed by the directed Ad pair. The Negotiation aggregate holds no request-right record and no reference or pointer to it. Absence of the record means zero used rights.
- AdFacts is read from Ad via `GetAd` when needed; it is not stored. The stored Negotiation keeps Participants (user + Ad) and Proposal AdRefs (Ad + version), not live Ad states.
- Ad and Swap are external references. The Negotiation does not own their state.

### Invariants

- Only one active Proposal exists. Each party has at most one approval for it. Approvals are explicit; there is no implicit approval by the author of a Proposal.
- A directed Ad pair has three request rights. A request consumes one. Acceptance deletes only the accepted direction's record. The reverse direction is a different record.
- Only one non-terminal negotiation exists for an unordered Ad pair. This one-open rule is separate from the directed request-right records.
- A new request targets a Published Ad in the same city as the requester's Ad (Phase 1 single-city scope). The requester's own Ad may be Published or Hidden. A Published or Hidden target may be accepted; a Locked or Closed target/requester makes Accept fail and closes the negotiation (`Cancelled(Transferred)`). A Suspended Ad cannot be requested or accepted.
- The requester and the target must be different users. A user cannot request against the same Ad or a second Ad they own.
- A Closed Ad closes all its related negotiations. No new request and no Accept can use a Closed Ad.
- The Ads are locked only after both parties approve the same Proposal and the lock succeeds. Lock outcomes (`lock succeeds`, `AlreadyLocked`, `VersionChanged`) apply only while `WaitingForLock` and only if the callback matches the current `activeProposal.id`. When the lock succeeds, the winning negotiation is `Agreed`; every other `Pending`, `Active`, or `WaitingForLock` negotiation on either Ad is `Closed(Cancelled(Transferred))`.
- `Closed` is terminal and never reopens. `Agreed` is non-terminal until the Swap outcome.
- Only the two participants act on a negotiation. The target owner accepts or declines; either participant revises, approves, retracts, withdraws or reads. System actions are system-driven.

### Current Ad facts

The domain does not cache the live Ad state. When a command or lock refusal needs live Ad data, Deal calls `Ad.GetAd` for the required Ad(s). `AdFacts` is an input snapshot, not a stored part of the Negotiation.

| Trigger | Current Ad facts needed |
|---|---|
| `RequestNegotiation` | requester: `ownerId`, `cityId`, `state`, `version`; target: `ownerId`, `cityId`, `state`, `version` |
| `AcceptNegotiation` | requester: `state`, `version`; target: `state`, `version` |
| lock refusal `VersionChanged` | Swap/Deal calls `Ad.GetAd` on both Ads (since `ClaimLockResponse` returns only `success` and `refusal_reason`) to obtain current `version`s |
| all other commands and events | none; use the stored negotiation, the event payload or the lock result |

The request uses the owner ids to verify ownership and different users, `cityId` to enforce Phase 1 same-city matching, the states to enforce Published/Hidden/Locked/Suspended/Closed, and the versions for Proposal v1. The target participant's user is the target Ad's owner. Accept checks both Ads' states (closing on `Locked`/`Closed`, rejecting on `Suspended`) and rebases if either Ad's version already advanced ahead of the active Proposal; the owner ids and participants are already stored.

## 4. Proposal, Terms, Approval and Agreement

### Proposal

`Proposal` is an entity owned by the Negotiation aggregate. It is immutable: a change creates a new Proposal with a new id; an existing Proposal is never edited.

A Proposal contains both Ad versions and the Terms. The initial Proposal v1 (`changeReason = Initial`) is created by a request:

- both delivery methods are `InPersonOrCourier`;
- the price difference is zero (`0 IRT`);
- there is no approval.

A user revision (`ReviseProposal`, either participant, only in `Active`) validates the new Terms, creates a new Proposal (`changeReason = UserRevised`) with the new Terms and the previous Ad versions. Both approvals are cleared; both parties must approve again. The revision extends `lastActivityAt` (and `expiresAt`).

A system rebase (`RebaseProposal`) reacts to an Ad version change (from `AdEdited`, `AcceptNegotiation` seeing a newer `AdFacts.version`, or `ClaimLock` `VersionChanged`). It creates a new Proposal (`changeReason = AdChanged`) with the current Ad version and the same Terms. Both approvals are cleared, including the approval of the Ad owner who edited. It does not extend `lastActivityAt`. In `Pending` and `Active` the state stays the same; in `WaitingForLock` it returns to `Active` and resumes `expiresAt` from `min(lastActivityAt + 3 days, absoluteDeadline)`.

Only the active Proposal is kept while it is valid. When `AgreementReached` is reached, the active Proposal is frozen and is the agreed Proposal. Invalidated Proposals are not retained. Not approving a revision, revising again or withdrawing covers rejection.

Each Ad version creates a separate new Proposal.

### Terms

Terms is a value object inside a Proposal, never a direct field of the Negotiation root.

- `requesterDelivery` and `targetDelivery` are the handover methods for the requester's and target's legs. Both must be `Locker` or `InPersonOrCourier` (`Unspecified` is rejected).
- `priceDifference.amount` is signed. Positive means the requester pays the target; negative reverses it; zero means no payment.
- `priceDifference.currency` must be `"IRT"` in this design (missing or other currencies are rejected). Money is settled outside the system.

### Approval

`Approval` is an entity with identity `(proposalId, party)`, not a value object. It has a lifecycle: it is created when a party approves the active Proposal, removed when the party retracts, and can be created again. A proposal's approvals are reset whenever a new Proposal is created.

- A party has at most one current approval.
- Approvals only count for the active Proposal.
- A stale approval for an older Proposal never becomes current.
- Repeated `ApproveProposal` by the same party on the same active `proposalId` is an idempotent no-op: it returns the current Negotiation without extending the clock or emitting a duplicate `ProposalApproved`.
- When both parties approve the same active Proposal, `AgreementReached` is reached: the Proposal is frozen, the negotiation moves to `WaitingForLock`, and `expiresAt` is cleared (clocks stop).

### Agreement

Agreement is not a separate entity or aggregate. It is the frozen active Proposal after both parties approve it. `AgreementReached` is the transition that freezes the Proposal and hands it to the Swap flow; `Agreed` is the later state after the lock succeeds and while the Swap outcome is pending.

## 5. Request rights and the one-open rule

### RequestRight record

`RequestRight` is a separate record, not part of the Negotiation aggregate. It is keyed by the directed pair `(requesterAdId, targetAdId)` and stores the number of used rights.

- Absence of the record means zero used.
- The first successful request creates the record with `used = 1`.
- Every further successful request increments it atomically in the same transaction as opening the Negotiation (`INSERT ... ON CONFLICT ... DO UPDATE SET used = used + 1 WHERE used < 3`).
- `used = 3` means no rights. The request is rejected; no negotiation and no event are created.
- Decline, withdrawal and expiry do not refund a right.
- A system cancellation before acceptance (including when `AcceptNegotiation` sees `Locked`) refunds one right. If the result is zero, delete the record.
- A system cancellation after acceptance does not refund.
- Acceptance deletes only the accepted direction's record. The reverse direction is untouched.
- When either Ad is `Closed` (via `AdClosed` or observed by `AcceptNegotiation`), delete the request-right records for both directions involving that Ad.
- The Negotiation aggregate never stores the record, its id or a reference to it.

### One-open rule

At most one negotiation may be non-terminal for an unordered Ad pair. The non-terminal states are `Pending`, `Active`, `WaitingForLock` and `Agreed`. The rule is undirected: a negotiation from Ad A to Ad B blocks a request from B to A as well.

In PostgreSQL, enforce the one-open invariant under concurrent `A -> B` and `B -> A` requests using canonical pair columns `(least(requester_ad_id, target_ad_id), greatest(requester_ad_id, target_ad_id))` with a partial unique index covering non-terminal states (`Pending`, `Active`, `WaitingForLock`, `Agreed`).

The one-open rule is separate from the directed request-right records:

- A request is rejected while an unordered-pair negotiation is non-terminal (consuming no right).
- Once that negotiation is `Closed`, a new request is allowed if the requested direction still has a right and the target state allows it.
- The reverse direction's rights are not affected by a negotiation in the other direction.
- A request's right consumption is not a reference stored on the Negotiation.

## 6. Commands and state transitions

```text
  RequestNegotiation
         |
         v
   +-----------+   AcceptNegotiation    +--------+
   |  Pending  | ---------------------> | Active |<--+
   +-----------+                        +--------+   |
     |   |   |                            |   |      | RebaseProposal
     |   |   +--- DeclineNegotiation      |   |      | (AdEdited /
     |   |        -> Closed(Declined)     |   |      |  VersionChanged)
     |   |                                |   |      |
     |   +------- Withdraw / Expire /     |   |      |
     |            Cancel                  |   |      |
     |            -> Closed(...)          |   |      |
     |                                    |   |      |
     |   (Withdraw / Expire / Cancel) <---+   | Both ApproveProposal
     |                                        v
     |                              +----------------+
     |                              | WaitingForLock |
     |                              +----------------+
     |                                |       |
     |               AlreadyLocked /  |       | lock succeeds
     |               Cancel / AdClosed|       v
     |                                |   +--------+
     |                                |   | Agreed |
     |                                |   +--------+
     |                                |     |     |
     |                                v     v     | SwapCompleted /
     +-----------------------------> Closed(...)  | AdClosed (winner)
                                       (Terminal) <-+
```

### Transitions

| From | Trigger | To | Outcome |
|---|---|---|---|
| — | `RequestNegotiation` | `Pending` | `NegotiationOpened`; one right consumed; Proposal v1 (`Initial`) |
| `Pending` | `AcceptNegotiation` | `Active` | `NegotiationAccepted` (after any `ProposalRevised(AdChanged)` rebase if `AdFacts` version already jumped); accepted direction's right record deleted; clock extended |
| `Pending` | `AcceptNegotiation` when either Ad is `Locked`/`Closed` | `Closed(Cancelled(Transferred))` | `NegotiationCancelled`; pre-acceptance refund if `Locked`, or rights deleted for `Closed` Ad; commit before returning `FAILED_PRECONDITION` |
| `Pending` | `DeclineNegotiation` | `Closed(Declined)` | `NegotiationDeclined`; pair freed; right not refunded |
| `Pending`, `Active` | `WithdrawNegotiation` | `Closed(Withdrawn)` | `NegotiationWithdrawn`; pair freed; right not refunded |
| `Pending`, `Active` | `ExpireNegotiation` | `Closed(Expired)` | `NegotiationExpired`; pair freed; right not refunded |
| `Pending`, `Active`, `WaitingForLock` | system `CancelNegotiation` | `Closed(Cancelled(reason))` | `NegotiationCancelled`; refund only if `Pending` |
| `Active` | `ReviseProposal` | `Active` | `ProposalRevised(UserRevised)`; new Proposal; approvals cleared; clock extended |
| `Pending`, `Active` | `RebaseProposal` from `AdEdited` | same state | `ProposalRevised(AdChanged)`; new Proposal; approvals cleared; no clock extension |
| `WaitingForLock` | `RebaseProposal` from `AdEdited` or `VersionChanged` (matching `proposalId`) | `Active` | `ProposalRevised(AdChanged)` per changed Ad; both approve again; `expiresAt` resumes without extending `lastActivityAt` |
| `Active` | `ApproveProposal` | `Active` or `WaitingForLock` | `ProposalApproved` (no-op if duplicate by same party); when both approve, `AgreementReached` and `expiresAt` unset |
| `Active` | `RetractApproval` | `Active` | `ApprovalRetracted`; approval removed; no clock extension |
| `WaitingForLock` | lock succeeds (matching `proposalId`) | `Agreed` | `swapId` recorded (no new Negotiation event for winner); every other `Pending`/`Active`/`WaitingForLock` negotiation on either Ad `CancelNegotiation(Transferred)` |
| `WaitingForLock` | lock refused `AlreadyLocked` (matching `proposalId`) | `Closed(Cancelled(Transferred))` | `NegotiationCancelled`; no refund |
| `WaitingForLock` | lock timeout | `WaitingForLock` | no state change; Swap retries |
| `Agreed` | `SwapCompleted` | `Closed(Agreed)` | terminal (no new Negotiation event); no reopen |
| `Agreed` | `SwapCancelled` | `Closed(Cancelled(SwapCancelled))` | `NegotiationCancelled`; terminal; no reopen |
| `Agreed` | `AdClosed` matching its `swapId` | `Closed(Agreed)` | idempotent confirmation (no new Negotiation event); cleanup |
| `Pending`, `Active`, `WaitingForLock`, `Agreed` (non-matching) | `AdClosed` | `Closed(Cancelled(Transferred))` | `NegotiationCancelled`; delete all rights involving closed Ad |
| `Closed(...)` | any command or event | unchanged | terminal; no further command; ignore events |

### Trigger and action map

This is the complete current trigger set. A trigger outside this table does not change a negotiation. For public user RPCs, non-participants are rejected with `NOT_FOUND` (to avoid leaking negotiation existence), invalid arguments with `INVALID_ARGUMENT`, invalid state/rights/Ad state with `FAILED_PRECONDITION`, and Ad service outages with `UNAVAILABLE`.

| Trigger | Kind | Valid state or input | Action | Otherwise |
|---|---|---|---|---|
| `RequestNegotiation` | user | no existing non-terminal pair; both current `AdFacts` present; owner/same-city/state checks pass; versions captured; `used < 3` | create `Pending`, Proposal v1 (`Initial`); consume directed right | reject; no negotiation, event or right |
| `AcceptNegotiation` | target user | `Pending`; both current Ad states `Published`/`Hidden` | rebase if `AdFacts` version jumped; `Active`; extend clock; delete accepted direction's right record; emit `NegotiationAccepted` | if `Locked`/`Closed`: commit `Closed(Cancelled(Transferred))` + `NegotiationCancelled` + right refund/delete, then reject; if `Suspended` or wrong state/actor: reject without closing |
| `DeclineNegotiation` | target user | `Pending` | `Closed(Declined)` | reject |
| `WithdrawNegotiation` | either user | `Pending` or `Active` | `Closed(Withdrawn)` | reject, including `WaitingForLock`/`Agreed` |
| `ReviseProposal` | either user | `Active`; current `proposalId`; valid `Terms` (non-`UNSPECIFIED` delivery, `currency == "IRT"`) | new Proposal with new Terms; clear approvals; extend clock | reject |
| `ApproveProposal` | either user | `Active`; current `proposalId` | if already approved by actor: idempotent no-op; else create Approval, extend clock, emit `ProposalApproved`, and if both approved -> `WaitingForLock` + clear `expiresAt` + emit `AgreementReached` | reject |
| `RetractApproval` | either user | `Active`; current `proposalId`; approval exists | remove the Approval; update `updatedAt`; do not extend `lastActivityAt` | reject |
| `ExpireNegotiation` | system | `Pending` or `Active`; `expiresAt <= now` | `Closed(Expired)` | ignore |
| `CancelNegotiation` | system | `Pending`, `Active`, or `WaitingForLock` | `Closed(Cancelled(reason))`; refund only in `Pending` | ignore |
| lock success | Swap result | `WaitingForLock`; matching `proposalId` | `Agreed`; record `swapId`; cancel every other `Pending`/`Active`/`WaitingForLock` pair negotiation (`Transferred`) | ignore |
| lock `AlreadyLocked` | Swap result | `WaitingForLock`; matching `proposalId` | `Closed(Cancelled(Transferred))`; no refund | ignore |
| lock `VersionChanged` | Swap result | `WaitingForLock`; matching `proposalId`; fetch current versions via `Ad.GetAd` | rebase per Ad whose current version exceeds active Proposal; return to `Active`; both approve again; no `lastActivityAt` extension | ignore |
| lock timeout | Swap result | `WaitingForLock` | remain; Swap retries | ignore |
| `AdEdited` | Ad event | `Pending`/`Active`/`WaitingForLock`; involved Ad; newer version | rebase with new version and same Terms; clear approvals; `WaitingForLock` -> `Active`; no `lastActivityAt` extension | ignore: `Agreed`/`Closed`, older/equal version, other Ad |
| `AdClosed` | Ad event | any state of a negotiation involving the Ad; request-right records may exist without an open negotiation | winner: `Closed(Agreed)`; otherwise non-terminal: `Closed(Cancelled(Transferred))`; delete every request-right record involving the Ad; no new request | already `Closed`: no state change; cleanup is idempotent |
| `SwapCompleted` | Swap event | `Agreed` | `Closed(Agreed)` | ignore |
| `SwapCancelled` | Swap event | `Agreed` | `Closed(Cancelled(SwapCancelled))` | ignore |
| `GetNegotiation` / `ListNegotiations` | user query | participant | no state or clock change | reject non-participant with `NOT_FOUND` |

### Requests and responses

```text
on RequestNegotiation(requesterUserId, requesterAdId, targetAdId):
  requesterAd = load current AdFacts(requesterAdId)   // via Ad.GetAd
  targetAd = load current AdFacts(targetAdId)         // via Ad.GetAd
  require requesterAd.ownerId == requesterUserId
  require targetAd.ownerId != requesterUserId
  require requesterAdId != targetAdId
  require requesterAd.cityId == targetAd.cityId
  require targetAd.state == Published
  require requesterAd.state in {Published, Hidden}
  require no non-terminal negotiation for unorderedPair(requesterAdId, targetAdId)
  right = RequestRight(requesterAdId, targetAdId) or used = 0
  require right.used < 3
  right.used += 1; create or update the record atomically
  create Negotiation(
    state = Pending,
    requester = Participant(requesterUserId, requesterAdId),
    target = Participant(targetAd.ownerId, targetAdId),
    openedAt = now,
    lastActivityAt = now,
    updatedAt = now,
    absoluteDeadline = now + 30 days,
    expiresAt = now + 3 days,
    activeProposal = Proposal v1 with
      AdRef(requesterAdId, requesterAd.version),
      AdRef(targetAdId, targetAd.version),
      default Terms (InPersonOrCourier, InPersonOrCourier, 0 IRT),
      changeReason = Initial)
  emit NegotiationOpened
```

```text
on AcceptNegotiation(negotiationId, actorUserId):
  n = load negotiation
  require actorUserId == n.target.userId
  require n.state == Pending
  requesterAd = load current AdFacts(n.requester.adId)   // via Ad.GetAd
  targetAd = load current AdFacts(n.target.adId)         // via Ad.GetAd
  if targetAd.state in {Locked, Closed} or requesterAd.state in {Locked, Closed}:
    n.close(Cancelled(Transferred))
    if targetAd.state == Closed: delete all RequestRight rows for targetAd.adId
    if requesterAd.state == Closed: delete all RequestRight rows for requesterAd.adId
    if targetAd.state != Closed and requesterAd.state != Closed:
      refund one right in RequestRight(n.requester.adId, n.target.adId)
    emit NegotiationCancelled(Transferred)
    commit transaction before returning FAILED_PRECONDITION
    return rejected (FAILED_PRECONDITION)
  require targetAd.state in {Published, Hidden}          // Suspended rejects without closing
  require requesterAd.state in {Published, Hidden}
  if requesterAd.version > n.activeProposal.requesterAd.version:
    rebase activeProposal to requesterAd.version (AdChanged), emit ProposalRevised
  if targetAd.version > n.activeProposal.targetAd.version:
    rebase activeProposal to targetAd.version (AdChanged), emit ProposalRevised
  n.state = Active
  n.lastActivityAt = now
  n.updatedAt = now
  n.expiresAt = min(now + 3 days, n.absoluteDeadline)
  delete RequestRight(n.requester.adId, n.target.adId)   // accepted direction only
  emit NegotiationAccepted
```

An `Accept` of a `Locked` or `Closed` Ad commits the `Closed(Cancelled(Transferred))` state, right cleanup/refund, and `NegotiationCancelled` outbox write before returning `FAILED_PRECONDITION` (so unit-of-work error rollback does not erase the closure). A `Suspended` Ad rejects `AcceptNegotiation` without cancelling as `Transferred`. A `Hidden` target is valid for an existing negotiation; only a new request requires a `Published` target.

```text
on DeclineNegotiation(negotiationId, actorUserId):
  require actorUserId == target.userId
  require state == Pending
  close(Declined); emit NegotiationDeclined

on WithdrawNegotiation(negotiationId, actorUserId):
  require actorUserId in {requester.userId, target.userId}
  require state in {Pending, Active}
  close(Withdrawn, actorUserId); emit NegotiationWithdrawn
```

Decline, withdrawal and expiry free the unordered pair but do not refund the request-right record.

### Revision and approval

```text
on ReviseProposal(negotiationId, proposalId, actorUserId, newTerms):
  require actorUserId in {requester.userId, target.userId}
  require state == Active
  require proposalId == activeProposal.id
  require newTerms.requesterDelivery in {Locker, InPersonOrCourier}
  require newTerms.targetDelivery in {Locker, InPersonOrCourier}
  require newTerms.priceDifference.currency == "IRT"
  activeProposal = new Proposal(activeProposal Ads, newTerms, UserRevised)
  clear all approvals
  lastActivityAt = now
  updatedAt = now
  expiresAt = min(now + 3 days, absoluteDeadline)
  emit ProposalRevised(actorUserId)
```

```text
on RebaseProposal(negotiationId, adId, version):
  require state in {Pending, Active, WaitingForLock}
  require adId in {requester.adId, target.adId}
  require version > activeProposal.versionFor(adId)
  activeProposal = new Proposal(Ad versions with the new version, same Terms, AdChanged)
  clear all approvals
  updatedAt = now
  if state == WaitingForLock:
    state = Active
    expiresAt = min(lastActivityAt + 3 days, absoluteDeadline)
  // Pending keeps openedAt + 3d; Active keeps min(lastActivityAt + 3d, absoluteDeadline)
  emit ProposalRevised(changedAdId = adId)
```

An `AdEdited` event for an Ad that is not part of the negotiation, for a version at or below the active Proposal, or after `Closed` is ignored. An `AdEdited` while `Agreed` is ignored; the Ad is part of the locked pair.

```text
on ApproveProposal(negotiationId, proposalId, actorUserId):
  require actorUserId in {requester.userId, target.userId}
  require state == Active
  require proposalId == activeProposal.id
  if actor already has Approval for activeProposal.id:
    return current negotiation   // idempotent no-op: no clock extension, no event
  create Approval(proposalId, party(actorUserId))
  lastActivityAt = now
  updatedAt = now
  expiresAt = min(now + 3 days, absoluteDeadline)
  emit ProposalApproved
  if both parties have an Approval for activeProposal:
    freeze activeProposal; state = WaitingForLock; expiresAt = null
    emit AgreementReached
    hand frozen snapshot to Swap for ClaimLock

on RetractApproval(negotiationId, proposalId, actorUserId):
  require actorUserId in {requester.userId, target.userId}
  require state == Active
  require proposalId == activeProposal.id
  require actor has an Approval for activeProposal.id
  remove the actor's Approval
  updatedAt = now              // do not move lastActivityAt or expiresAt
  emit ApprovalRetracted
```

### Expiry and system cancellation

```text
on ExpireNegotiation(negotiationId):
  require state in {Pending, Active}
  require expiresAt <= now
  close(Expired); emit NegotiationExpired   // request-right record unchanged

on CancelNegotiation(negotiationId, reason):
  require state in {Pending, Active, WaitingForLock}
  if state == Pending: refund one right in the directed pair record (delete if zero)
  close(Cancelled(reason)); emit NegotiationCancelled
```

A post-acceptance cancellation does not refund. A negotiation in `WaitingForLock` or `Agreed` is not expired and is not voluntarily withdrawn; its exit is the lock result or the Swap outcome.

## 7. Ad and Swap interactions

### Target states

| State | New request target | Existing negotiation can Accept | Lock can use it |
|---|---|---|---|
| `Published` | yes | yes | yes |
| `Hidden` | no | yes | yes |
| `Locked` | no | no: fail and close `Closed(Cancelled(Transferred))` | only if the caller owns the lock and the versions match |
| `Suspended` | no | no: reject without closing (Phase 2 `AdSuspended` cancels non-agreed) | no (`AlreadyLocked` refusal) |
| `Closed` | no | no: fail and close `Closed(Cancelled(Transferred))` | no |

The requester's own Ad may be `Published` or `Hidden`. It may not be `Locked`, `Suspended`, or `Closed`. A `Closed` Ad is terminal and closes all its related negotiations.

### Agreement and lock

1. Both parties approve the same active Proposal. The negotiation moves to `WaitingForLock`, clears `expiresAt`, and writes `AgreementReached` to Deal's transactional outbox; the agreement is tentative and the Ads are not locked.
2. Swap starts the lock flow and calls `ClaimLock` on the Ad service with `swapId` and both `(adId, version)` pairs.
3. Because `ad.events` does not publish `ExclusiveLockRejected` and `ClaimLockResponse` returns only `(success, refusal_reason)`, Swap reports the lock result (keyed by `negotiationId` and `proposalId`) back to Negotiation inside Deal:
   - **Lock success** (matching `WaitingForLock` and `activeProposal.id`):
     - both Ads become `Locked` in Ad;
     - the winner moves to `Agreed`, clears `expiresAt`, and records `swapId` (no new Negotiation event for the winner);
     - every other `Pending`, `Active`, or `WaitingForLock` negotiation involving either Ad runs `CancelNegotiation(..., Transferred)` (refunding a right only for `Pending` ones);
     - no new request can use either Ad; a locked target cannot be accepted;
     - only the winner remains non-terminal on that pair.
   - **`AlreadyLocked`** (matching `WaitingForLock` and `activeProposal.id`): the losing negotiation becomes `Closed(Cancelled(Transferred))`. It is after acceptance, so the request-right record is not refunded. The item is unavailable and the pair is freed.
   - **`VersionChanged`** (matching `WaitingForLock` and `activeProposal.id`): Swap/Deal calls `Ad.GetAd` on both Ads to get their current versions and runs `RebaseProposal` for each Ad whose current version exceeds the Proposal's version, returning to `Active` with `expiresAt = min(lastActivityAt + 3 days, absoluteDeadline)`. Both parties must approve again; `lastActivityAt` is not extended.
   - **Lock timeout**: a timeout is not a rejection. The negotiation remains `WaitingForLock` and Swap retries `ClaimLock` with backoff. There is no expiry or voluntary withdrawal in this state. (The Phase 1 sweeper only nudges stalled `AgreementReached` delivery without cancelling `WaitingForLock`; see [outbox-and-sweepers.md](../guidelines/outbox-and-sweepers.md).)

### After the lock

- `SwapCompleted`: the winner becomes `Closed(Agreed)` (no new Negotiation event). The Swap/Ad side closes both Ads and emits `AdClosed`; the negotiation treats `AdClosed` as an idempotent confirmation and cleanup. No negotiation reopens.
- `SwapCancelled`: the winner becomes `Closed(Cancelled(SwapCancelled))` and emits `NegotiationCancelled`. The Swap/Ad side releases the lock and the Ads return to their previous `Published`/`Hidden` state; the Ad is not closed. No negotiation reopens; a later request is a new negotiation, subject to the target, same-city, one-open, and request-right rules.
- `AdClosed` for the winner's `Ad` after `SwapCompleted` does not change the already terminal `Closed(Agreed)`. `AdClosed` for any other negotiation involving that Ad closes it as `Closed(Cancelled(Transferred))`.

### AdClosed

`AdClosed` is terminal for the Ad. For every negotiation involving that Ad:

- if the negotiation is `Agreed` and its `swapId` matches the closed Ad's swap, close `Closed(Agreed)`;
- otherwise, if it is `Pending`, `Active`, `WaitingForLock` or `Agreed`, close `Closed(Cancelled(Transferred))` and emit `NegotiationCancelled`;
- if it is already `Closed`, do nothing; the state is not reopened;
- delete every request-right record whose `requesterAdId` or `targetAdId` is the closed Ad, including records whose negotiation is already `Closed` or no longer open;
- no new request can target the Ad.

This is true for all negotiations of the Ad, not only the pair whose swap completed: one Ad may have several open pairs; all of them become terminal when the Ad closes.

### AdEdited

`AdEdited` supplies the Ad id and its new version. In `Pending` and `Active`, create a rebased Proposal with the new version and the same Terms; the state stays the same. In `WaitingForLock`, create the rebased Proposal and return to `Active` with `expiresAt = min(lastActivityAt + 3 days, absoluteDeadline)`. Clear all approvals in every case. Do not move `lastActivityAt`. Ignore a version at or below the active Proposal, ignore an event for an Ad not in the negotiation, and ignore events after `Closed` or while `Agreed`.

The lock's version check is the final authority for an Ad change that arrives after the approvals: if the Ad version no longer matches the Proposal, the lock is refused as `VersionChanged`, Deal reads current versions via `Ad.GetAd`, and the rebase rule applies.

## 8. Timers and closure

- `Pending` (before acceptance): fixed `expiresAt = openedAt + 3 days`.
- `Active` (after acceptance): `expiresAt = min(lastActivityAt + 3 days, absoluteDeadline)` where `absoluteDeadline = openedAt + 30 days`.
- Extend `lastActivityAt` (and `expiresAt`) on `AcceptNegotiation`, new `ProposalApproved`, and a user's `ReviseProposal`.
- Do not extend `lastActivityAt` on `ApprovalRetracted`, a rejected revision, a system `RebaseProposal`, chat, or viewing (`updatedAt` still updates on state/proposal/approval mutations).
- Clocks stop (`expiresAt` unset) at `AgreementReached`. There is no expiry or voluntary withdrawal in `WaitingForLock` or `Agreed`.
- When `RebaseProposal` moves `WaitingForLock` back to `Active`, `expiresAt` resumes as `min(lastActivityAt + 3 days, absoluteDeadline)` without extending `lastActivityAt` (if an Ad outage kept `WaitingForLock` beyond `lastActivityAt + 3 days`, the negotiation becomes immediately due for expiry upon returning to `Active`).
- Expiry applies only to `Pending` and `Active`; Deal's internal expiry sweeper triggers `ExpireNegotiation` when `expiresAt <= now` (see [outbox-and-sweepers.md](../guidelines/outbox-and-sweepers.md)), closing `Closed(Expired)`, freeing the unordered pair and leaving the request-right record unchanged. User commands check `state` rather than `expiresAt`, so an action arriving in the short window before the sweeper runs is still accepted.
- `Closed` is terminal (`expiresAt` unset). A new request after a closure creates a new negotiation; it does not reopen the old one.

### Reads

`GetNegotiation` and `ListNegotiations` are read-only. They do not change state or clocks. Only a participant can read a negotiation; `GetNegotiation` returns `NOT_FOUND` to non-participants so negotiation existence is not leaked, and `ListNegotiations` returns the caller's simple list. These reads have no effect on the request-right or one-open rules.

## 9. Phase 2

The following are deliberately deferred and are not part of the current model:

- pagination, filters and sorting for the negotiation list;
- pair incoming/outgoing statistics, eligibility views and read models;
- previous-Proposal rollback, approval history and a dedicated reject-revision action;
- an optional in-person/courier time window in Terms;
- `UserBlocked` and `AdSuspended`/`AdReinstated` policies;
- coalescing multiple Ad edits into one Proposal;
- admin read and admin actions on negotiations.
