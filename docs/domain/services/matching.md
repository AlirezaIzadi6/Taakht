# Matching Domain Design

This document specifies the domain model, invariants, state machines, matching/scoring rules, and communication contracts for the **Matching** service in Taakht. Terms follow [ubiquitous-language.md](../ubiquitous-language.md) and [event-storming.md](../event-storming.md); architecture decisions follow [ADR 0019](../../adr/0019-use-elasticsearch-for-the-matching-index.md), [context-map.md](../context-map.md), and [architecture-overview.md](../../architecture/architecture-overview.md).

---

## 1. Overview and Responsibility

The Matching service is a **Core Context** implemented in Go with **Elasticsearch** as its derived search and matching index and **PostgreSQL** for durable pair-deduplication and index state. It is a downstream listener (**Conformist**) of `ad.events` and publishes `MatchFound` events to `matching.events`.

Key responsibilities:
- **Index Synchronization:** Maintaining a derived index of `Published` (and non-locked, non-closed) Ads from `ad.events`, immediately removing Ads that are hidden, locked, or closed.
- **Two-Way Matching:** Evaluating mutual compatibility ("I have" $\leftrightarrow$ "I want") whenever an Ad is published, edited, or released from a lock, and emitting `MatchFound` once per Ad pair.
- **One-Way Search / Browse:** Answering synchronous user search queries (`SearchAds`) over active Ads using ad-hoc `Criteria` (no stored item required).
- **Live Match Recomputation:** Answering synchronous queries (`FindMatchesForAd`) to recompute current two-way matches for an Ad on demand when a user opens a match notification.

---

## 2. Ubiquitous Language & Core Concepts

| Term | Kind | Definition |
|---|---|---|
| **IndexedAd** | Derived Read Model | A projection of a `Published` Ad's matching-relevant attributes (`ad_id`, `owner_id`, `version`, `city_id`, "I have" category & neighbourhood, "I want" `Criteria`, `created_at`). |
| **Criteria** | Value Object | What someone is looking for: `target_category_ids` (empty means any), `target_neighbourhood_ids` (empty means the whole city), and an optional `max_distance_km` (`2`, `5`, or `10`). Stored on an Ad as its "I want" side; passed ad-hoc in `SearchAds`. |
| **AnnouncedMatch** | Aggregate Root | A durable record of a canonical unordered Ad pair `(ad_a_id, ad_b_id)` (`ad_a_id < ad_b_id`) for which `MatchFound` has already been emitted, enforcing the "once per pair" rule. |
| **AdIndexState** | Entity | Local lifecycle and version state tracked per `ad_id` (`state`, `version`) to keep the derived index consistent under out-of-order events. |
| **ReferenceData** | Domain Reference | Static/slow-changing taxonomy data held in service memory: the category tree, city/neighbourhood mappings, and the precomputed pairwise neighbourhood distance matrix. |

---

## 3. Match versus Search

Both capabilities live in Matching and query the same index, but their semantics differ:

| | **Match** | **Search / Browse** |
|---|---|---|
| **Trigger** | Event-driven (`AdPublished`, `AdEdited`, `ExclusiveLockReleased`), or `FindMatchesForAd` on notification open | Synchronous user request (`SearchAds`) |
| **Input** | Stored Ad ("I have" + "I want" `Criteria`) | Ad-hoc `Criteria` (not stored) + required `city_id` |
| **"I have" side** | Required (`category_id`, `neighbourhood_id`) | Not present |
| **"I want" side** | Optional; empty means "anything" | Optional; empty means browse all Ads in the city |
| **Direction** | **Two-way:** each Ad's "I have" must fit the other's "I want" | **One-way:** filter over active Ads |
| **Distance** | Used in both filter (`max_distance_km`) and ranking (closeness) | Not applicable (no "my item") |
| **Result** | `MatchFound` event (once per pair) + live list via `FindMatchesForAd` | Ranked list on screen only |

---

## 4. Aggregates and Invariants

### 4.1 The `AnnouncedMatch` Aggregate

```
+-------------------------------------------------------+
| AnnouncedMatch (Aggregate Root)                       |
|   ad_a_id: UUID  (canonical: ad_a_id < ad_b_id)       |
|   ad_b_id: UUID                                       |
|   announced_at: Timestamp                             |
+-------------------------------------------------------+
```

Matches themselves are **not** stored; only the fact that a pair has been announced is persisted so service restarts or index rebuilds never re-notify the same pair.

### 4.2 Domain Invariants

#### A. Minimum Ad & Scope Invariants
1. **Mandatory "I have":** An indexed Ad always has a `category_id` and a `neighbourhood_id` (which determines its single `city_id`).
2. **Single-City Boundary:** Matching and Search never cross cities. Both sides of a match must share the same `city_id`.
3. **Optional "I want" (`Criteria`):** Empty `target_category_ids` means any category; empty `target_neighbourhood_ids` means the entire city; `max_distance_km` is optional and restricted to `{2, 5, 10}`.

