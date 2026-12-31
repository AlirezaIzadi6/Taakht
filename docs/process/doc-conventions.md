# Documentation conventions

How documentation is written and kept up to date. This is the single place for doc authoring rules; `AGENTS.md` only routes here.

## Boundaries

- **One rule, one place.** Link to the source instead of copying rules into a second file.
- **Domain service documents (`docs/domain/services/*.md`)** describe behaviour, states, and invariants only. No pseudo-code, no proto fields, no HTTP paths, and no Phase 2 detail beyond a one-line list.
- **Two-question rule for technical details:**
  1. Is it a system-wide shared mechanism (e.g. transactional outbox, inbox/idempotency, logging, error format)? Keep it only in `docs/guidelines/` (and its rationale in `docs/adr/`); zero lines in service docs.
  2. Is it a service-specific mechanism needed to understand domain behaviour (e.g. `ClaimLock`, `MatchBatch` windows, `Negotiation` clocks, Reputation event stream)? Document only its behavioural effect in that service's doc.
- **Historical artifacts:** `docs/domain/event-storming.md` is a historical workshop record; never edit it to match later code or spec changes.
- **Undecided vs decided:** `docs/open-items.md` is the only home for undecided questions; `docs/product/parked-ideas.md` holds deliberately postponed Phase 2 ideas. When a question is decided, move it out of `open-items.md` into `docs/architecture/architecture-decisions-log.md` (and an ADR if it passes the gate in [adr/README.md](../adr/README.md)) — never leave it in both.
- **Decisions log (`architecture-decisions-log.md`)** is chronological and append-only: add a dated section, never rewrite older entries. When the log and `architecture-overview.md` disagree, the overview wins.

## End-of-task check

Before opening a PR, run these three questions to decide what (if anything) to update:

1. **Did behaviour, an invariant, or a contract change?** Update the area's `domain/` doc and `testing/` matrix (plus `api/` if the contract moved).
2. **Was an open question settled or a convention/architecture decision changed?** Update `open-items.md`, `architecture-decisions-log.md` (or an ADR), `guidelines/`, or the service `README.md`.
3. **Did setup, ports, or everyday commands change?** Update `docs/get-started.md` or the root `README.md`.

If the answer to all three is no (e.g. an internal refactor or a bug fix matching the existing spec), touch no docs and write `None` under `## Docs touched` in the PR.
