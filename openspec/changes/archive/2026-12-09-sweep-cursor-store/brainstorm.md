## Design Summary

Issue #54: after `sweep-candidate-paging` (#53) a granted run walks candidates by id and stops at 24 pages, keeping its cursor in `Sweeper.cursor`. `engramd` usually restarts with each agent session, and the daily claim (#49) goes to whichever process asks first, so the cursor is usually lost and most runs start at the front. A store with more than 12,000 past-grace survivors sorting first by id still hides decayed rows.

Measured on the unchanged code (fresh `Sweeper` per run, as a new process is): 300 survivors then 100 decayed rows at batch 10: every run reads the same 24 pages and prunes 0. Live: 60 procedural rows then 4 episodic rows at batch 2, second run by a new `Sweeper` over the real store left all 4 decayed rows (mutation of the new code that ignores the stored cursor reproduces it).

Chosen: keep the cursor as a `cursor` property on the claim's `:OpsState` node. `ClaimRun` returns it with a granted claim; the claim holder writes where it stopped (or clears it on a short page) when its run ends.

## Alternatives Considered

### Alternative A: A separate `:OpsCursor` node or key
- **Approach**: second node per job.
- **Cons**: a second statement and a second constraint to keep in step with the claim; the claim already locks the node that decides who may run (argued).
- **Why not chosen**: more schema for no gain.

### Alternative B: Write the cursor inside the claim statement, advancing it per page
- **Approach**: the sweep writes the cursor after every page.
- **Cons**: 24 writes a run instead of one; a crash mid-run is not a case worth the cost, since the next run only re-reads at most one run of pages (argued).
- **Why not chosen**: one write at the end is enough.

### Alternative C: Persist to a file next to the process
- **Cons**: another process on another host or working directory cannot see it; the store is the shared state (argued).
- **Why not chosen**: does not solve the issue.

### Alternative D: One combined `Claim` returning a struct with a `Save` method
- **Cons**: a closure that returns a closure hides when the write happens; two plain func types match `Claim` today (argued).
- **Why not chosen**: more shape than two funcs.

## Agreed Approach

`sweep.Claim` gains the cursor in its result; a second func type `sweep.SaveCursor` is passed to `Run`. `(*neo4j.Store).ClaimRun` returns the cursor, and a new `SetRunCursor` writes it only while `last_run_at` still equals the claim's time. `Sweeper.cursor` is removed.

## Key Decisions

- The write is guarded by the claim's own time (`WHERE o.last_run_at = $claimedAt`, after the same SET/REMOVE lock trick as the claim). A holder whose run outlived its window cannot overwrite the newer run's cursor. Measured: `TestStoreSetRunCursorIgnoresSupersededHolder` is red with the guard removed.
- A nil claim (tests, eval) starts at the front and keeps nothing: the stored cursor is the only cursor, and the eval reads `SweepOnce`, which never used it.
- A failed save is logged once by `tick`, does not fail the run and does not change what is recorded; the next run starts from the older stored cursor (or the front if none). A cancelled run does not save.
- No schema change: a property on an existing node, and a node that has no `cursor` has none.

## Open Questions

- How many past-grace survivors a real store holds is still unmeasured. The design does not depend on it.