#### B. Matching & Pair Invariants
4. **No Self-Match:** An Ad never matches itself, and two Ads owned by the same `owner_id` never match (`candidate.owner_id != target.owner_id`).
5. **Two-Way Mutual Fit:** A pair `(A, B)` is a match if and only if $A$ fits $B$'s `Criteria` **and** $B$ fits $A$'s `Criteria`, including category tree compatibility, neighbourhood filters, and both sides' `max_distance_km` limits.
6. **Once-Per-Pair Notification:** A canonical pair `(ad_a_id, ad_b_id)` (`ad_a_id < ad_b_id`) emits `MatchFound` at most once. Later `AdEdited` events on either Ad do not re-emit `MatchFound` for an already-announced pair.
7. **On-Demand Recomputation:** `FindMatchesForAd` recomputes matches live from the index; if an edit breaks compatibility, the pair disappears from the returned list without needing a `MatchRemoved` event.

#### C. Index Consistency Invariants
8. **Active-Only Index:** Only Ads in `Published` state exist in the matching index. `Hidden`, `Locked`, and `Closed` Ads are immediately removed.
9. **Monotonic Version Guard:** An incoming `AdPublished` or `AdEdited` event older than the Ad's latest recorded `version` is ignored as stale, preventing out-of-order redeliveries from resurrecting a locked or closed Ad.

---

## 5. States, Transitions, and Lifecycle

### 5.1 Indexed Ad Lifecycle (Derived Read Model)

Matching maintains a derived view of each Ad's visibility in the index (`NotIndexed` $\leftrightarrow$ `Indexed`):

```
                    AdPublished
  +--------------+ ------------------------------------------> +-----------+
  |  NotIndexed  |                                             |  Indexed  |
  +--------------+ <------------------------------------------ +-----------+
         ^           AdHidden / ExclusiveLockAcquired / AdClosed     |  ^
         |                                                           |  |
         +--- ExclusiveLockReleased (if previous_state == Published) +--+
                                                            AdEdited (re-index)
```

| Current State | Consumed Event | Target State | Action in Matching | Emitted Event |
|---|---|---|---|---|
| *Any* | `AdPublished` | `Indexed` | Index Ad; run two-way match | `MatchFound` (per new pair) |
| `Indexed` | `AdEdited` | `Indexed` | Update indexed Ad with new version; run two-way match | `MatchFound` (per new pair only) |
| `NotIndexed` | `AdEdited` | `NotIndexed` | Record latest version only; do not index | *None* |
| `Indexed` | `AdHidden` | `NotIndexed` | Remove Ad from index | *None* |
| `Indexed` | `ExclusiveLockAcquired` | `NotIndexed` | Remove locked Ad from index | *None* |
| `NotIndexed` | `ExclusiveLockReleased` | `Indexed` / `NotIndexed` | Check current Ad state via `AdService.GetAd`; if `Published`, re-index and run two-way match | `MatchFound` (per new pair) |
| *Any* | `AdClosed` | `NotIndexed` | Remove Ad from index; optionally prune `AnnouncedMatch` records | *None* |

### 5.2 `AnnouncedMatch` Lifecycle

| Current State | Trigger | Target State | Emitted Event | Notes |
|---|---|---|---|---|
| *None* | Two-way match discovers `(ad_a_id, ad_b_id)` | `Announced` | `MatchFound` | Canonical order `ad_a_id < ad_b_id`; idempotent creation. |
| `Announced` | Subsequent `AdEdited` / `AdPublished` matches same pair | `Announced` | *None* | Suppressed; no repeat notification. |
| `Announced` | `AdClosed` on either Ad | *Pruned* | *None* | Optional housekeeping; closed Ads can never match again. |

---

## 6. Matching Rules & Ranking Model

