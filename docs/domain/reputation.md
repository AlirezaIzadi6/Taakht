# Reputation Domain Design

This document specifies the domain model, invariants, state machines, event-store model, and communication contracts for the **Reputation** service in Taakht. Terms follow [ubiquitous-language.md](ubiquitous-language.md) and [event-storming.md](event-storming.md); architecture decisions follow [ADR 0021](../adr/0021-event-source-reputation.md), [ADR 0018](../adr/0018-run-the-swap-lifecycle-as-a-saga.md), [context-map.md](context-map.md), and [architecture-overview.md](../architecture/architecture-overview.md).

---

## 1. Overview and Responsibility

The Reputation service is a **Supporting Context** implemented in **C# / .NET 10** with a **PostgreSQL** datastore, built with **Event Sourcing** ([ADR 0021](../adr/0021-event-source-reputation.md)). It records swap outcomes and penalties from Deal, accepts user-submitted abuse reports, maintains minimal rebuildable projections, and publishes reputation events.

Key responsibilities:
- **Per-User Event Stream:** Storing reputation facts in one append-only stream per user with lazy rehydration and optimistic concurrency.
- **Swap Outcome & Penalty Tracking:** Reacting to `SwapCompleted` and `PaymentTimedOut` from Deal to record completed swaps and full or half locker-timeout penalties.
- **Abuse Reporting:** Recording user-submitted abuse reports (`ReportAbuse`) with validation, retry idempotency, and target-reference deduplication.
- **Minimal Projections:** Maintaining `user_reputations`, `penalties`, and `abuse_reports` read models that can be rebuilt by replaying the event streams.

Boundaries (what Reputation does **not** own):
- **User identity, login, or sessions:** Owned by Auth (`AuthProvider`). Reputation uses no `UserProvisioned` event.
- **Swap execution or payment deadlines:** Owned by Deal (Swap). Reputation only reacts asynchronously to `SwapCompleted` and `PaymentTimedOut`.
- **External report forwarding:** Forwarding reports to the host platform's abuse-report system sits behind an internal `ReportProvider` outbound port; there is no separate external report mock service.

---

## 2. Ubiquitous Language & Core Concepts

| Term | Kind | Definition |
|---|---|---|
| **UserReputation** | Aggregate Root / Stream | The per-user event-sourced aggregate identified by `user_id`, lazily rehydrated from empty history on its first event. |
| **CompletedSwapRecord** | Immutable Entity | A participant's record of a completed Swap (`swap_id`, `negotiation_id`, `counterparty_user_id`, `completed_at`). |
| **Penalty** | Entity | A negative mark recorded on a user's stream for misconduct (`PaymentTimeout`), with `Full` or `Half` weight. |
| **PenaltySource** | Value Object | Causal identity of a `Penalty` (`reason`, `source_id`, `counterparty_user_id`). |
| **AbuseReport** | Entity | A misconduct report submitted via `ReportAbuse` against a `target_user_id` and recorded on the target's stream. |
| **ReportTarget** | Value Object | The target context (`kind` + optional `reference_id`) attached to an `AbuseReport`. |

---

## 3. Aggregates, Entities, Value Objects, and Invariants

Reputation keeps **one event stream per user** (`stream_id = user_id`), following [ADR 0021](../adr/0021-event-source-reputation.md). Rehydrating a user's stream rebuilds `UserReputation` and the domain records on that stream.

### 3.1 `UserReputation` (Aggregate Root / Stream Root)

`UserReputation` is the stream root that owns stream versioning and per-user uniqueness guards across all facts appended to `user_id`.

```
+-------------------------------------------------------+
| UserReputation (Aggregate Root)                       |
|   user_id: String  (stream_id)                        |
|   version: Int64   (0 when stream is empty)           |
+-------------------------------------------------------+
```

### 3.2 `CompletedSwapRecord` (Immutable Entity)

Recorded on both participants' streams when a Swap completes, keyed within the stream by `swap_id`.

```
+-------------------------------------------------------+
| CompletedSwapRecord (Immutable Entity)                |
|   swap_id: String  (identity within stream)           |
|   negotiation_id: String                              |
|   counterparty_user_id: String                        |
|   completed_at: Timestamp                             |
+-------------------------------------------------------+
```

### 3.3 `Penalty` and `PenaltySource`

Recorded on an unpaid user's stream when a Swap payment times out.

