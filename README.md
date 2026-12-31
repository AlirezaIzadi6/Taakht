# Taakht

![Go](https://img.shields.io/badge/Go-1.27-00ADD8?style=flat&logo=go)
![.NET](https://img.shields.io/badge/.NET-10-512BD4?style=flat&logo=dotnet)
![DDD](https://img.shields.io/badge/Design-DDD-success?style=flat)

**A money-free goods-swap layer for a classifieds platform, where any price difference is settled directly between the two parties without escrow or wallets.**
Built around real distributed-systems boundaries—versioned Ads, 3-pillar Proposal snapshots, atomic cross-Ad locking, a Swap saga, two-way Matching, and event-sourced Reputation—in **Go 1.27**, **.NET 10**, **gRPC / REST (Envoy)**, **Kafka**, **PostgreSQL**, and **Elasticsearch**.

---

## The idea & Phase 1 boundaries

Many people hold low-value items that are uneconomical to sell for cash (high friction, steep discounts) and hard to barter in informal groups (no matching or safety net). Taakht lets users declare what they have and what they want, matches them asynchronously, and guides both sides through negotiation and handover.

- **No money through the platform:** no escrow, wallet, deposit, or commission. Any agreed price difference is settled directly between the parties; paid matching priority is the sole revenue idea.
- **Two handover methods only:** an integrated locker partner (each party pays their own leg fee within 1 hour) or in-person/courier arranged by the parties.
- **Honest framing:** a calculated bet for a Growth/Experiments team targeting engagement and idle-inventory reactivation, with a capped direct-revenue ceiling.

## Contexts & current status

> **Current state:** Domain specs, ADRs, Protobuf contracts, CI, Envoy gateway, Docker Compose, `libs/goplatform`, `auth`/`taxonomy` mocks, and **Ad Slice 1** (`CreateAd`, `GetAd`, `GetAdVersion`, `ListMyAds`) are implemented. The remaining Ad slices and the other four core services are designed and queued for implementation.

| Component | Responsibility | Class | Phase 1 Status |
|---|---|---|---|
| **Ad** (Go 1.27) | Versioned Ads (`Published ⇄ Hidden`), atomic 2-Ad `ClaimLock`, `CloseAd` | Core | **In progress** (Slice 1 implemented) |
| **Matching** (Go 1.27) | Two-way async & sync candidate discovery, Eligibility Config, ES index | Core | **Designed** (`.proto` + domain spec) |
| **Deal** (.NET 10) | Modular monolith: **Negotiation** (3-pillar proposals, clocks) + **Swap** (lock saga, audit vault) | Core | **Designed** (`.proto` + domain spec) |
| **Communication** (Go 1.27) | Downstream event-to-notification translator + minimal REST polling chat | Supporting | **Designed** (`.proto` + domain spec) |
| **Reputation** (.NET 10) | Event-sourced internal trust score, penalties, abuse reports | Supporting | **Designed** (`.proto` + domain spec) |
| **Provider adapters** | Peripheral dependencies behind ports: `AuthProvider`, `TaxonomyProvider`, `DeliveryProvider`, `NotificationProvider`, `ReportProvider`, `KYCProvider` | Generic | **Mock** (`auth` & `taxonomy` implemented) |

## Reading paths (`2 → 1 → 3`)

Start from the gate that matches what you want to evaluate:

1. **Business & Domain (`2`):** [Business Summary](docs/product/business-summary.md) — problem statement, revenue model, risk containment, and Phase 1 limitations (links onward to [business decisions](docs/product/business-decisions-log.md), [parked ideas](docs/product/parked-ideas.md), and [domain service specs](docs/domain/services/)).
2. **Architecture, Trade-offs & Evidence (`1`):** [Architecture Overview](docs/architecture/architecture-overview.md) — system boundaries, service map, sync/async communication, and trade-offs (links onward to [ADRs](docs/adr/README.md) and [measured evidence](docs/evidence/README.md)).
3. **Team, Process & Agent Workflow (`3`):** [Development Process](docs/process/development-process.md) — two-person Scrum, linear rebase workflow, testing strategy, and spec-driven AI rules (links onward to [guidelines](docs/guidelines/), [testing](docs/testing/README.md), and [AGENTS.md](AGENTS.md)).

For the full documentation index, see [docs/README.md](docs/README.md); undecided questions live in [docs/open-items.md](docs/open-items.md).

## Quick start

You need `git`, `.NET 10 SDK`, and `Go 1.27` installed (on Windows, run `make` from Git Bash).

```bash
git clone https://github.com/AlirezaIzadi6/Taakht.git
cd Taakht
make setup   # checks prerequisites, installs lefthook/golangci-lint if missing, registers hooks
make up      # starts Postgres, Kafka, Envoy gateway (http://localhost:8080), and implemented services
```

Everyday commands: `make fmt` (auto-fix style), `make lint` (matches CI), `make test` (all .NET & Go tests), `make generate` (rebuild Protobuf code). See [Get started](docs/get-started.md) for details.

## Repository layout

```text
Taakht/
├── api/        Protobuf contracts (only source of truth for RPCs and events)
├── docs/       product, domain, architecture, ADRs, evidence, guidelines, testing, process
├── deploy/     Docker Compose for local development
├── gateway/    Envoy edge gateway config (REST/JSON to gRPC, JWT validation)
├── libs/       shared per-language platform libraries (e.g. libs/goplatform)
├── spikes/     throwaway experiments behind docs/evidence/
├── src/        services (src/services/) and peripheral mocks (src/mocks/)
└── tools/      dev-keys and seed tools (seed-users, seed-ads, seed-neighbourhoods)
```

## Contributing

- **Linear history & Conventional Commits:** rebase onto `main` (never merge `main`), merge PRs with "Rebase and merge", and pass the `ci-ok` check.
- **Language:** English for all code, identifiers, commits, and docs; Persian only for user-facing copy.
- **Docs & ADRs:** one rule in one place; see [doc conventions](docs/process/doc-conventions.md) and [ADR rules](docs/adr/README.md).
