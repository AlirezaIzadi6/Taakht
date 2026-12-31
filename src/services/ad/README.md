# Ad service

The Ad service is the single authority and system of record for barter advertisements in Taakht. It is implemented in Go with a PostgreSQL datastore and gRPC/REST APIs.

The domain design is [ad.md](../../../docs/domain/services/ad.md) and the Slice 1 unit test matrix is [ad.md](../../../docs/testing/ad.md). This readme covers how the service is structured and run.

## Ports & environment

- gRPC `9101`, health HTTP `8101` (`/healthz`, `/readyz`) ([service conventions](../../../docs/guidelines/service-conventions.md)).
- Environment variables: `GRPC_ADDR` (`:9101`), `HTTP_ADDR` (`:8101`), `DATABASE_URL`, `TAXONOMY_GRPC_ADDR` (`:9201`), `LOG_LEVEL`, `INTERNAL_TOKEN`, `OTEL_SERVICE_NAME`.

## Structure

Clean Architecture layout inside `src/services/ad`:

- `internal/domain`: pure domain types (`Ad`, `AdVersion`, `Criteria`, `AdState`), invariants, and structured `ValidationError` (zero I/O).
- `internal/application`: use cases (`CreateAd`, `GetAd`, `GetAdVersion`, `ListMyAds`) and port interfaces (`AdRepository`, `TaxonomyCatalog`, `Clock`, `IDGenerator`).
- `internal/infrastructure`: PostgreSQL repository (`pgxpool`) and startup in-memory `TaxonomyCatalogClient`.
- `internal/api`: gRPC `AdServiceServer` implementation and `google.rpc.BadRequest` error mapping.
- `migrations`: embedded `goose` SQL migrations (`ads`, `ad_versions`).
- `cmd/ad`: binary entrypoint, health server, gRPC server with `libs/goplatform` interceptors, and graceful shutdown.

## Slice 1 scope

Implemented: `CreateAd`, `GetAd`, `GetAdVersion`, `ListMyAds`. Remaining RPCs (`EditAd`, `PublishAd`, `HideAd`, `ClaimLock`, `ReleaseLock`, `CloseAd`, `SuspendAd`, `ReinstateAd`) return `Unimplemented`. Transactional outbox and Kafka events are deferred to a subsequent slice.
