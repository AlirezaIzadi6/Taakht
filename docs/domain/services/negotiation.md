# Negotiation design

## 1. Purpose and boundaries

Negotiation owns the bargaining phase of a Deal: requests, proposals, approvals, the negotiation state, and the negotiation clocks. It starts with the first request and ends when the parties agree and the Swap outcome is known, when one party withdraws or declines, or when the system expires or cancels the negotiation.

Negotiation does not own the Ad, its content or versions, the exclusive lock, Matching, chat, notifications, payments, the locker reservation or the Swap lifecycle. The Ad is the authority for the Ad state and versions. The Swap module owns the physical exchange after the agreement. A negotiation records the Ad ids and versions the parties approved; it does not keep a copy of the Ad.

No money moves through Taakht. The agreed price difference is recorded in the Terms and settled outside the system. Chat, viewing an Ad and notifications do not change a negotiation or extend its clock.

## 2. Terms

The terms follow [ubiquitous-language.md](../ubiquitous-language.md): **Deal**, **Negotiation**, **Proposal**, **Terms**, **Agreement**, **Request**, **Accept**, **Decline**, **Revise**, **Rebase**, **Approve**, **Retract**, **Withdraw**, **Expire**, **Cancel**. There is no `DealCreated`, `NegotiationStarted`, `Offer` or `Deal` event.

## 3. Domain model

The domain model has this shape. It is pseudocode, not a programming language.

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

AdFacts (current input snapshot for a command; not stored)
  adId: AdId
  ownerId: UserId
  cityId: CityId
  state: Published | Hidden | Locked | Closed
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
- AdFacts is read from Ad when a command needs it; it is not stored. The stored Negotiation keeps Participants (user + Ad) and Proposal AdRefs (Ad + version), not live Ad states.
- Ad and Swap are external references. The Negotiation does not own their state.

### Invariants

- Only one active Proposal exists. Each party has at most one approval for it. Approvals are explicit; there is no implicit approval by the author of a Proposal.
- Only one non-terminal negotiation exists for an unordered Ad pair.
- A new request targets a Published Ad in the same city as the requester's Ad. The requester's own Ad may be Published or Hidden. A Published or Hidden target may be accepted; a Locked or Closed target or requester makes Accept fail and closes the negotiation (`Cancelled(Transferred)`).
- The requester and the target must be different users. A user cannot request against the same Ad or a second Ad they own.
- A Closed Ad closes all its related negotiations. No new request and no Accept can use a Closed Ad.
- The Ads are locked only after both parties approve the same Proposal and the lock succeeds. Lock outcomes (`lock succeeds`, `AlreadyLocked`, `VersionChanged`) apply only while `WaitingForLock` and only if the callback matches the current `activeProposal.id`. When the lock succeeds, the winning negotiation is `Agreed`; every other `Pending`, `Active`, or `WaitingForLock` negotiation on either Ad is `Closed(Cancelled(Transferred))`.
- `Closed` is terminal and never reopens. `Agreed` is non-terminal until the Swap outcome.
- Only the two participants act on a negotiation. The target owner accepts or declines; either participant revises, approves, retracts, withdraws or reads. System actions are system-driven.

## 4. Proposal, Terms, Approval and Agreement

### Proposal

`Proposal` is an entity owned by the Negotiation aggregate. It is immutable: a change creates a new Proposal with a new id; an existing Proposal is never edited.

A Proposal contains both Ad versions and the Terms. The initial Proposal v1 (`changeReason = Initial`) is created by a request:

- both delivery methods are `InPersonOrCourier`;
- the price difference is zero (`0 IRT`);
- there is no approval.

A user revision (`ReviseProposal`, either participant, only in `Active`) validates the new Terms, creates a new Proposal (`changeReason = UserRevised`) with the new Terms and the previous Ad versions. Both approvals are cleared; both parties must approve again. The revision extends `lastActivityAt` (and `expiresAt`).

A system rebase (`RebaseProposal`) reacts to an Ad version change (from `AdEdited`, an accept that sees a newer `AdFacts.version`, or a lock refused as `VersionChanged`). It creates a new Proposal (`changeReason = AdChanged`) with the current Ad version and the same Terms. Both approvals are cleared, including the approval of the Ad owner who edited. It does not extend `lastActivityAt`. In `Pending` and `Active` the state stays the same; in `WaitingForLock` it returns to `Active` and resumes `expiresAt` from `min(lastActivityAt + 3 days, absoluteDeadline)`.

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

