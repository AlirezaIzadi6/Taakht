# Communication Domain Design

This document specifies the domain model, invariants, policies, state machines, and communication contracts for the **Communication** service and the **`NotificationProvider`** mock in Taakht. Terms follow [ubiquitous-language.md](ubiquitous-language.md) and [event-storming.md](event-storming.md); architecture decisions follow [context-map.md](context-map.md) and [architecture-overview.md](../architecture/architecture-overview.md).

---

## 1. Overview and Responsibility

The Communication service is a **Supporting Context** implemented in Go with a PostgreSQL datastore. It is a downstream listener (**Conformist / Translator**) of domain events from Matching and Deal, and also hosts direct user-to-user chat for Phase 1.

Key responsibilities:
- **Direct Chat:** Managing independent, Ad-scoped 1-to-1 conversations (`Chat`) between two users, with text messages and read markers. Chat has no effect on Negotiation timers, counters, or states.
- **Notifications:** Translating upstream domain events into user-facing notifications (`Notification`), persisting them for in-app listing and read tracking, and dispatching them through the `NotificationProvider` adapter.
- **Match Notification Grouping:** Batching and rate-limiting `MatchFound` notifications per `(recipient_user_id, own_ad_id)` so newly published Ads are not bombarded by match bursts.

---

## 2. Ubiquitous Language & Core Concepts

| Term | Kind | Definition |
|---|---|---|
| **Chat** | Aggregate Root | An independent 1-to-1 conversation between two distinct users scoped to a single `Ad`. Uniquely identified by `(ad_id, participant_a, participant_b)`. |
| **Message** | Entity (inside `Chat`) | An immutable text message sent by one participant to the other inside a `Chat`, ordered by a per-chat sequence number. |
| **Notification** | Aggregate Root | A persisted user-facing alert produced from an upstream domain event (or grouped match batch), with a `ReadState` (`Unread` / `Read`) and delivery record. |
| **MatchBatch** | Internal Aggregation Policy | A per-`(recipient_user_id, own_ad_id)` batching and cooldown state machine persisted in PostgreSQL that groups `MatchFound` bursts into a single notification. |
| **`NotificationProvider`** | External Provider Interface | The outbound delivery adapter (mocked in Phase 1 under `src/mocks/notification`) representing the host platform's messaging/push channel. |

---

## 3. Aggregates and Invariants

### 3.1 The `Chat` Aggregate

The `Chat` aggregate consists of the aggregate root (`Chat`) and its append-only sequence of immutable `Message` entities.

```
+-------------------------------------------------------+
| Chat (Aggregate Root)                                 |
|   id: UUID                                            |
|   ad_id: UUID                                         |
|   participant_a: String  (canonical: a < b)           |
|   participant_b: String                               |
|   latest_seq: Int64                                   |
|   participant_a_last_read_seq: Int64                  |
|   participant_b_last_read_seq: Int64                  |
|   created_at: Timestamp                               |
|   updated_at: Timestamp                               |
+---------------------------+---------------------------+
                            | 0..*
                            v
+-------------------------------------------------------+
| Message (Immutable Entity)                            |
|   id: UUID                                            |
|   chat_id: UUID                                       |
|   seq: Int64 (1, 2, 3...)                             |
|   sender_id: String                                   |
|   body: String (1..2000 chars)                        |
|   sent_at: Timestamp                                  |
+-------------------------------------------------------+
```

### 3.2 The `Notification` Aggregate

```
+-------------------------------------------------------+
| Notification (Aggregate Root)                         |
|   id: UUID                                            |
|   recipient_user_id: String                           |
|   type: NotificationType                              |
|   title: String                                       |
|   body: String                                        |
|   reference_id: String (e.g. ad_id, negotiation_id)   |
|   state: Unread | Read                                |
|   source_key: String (idempotency key)                |
|   created_at: Timestamp                               |
|   read_at: Nullable<Timestamp>                        |
+-------------------------------------------------------+
```

### 3.3 Invariants (Aggregate Consistency Rules)

