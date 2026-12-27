# AGENTS.md

Canonical working agreement for this repository, for humans and agents. It is a router and a
list of hard rules, not a document: every line is read on every task, so detail lives in `docs/`.
Other tool files (`CLAUDE.md`, `.cursor/rules`, `.github/copilot-instructions.md`) must only point
here, never restate these rules. The document map is [docs/README.md](docs/README.md).

## Hard rules

| Rule | Why |
|---|---|
| `api/**/*.proto` is the only contract source. Never restate fields, enums or routes in docs | Two copies always drift |
| Generated code (`gen/`, `Grpc.Tools` output) is never committed and never edited | `make generate` rebuilds it |
| Every phase-1 behaviour must already be written somewhere in `docs/`; if it is not, it is open | The agent must not invent a decision |
| Phase 2 items stay in `product/parked-ideas.md` and `open-items.md` "Later". Never implement them | Scope creep is the main failure mode here |
| An accepted ADR is immutable: a change means a new ADR plus `Superseded by NNNN` | See [adr/README.md](docs/adr/README.md) |
| `open-items.md` ids are stable: never renumber, never delete a closed row | ADRs and guidelines reference them |
| History is linear: rebase, never merge `main` into a branch; PRs use "Rebase and merge" | Enforced by CI |
| Conventional Commits in English (hook enforces the format); no fixup commits in a PR | See [development-process.md](docs/process/development-process.md) |
| Documentation and identifiers in English; Persian only for user-facing copy | [docs/README.md](docs/README.md) |

## Task protocol

1. Read the task: `gh issue view <n> --repo AlirezaIzadi6/Taakht` and open its sub-issues and
   linked PRs. The issue is the spec; the repo docs are the rules. Work outside the issue gets its
   own issue or is left out. To create or change an issue, follow
   [issue-conventions.md](docs/process/issue-conventions.md).
2. Route by the issue's `area` field (table below) and read only those documents.
3. If a rule is missing, a contract or event change is involved, or the issue is ambiguous, ask
   before writing code. Ask once, with a concrete proposal.
4. Write the tests first (see `docs/testing/README.md` and the context's test matrix), then the
   implementation. Tests and implementation land in the same commit.
5. Update the documents the change affects (routing table, right column) following
   [doc-conventions.md](docs/process/doc-conventions.md).
6. `make lint` and `make test` pass for the touched modules (`make generate` after a proto edit).
   Open the PR with: what changed, which docs were touched, assumptions made, and open questions.

## Routing table

| Issue area | Read first | Update after a change |
|---|---|---|
| `ad` | [domain/ad.md](docs/domain/ad.md), [ADR 0017](docs/adr/0017-take-the-exclusive-ad-lock-in-the-ad-service.md) | `domain/ad.md`, its test matrix, proto if the contract moves |
| `matching` | [domain/matching.md](docs/domain/matching.md), [ADR 0019](docs/adr/0019-use-elasticsearch-for-the-matching-index.md) | `domain/matching.md`, `evidence/` for a new experiment |
| `deal` (negotiation) | [domain/negotiation.md](docs/domain/negotiation.md), [testing/negotiation.md](docs/testing/negotiation.md), ADR 0016 and 0017 | `domain/negotiation.md`, `testing/negotiation.md`, both negotiation protos |
| `deal` (swap) | [domain/swap.md](docs/domain/swap.md), [testing/swap.md](docs/testing/swap.md), ADR 0016 and 0018 | the swap doc, its test matrix, swap protos |
| `communication` | [domain/communication.md](docs/domain/communication.md) | `domain/communication.md`, its test matrix, `communication_service.proto` |
| `reputation` | [ADR 0021](docs/adr/0021-event-source-reputation.md), [reputation-event-store.md](docs/guidelines/reputation-event-store.md) | `domain/reputation.md`, the event-store guideline |
| `api` | [api-conventions.md](docs/guidelines/api-conventions.md), `buf.yaml` | `api/`, `api-conventions.md`; rerun `make generate` and `make gateway` |
| `platform`, `deploy` | [architecture-overview.md](docs/architecture/architecture-overview.md), `guidelines/deployment.md` | overview, the decisions log if a decision is made |
| `seed`, `mock` | [service-conventions.md](docs/guidelines/service-conventions.md), `docs/testing/README.md` | the mock's README, `service-conventions.md` for ports/ids |
| `docs` | [docs/README.md](docs/README.md), [doc-conventions.md](docs/process/doc-conventions.md) | the affected document only |

A new decision that is expensive to reverse is an ADR; a cheap one is a guideline edit; an
unresolved one is an `open-items.md` row. The gate is the rule of thumb in
[adr/README.md](docs/adr/README.md). Product rules and rejected features go to
[product/business-decisions-log.md](docs/product/business-decisions-log.md); evidence and spikes
to `docs/evidence/`.