## 5. The one-open rule

At most one negotiation may be non-terminal for an unordered Ad pair. The non-terminal states are `Pending`, `Active`, `WaitingForLock` and `Agreed`. The rule is undirected: a negotiation from Ad A to Ad B blocks a request from B to A as well.

- A request is rejected while an unordered-pair negotiation is non-terminal.
- Once that negotiation is `Closed`, a new request is allowed if the target state allows it.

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

This is the complete trigger set; any trigger outside this table does not change a negotiation.

| Trigger | Actor | Preconditions (From State & Input) | Next State | Clock & Side Effects / Event |
|---|---|---|---|---|
| `RequestNegotiation` | Requester | No non-terminal unordered-pair negotiation; `requesterAd` `Published`/`Hidden` (owned by actor), `targetAd` `Published` (other owner, same `cityId`), different Ads | `Pending` | Proposal v1 (`Initial`, `InPersonOrCourier` both legs, `0 IRT`); `openedAt = lastActivityAt = updatedAt = now`; `absoluteDeadline = now + 30d`; `expiresAt = now + 3d`; emits `NegotiationOpened` |
| `AcceptNegotiation` | Target user | `Pending`; both current `AdFacts` `Published`/`Hidden` | `Active` | Rebases Proposal (`ProposalRevised(AdChanged)`) if either `AdFacts.version` jumped; extends `lastActivityAt` and `expiresAt`; emits `NegotiationAccepted` |
| `AcceptNegotiation` | Target user | `Pending`; either current `AdFacts` is `Locked` or `Closed` | `Closed(Cancelled(Transferred))` | Emits `NegotiationCancelled(Transferred)` and **rejects** the command; frees pair |
| `DeclineNegotiation` | Target user | `Pending` | `Closed(Declined)` | Unsets `expiresAt`; emits `NegotiationDeclined`; frees pair |
| `WithdrawNegotiation` | Either party | `Pending` or `Active` | `Closed(Withdrawn)` | Unsets `expiresAt`; emits `NegotiationWithdrawn`; frees pair |
| `ReviseProposal` | Either party | `Active`; matching `proposalId`; valid `Terms` (non-`Unspecified` delivery, `currency == "IRT"`) | `Active` | New Proposal (`UserRevised`) with same Ad versions and new `Terms`; clears approvals; extends `lastActivityAt` and `expiresAt`; emits `ProposalRevised(actorUserId)` |
| `RebaseProposal` (`AdEdited` / `VersionChanged`) | System | `Pending`, `Active`, or `WaitingForLock`; involved Ad with `version > activeProposal.versionFor(adId)` | `Pending` / `Active` (`WaitingForLock` -> `Active`) | New Proposal (`AdChanged`) with newer Ad version and same `Terms`; clears approvals; updates `updatedAt` without extending `lastActivityAt`; if from `WaitingForLock`, resumes `expiresAt = min(lastActivityAt + 3d, absoluteDeadline)`; emits `ProposalRevised(changedAdId)` |
| `ApproveProposal` | Either party | `Active`; matching `proposalId` | `Active` or `WaitingForLock` | Duplicate by same party is an idempotent no-op (no clock extension, no event). Otherwise records Approval, extends `lastActivityAt` and `expiresAt`, emits `ProposalApproved`; when both approve, freezes Proposal, moves to `WaitingForLock`, unsets `expiresAt`, emits `AgreementReached`, hands to Swap |
| `RetractApproval` | Either party | `Active`; matching `proposalId`; actor has an Approval | `Active` | Removes Approval; updates `updatedAt` (no `lastActivityAt` or `expiresAt` extension); emits `ApprovalRetracted` |
| `ExpireNegotiation` | System | `Pending` or `Active`; `expiresAt <= now` | `Closed(Expired)` | Unsets `expiresAt`; emits `NegotiationExpired`; frees pair |
| `CancelNegotiation` | System | `Pending`, `Active`, or `WaitingForLock` | `Closed(Cancelled(reason))` | Unsets `expiresAt`; emits `NegotiationCancelled`; frees pair |
| Lock succeeds | Swap result | `WaitingForLock`; matching `proposalId` | `Agreed` | Records `swapId` (no new Negotiation event for winner); cancels every other `Pending`/`Active`/`WaitingForLock` negotiation on either Ad (`Cancelled(Transferred)`) |
| Lock `AlreadyLocked` | Swap result | `WaitingForLock`; matching `proposalId` | `Closed(Cancelled(Transferred))` | Emits `NegotiationCancelled(Transferred)`; frees pair |
| Lock `VersionChanged` | Swap result | `WaitingForLock`; matching `proposalId`; current Ad versions | `Active` | Runs `RebaseProposal` per Ad whose current version exceeds `activeProposal` (see `RebaseProposal` row) |
| Lock timeout | Swap result | `WaitingForLock` | `WaitingForLock` | No state change; lock is retried |
| `SwapCompleted` | Swap event | `Agreed` | `Closed(Agreed)` | Terminal (no new Negotiation event); no reopen |
| `SwapCancelled` | Swap event | `Agreed` | `Closed(Cancelled(SwapCancelled))` | Emits `NegotiationCancelled(SwapCancelled)`; terminal; no reopen |
| `AdClosed` | Ad event | Any non-terminal state involving the Ad | `Closed(Agreed)` (if `Agreed` with matching `swapId`) or `Closed(Cancelled(Transferred))` | Idempotent cleanup on `Closed`; emits `NegotiationCancelled(Transferred)` for non-winner; blocks new requests |
| `GetNegotiation` / `ListNegotiations` | Participant | Caller is `requester.userId` or `target.userId` | Unchanged | Read-only; no state or clock change |