#### A. `Chat` Structural & Message Invariants
1. **Unique Conversation Key:** At most one `Chat` exists per `(ad_id, participant_a, participant_b)` where `participant_a < participant_b`. Calling `StartChat` for an existing key returns the existing `Chat` without creating a duplicate or re-emitting `ChatStarted`.
2. **No Self-Chat:** `participant_a != participant_b`; a user cannot start a chat with themselves on their own Ad.
3. **Non-Empty Bounded Message Body:** Every `Message` body must be non-empty after trimming whitespace and at most **2,000 characters** (Phase 1: text-only, no attachments).
4. **Strictly Monotonic Append-Only Messages:** Every message in a `Chat` receives a strictly increasing sequence number (`seq = latest_seq + 1`, starting at `1`). Messages are immutable (never edited or deleted in Phase 1).
5. **Monotonic Read Progress:** Read progress for each participant only moves forward and cannot exceed the latest message in the `Chat`. `MessageRead` is emitted only when progress actually advances.

#### B. `Chat` Authorization Rules
- Only the two participants (`participant_a` or `participant_b`) of a `Chat` may view its messages, send messages, or mark messages as read.

#### C. `Notification` Invariants
6. **Single Recipient Ownership:** Every `Notification` belongs to exactly one `recipient_user_id`. Only that user may list it or mark it as read.
7. **One-Way Read Lifecycle:** A `Notification` is created in `Unread` state and transitions only to `Read` via `MarkNotificationAsRead`. It never reverts to `Unread`; marking an already-`Read` notification is a no-op (no duplicate `NotificationRead` event).
8. **At-Most-Once Event Translation:** Each upstream domain event produces at most one `Notification` per recipient. *(Implemented via inbox deduplication on `(source_event_id, recipient_user_id)` per [ADR 0015](../adr/0015-deliver-events-at-least-once-with-idempotent-consumers.md).)*

#### D. Match Notification Policies
9. **Pair Deduplication:** A directed pair `(own_ad_id, matched_ad_id)` never triggers a match notification for the same recipient more than once.
10. **Burst Batching & Cooldown:** `MatchFound` events for the same `(recipient_user_id, own_ad_id)` are grouped in a short aggregation window (**30 seconds**) and dispatched as a single summary notification, followed by a **15-minute cooldown** during which newly discovered matches accumulate for the next summary. *(Supersedes the earlier undecided window in [matching.md](matching.md).)*

---

## 4. States, Transitions, and Lifecycle

### 4.1 `Chat` Lifecycle

In Phase 1, `Chat` has a single active state (`Open`). Closing or locking the underlying Ad does not close existing chats; old messages remain readable.

| Current State | Action / Command | Target State | Published Event | Notes |
|---|---|---|---|---|
| *None* | `StartChat` | `Open` | `ChatStarted` | Idempotent if `(ad_id, participant_a, participant_b)` already exists (no event on repeat). |
| `Open` | `SendMessage` | `Open` | `MessageSent` | Appends message; triggers push/notification to the recipient via `NotificationProvider`. |
| `Open` | `ReadMessages` | `Open` | `MessageRead` | Clamps `up_to_seq` to `latest_seq`; no-op if `up_to_seq <= last_read_seq`. |

### 4.2 `Notification` Lifecycle

```
+----------+   MarkNotificationAsRead   +--------+
|  Unread  | -------------------------> |  Read  | (Terminal)
+----------+                            +--------+
```

| Current State | Action / Command | Target State | Published Event | Notes |
|---|---|---|---|---|
| *None* | `DispatchNotification` (system) | `Unread` | `NotificationDispatched` | Persists record and calls `NotificationProvider.SendNotification`. |
| `Unread` | `MarkNotificationAsRead` | `Read` | `NotificationRead` | Records `read_at`. Idempotent if already `Read`. |

### 4.3 `MatchBatch` State Machine (Internal Grouping)

Each `(recipient_user_id, own_ad_id)` pair runs a persisted grouping state machine:

```
         MatchFound                  30s window elapsed
+------+ ----------> +------------+ -------------------> +----------+
| Idle |             | Collecting | (dispatch 1 summary) | Cooldown |
+------+ <---------- +------------+                      +----+-----+
   ^                                                          |
   |          15m elapsed & pending == 0                      |
   +----------------------------------------------------------+
              (if pending > 0: dispatch summary & restart 15m Cooldown)
```

