## Why

Sweep candidates are read with no order, 500 at a time, and the sweep keeps rows still above the retrievability floor. Past-grace survivors (reinforced, high importance, procedural) can fill the batch, so a granted run prunes nothing, or one row a pass, and decayed rows behind them are never reached (#48). With one granted run a day this stalls pruning for the whole store. A cursor lets the drain walk past survivors.

## What Changes

**Milestone.** No new milestone. Post-M6 cleanup of M4's sweep (PRD section 9), the follow-up that `sweep-daily-claim` named.

**Candidate paging**
- From: `PruneCandidates(ctx, before, limit)` returns up to `limit` rows in no order; the drain stops when a pass prunes nothing.
- To: `PruneCandidates(ctx, before, after, limit)` returns rows with `id > after`, ordered by `id`; the drain walks pages with the last id as the cursor and stops on a short page or after 24 passes.
- Reason: survivors cannot block rows behind them; a page boundary neither skips nor repeats a row, because the cursor only increases and a delete moves no id; a run that stops at the bound resumes there next time.
- Impact: the `sweep.Pruner` port changes; `neo4j.Store`, `mock.MemStore`, `mock.FakeStore` and test fakes follow. No change to any eval figure.

**Out of scope**
- Filtering survivors in Cypher or ordering by decay (decay stays pure Go).
- A cursor persisted in Neo4j. The cursor lives on the `Sweeper` and resumes across granted runs of one process.
- Anything on the v2 list.

## Capabilities

### New Capabilities
None.

### Modified Capabilities
- `sweep-schedule`: the drain requirement walks pages instead of stopping on a pass that prunes nothing.
- `memory-store-fake`: `PruneCandidates` takes a cursor and returns candidates by id.

## Impact

`sweep/sweep.go`, `neo4j/store.go`, `mock/memstore.go`, `mock/fakes.go` and their tests; `openspec/specs/sweep-schedule` and `openspec/specs/memory-store-fake`. No domain (`engram.go`) change and no schema change (`memory_id` is already unique).
