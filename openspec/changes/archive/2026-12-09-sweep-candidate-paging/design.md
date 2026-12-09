## Context

`sweep.Pruner` is `PruneCandidates` plus `DeleteIfStale`, defined in `sweep` and implemented by `neo4j.Store`, `mock.MemStore` and `mock.FakeStore`. `tick` repeats `pass` while it read a full batch and pruned something, at most 24 passes (`sweep-daily-claim` D7). Measured on `main`: 10 survivors ahead of 100 decayed at batch 10 gave 1 read, 0 pruned; 9 ahead gave 24 reads, 24 pruned, 85 left.

## Goals / Non-Goals

**Goals:**
- A backlog behind survivors drains within the existing 24-pass bound.
- No row skipped and no page read twice in one attempt.
- Eval figures unchanged.

**Non-Goals:**
- Decay in Cypher, a cursor persisted in Neo4j, or a change to the 24-pass bound, the batch or the claim.

## Decisions

**D1. Keyset cursor on `id` (argued).** `PruneCandidates(ctx, before, after engram.MemoryID, limit)`: `WHERE ... AND m.id > $after`, `WITH m ORDER BY m.id LIMIT $limit`, every value a bound parameter. `id` has a uniqueness constraint (`memory_id`), so the order is total and needs no tie-break. Rejected: ordering by `last_accessed` (does not separate survivors, brainstorm A); decay in Cypher (forks the formula, B); `SKIP` (deletes shift pages, C); `(last_accessed, id)` (more machinery, no gain, D).

**D2. The drain walks pages (measured by the red and green tests).** `pass(ctx, now, after)` returns `(pruned, read, last, err)`; `tick` sets `after = last` and breaks when `read < batch`. It no longer breaks on `n == 0`, so the page after a full page of survivors is read. A backlog that is an exact multiple of the batch costs one extra read, of an empty page.

**D3. Termination and no skip (argued).** `after` strictly increases (the next page has `id > last`) and at most 24 passes run, so the walk ends and no id is read twice in an attempt. A delete removes a row and moves no id, so a page boundary cannot skip a row. A row created or reinforced mid-walk with `id <= after` waits for the next attempt; a row inside grace is not a candidate anyway.

**D4. The cursor survives a run that stops at the bound (measured, argued).** `Sweeper.cursor` is read and written only by `tick`, and `tick` runs on the `Run` goroutine one attempt at a time (tests call it sequentially), so it needs no lock and passes `-race`. A granted attempt starts at `s.cursor`; one that stops at the 24-pass bound stores the last id it advanced to; one that reaches a short page stores empty, so the next starts from the front. A denied claim, a failed first pass and a recovered panic leave it alone. Survivors at the front can no longer hide the rows behind them: `TestTickReachesRowsBehindMoreThanTheBoundOfSurvivors` (300 survivors then 100 decayed at batch 10) prunes 0 in the first attempt and 100 in the second; before, 0 in every attempt. Argued: a restart or another process starts from the front, which only costs one run of reach; a row with an id before the cursor waits for the next wrap.

**D5. `SweepOnce` reads one page (measured).** It calls `pass(ctx, now, "")`. The eval arms size the batch to `store.Len()`, so one page holds every candidate; `go run ./cmd/eval --ci` output equals `main`'s apart from p50/p95.

**D6. Fakes (argued).** `mock.MemStore.PruneCandidates` filters `id > after`, sorts by id and truncates to `limit` (it used insertion order). `mock.FakeStore` records the cursor in `PruneAfter` and still returns its configured rows, so existing sweep tests keep their meaning. A `pagingPruner` in `sweep_test.go` honours cursor and limit for the new cases.

Ports consumed: `sweep.Pruner` only. No new package or interface; `engram.go` is unchanged.

## Risks / Trade-offs

- [A restart, or another process, loses the cursor] -> that run starts from the front; with a shared store only the granted process's cursor matters, and a lost one costs at most the reach of one run.
- [A run that resumes past the last row reads one short page and resets] -> that day's run prunes nothing and the next starts from the front; accepted.
- [`MemStore` order changes from insertion to id] -> only which rows `limit` keeps when it truncates; the eval does not truncate (measured: figures equal).