```
+-------------------------------------------------------+
| Penalty (Entity)                                      |
|   id: UUID                                            |
|   user_id: String                                     |
|   source: PenaltySource                               |
|   weight: PenaltyWeight (Full | Half)                 |
|   status: PenaltyStatus (Active)                      |
|   applied_at: Timestamp                               |
+---------------------------+---------------------------+
                            | 1
                            v
+-------------------------------------------------------+
| PenaltySource (Value Object)                          |
|   reason: PenaltyReason (PaymentTimeout)              |
|   source_id: String  (swap_id)                        |
|   counterparty_user_id: String                        |
+-------------------------------------------------------+
```

### 3.4 `AbuseReport` and `ReportTarget`

Recorded on the `target_user_id` stream when a user submits `ReportAbuse`.

```
+-------------------------------------------------------+
| AbuseReport (Entity)                                  |
|   id: UUID                                            |
|   reporter_user_id: String                            |
|   target_user_id: String                              |
|   reason: ReportReason (Enum VO)                      |
|   description: String                                 |
|   target: ReportTarget                                |
|   idempotency_key: String (internal; omitted in API)    |
|   status: ReportStatus (Recorded)                     |
|   reported_at: Timestamp                              |
+---------------------------+---------------------------+
                            | 1
                            v
+-------------------------------------------------------+
| ReportTarget (Value Object)                           |
|   kind: User | Ad | Negotiation | Swap | Chat         |
|   reference_id: String (empty when kind == User)      |
+-------------------------------------------------------+
```

### 3.5 Invariants (Aggregate Consistency Rules)

#### A. Stream & Concurrency Invariants
1. **Valid Stream Identity & Lazy Rehydration:** `user_id` must be non-empty. A user with zero stored events starts cleanly at `version = 0` with empty collections; no initial `UserProvisioned` record is created.
2. **Strict Sequential Versioning & Optimistic Concurrency:** Stored events start at `version = 1`, increment by `1` per event, and are immutable once written. Every append specifies its `expected_version` so concurrent writers to the same stream cannot both succeed.

#### B. Completed Swap Invariants
3. **Valid Distinct Participants:** Every `CompletedSwapRecord` requires non-empty `swap_id`, `negotiation_id`, and `counterparty_user_id`, with `counterparty_user_id != user_id`.
4. **Symmetric & Idempotent Recording:** Each `SwapCompleted` event is recorded on **both** `requester_user_id` and `target_user_id` streams (each naming the other as `counterparty_user_id`), and at most one `CompletedSwapRecord` exists per `swap_id` on a user's stream.

#### C. Penalty Invariants
5. **Valid Source & Weighting:** A `Penalty` requires a non-empty `user_id`, a valid `PenaltySource` (`reason != Unspecified`, non-empty `source_id`, `counterparty_user_id != user_id` when set), and `weight != Unspecified`. For `PaymentTimedOut`, `unpaid_user_ids` must name 1 or 2 distinct swap participants: `Full` when one party missed payment and `Half` for each when both missed it.
6. **Idempotent & Immutable Penalties:** At most one `Penalty` exists per `(reason, source_id)` on a user's stream. Once recorded as `Active`, a `Penalty` is never mutated or removed.

#### D. Abuse Report & Read Invariants
7. **No Self-Report:** `reporter_user_id` and `target_user_id` must be non-empty (after trimming) and distinct (`reporter_user_id != target_user_id`). No prior Swap or Negotiation between them is required.
8. **Valid Reason & Bounded Description:** `reason` cannot be `Unspecified`. `description` is trimmed (whitespace-only normalizes to empty), must not exceed **2,000 characters**, and is **required** (non-empty) when `reason == Other`.
9. **Valid `ReportTarget`:** `target.kind` cannot be `Unspecified`. `target.reference_id` is trimmed: when `target.kind == User`, it must be empty; for `Ad`, `Negotiation`, `Swap`, or `Chat`, it must be non-empty.
10. **Retry Idempotency & Target Deduplication:**
    - When `idempotency_key` is non-empty (after trimming), repeating `ReportAbuse` with the same `(reporter_user_id, idempotency_key)` and identical report parameters returns the existing `AbuseReport` without appending a duplicate event; reusing the same `(reporter_user_id, idempotency_key)` with different parameters is rejected.
    - When `target.reference_id` is non-empty, the same reporter cannot submit a second report for the same `(target_user_id, target.kind, target.reference_id)`.
11. **Immutable Reports & Caller-Only Reads:** Recorded `AbuseReport` entities are immutable (`Recorded`). `GetReport` returns a report if and only if the caller is `reporter_user_id` (`NOT_FOUND` otherwise); `ListMyReports` and `ListMyPenalties` return only the caller's own records.

---

## 4. States, Transitions, and Lifecycle