### 6.1 Category Compatibility
Categories form a tree (from the host platform's taxonomy). Two categories are compatible if they are the same or one is an ancestor of the other; siblings and separate branches never match.
- **Forward check:** Candidate's "I have" category must equal or be a descendant of at least one category in the target's `Criteria` (or any category when `target_category_ids` is empty).
- **Reverse check:** Target's "I have" category must equal or be a descendant of at least one category in the candidate's `Criteria` (or any category when empty).

### 6.2 Location & Distance Filtering
Distances between neighbourhoods within a city come from a precomputed matrix (between neighbourhood centres in Phase 1).
- **Forward location check:** Candidate's neighbourhood must be inside the target's `target_neighbourhood_ids` (whole city if empty) **and** within `target.max_distance_km` (if set).
- **Reverse location check:** Target's neighbourhood must be inside the candidate's `target_neighbourhood_ids` (whole city if empty) **and** within `candidate.max_distance_km` (if set).

### 6.3 Blended Scoring Model
All scoring weights are configurable so they can be tuned with real traffic. Instead of rigid non-overlapping tiers, Phase 1 uses **blended additive weights** so strong closeness or freshness can compensate for a one-step broader category or slightly farther distance:
- **Two-Way Match Scoring:** Combines **Category fit** (tree distance in the viewer's direction: exact > child > grandchild > deeper/wildcard), **Closeness** (distance bucket between the two neighbourhoods: same neighbourhood > 2 km > 5 km > 10 km > >10 km), and **Recency** (time decay on `created_at`, favouring newer active Ads).
- **One-Way Search Scoring (`SearchAds`):** Combines **Category fit** (when `category_ids` is provided) and **Recency** (no distance, since there is no "my item"). When `category_ids` is empty, results are ordered by **Recency** (newest first).

---

## 7. Service API Contracts (`matching_service.proto`)

Public endpoints are exposed through the Envoy gateway (`/v1/matching/...`) under package `taakht.matching.v1`. When authenticated, caller identity arrives via `x-user-id` metadata.

- **`SearchAds(SearchAdsRequest) -> SearchAdsResponse`** (`GET /v1/matching/search`)
  - One-way search/browse over `IndexedAd` documents.
  - Request: `city_id` (required), `repeated string category_ids` (optional), `repeated string neighbourhood_ids` (optional), `page_token` (optional), `limit` (optional, default 20, max 100).
  - Excludes caller's own Ads when `x-user-id` is present.
  - Response: ranked list of `MatchedAdSummary` (`ad_id`, `owner_id`, `version`, `category_id`, `city_id`, `neighbourhood_id`, `created_at`) and `next_page_token`. Raw internal scores are never exposed to clients.
- **`FindMatchesForAd(FindMatchesForAdRequest) -> FindMatchesForAdResponse`** (`GET /v1/matching/ads/{ad_id}/matches`)
  - Recomputes current two-way matches for `ad_id` on demand (used when opening a match notification or viewing matches for an Ad).
  - Request: `ad_id` (required), `page_token` (optional), `limit` (optional, default 20, max 100).
  - Response: ranked list of `MatchedAdSummary` and `next_page_token`.

---

## 8. Kafka Domain Events (`matching_events.proto`)

Matching publishes events to the `matching.events` topic under package `taakht.matching.v1`. The partition key is the canonical pair key `ad_a_id:ad_b_id` (where `ad_a_id < ad_b_id`), matching the `AnnouncedMatch` aggregate ID and preventing hot-partition skew.

| Event Message | Trigger | Key Payload Fields | Downstream Reaction |
|---|---|---|---|
| **`MatchFound`** | New two-way match discovered for an unannounced canonical pair `(ad_a_id, ad_b_id)` | `match_id`, `ad_a_id`, `ad_a_owner_id`, `ad_b_id`, `ad_b_owner_id`, `occurred_at` | Communication batches and notifies both Ad owners via `MatchBatch`. |

---

## 9. Alignment with Phase 1 Scope & Later Phases

- **Phase 1 Implementation:**
  - Consuming `ad.events` (`AdPublished`, `AdEdited`, `AdHidden`, `ExclusiveLockAcquired`, `ExclusiveLockReleased`, `AdClosed`).
  - Elasticsearch index of active Ads with two-way matching (blended category fit + closeness + recency), one-way `SearchAds` (category fit + recency), and live `FindMatchesForAd`.
  - Durable `AnnouncedMatch` ("once per pair") and `AdIndexState` store.
  - In-memory category tree and neighbourhood distance matrix loaded from Taxonomy.
- **Postponed to Later Phases:**
  - **Trust Score Ranking (`TrustScoreUpdated`):** Consuming trust scores from Reputation to include `trust` as a ranking factor in Match and Search.
  - **Additional Ranking Signals:** Open negotiation count and photo count as scoring factors.
  - **Two-Way User Blocking (`UserBlocked` / `UserUnblocked`):** Hiding blocked users' Ads in `SearchAds` and `FindMatchesForAd` and suppressing `MatchFound` between them.
  - **Ad Suspension (`AdSuspended` / `AdReinstated`):** Removing suspended Ads from the index and re-indexing on reinstatement if restored to `Published`.
  - **Index Rebuild & Sharding by `city_id`:** Rebuilding the derived index from compacted events and sharding beyond a single node ([open-items.md](../../open-items.md), item 16).
  - **Broader Search Row & Polygon Distance Matrix:** Separate broader-results row in Search and polygon-based neighbourhood distances ([parked-ideas.md](../../product/parked-ideas.md)).
