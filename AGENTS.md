# AGENTS.md

Canonical working agreement for this repository, for humans and agents. It is a router and a
list of hard rules, not a document: every line is read on every task, so detail lives in `docs/`.
Other tool files (`CLAUDE.md`, `.cursor/rules`, `.github/copilot-instructions.md`) must only point
here, never restate these rules.

## What this repo is

Taakht is a goods-swap layer for a classifieds platform, with no money or escrow in the loop.
Five services: Ad (Go), Matching (Go), Deal (.NET modular monolith: Negotiation + Swap),
Communication (Go), Reputation (.NET, event-sourced); external providers sit behind mocks.
Phase 1 is one thin end-to-end deal flow. The document map is [docs/README.md](docs/README.md);
read it once, it says what belongs where.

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
   linked PRs. The issue is the spec; the repo docs are the rules.
2. Route by the issue's `area` field (see the table below) and read only those documents.
3. Check "Definition of ready". If a rule is missing, a contract change is involved, or the issue
   is ambiguous, ask before writing code. Ask once, with a concrete proposal.
4. Write the tests first (see `docs/testing/README.md` and the context's test matrix), then the
   implementation. Tests and implementation land in the same commit.
5. Update the documents the change affects (routing table, right column).
6. Run the checks for the touched modules, then open the PR with: what changed, which docs were
   touched, assumptions made, and open questions. The other person reviews.

## Routing table

| Issue area | Read first | Update after a change |
|---|---|---|
| `ad` | [domain/ad.md](docs/domain/ad.md), [ADR 0017](docs/adr/0017-take-the-exclusive-ad-lock-in-the-ad-service.md) | `domain/ad.md`, its test matrix, proto if the contract moves |
| `matching` | [domain/matching.md](docs/domain/matching.md), [ADR 0019](docs/adr/0019-use-elasticsearch-for-the-matching-index.md) | `domain/matching.md`, `evidence/` for a new experiment |
| `deal` (negotiation) | [domain/negotiation.md](docs/domain/negotiation.md), [testing/negotiation.md](docs/testing/negotiation.md), ADR 0016 and 0017 | `domain/negotiation.md`, `testing/negotiation.md`, both negotiation protos |
| `deal` (swap) | `domain/swap.md` (when it exists), ADR 0016 and 0018 | the swap doc, its test matrix, swap protos |
| `communication` | [domain/communication.md](docs/domain/communication.md) | `domain/communication.md`, its test matrix, `communication_service.proto` |
| `reputation` | [ADR 0021](docs/adr/0021-event-source-reputation.md), [reputation-event-store.md](docs/guidelines/reputation-event-store.md) | `domain/reputation.md`, the event-store guideline |
| `api` | [api-conventions.md](docs/guidelines/api-conventions.md), `buf.yaml` | `api/`, `api-conventions.md`; rerun `make generate` and `make gateway` |
| `platform`, `deploy` | [architecture-overview.md](docs/architecture/architecture-overview.md), `guidelines/deployment.md` | overview, the decisions log if a decision is made |
| `seed`, `mock` | [service-conventions.md](docs/guidelines/service-conventions.md), `docs/testing/README.md` | the mock's README, `service-conventions.md` for ports/ids |
| `docs` | [docs/README.md](docs/README.md) | the affected document only |

A new decision that is expensive to reverse is an ADR; a cheap one is a guideline edit; an
unresolved one is an `open-items.md` row. The gate is the rule of thumb in
[adr/README.md](docs/adr/README.md). Product rules and rejected features go to
[product/business-decisions-log.md](docs/product/business-decisions-log.md); evidence and spikes
to `docs/evidence/`.

## Definition of ready

Before coding, all of these must be true. If one is not, ask.

- The issue states the scope and what is explicitly out of scope.
- The affected context and its document are identified.
- Any contract or event change is named, with the compatibility impact.
- Decisions it relies on are linked (ADR, guideline, or open item with a default).
- Acceptance criteria map to rows of the context's test matrix (or add the rows).

## Definition of done

- Unit tests follow TDD and land in the same commit; new matrix rows exist where behaviour moved.
- `make lint` and `make test` pass for the touched modules.
- The documents in the routing table are updated, and no rule was copied into a second file.
- The PR body lists docs touched, assumptions, and open questions; no fixup commits.

## Document rules (kept here because agents edit docs)

- One rule, one place. Everything else links to it.
- Budgets: a context document stays around 200 lines (ceiling ~250); an ADR under a page;
  a guideline under ~60 lines. A document that cannot shrink is two documents.
- Domain documents describe behaviour, states and invariants. No pseudo-code, no proto fields, no
  HTTP paths, no Phase 2 detail beyond a one-line list.
- `open-items.md` is the only home for undecided things; `parked-ideas.md` for deliberately
  postponed features.
- `architecture-decisions-log.md` is chronological and append-only; add a dated section, never
  rewrite older entries. When the log and the overview disagree, the overview wins.
- When a decision changes, move the item out of `open-items.md` into the log (and an ADR if it
  passes the gate); do not leave both.

## Commands

Git Bash on Windows (`make` uses bash). `make tools` and `make setup` are one-time.

| Command | Use |
|---|---|
| `make generate` | Regenerate Go stubs from `api/` (run after any proto edit) |
| `make gateway` | Rebuild the Envoy image after a proto or gateway config change |
| `make lint` / `make test` | Full check, same as CI; slow because it builds every .NET solution |
| per module | While iterating: `cd src/services/<svc> && go test -race ./...` or `dotnet test` in the service's solution |
| `make gen-users` / `make gen-users-check` | After editing the auth mock's user file |
| `make up` / `make down` / `make reset` | Local stack; `reset` deletes the data volumes |

## Not here

No general programming advice, no language tutorials, no architecture recap, no board management,
no per-task specs. If a rule here grows a rationale longer than a line, it belongs in a document
under `docs/` and this file links to it.
