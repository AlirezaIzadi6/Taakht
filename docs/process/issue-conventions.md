# Issue conventions

How a task is written and tracked. This is the single source of truth; the issue template and any
agent or tool instructions point here and do not restate it. The team works from the `Taakht` GitHub
Project (board) and the `Phase 1` / `Phase 2` milestones ([development-process.md](development-process.md)).

## One task, one issue

- Every piece of work has an issue before it starts, and its PR closes it (`Closes #N`).
- The issue is the scope. Work that is not in the issue gets its own issue or is left out; do not grow
  a task while doing it.
- Small enough for one person to finish in a few days. Anything bigger than 5 points is split.

## Title

`<area>: <imperative English sentence>`, for example `ad: add the ClaimLock RPC`.

Areas (the same values as the `Area` field on the board): `ad`, `matching`, `communication`,
`negotiation`, `swap`, `reputation`, `platform`, `gateway`, `api`, `deploy`, `seed`, `mock`, `demo`,
`docs`.

## Body

A short flat bullet list in English, about 3 to 7 lines, no headings:

- the pieces of work, concrete enough to check;
- what is explicitly out of scope or deferred, when it would otherwise be assumed;
- dependencies as `Blocked by #N` or `Related to #N`.

## Fields

| Field | Rule |
|---|---|
| Assignee | The person who does it |
| Milestone | `Phase 1` or `Phase 2` |
| Project | `Taakht` |
| Area | Same as the title prefix |
| Estimate | 1, 2, 3, 5 or 8 points |
| Iteration | The current sprint; left empty only when no sprint is active |
| Epic | Only when asked for; the task is then a sub-issue of it |

## Sprints

One week, Saturday to Friday. A sprint can be extended by agreement; the end date is then moved on the
board, and items keep their iteration.
