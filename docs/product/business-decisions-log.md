# Consolidated Business Decisions: Taakht Project

This log records why key business decisions were made or revised. For the current product picture, see [business-summary.md](business-summary.md).

## Revenue model
- **Current decision:** Paid matching priority (**Priority Matching Tier**), following the host platform's proven pattern, is the sole revenue source.
- **Rationale:** Fixed ad fees do not hold for the whitelisted low-value categories, which are generally listed for free on the host platform.
- **Previous revision (1405/07/11):** An earlier idea to take a processing fee from a commitment deposit was dropped when deposits and all money movement were removed from the platform.

## Tax evasion / lack of formal registration of deal value
- **Current decision:** Accepted as a small residual risk with no extra containment mechanism.
- **Rationale:** Out-of-scope categories (gold, cars, digital goods) are permanently excluded. Value growth inside the allowed categories (for example an expensive sofa) remains possible, and an overall value cap was rejected (see below).

## Cannibalisation of Nardeban (ladder) / urgent ads
- **Current decision:** Negligible risk; an overall value cap for swappable items is **rejected**.
- **Rationale:** Nardeban is not used to any meaningful degree in the whitelisted categories (books, tools, sofas, sports equipment), regardless of item price.

## Logistics risk (loss/damage in transit)
- **Current decision:** Contractual liability with the locker partner (Ganjeh) up to the declared value; the platform only forwards the claim and does not arbitrate item condition.
- **Rationale:** Transit damage by a logistics partner is distinct from an item-condition mismatch between users (where the platform does not arbitrate).
- **Previous revision (1405/07/11):** Narrowed to **locker** handover only; courier handover is coordinated directly by the parties and is outside platform responsibility.

## Existing informal competitors
- **Current decision:** Working assumption is that the host platform's advantage rests on network effects (more ads → higher match probability + historical price data), not merely size.
- **Status:** Real competitor research is still open ([open-items.md](../open-items.md)).

## Unsourced figures (90% ghosting, 15% vs. 2% conversion target)
- **Current decision:** Removed from product docs; only qualitative direction is kept (e.g. traditional swap channels have low conversion) without claiming unverified numbers.

## Legal liability model (no platform arbitration)
- **Current decision:** Documented as an accepted limitation; not solved in Phase 1.

## Escrow and internal wallet (removed, 1405/07/11)
- **Current decision:** The platform locks or holds no money. Any price difference is settled directly between the parties; escrow, internal wallet, deposits, transaction commissions, and PSP licensing are out of scope.
- **Accepted limitation:** The platform does not guarantee off-system payment of a price difference.
- **Previous revision (1405/07/11):** Replaced the earlier plan to mock escrow and an internal wallet.
- **Open follow-up:** Money laundering through a fake price difference is no longer a platform intermediary risk, but whether the agreed amount in a Proposal needs a cap or flag remains open ([open-items.md](../open-items.md)).

---
*Initial log: 1405/06/19 (2026-09-10). Last revised: 1405/07/11.*
