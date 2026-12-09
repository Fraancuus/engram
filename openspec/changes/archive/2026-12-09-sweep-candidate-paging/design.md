## Context

`sweep.Pruner` is `PruneCandidates` plus `DeleteIfStale`, defined in `sweep` and implemented by `neo4j.Store`, `mock.MemStore` and `mock.FakeStore`. `tick` repeats `pass` while it read a full batch and pruned something, at most 24 passes (`sweep-daily-claim` D7). Measured on `main`: 10 survivors ahead of 100 decayed at batch 10 gave 1 read, 0 pruned; 9 ahead gave 24 reads, 24 pruned, 85 left.

## Goals / Non-Goals

**Goals:**
- A backlog behind survivors drains within the existing 24-pass bound.
- No row skipped and no page read twice in one attempt.
- Eval figures unchanged.

**Non-Goals:**
- Decay in Cypher, a persisted cursor, or a change to the 24-pass bound, the batch or the claim.

## Decisions

**D1. Keyset cursor on `id` (argued).** `PruneCandidates(ctx, before, after engram.MemoryID, limit)`: `WHERE ... AND m.id > $after`, `WITH m ORDER BY m.id LIMIT $limit`, every value a bound parameter. `id` has a uniqueness constraint (`memory_id`), so the order is total and needs no tie-break. Rejected: ordering by `last_accessed` (does not separate survivors, brainstorm A); decay in Cypher (forks the formula, B); `SKIP` (deletes shift pages, C); `(last_accessed, id)` (more machinery, no gain, D).

**D2. The drain walks pages (measured by the red and green tests).** `pass(ctx, now, after)` returns `(pruned, read, last, err)`; `tick` sets `after = last` and breaks when `read < batch`. It no longer breaks on `n == 0`, so the page after a full page of survivors is read. A backlog that is an exact multiple of the batch costs one extra read, of an empty page.

**D3. Termination and no skip (argued).** `after` strictly increases (the next page has `id > last`) and at most 24 passes run, so the walk ends and no id is read twice in an attempt. A delete removes a row and moves no id, so a page boundary cannot skip a row. A row created or reinforced mid-walk with `id <= after` waits for the next attempt; a row inside grace is not a candidate anyway.

**D4. The cursor resets every granted attempt (argued).** It is a local of `tick`, empty at the start. Reach per attempt is `24 x batch` rows from the front (12,000 at 500). Rows pruned in an attempt leave the front, so the next attempt reaches further. Survivors never leave the front: more than 12,000 of them sorting first would hide the decayed rows behind. Accepted for v1; a persisted cursor would be a second `:OpsState` value.

**D5. `SweepOnce` reads one page (measured).** It calls `pass(ctx, now, "")`. The eval arms size the batch to `store.Len()`, so one page holds every candidate; `go run ./cmd/eval --ci` output equals `main`'s apart from p50/p95.

**D6. Fakes (argued).** `mock.MemStore.PruneCandidates` filters `id > after`, sorts by id and truncates to `limit` (it used insertion order). `mock.FakeStore` records the cursor in `PruneAfter` and still returns its configured rows, so existing sweep tests keep their meaning. A `pagingPruner` in `sweep_test.go` honours cursor and limit for the new cases.

Ports consumed: `sweep.Pruner` only. No new package or interface; `engram.go` is unchanged.

## Risks / Trade-offs

- [More than 12,000 survivors sort ahead of decayed rows] -> a run cannot reach the rows behind them. Not measured on a real store; accepted for v1, a persisted cursor is the follow-up.
- [Each attempt re-reads the survivors at the front] -> at most 24 reads of 500 rows a day.
- [`MemStore` order changes from insertion to id] -> only which rows `limit` keeps when it truncates; the eval does not truncate (measured: figures equal).
