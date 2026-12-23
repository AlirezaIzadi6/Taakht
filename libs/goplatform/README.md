# goplatform

Minimal shared Go platform library (`github.com/AlirezaIzadi6/Taakht/libs/goplatform`) for Taakht Go services.

## Packages

- `identity`: gRPC server interceptor and context helpers for `x-user-id` / `x-user-role` and the fail-closed `system:` + `x-internal-token` guard (ADR 0009, ADR 0010).
- `logging`: JSON-lines `slog` logger (`ts`, `level`, `service`, `msg`, `request_id`, `user_id`), `x-request-id` server interceptor, and gRPC access-log server interceptor.
- `health`: `/healthz` and `/readyz` HTTP handler (2s per-check timeout, readiness failures logged at `Warn`) and `NewServer` with `ReadHeaderTimeout`.
- `postgres`: `pgx/v5` (`pgxpool`) setup and embedded `goose/v3` migration runner via `pgx/v5/stdlib`.

## Usage in a Go service

Each service under `src/services/<name>/` is its own Go module and references this library via a `replace` directive in its `go.mod` (no `go.work` is used):

```go
require github.com/AlirezaIzadi6/Taakht/libs/goplatform v0.0.0

replace github.com/AlirezaIzadi6/Taakht/libs/goplatform => ../../../libs/goplatform
```

## Entry criteria

Only add code here if it is:
1. A cross-service platform convention (identity, logging, health, DB/messaging plumbing), or
2. Infrastructure code needed by at least two Go services.

Domain logic, service-specific helpers, and generated `gen/go` contracts do not belong in `libs/goplatform`.
