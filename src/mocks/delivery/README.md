# Delivery mock

Mock implementation of `DeliveryProvider` for phase 1. It stands in for the external locker partner: it opens a reservation and a payment session per leg, reports a payment back to Deal, answers status queries, and cancels or refunds a reservation. There is no real partner behind it.

The domain boundary it serves is in [swap.md](../../../docs/domain/swap.md).

## Contract

- gRPC: `taakht.delivery.v1.DeliveryService`, defined in [`api/taakht/delivery/v1/delivery_service.proto`](../../../api/taakht/delivery/v1/delivery_service.proto).
- It is an internal service and is not exposed at the edge; no RPC has a `google.api.http` annotation.
- The mock also **calls out**: to report a payment it invokes `taakht.deal.swap.v1.SwapService/RecordLockerPayment` on the Deal service. This is the same direction the real partner's webhook takes, so the mock exercises the real flow rather than a shortcut. It is the only mock that depends on a core service's contract.

| RPC | Purpose | Idempotency |
|---|---|---|
| `CheckEligibility` | whether a user may use the locker service in a city | read-only |
| `CreatePaymentSession` | opens one reservation for one Swap leg and returns the reservation id, the payment link and the expiry | by `idempotency_key`, conventionally `<swap_id>:<party>`; a retry returns the same reservation |
| `GetPaymentStatus` | the current status of a reservation and when it was paid | read-only |
| `CancelReservation` | withdraws a reservation | by `reservation_id` |
| `RefundPayment` | returns a payment made after the Swap was cancelled | by `reservation_id` |

Every input carries one leg: `swap_id` and `party` on a session, `reservation_id` on a status, cancel or refund. The mock never receives the agreement, the other leg or the Terms.

## Ports and configuration

- gRPC `9202`, health HTTP `8202` ([service conventions](../../../docs/guidelines/service-conventions.md)).
- `GRPC_ADDR`, `HTTP_ADDR`; the Deal address for the payment callback.

## Behaviour in phase 1

- A session expires one hour after it is created, matching the Swap payment deadline.
- Payment is simulated: a session reports `PENDING` until it is told otherwise, and a seeded trigger completes it. The trigger is a setting, not a decision.
- `CheckEligibility` answers from the seeded user set. It is consulted when the Terms are agreed, so a locker leg that reaches Swap has already passed it.
- No money moves. The payment link is a placeholder and the partner holds no funds.

## Run and test

```bash
make up
# or, without Docker:
docker compose --project-directory deploy/compose up -d postgres kafka
```