- **`Idle`:** No pending matches and no active cooldown. First `MatchFound` stores the pair, sets a 30-second `flush_at` deadline, and enters `Collecting`.
- **`Collecting` (30s):** Additional `MatchFound` events for the same `(recipient_user_id, own_ad_id)` are added to the batch silently. When the 30s window elapses, one grouped notification is dispatched (*"1 new swap match..."* or *"N new swap matches..."*) and the state moves to `Cooldown` (15 minutes).
- **`Cooldown` (15m):** New `MatchFound` events arriving during cooldown are stored as pending without sending. When the 15m cooldown elapses: if pending > 0, one grouped notification is dispatched and a new 15m `Cooldown` begins; otherwise the state returns to `Idle`.
- **Persistence:** `MatchBatch` rows and their due timestamps (`flush_at` / `cooldown_until`) are persisted in PostgreSQL and swept by a background worker so service restarts do not drop queued matches.

---

## 5. Notification Translation & Event Mapping

In Phase 1, Communication subscribes to `matching.events` and `deal.events` (and its own `MessageSent` for outbound push delivery). Subscription to `ad.events` is deferred to later phases (Ad-watch notifications), since negotiation-affecting Ad edits are surfaced to negotiating parties via Deal's `ProposalRevised` event.

| Source Context | Consumed Event | Recipient(s) | Notification Content / Purpose | Grouping / Notes |
|---|---|---|---|---|
| **Matching** | `MatchFound` | Owners of both Ads | New swap match(es) found for your Ad | Grouped via `MatchBatch` + pair-deduped. |
| **Deal (Negotiation)** | `NegotiationOpened` | Target Ad owner | New swap request received | Instant. |
| **Deal (Negotiation)** | `NegotiationAccepted` | Requester | Your swap request was accepted | Instant. |
| **Deal (Negotiation)** | `NegotiationDeclined` | Requester | Your swap request was declined | Instant. |
| **Deal (Negotiation)** | `ProposalRevised` | Counterparty (both on Ad-change rebase) | Deal terms updated, or proposal rebased after an Ad edit | Includes reason when triggered by `RebaseProposal`. |
| **Deal (Negotiation)** | `NegotiationWithdrawn` | Counterparty | The other party withdrew from negotiation | Instant. |
| **Deal (Negotiation)** | `NegotiationExpired` | Both parties | Negotiation expired due to inactivity or cap | Instant. |
| **Deal (Negotiation)** | `NegotiationCancelled` | Both parties | Negotiation cancelled (e.g. item taken in another swap) | Includes reason. |
| **Deal (Swap)** | `SwapCreated` | Both parties | Agreement finalized; proceed to handover / locker fee | Covers `AgreementReached` to avoid duplicate alerts. |
| **Deal (Swap)** | `PaymentTimedOut` | Both parties | Swap failed due to payment timeout | Instant. |
| **Deal (Swap)** | `SwapCancelled` | Both parties | Swap was cancelled | Instant. |
| **Deal (Swap)** | `SwapCompleted` | Both parties | Swap completed; prompt to submit review | Instant. |
| **Communication** | `MessageSent` | Chat recipient | New chat message preview | Sent via `NotificationProvider` (no extra in-app `Notification` row). |

---

## 6. Service API Contracts

### 6.1 Public REST / gRPC Endpoints (`communication_service.proto`)

Public endpoints are exposed through the Envoy gateway (`/v1/communication/...`) under package `taakht.communication.v1` with verified `x-user-id` metadata.

- **`StartChat(StartChatRequest) -> StartChatResponse`** (`POST /v1/communication/chats`)
  - Starts or returns an existing `Chat` for `(ad_id, caller, recipient_user_id)`.
  - *Phase 1 simplification:* Communication trusts the supplied `ad_id` and `recipient_user_id` without a synchronous `Ad.GetAd` call.
- **`ListChats(ListChatsRequest) -> ListChatsResponse`** (`GET /v1/communication/chats`)
  - Lists all chats the calling user participates in, including `latest_seq` and unread count.
- **`ListMessages(ListMessagesRequest) -> ListMessagesResponse`** (`GET /v1/communication/chats/{chat_id}/messages`)
  - Returns messages in a `Chat` using forward cursor pagination (`after_seq`, `limit`). Reverse pagination (`before_seq`) is deferred beyond Phase 1.
- **`SendMessage(SendMessageRequest) -> SendMessageResponse`** (`POST /v1/communication/chats/{chat_id}/messages`)
  - Appends a text message to the `Chat` and emits `MessageSent`.