### Edge rules and rejection behaviour

- **Non-participants and invalid commands:** Any user command or query from a non-participant is rejected without revealing whether the negotiation exists. Invalid input, invalid state (including `WithdrawNegotiation` in `WaitingForLock` or `Agreed`), or invalid Ad state is rejected without side effects (except `AcceptNegotiation` on a `Locked`/`Closed` Ad, which closes the negotiation first).
- **Ignored events:** `AdEdited` for an unrelated Ad, for `version <= activeProposal`, or while `Agreed` or `Closed` is ignored. `ExpireNegotiation` in `WaitingForLock`, `Agreed`, or `Closed` is ignored; stale lock callbacks (`proposalId != activeProposal.id` or state != `WaitingForLock`) are ignored.
- **Terminal state:** `Closed(...)` is strictly terminal and never reopens; any later command is rejected and any later event is ignored.

## 7. Ad and Swap interactions

### Target states

| State | New request target | Existing negotiation can Accept | Lock can use it |
|---|---|---|---|
| `Published` | yes | yes | yes |
| `Hidden` | no | yes | yes |
| `Locked` | no | no: fail and close `Closed(Cancelled(Transferred))` | only if the caller owns the lock and the versions match |
| `Closed` | no | no: fail and close `Closed(Cancelled(Transferred))` | no |

The requester's own Ad may be `Published` or `Hidden`. It may not be `Locked` or `Closed`. A `Closed` Ad is terminal and closes all its related negotiations.

### Agreement and lock

1. Both parties approve the same active Proposal. The negotiation moves to `WaitingForLock`, clears `expiresAt`, and emits `AgreementReached`; the agreement is tentative and the Ads are not locked.
2. Swap starts the lock flow by asking the Ad service to claim both Ads at the versions the parties approved.
3. The lock result is reported back to Negotiation, keyed by `negotiationId` and `proposalId`, so a result for an older Proposal is ignored:
   - **Lock success** (matching `WaitingForLock` and `activeProposal.id`):
     - both Ads become `Locked` in Ad;
     - the winner moves to `Agreed`, clears `expiresAt`, and records `swapId` (no new Negotiation event for the winner);
     - every other `Pending`, `Active`, or `WaitingForLock` negotiation involving either Ad runs `CancelNegotiation(..., Transferred)`;
     - no new request can use either Ad; a locked target cannot be accepted;
     - only the winner remains non-terminal on that pair.
   - **`AlreadyLocked`** (matching `WaitingForLock` and `activeProposal.id`): the losing negotiation becomes `Closed(Cancelled(Transferred))`. The item is unavailable and the pair is freed.
   - **`VersionChanged`** (matching `WaitingForLock` and `activeProposal.id`): the current Ad versions are read and `RebaseProposal` runs for each Ad whose current version exceeds the Proposal's version, returning to `Active` with `expiresAt = min(lastActivityAt + 3 days, absoluteDeadline)`. Both parties must approve again; `lastActivityAt` is not extended.
   - **Lock timeout**: a timeout is not a rejection. The negotiation remains `WaitingForLock` and the lock is retried. There is no expiry or voluntary withdrawal in this state.

### After the lock

