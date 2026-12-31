# Ubiquitous Language

This document defines the standard, agreed vocabulary of the Taakht system, following Domain-Driven Design, so that all architecture documents, domain models, C# and Go code, variable names and database tables use the same terms without ambiguity.

---

## 1. High-level terms: containers and phases of a deal

| Term | Kind | Precise definition |
|---|---|---|
| **Deal** | Bounded Context / Service | The largest container of a deal in Taakht, implemented as a Modular Monolith in .NET. It contains both the negotiation phase (Negotiation) and the physical exchange (Swap). There is no event called `DealCreated`; the name is only an architectural boundary. |
| **Negotiation** | Module / Aggregate Root | The first phase of a Deal: the human world of bargaining, changing minds and uncertainty. It starts with the first request and ends with agreement and Swap outcome, decline, withdrawal, expiry, or cancellation. See [negotiation.md](services/negotiation.md). |
| **Swap** | Module / Aggregate Root | The second phase of a Deal: the definite, physical and logistical world. It starts when `AgreementReached` is emitted and becomes binding only once the exclusive lock (`ExclusiveLockAcquired`) is acquired, so a Swap that never gets the lock is discarded. It records the evidence (**Audit Vault**) and relays the locker-fee payment. See [swap.md](services/swap.md). |

---

## 2. Entities and documents inside a negotiation

| Term | Kind | Precise definition |
|---|---|---|
| **Ad** | Aggregate Root | The persistent advertisement of an item in the Ad service, with a stable id and immutable versions (`AdVersion`). It has an "I have" side (required: a category, which can be very general, and the neighbourhood of the item; optional: description and photo references, e.g. CDN image URLs or asset keys) and an "I want" side (a Criteria, all optional). An Ad belongs to one city. (Category-specific claim checklists and the 10-negotiation cap are postponed to later phases; see [parked-ideas.md](../product/parked-ideas.md).) See [ad.md](services/ad.md) and [matching.md](services/matching.md). |
| **Criteria** | Value Object | What someone is looking for: categories (empty means any), neighbourhoods of the city (empty means the whole city) and an optional maximum distance (2, 5 or 10 km); no value or price in the first version. Inside an Ad it is the "I want" side and is stored with the Ad; in a search it is ad-hoc, not stored, and passed directly to the Matching index. |
| **Proposal** | Entity / Snapshot | An immutable snapshot entity owned by the Negotiation aggregate. A Proposal has three components: `(requester AdRef + target AdRef + Terms)`. It is immutable; any change to the Ads or the Terms invalidates the current Proposal and a new Proposal is created. |
| **Terms** | Value Object | The logistics details and the agreed price difference inside a Proposal: the delivery method for each leg (locker or in person/courier) and the agreed price difference, settled outside the system. |
| **Agreement** | Domain Concept / Event | The final, frozen version of a proposal approved by both parties (`AgreementReached`). It is not an independent entity but the transition of the active proposal into a binding agreement and the input of the Swap module. |

---

## 3. Entities and documents inside a swap

| Term | Kind | Precise definition |
|---|---|---|
| **Audit Vault** | Value Object | The immutable snapshot inside a Swap of what the parties agreed: the Proposal id, both Ad refs with their versions, both delivery methods and the price difference. It is the evidence of the agreement and never changes after the Swap is created. |
| **Locker Leg** | Entity | One party's side of a locker handover inside a Swap: the user, the reservation with the locker partner, the payment link and the payment state. A Swap has one Locker Leg per party whose agreed delivery method is locker, so none, one or two. |
| **Locker Fee** | Domain Concept | The fee a party pays the locker partner for their own leg, paid directly to the partner and never through Taakht. Non-payment within the payment deadline is what makes a Swap fail. |
| **Payment Deadline** | Domain Concept | The one-hour window, measured from the moment a Swap starts waiting for the locker fee, within which every locker leg must be paid. It exists only when at least one leg uses a locker. |

---

## 4. Verbs and actions (Commands & Actions)

To avoid overlap and conflicts between concepts, these verbs are standardised strictly:

