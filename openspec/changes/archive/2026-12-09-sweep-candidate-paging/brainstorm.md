## Design Summary

Issue #48: `(*neo4j.Store).PruneCandidates` returns up to 500 rows past the 30-day grace with no
`ORDER BY`. The sweep deletes only rows whose retrievability is below the floor, so rows that are
past grace but above it (reinforced, high importance, procedural) are read again and again.
`sweep-daily-claim` made it matter more: one granted run a day, whose drain stops at the first
pass that prunes nothing.

Measured on `main` (1779704), fake pruner at batch 10 (the issue's numbers, reproduced by
`TestTickPagesPastSurvivors` run against `main`'s `tick`):

| Case | Reads | Pruned | Left |
|---|---|---|---|
| 10 survivors ahead of 100 decayed | 1 | 0 | 110 |
| 9 survivors ahead of 100 decayed | 24 | 24 | 85 |

Chosen: page the candidates with a keyset cursor on `id`. `PruneCandidates(ctx, before, after, limit)`
returns rows with `id > after`, ordered by `id`; the sweep passes the last id of each page as the
next `after`, and the drain ends on a short page or after 24 passes, not on a pass that pruned
nothing. A run that stops at the bound leaves its cursor on the `Sweeper` for the next granted run; a run that reaches a short page resets it.

## Alternatives Considered

### Alternative A: Order by `last_accessed` ascending (issue option 1)
- **Approach**: `ORDER BY m.last_accessed` in the query; take the oldest first.
- **Pros**: one line of Cypher; no port change.
- **Cons**: retrievability also depends on stability, importance and type, so the oldest rows are
  not the most decayed. A procedural or high-importance row idle for a year sorts ahead of a
  decayed episodic row idle for 40 days. 500 such survivors still fill the batch and the drain
  still stops on a pass that prunes nothing (argued; the 10-survivors case has the same shape).
- **Why not chosen**: it shrinks the problem on typical data and does not remove it.

### Alternative B: Filter above-floor rows in the query (issue option 2)
- **Approach**: pass the decay parameters to Cypher and compute retrievability there.
- **Pros**: a batch would hold only rows the sweep will delete.
- **Cons**: decay is pure Go behind `DecayModel`, keyed by type, and the eval swaps models
  (`uniform` vs `type-aware`). The formula in Cypher forks it into a second place that must match
  the first, and the port would carry the model's parameters (argued, repo rule).
- **Why not chosen**: no strong reason once paging solves it without touching decay.

### Alternative C: Offset paging (`SKIP`)
- **Approach**: page by position.
- **Cons**: a pass deletes rows, so the next `SKIP n` skips the rows that moved up (argued).
- **Why not chosen**: skips rows silently. A keyset cursor is unaffected by deletes.

### Alternative D: Keyset on `(last_accessed, id)`
- **Approach**: oldest first, the cursor is the pair.
- **Cons**: a compound predicate in Cypher and a sort on an unindexed property, and the order buys
  nothing here (see A). `id` is unique-constrained, so it needs no tie-break.
- **Why not chosen**: more machinery for no measured gain.

## Agreed Approach

The id keyset cursor (the issue's option 3 with a stable order). It is the smallest change that
makes a backlog behind survivors drainable within the existing bound of 24 passes. Decay, the
clock and the parameterized-Cypher rule are untouched.

## Key Decisions

- The cursor is an `engram.MemoryID`, the last id of the previous page; empty means the start.
  Argued: it strictly increases, so a page is never read twice in an attempt, and deleting rows
  never shifts it, so no row is skipped.
- The cursor is a field on `Sweeper`, kept across granted attempts in one process and not
  persisted in Neo4j. A run that stops at the 24-pass bound resumes there next time, so survivors
  at the front cannot hide the rows behind them (measured: 300 survivors, then 100 decayed, are
  pruned by the second attempt). Argued: a restart or another process starts from the front, which
  only costs the reach of one run.
- `SweepOnce` reads only the first page. The eval batch is `store.Len()`, so it reads everything,
  and the eval is unchanged (measured: `--ci` output equals `main`'s apart from p50/p95).
- `mock.MemStore` returns candidates in id order (was insertion order). `FakeStore` records the
  cursor and still returns its configured rows.

## Open Questions

- How many past-grace rows sit above the floor on a real store? Not measured: the dev store holds
  305 `:Memory` rows, nearly all recent. The design does not depend on it.