- `SwapCompleted`: the winner becomes `Closed(Agreed)` (no new Negotiation event). The Swap/Ad side closes both Ads and emits `AdClosed`; the negotiation treats `AdClosed` as an idempotent confirmation and cleanup. No negotiation reopens.
- `SwapCancelled`: the winner becomes `Closed(Cancelled(SwapCancelled))` and emits `NegotiationCancelled`. The Swap/Ad side releases the lock and the Ads return to their previous `Published`/`Hidden` state; the Ad is not closed. No negotiation reopens; a later request is a new negotiation, subject to the target, same-city, and one-open rules.
- `AdClosed` for the winner's `Ad` after `SwapCompleted` does not change the already terminal `Closed(Agreed)`. `AdClosed` for any other negotiation involving that Ad closes it as `Closed(Cancelled(Transferred))`.

### AdClosed

`AdClosed` is terminal for the Ad. For every negotiation involving that Ad:

- if the negotiation is `Agreed` and its `swapId` matches the closed Ad's swap, close `Closed(Agreed)`;
- otherwise, if it is `Pending`, `Active`, `WaitingForLock` or `Agreed`, close `Closed(Cancelled(Transferred))` and emit `NegotiationCancelled`;
- if it is already `Closed`, do nothing; the state is not reopened;
- no new request can target the Ad.

This is true for all negotiations of the Ad, not only the pair whose swap completed: one Ad may have several open pairs; all of them become terminal when the Ad closes.

### AdEdited

`AdEdited` supplies the Ad id and its new version. In `Pending` and `Active`, create a rebased Proposal with the new version and the same Terms; the state stays the same. In `WaitingForLock`, create the rebased Proposal and return to `Active` with `expiresAt = min(lastActivityAt + 3 days, absoluteDeadline)`. Clear all approvals in every case. `lastActivityAt` is not moved. A version at or below the active Proposal, an event for an Ad not in the negotiation, and events after `Closed` or while `Agreed` are ignored.

The lock's version check is the final authority for an Ad change that arrives after the approvals: if the Ad version no longer matches the Proposal, the lock is refused as `VersionChanged` and the rebase rule applies.

## 8. Timers and closure

- `Pending` (before acceptance): fixed `expiresAt = openedAt + 3 days`.
- `Active` (after acceptance): `expiresAt = min(lastActivityAt + 3 days, absoluteDeadline)` where `absoluteDeadline = openedAt + 30 days`.
- `lastActivityAt` (and `expiresAt`) is extended by `AcceptNegotiation`, a new `ProposalApproved`, and a user's `ReviseProposal`.
- `lastActivityAt` is not extended by `ApprovalRetracted`, a rejected revision, a system `RebaseProposal`, chat, or viewing (`updatedAt` still changes on state, proposal and approval mutations).
- Clocks stop (`expiresAt` unset) at `AgreementReached`. There is no expiry or voluntary withdrawal in `WaitingForLock` or `Agreed`.
- When `RebaseProposal` moves `WaitingForLock` back to `Active`, `expiresAt` resumes as `min(lastActivityAt + 3 days, absoluteDeadline)` without extending `lastActivityAt` (if an Ad outage kept `WaitingForLock` beyond `lastActivityAt + 3 days`, the negotiation becomes immediately due for expiry upon returning to `Active`).
- Expiry applies only to `Pending` and `Active`. When `expiresAt` has passed, the system closes the negotiation as `Closed(Expired)`, freeing the unordered pair. A command that arrives before the expiry is still processed.
- `Closed` is terminal (`expiresAt` unset). A new request after a closure creates a new negotiation; it does not reopen the old one.

### Reads

`GetNegotiation` and `ListNegotiations` are read-only. They do not change state or clocks. Only a participant can read a negotiation; a non-participant learns nothing about whether it exists, and `ListNegotiations` returns the caller's simple list. These reads have no effect on the one-open rule.

## 9. Phase 2

The following are deliberately deferred and are not part of the current model:

- the request-right cap (three requests per directed Ad pair, with its refund and deletion rules);
- pagination, filters and sorting for the negotiation list;
- pair incoming/outgoing statistics, eligibility views and read models;
- previous-Proposal rollback, approval history and a dedicated reject-revision action;
- an optional in-person/courier time window in Terms;
- `UserBlocked` and `AdSuspended`/`AdReinstated` policies;
- coalescing multiple Ad edits into one Proposal;
- the locker eligibility check (KYC and a payment method at the partner) before a locker leg is agreed;
- admin read and admin actions on negotiations.