| Verb / term | Scope | Meaning |
|---|---|---|
| **Request** (`RequestNegotiation`) | Only for starting contact | The requester asks for a negotiation to start over two Ads in the same city owned by two different users. The negotiation is born in the `Pending` state. |
| **Accept** (`AcceptNegotiation`) | Only in response to a Request | By accepting the request (`NegotiationAccepted`), the Ad owner opens the chat/negotiation room and the negotiation becomes `Active`. Nothing has been agreed about the items yet. |
| **Decline** (`DeclineNegotiation`) | In response to a Request | The Ad owner rejects the request to start a negotiation and the negotiation is closed. |
| **Revise** (`ReviseProposal`) | Only on the content of the Terms | One of the parties edits the delivery terms or the price difference. A new proposal is produced that has no approval; both parties must explicitly approve again (there is no implicit approval). |
| **Rebase** (`RebaseProposal`) | System-driven; reaction to `AdEdited` or `VersionChanged` | A new proposal is built with the current Ad versions and the same terms. It has no approval and does not extend the negotiation deadline. |
| **Approve** (`ApproveProposal`) | Only on the snapshot of the active proposal | The user declares that they accept the terms in this version of the proposal (`ProposalApproved`). Approval by both parties leads to `AgreementReached`. |
| **Retract** (`RetractApproval`) | On an active approval | The user takes back an earlier approval before the final agreement is reached. |
| **Withdraw** (`WithdrawNegotiation`) | During an open negotiation | One of the two parties voluntarily leaves the negotiating table. |
| **Expire** (`ExpireNegotiation`) | System-driven (time) | 3 days pass from opening before acceptance, or 3 days pass without new activity after acceptance up to the 30-day absolute cap. |
| **Cancel** (`CancelNegotiation`) | System-driven (external event) | The system cancels the negotiation with a stated reason (for example the item was given away in a competing negotiation following a rejected lock). |

---

## 5. Reputation and trust lifecycle

| Term | Kind | Precise definition |
|---|---|---|
| **UserReputation** | Aggregate Root / Stream | The per-user event-sourced aggregate in Reputation, lazily rehydrated from that user's event stream (`user_id`) with optimistic concurrency. See [reputation.md](services/reputation.md). |
| **Trust Score** | Projection / State | A user's internal trust score, calculated from the history of Event Sourced events and never shown to end users. *(Publishing `TrustScoreUpdated` to Matching is Phase 2.)* |
| **SubmitReview** | Command | *(Phase 2)* The deal party's answer to "were you satisfied with the deal?" after `SwapCompleted` (the answer shape, yes/no or score, and the time window are decided later). It is an input to the other party's internal score and is not shown to the user. |
| **AbuseReport** | Entity / Record | A report of a user's misconduct submitted via `ReportAbuse` against a target user (optionally referencing an Ad, Negotiation, Swap, or Chat), recorded on the target user's stream. |
| **ReportAbuse** | Command | A report of a user's misconduct. Currently records the report as `Recorded`; *(Phase 2)* a reporter at or above the minimum score has an instant effect, others need admin confirmation (`AbuseConfirmed` / `AbuseRejected`), and a rejected report lowers the reporter's score. |
| **BlockUser** | Command | *(Phase 2)* One user blocks another. The block works both ways until `UnblockUser`: no new chat messages, no visibility of each other's Ads and no `MatchFound` in Matching, no new negotiation requests, and open negotiations that have not reached `AgreementReached` are cancelled (`CancelNegotiation`, reason: user blocked). Old messages stay; a negotiation waiting for the lock and any existing Swap are untouched. The blocked user is notified. |
| **Objection** (`FileObjection`) | Command / Entity | *(Phase 2)* The penalised user, or the owner of a suspended Ad, disputes the penalty or suspension. One per penalty or suspension, no deadline for now. The penalty or suspension stays in force until an admin decides; if the objection is upheld (`ObjectionUpheld`) it is lifted and the reporter's score drops. |
| **Suspended** | Ad / User state | *(Phase 2)* An admin has suspended the Ad (`AdSuspended`) or the user (`UserSuspended`, admin-only, never automatic). For an Ad it is separate from `Hidden`: the owner cannot publish it and can only edit it or object, and reinstating restores the earlier state. |
| **Penalty** | Entity / Domain Concept | A negative mark recorded on a user's stream for misconduct (in Phase 1: not paying the locker fee, which led to `PaymentTimedOut` — full penalty when one party missed the deadline, half each when both did; in Phase 2: abuse or false-report penalties, and `PenaltyWaived`). |