```
  SwapCompleted (Deal)           ---> CompletedSwapRecord: Recorded
  PaymentTimedOut (Deal)         ---> Penalty:             Active
  ReportAbuse (User)             ---> AbuseReport:         Recorded
```

| Entity | Current State | Trigger | Guard | Target State | Store Fact | Published Event |
|---|---|---|---|---|---|---|
| `CompletedSwapRecord` | *None* | `SwapCompleted` (Deal) | invariants 3–4 pass; `swap_id` not yet on user's stream | `Recorded` | `CompletedSwapRecorded` (on both parties' streams) | *None* |
| `CompletedSwapRecord` | `Recorded` | `SwapCompleted` (Deal) | `swap_id` already recorded | `Recorded` | *None* (idempotent no-op) | *None* |
| `Penalty` | *None* | `PaymentTimedOut` (Deal) | invariant 5 passes; `(PaymentTimeout, swap_id)` not recorded | `Active` | `PenaltyRecorded` (`Full` if 1 unpaid; `Half` if 2) | `PenaltyApplied` |
| `Penalty` | `Active` | `PaymentTimedOut` (Deal) | `(PaymentTimeout, swap_id)` already recorded | `Active` | *None* (idempotent no-op) | *None* |
| `AbuseReport` | *None* | `ReportAbuse` (User) | invariants 7–10 pass | `Recorded` | `AbuseReportRecorded` (on `target_user_id` stream) | `AbuseReported` |
| `AbuseReport` | `Recorded` | `ReportAbuse` (User) | matching `(reporter_user_id, idempotency_key)` and parameters | `Recorded` | *None* (returns existing report) | *None* |

---

## 5. Event Store, Consumed Events, and Projections

### 5.1 Events Listened To

Reputation listens to Deal's swap outcome events on `deal.events` and processes each delivery idempotently:

- **`SwapCompleted`:** Appends `CompletedSwapRecorded` to both `requester_user_id` and `target_user_id` streams (recording the counterparty on each) and updates `user_reputations`.
- **`PaymentTimedOut`:** Appends `PenaltyRecorded` (`PaymentTimeout`) to each stream listed in `unpaid_user_ids` (`Full` for one unpaid party, `Half` each when both missed payment), updates `penalties` and `user_reputations`, and publishes `PenaltyApplied`.
- **Other Deal events** (`SwapCreated`, `LockerFeePaid`, `SwapCancelled`, and Negotiation events) are ignored (`PaymentTimedOut` already carries `unpaid_user_ids`).

### 5.2 Event Store (ADR 0021)

Following [ADR 0021](../adr/0021-event-source-reputation.md) and [reputation-event-store.md](../guidelines/reputation-event-store.md):

- Reputation stores immutable domain facts in one stream per user (`stream_id = user_id`), keyed with an expected stream version on append and a `schema_version` for non-destructive read-time upcasting.
- Stored payloads (`CompletedSwapRecorded`, `PenaltyRecorded`, `AbuseReportRecorded`) are defined in [reputation_store_events.proto](../../api/taakht/reputation/v1/reputation_store_events.proto) alongside queryable counterparty (`other_party_user_id`) and timestamp (`occurred_at`) attributes so pair-history queries do not decode payloads.
- Storage layout, column indexing, upcasting chains, and projection-update timing follow [reputation-event-store.md](../guidelines/reputation-event-store.md).

### 5.3 Minimal Projections

All projections live in Reputation's database and are rebuildable from scratch by replaying the event streams in version order:

- **`user_reputations`:** Per-user summary keyed by `user_id` holding `stream_version`, `completed_swaps_count`, `active_penalties_count`, `reports_against_count`, and `updated_at`.
- **`penalties`:** Per-penalty read model keyed by `penalty_id` (unique per `(user_id, reason, source_id)`), backing `ListMyPenalties`.
- **`abuse_reports`:** Per-report read model keyed by `report_id` (unique per `(reporter_user_id, idempotency_key)` when non-empty and `(reporter_user_id, target_user_id, target_kind, target_reference_id)` when `target_reference_id` is non-empty), backing `GetReport` and `ListMyReports`. Updated in the same database transaction as the stream append so its unique constraints enforce cross-stream retry idempotency and target deduplication atomically.

### 5.4 Recording a Report

