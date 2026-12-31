# Deal service

The Deal service is one deployable .NET service holding two modules, **Negotiation** and **Swap**, as a modular monolith ([ADR 0016](../../../docs/adr/0016-structure-deal-as-modular-monolith.md)). Each module owns its own domain, its own tables and its own API contract; they do not share a transaction.

The domain designs are [negotiation.md](../../../docs/domain/services/negotiation.md) and [swap.md](../../../docs/domain/services/swap.md). This readme covers how the service is built, not what the domain means.

> The service is not scaffolded yet (#83). This readme records the decisions that the domain designs deliberately leave to the implementation, so they are not lost when the code is written.

## Ports

- gRPC `9103`, health and metrics HTTP `8103` ([service conventions](../../../docs/guidelines/service-conventions.md)).
- `GRPC_ADDR`, `HTTP_ADDR`, `DATABASE_URL`, `KAFKA_BROKERS`, `INTERNAL_TOKEN`, `OTEL_*`.

## API contracts

Both modules ship protos under the Deal package, one directory per module, and the Deal host serves both:

- `api/taakht/deal/negotiation/v1/` — `taakht.deal.negotiation.v1`
- `api/taakht/deal/swap/v1/` — `taakht.deal.swap.v1`

They are never merged into one `deal_service.proto` ([api conventions](../../../docs/guidelines/api-conventions.md)).

## Persistence

One PostgreSQL database for Deal, with a separate schema per module. A module never reads or writes the other module's tables; when the Swap module needs something Negotiation decided, it arrives through the agreement or through an event.

## The Swap Saga

[ADR 0018](../../../docs/adr/0018-run-the-swap-lifecycle-as-a-saga.md) runs the Swap lifecycle as a Saga orchestrated by the Swap module. The domain document states the steps and their compensations; this section states how they survive failure.

### Write-ahead lock record

The Swap is persisted in `Locking` **before** the claim is sent to Ad, and Ad's answer is applied afterwards. Persisting after the call instead would mean a crash between Ad committing the claim and Deal recording the Swap; the retry would mint a new Swap id, and Ad would refuse the second claimant for the same two Ads, destroying a valid agreement and leaving both Ads locked with no owner.

The same record (keyed by `(negotiation_id, proposal_id)`) is what makes a repeated `AgreementReached` delivery reuse one Swap id instead of racing a second claim, and once a refused attempt moves internally to `LockRefused`, any late redelivery for that agreement is ignored rather than retried.

### Event and step in one transaction

Each transition writes the Swap row and its event together in one local transaction using the transactional outbox ([ADR 0014](../../../docs/adr/0014-publish-events-through-a-transactional-outbox.md)), so no event is published for a transition that did not commit, and no transition commits without its event.

The relay publishes the outbox rows to Kafka with at-least-once delivery ([ADR 0015](../../../docs/adr/0015-deliver-events-at-least-once-with-idempotent-consumers.md)). Intervals and relay behaviour follow the [outbox and sweeper conventions](../../../docs/guidelines/outbox-and-sweepers.md).

### Confirmation of external steps

An external step — notifying Negotiation of the lock outcome, claim, close, release, cancel a reservation, refund — may fail after the local transaction committed. The Swap aggregate holds domain state only; whether a downstream step has been acknowledged is **not** aggregate state. It is tracked beside the Swap, in a step record read by the retry process:

| Step | Recorded when |
|---|---|
| Ad claim | the lock is answered and applied |
| Negotiation lock outcome | Negotiation has recorded the lock outcome (success, `AlreadyLocked`, or `VersionChanged`) |
| Ad closure | both Ads are closed after `Completed` |
| Ad release | the lock is released after `Cancelled` |
| Reservation cancellation | every reservation held by a locker leg is cancelled |
| Late-payment refund | a payment that arrived after `Cancelled` is refunded |

A step that is not confirmed is retried until it is. `Ad closure` waits until `Negotiation lock outcome` is confirmed so `AdClosed` can never arrive on `ad.events` while Negotiation is still `WaitingForLock`. Retrying is idempotent on both sides: the domain guards the state transition, and each external operation is idempotent by Swap id or reservation id. Nothing here is a domain rule — the domain rule is the outcome ("a cancellation frees the Ads and cancels the reservations"), and this is how that outcome is reached after a failure.

### Sweepers

The payment deadline and the pending agreement are enforced by sweepers inside Deal rather than by a timer per aggregate, with the intervals in the [conventions](../../../docs/guidelines/outbox-and-sweepers.md).

A Swap whose locker leg has no reservation is picked up by the same retry process, so a lost payment session is requested again instead of leaving the leg pending until the deadline.

## The delivery provider

`DeliveryProvider` is a separate service owned outside the Deal service. Swap holds a gRPC client for it as an infrastructure dependency; the domain depends on an interface, and the stub never appears in a domain type.