- **`ReadMessages(ReadMessagesRequest) -> ReadMessagesResponse`** (`POST /v1/communication/chats/{chat_id}/read`)
  - Advances the caller's read progress up to `up_to_seq` (clamped to `latest_seq`; no-op if `up_to_seq <= last_read_seq` or `<= 0`) and emits `MessageRead` only when advanced.
- **`ListNotifications(ListNotificationsRequest) -> ListNotificationsResponse`** (`GET /v1/communication/notifications`)
  - Lists the calling user's persisted notifications with token pagination (`page_token`, `limit`, `next_page_token`).
- **`MarkNotificationAsRead(MarkNotificationAsReadRequest) -> MarkNotificationAsReadResponse`** (`POST /v1/communication/notifications/{notification_id}/read`)
  - Marks a notification as `Read` and emits `NotificationRead` if it was `Unread`.

### 6.2 `NotificationProvider` Mock Contract (`notification_service.proto`)

Internal provider mock (`src/mocks/notification/`, ports gRPC `9203`, HTTP health `8203`) under package `taakht.notification.v1`:

- **`SendNotification(SendNotificationRequest) -> SendNotificationResponse`**
  - Idempotent delivery keyed by `idempotency_key`; records the notification payload (`recipient_user_id`, `title`, `body`, `category`, `reference_id`) and returns a `delivery_id`.
- **`ListDeliveries(ListDeliveriesRequest) -> ListDeliveriesResponse`**
  - Demo/test inspection endpoint with token pagination (`page_token`, `limit`, `next_page_token`) to view delivered notifications stored by the mock.

---

## 7. Kafka Domain Events (`communication_events.proto`)

All Communication events are published to the `communication.events` topic. Chat events use `chat_id` as the partition key; notification events use `recipient_user_id` as the partition key.

| Event Message | Trigger | Key Payload Fields | Downstream Reaction |
|---|---|---|---|
| **`ChatStarted`** | New `Chat` created | `chat_id`, `ad_id`, `participant_a`, `participant_b`, `occurred_at` | Audit / logging. |
| **`MessageSent`** | Message appended to `Chat` | `chat_id`, `message_id`, `seq`, `sender_id`, `recipient_id`, `body_preview`, `occurred_at` | Push notification via `NotificationProvider`. |
| **`MessageRead`** | Read cursor advances | `chat_id`, `reader_id`, `last_read_seq`, `occurred_at` | Audit / read-receipt sync. |
| **`NotificationDispatched`** | Notification persisted and sent | `notification_id`, `recipient_user_id`, `notification_type`, `reference_id`, `occurred_at` | Audit / logging. |
| **`NotificationRead`** | Recipient marks notification read | `notification_id`, `recipient_user_id`, `occurred_at` | Audit / logging. |

---

## 8. Alignment with Phase 1 Scope & Later Phases

- **Phase 1 Implementation:**
  - `Chat`: `StartChat`, `ListChats`, `ListMessages` (forward cursor), `SendMessage`, `ReadMessages`.
  - `Notification`: `ListNotifications`, `MarkNotificationAsRead`, Kafka event consumption with idempotency, and persisted `MatchBatch` grouping.
  - `NotificationProvider` mock (`SendNotification`, `ListDeliveries`).
  - Events: `ChatStarted`, `MessageSent`, `MessageRead`, `NotificationDispatched`, `NotificationRead`.
- **Postponed to Later Phases:**
  - **Two-way user blocking (`UserBlocked` / `UserUnblocked`):** Refusing `StartChat` and `SendMessage` between blocked users, and notifying the blocked user (neutral wording).
  - **Mute / Unmute Chat:** `MuteChat` / `UnmuteChat` commands to suppress push notifications for a specific chat.
  - **Ad Watch / Bookmark Notifications:** Subscribing to `ad.events` (`AdEdited` / `AdHidden` / `AdClosed`) for watchers who enabled notifications.
  - **Real-time delivery channel:** WebSocket / SSE push to connected clients (Phase 1 uses polling over REST).
  - **Reverse chat pagination (`before_seq`)** and **rich media in chat** (image or attachment messages).
  - **Synchronous Ad existence/ownership validation** in `StartChat`.
