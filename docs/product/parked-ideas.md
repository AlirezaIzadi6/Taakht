# Parked ideas

Ideas that are deliberately not part of the first version. They are kept here so we can come back to them, with the reason each one was parked and what would have to be true to take it up. This is not a backlog and promises nothing; moving an idea into scope is a decision recorded in the decisions log.

Each entry answers five questions: what the idea is, how it helps, why it is parked, what it needs, and when to look at it again.

---

## Item value and price estimation

- **Idea:** Ads carry an estimated value, and the system estimates market prices (extracting prices from the internet, taking the physical condition and damage of the item into account). The estimate could drive a value range in Criteria, match scoring, and a suggested price difference.
- **How it helps:** better matches (similar value on both sides), less haggling over the price difference, and a basis for flagging absurd amounts.
- **Why parked:** it adds a whole sub-domain (scraping, legality of price sources, per-category damage models, offline processing) before the core exchange flow is proven. Matching works on category and neighbourhood without it.
- **What it needs:** a value field on the Ad (with an optional value the user enters themselves; if they enter one, that number is shown and also influences the system's estimate), a pricing sub-domain (a separate service or part of Matching), and a decision on AI versus ML versus fixed rules.
- **Revisit when:** matching on category and neighbourhood alone gives poor matches, or users keep asking about fair price differences.

## Chain (multi-party) trades

- **Idea:** match loops of three or more people: A wants B's item, B wants C's, C wants A's.
- **How it helps:** the "coincidence of wants" problem shrinks a lot when loops are allowed, which raises the match rate.
- **Why parked:** every deal today is between exactly two Ads. A loop needs a commitment from all members at once, and one member backing out breaks the whole chain.
- **What it needs:** loop detection in Matching, an all-or-nothing agreement and lock across several Ads, and a rule for what happens when one member drops out.
- **Revisit when:** two-party matching leaves many Ads without any match.

## Ranking by the number of open negotiations

- **Idea:** an Ad with no open negotiation ranks above an Ad that has some, so owners are encouraged to settle their negotiations.
- **How it helps:** pushes owners to answer and decide, and spreads attention over Ads that are still free.
- **Why parked:** it is one more ranking factor and its weight is a guess; matching works without it, and the negotiation cap and deadlines already push owners to settle.
- **What it needs:** the open-negotiation counter of an Ad exposed to Matching (fed by events), and a place and weight among category fit, closeness and trust.
- **Revisit when:** many Ads sit with open negotiations that nobody settles.

## Penalty for repeated ghosting

- **Idea:** a user whose negotiations keep expiring without a response loses reputation, and may lose some swap access.
- **How it helps:** discourages opening many negotiations and leaving them unanswered.
- **Why parked:** for now only a locker payment timeout (`PaymentTimedOut`) costs reputation; the request limit and the negotiation deadlines already contain much of this behaviour.
- **What it needs:** a reputation input for expired negotiations, a definition of "repeated", and care that the other party's inactivity does not punish the wrong person.
- **Revisit when:** unanswered requests turn out to be a real problem.

## Inter-city exchange

- **Idea:** an Ad can be matched with Ads in other cities.
- **How it helps:** more candidates, which matters most in small cities.
- **Why parked:** it brings many consequences: lockers exist in some cities only, delivery options become conditional on the pair of cities, distance between neighbourhoods in different cities needs a definition, and handover logistics change.
- **What it needs:** a definition of cross-city distance and eligibility, delivery rules per city pair, and a decision on how the locker partner is involved.
- **Revisit when:** single-city matching leaves too many users without matches, and the locker partner covers more than one city.

## Neighbourhood polygons for distance

- **Idea:** compute the distance between neighbourhoods from their real boundaries, so a neighbourhood that is partly inside a chosen distance counts as inside.
- **How it helps:** the optional distance filter becomes more accurate and friendlier near the edges.
- **Why parked:** it needs boundary data for every neighbourhood; centres are enough for the first version and for the coarse distance steps.
- **What it needs:** polygon data per neighbourhood and an offline job that rebuilds the precomputed distance matrix. The matching design does not change.
- **Revisit when:** users report missing nearby items at the edge of the distance filter, or boundary data becomes available.

## Broader results row in Search

- **Idea:** next to the results that fit the user's Criteria, show a separate, clearly labelled row of broader results (a wider category, a larger distance).
- **How it helps:** softens the cold-start problem when few Ads fit exactly.
- **Why parked:** Search is a plain filter for now; the user can loosen the Criteria themselves.
- **What it needs:** a rule for how far to relax each part of the Criteria and a way to label the results honestly.
- **Revisit when:** searches often return few or no results.

## Hotspots (demand map)

- **Idea:** users see the neighbourhoods with the most demand or swaps for a kind of item (for example where book swapping is busiest).
- **How it helps:** guides users to active areas and supports the cold-start story with data.
- **Why parked:** it needs enough real activity to be meaningful, and it raises privacy questions.
- **What it needs:** an owner (a projection of Swap and Ad events, in Matching or a separate service), neighbourhood-level granularity, and aggregated display.
- **Revisit when:** there is real swap volume, or the demo needs a data-driven showpiece.

## Multi-item Ads

- **Idea:** one Ad holds several different items (a table plus a dumbbell plus a barbell and so on).
- **How it helps:** people with a bundle do not have to post an Ad per item.
- **Why parked:** it multiplies the stories: combined matching, all-or-nothing bundles, eligibility per line, index fan-out.
- **What it needs:** a model for bundles in the Ad, Criteria and the Proposal, and a cap on items per deal.
- **Revisit when:** single-item Ads prove too restrictive.

## Optional filming of the item

- **Idea:** optional video of the item from several angles while creating an Ad.
- **How it helps:** more trust for the counterparty, and good input for computer vision later.
- **Why parked:** media storage and upload are outside the first version (Ads only reference Divar's photos).
- **What it needs:** media storage, upload handling, and a decision on moderation.
- **Revisit when:** media storage is added for another reason.

## Trust badge and a counterparty's record

- **Idea:** show a badge or tick for users with a good record, and possibly a summary of a counterparty's history.
- **How it helps:** builds trust before a negotiation starts.
- **Why parked:** the trust score is internal for now, and showing it needs business feedback on how it should look and what it should reveal.
- **What it needs:** a decision on what is shown, a stable score, and protection against gaming.
- **Revisit when:** the score has been running long enough to be believed, and after business feedback.

## User-interface questions

- **Idea:** decide the home page (which Ads, in what order, whether by the user's neighbourhood), how "search by what I am looking for" works for a user with no Ad yet, and the call to action "create an Ad first".
- **Why parked:** phase 1 is API-driven and has no product interface.
- **Revisit when:** a user interface is planned.

## User closing their own Ad (Withdrawing an Ad)

- **Idea:** allow an owner to close their own Ad (e.g. item sold outside the platform, broken, or withdrawn from barter) before an agreement is reached. Open, non-agreed negotiations on the Ad are cancelled.
- **How it helps:** cleans up inactive Ads and informs negotiating counterparties immediately rather than letting them wait or keeping the Ad indefinitely in `Hidden` state.
- **Why parked:** phase 1 keeps the Ad lifecycle minimal; `Hidden` is sufficient to remove an Ad from search and matching, and `Closed` is reserved as the terminal state of a completed Swap.
- **What it needs:** an owner-facing endpoint / authorization on `CloseAd`, a guard preventing closure when `state == Locked`, and a policy to cancel open negotiations.
- **Revisit when:** users accumulate stale Ads in `Hidden` or counterparties complain about negotiations hanging for items no longer available.

## Category-specific condition claim checklists

- **Idea:** each taxonomy category defines a dynamic checklist of condition claims (e.g. cookware: no cracks, complete parts; carpets: no burns, intact fringes), which the owner checks off when creating or editing an Ad.
- **How it helps:** counterparties receive structured condition details before negotiating, reducing disputes; can also back damage claims with locker partners.
- **Why parked:** requires dynamic category attributes and checklist schemas in the Taxonomy service, which only serves basic categories and locations in phase 1. The core barter flow functions without it.
- **What it needs:** Taxonomy API and storage for per-category checklist schemas, dynamic client form rendering, and storing asserted items in `AdVersion`.
- **Revisit when:** Taxonomy expands beyond basic tree navigation, or counterparties frequently dispute item condition.
- **Revisit when:** a user interface is planned.

---

## Negotiation Phase 2 (deliberately deferred)

These are Negotiation-module items only. Ad-side Phase 2 items (the 10-open cap/system hold, owner close, claim checklists, multi-item Ads, suspension docs/proto) are recorded in the Ad design and are not rewritten here.

### Request-right cap (three requests per directed Ad pair)

- **Idea:** each directed Ad pair (requester's Ad → target Ad) allows at most three requests. The module keeps a separate record keyed by the directed pair. A request consumes one right; acceptance deletes only the accepted direction's record; a system cancellation before acceptance refunds one right; decline, withdrawal and expiry do not refund; when an Ad closes, the records for both directions involving it are deleted. The one-open rule stays independent of this cap.
- **How it helps:** limits spam requests between the same two Ads and pushes a pair toward a decision after a few attempts.
- **Why parked:** the one-open rule and the 3-day/30-day clocks already bound most repeat behaviour, and the cap adds a separate write model and refund/cleanup rules that Phase 1 does not need to prove the negotiation flow. No live Phase 1 doc depends on it.
- **What it needs:** the directed-pair record with an atomic increment against the cap, the refund and deletion rules on acceptance, cancellation and `AdClosed`, and a read surface for remaining rights.
- **Revisit when:** a pair of Ads sees repeated rejected or expired requests, or spam between the same two Ads becomes a problem.

### Negotiation list pagination and filters

- **Idea:** add pagination, status/role/Ad filters and sorting to `ListNegotiations`.
- **How it helps:** the user can find the relevant negotiations instead of receiving a full list.
- **Why parked:** Phase 1 only needs a working simple list and `GetNegotiation`; the query model is a read-model/UX concern.
- **What it needs:** a read-model query with stable ordering, pagination tokens, filter indexes and privacy rules.
- **Revisit when:** a user has enough negotiations that the simple list is impractical.

### Pair statistics, eligibility view and read models

- **Idea:** expose incoming/outgoing open-negotiation counts, remaining request rights (once the request-right cap lands) and pair eligibility, plus read-model projections for list/detail views.
- **How it helps:** the user sees how close they are to the limits and with whom they are negotiating; avoids trial-and-error requests.
- **Why parked:** Phase 1 reports the request error and keeps the write tables; the stats are a derived read model, not a domain invariant.
- **What it needs:** event-driven or synchronous projections, a pair/rights read model, consistent authorization and a rebuild path.
- **Revisit when:** users need visibility beyond the simple list or the Phase 2 Ad cap becomes active.

### Previous-Proposal rollback, approval history and dedicated reject

- **Idea:** keep the previous Proposal for one-step rollback, keep approval history, and add a dedicated “reject revision” action/event.
- **How it helps:** richer bargaining UX and an auditable history.
- **Why parked:** Phase 1 keeps the active + agreed Proposal; `ReviseProposal` resets approvals and `Withdraw`/not-approving cover the change of mind. There is no `ProposalRejected` event.
- **What it needs:** Proposal retention/rollback rules, a history/audit model, a reject command/event and timer interactions.
- **Revisit when:** users need rollback/audit or the simple revise/withdraw flow proves insufficient.

### Optional in-person/courier time window

- **Idea:** include an optional time range in the Terms for in-person/courier legs.
- **How it helps:** the parties can record an expected handover window.
- **Why parked:** the delivery method + price difference are the core; the locker uses its own session, and in-person parties coordinate. It adds Terms/proto/UI complexity.
- **What it needs:** a time-window value object, validation, Terms/proto changes and display/notification rules.
- **Revisit when:** users need a recorded handover window or disputes arise from unstated timing.

### `UserBlocked` and `AdSuspended` policies

- **Idea:** make Negotiation react to Reputation `UserBlocked` and Ad `AdSuspended`/`AdReinstated` by system-cancelling only non-agreed negotiations, leaving WaitingForLock/Agreed untouched.
- **How it helps:** trust/safety and admin actions take effect without touching binding deals.
- **Why parked:** the Ad suspension is Ad Phase 2; the block is a Reputation/trust/safety policy, not the working deal path. Phase 1 leaves the events unhandled.
- **What it needs:** the Ad suspension docs/events from the Ad side, the Reputation block event, reason enums, the waiting/Agreed exceptions and tests.
- **Revisit when:** Ad suspension or Reputation blocking lands in Phase 2.

### Coalescing multiple Ad edits

- **Idea:** combine several Ad-version changes close together into one new Proposal instead of one Proposal per version.
- **How it helps:** fewer proposals, approval resets and notifications when both Ads change near the same time.
- **Why parked:** concurrent edits are rare; one Proposal per new Ad version is simple and auditable in Phase 1.
- **What it needs:** a debounce/batch window, rules for approvals/timers and event ordering.
- **Revisit when:** metrics show concurrent Ad edits are common or users complain about proposal churn.

### Locker eligibility check before a locker leg is agreed

- **Idea:** before the parties can settle on a leg whose delivery method is locker, check that the user may actually use the locker service: their identity level with the partner (KYC) and a usable payment method. A user who fails the check cannot agree on a locker leg. A real `KYCProvider` replaces the mock once this check exists.
- **How it helps:** a locker leg is agreed only when it can be paid for. Without the check, a party can agree on a leg they are unable to pay, and the deal fails an hour later on the payment deadline and costs them a penalty for something the system could have told them at agreement time.
- **Why parked:** it needs a real identity level and a payment-method check at the partner, neither of which the mock stands in for convincingly. It also forces a decision the current model does not have: what happens when the check fails for a leg that is otherwise agreed, and whether the failure blocks a revision, a lock or the agreement itself.
- **What it needs:** the partner's identity and payment-method contract, a real `KYCProvider` behind it, where the check belongs in the Terms flow, the rejection path with a stated reason, and a rule for a check that fails after a Proposal already carries a locker leg.
- **Revisit when:** real locker handovers start, the partner exposes the checks, or users agree on locker legs they cannot pay for.
---

## Swap Phase 2 (deliberately deferred)

These are Swap-module items only. Ad-side and Negotiation-side Phase 2 items are recorded above and in the Ad design.

### Swap list pagination, filters and sorting

- **Idea:** add pagination, status filters and sorting to the swap list.
- **How it helps:** a user with many past swaps can find the one they mean instead of scanning a full list.
- **Why parked:** Phase 1 needs a working simple list and a single swap view; everything else is a read-model concern that does not prove the swap flow.
- **What it needs:** a stable ordering and pagination tokens, filter indexes and consistent authorization.
- **Revisit when:** a user has enough swaps that the simple list is impractical.

### Real `KYCProvider` identity verification

- **Idea:** verify a user's identity with a real provider before a locker reservation is created, instead of the Phase 1 mock that passes the seeded users.
- **How it helps:** the locker is a physical handover of the other party's item; identity is the basis for holding someone accountable for a no-show.
- **Why parked:** the mock returns fixed results and is enough to exercise the eligibility path; a real provider needs a contract, credentials and a decision on what happens to a failed check mid-swap.
- **What it needs:** the real provider contract, a pass/fail policy for a leg that is already agreed, and a rule for a check that fails after the lock is granted.
- **Revisit when:** real locker handovers start and the partner requires verified identities.

### Locker drop-off, pick-up and dispute tracking

- **Idea:** follow the item through the locker beyond fee payment: dropped off, picked up, and a dispute when one side does not complete the physical handover.
- **How it helps:** today a Swap ends when the fees are paid, but the item may still never change hands; this closes the gap between "paid" and "actually exchanged".
- **Why parked:** it needs locker hardware or partner events that Phase 1 does not have, and it adds states after what is currently the terminal state of a Swap.
- **What it needs:** partner drop-off and pick-up notifications, new states after completion, a dispute model and a rule for which party is penalised.
- **Revisit when:** the locker partner exposes occupancy events or users report no-shows after paying.

### Optional in-person/courier handover time window

- **Idea:** let the parties record an expected handover window for in-person and courier legs, as part of the Terms.
- **How it helps:** the parties agree on when to meet instead of coordinating it entirely outside the system, which reduces no-shows.
- **Why parked:** the delivery method and price difference are the core of the Terms; the locker already has its own session timing, and in-person parties coordinate themselves in chat.
- **What it needs:** a time-window value object, validation, Terms and proto changes, and display and notification rules. It touches the Negotiation Terms as well, so it is not a Swap-only change.
- **Revisit when:** users need a recorded handover window or disputes arise from unstated meeting times.

### Administrative swap read and administrative cancellation

- **Idea:** let an administrator inspect Swaps and cancel one that is stuck, for example when the provider is permanently unavailable or both parties ask for help.
- **How it helps:** an operator can unblock a Swap without touching the database, and can resolve cases the deadline cannot.
- **Why parked:** Phase 1 has no admin surface, and a stuck Swap already recovers through the compensation retries, so the automatic path covers the realistic failures.
- **What it needs:** an admin authorization model, an admin read surface, and a cancellation path that runs the same compensations as the deadline while recording an administrative reason.
- **Revisit when:** an operator has to intervene in a live Swap, or the retries cannot clear a failure on their own.