When an authenticated user invokes `ReportAbuse`:
1. Validate invariants 7–9 (trimmed non-self target, valid reason/description, valid `ReportTarget`).
2. Enforce invariant 10: check `(caller, idempotency_key)` first (returning the existing report on matching retry, or rejecting with `INVALID_ARGUMENT` on parameter mismatch) and duplicate specific-reference guards (`(caller, target_user_id, target_kind, target_reference_id)`, rejecting with `ALREADY_EXISTS`).
3. Rehydrate `target_user_id`'s `UserReputation` stream, append `AbuseReportRecorded` at the expected version (with `reporter_user_id` as the counterparty attribute), update `abuse_reports` and `user_reputations`, and enqueue `AbuseReported` in the outbox within the same transaction. *(Forwarding to the host platform's external abuse-report system via `ReportProvider` is a no-op/stub behind the internal outbound port in Phase 1.)*

---

## 6. Service API Contracts (`reputation_service.proto`)

Public endpoints are exposed under `/v1/reputation/...` in package `taakht.reputation.v1`, with caller identity supplied via `x-user-id`:

- **`ReportAbuse(ReportAbuseRequest) -> ReportAbuseResponse`** (`POST /v1/reputation/reports`)
  - Records a misconduct report against `target_user_id` and emits `AbuseReported`.
- **`GetReport(GetReportRequest) -> GetReportResponse`** (`GET /v1/reputation/reports/{report_id}`)
  - Returns an abuse report submitted by the calling user (`NOT_FOUND` otherwise).
- **`ListMyReports(ListMyReportsRequest) -> ListMyReportsResponse`** (`GET /v1/reputation/reports`)
  - Lists all abuse reports submitted by the calling user, ordered newest-first (`reported_at` descending).
- **`ListMyPenalties(ListMyPenaltiesRequest) -> ListMyPenaltiesResponse`** (`GET /v1/reputation/penalties`)
  - Lists all penalties recorded on the calling user's own account, ordered newest-first (`applied_at` descending).

---

## 7. Kafka Domain Events (`reputation_events.proto`)

Reputation publishes domain events to the `reputation.events` topic, partitioned by the affected user's `user_id` (`target_user_id` for `AbuseReported`):

| Event Message | Trigger | Key Payload Fields | Downstream Reaction |
|---|---|---|---|
| **`PenaltyApplied`** | `PaymentTimedOut` from Deal | `penalty_id`, `user_id`, `reason`, `weight`, `source_id`, `counterparty_user_id`, `occurred_at` | Audit / downstream listeners. |
| **`AbuseReported`** | Valid `ReportAbuse` | `report_id`, `target_user_id`, `reporter_user_id`, `reason`, `target_kind`, `target_reference_id`, `occurred_at` | Audit / downstream listeners. |

---

## 8. Alignment with Phase 1 Scope & Later Phases

- **Phase 1 Implementation:**
  - Per-user event-sourced `UserReputation` streams (`stream_id = user_id`) with lazy rehydration, optimistic concurrency, `schema_version` upcasting support, and transactional outbox.
  - Idempotent consumption of `SwapCompleted` and `PaymentTimedOut` on `deal.events` (`CompletedSwapRecorded`, `PenaltyRecorded` with `Full`/`Half` weight, and `PenaltyApplied` outbox event).
  - Abuse reporting and user self-reads (`ReportAbuse`, `GetReport`, `ListMyReports`, `ListMyPenalties`) with `AbuseReportRecorded`, `AbuseReported`, retry idempotency, and specific-target deduplication.
  - Minimal rebuildable projections: `user_reputations`, `penalties`, and `abuse_reports`.
- **Postponed to Later Phases:** *(Details in [parked-ideas.md](../product/parked-ideas.md#reputation-phase-2-deliberately-deferred).)*
  - **Trust Score Calculation & Publishing (`TrustScoreUpdated`):** Calibrated scoring formula, instant-effect reporter threshold (`INSTANT_APPLIED`), and publishing `TrustScoreUpdated` for Matching ranking.
  - **Post-Deal Satisfaction Reviews (`SubmitReview`):** Collecting `ReviewSubmitted` within the post-swap review window.
  - **Admin Moderation, Objections, Waivers, & User Suspension:** `ConfirmReport`, `RejectReport`, `FileObjection`, `UpholdObjection`, `DismissObjection`, `WaivePenalty`, `SuspendUser`, and `ReinstateUser`.
  - **Two-Way User Blocking (`BlockUser` / `UnblockUser`):** `blocked_pairs` projection and `UserBlocked` / `UserUnblocked` integration across Deal, Matching, and Communication.
  - **Anti-Collusion Pair Cap & List Pagination:** Pair-frequency limits over the indexed event-store columns and cursor pagination on `ListMyReports` / `ListMyPenalties`.
  - **Real `ReportProvider` Wiring:** Forwarding abuse reports to the host platform's external abuse-report system behind the internal `ReportProvider` outbound port.
