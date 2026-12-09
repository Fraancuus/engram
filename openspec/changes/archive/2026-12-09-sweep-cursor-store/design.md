## Context

`sweep.tick` walks candidate pages by id, at most 24 per granted run (`sweep-candidate-paging` D2 to D4); `Sweeper.cursor` remembered where a run stopped. `(*neo4j.Store).ClaimRun` grants one run per 24 hours through `(:OpsState {key, last_run_at})` (`sweep-daily-claim`). `engramd` restarts with each agent session, so the in-memory cursor is usually gone when the next claim is won.

## Goals / Non-Goals

**Goals:**
- Whichever process wins the next claim resumes where the last granted run stopped.
- Two processes never overwrite each other's cursor.
- A failed write never fails a run.

**Non-Goals:**
- Per-page writes, a second node, a file, a change to the bound, the batch or the window.

## Decisions

**D1. The cursor is a `cursor` property on the claim's node (argued).** One node per job already exists and the claim already locks it. A fresh job has no `cursor`; a cleared one has none (`SET o.cursor = null` removes it), so a node that never stopped at a bound looks as it did before. No schema change: the constraint is on `key` only. Rejected: a second node (a second statement to keep in step, brainstorm A), per-page writes (24 writes a run instead of one, B), a file (not shared across working directories, C).

**D2. `ClaimRun` returns the cursor on a granted claim (measured).** The statement ends `RETURN count(o) AS claimed, head(collect(o.cursor)) AS cursor`: `head(collect())` is null when none and keeps the single row that `count` gives when the `WHERE` drops the node. A denied claim returns no cursor. Signature `(granted bool, cursor engram.MemoryID, err error)`. Proof: `TestStoreRunCursorRoundTrip`, `TestStoreClaimRunWindow` (unchanged properties `[key last_run_at]` after a fresh claim).

**D3. `SetRunCursor` writes only for the run that holds the claim (measured, argued).** `MATCH (o:OpsState {key}) SET o.claim_lock = true REMOVE o.claim_lock WITH o WHERE o.last_run_at = $claimedAt SET o.cursor = CASE $cursor WHEN '' THEN null ELSE $cursor END`. The SET and REMOVE take the node's write lock before the `WHERE` reads, as `ClaimRun` does, so the check and the write are one atomic step against a concurrent claim. `claimedAt` is the `now` the claim was granted with, which `ClaimRun` stored as `last_run_at`. Measured: with the guard replaced by `WHERE true`, `TestStoreSetRunCursorIgnoresSupersededHolder` fails; with it, it passes, as does `TestStoreSetRunCursorRace` (30 rounds, a superseded save racing the newer claim and save; the final cursor is always the newer one; this race test did not fail with the guard removed, so it does not prove the guard, the deterministic test does). Argued: two holders overlap only if one run outlives the 24-hour window; the superseded one then finds `last_run_at` changed and writes nothing, and its own prunes are unaffected. No node is created: `MATCH`, not `MERGE`. The save is a no-op, not an error, when superseded: the run did its job.

**D4. The port is two funcs in `sweep` (argued).** `type Claim func(ctx, now) (granted bool, cursor engram.MemoryID, err error)` and `type SaveCursor func(ctx, claimedAt time.Time, cursor engram.MemoryID) error`; `Run(ctx, firstDelay, claim, save)`. `cmd/engramd` closes both over the store with the job key. Rejected: one interface with two methods (the closures already exist and `Run` takes no store), a claim that returns a closure (hides when the write happens, D in the brainstorm). `Sweeper.cursor` is removed.

**D5. `tick` saves once, at the end (measured).** A granted attempt starts at the claimed cursor, walks pages as before and calls `save(ctx, now, after)`: `after` is the last id when the bound stopped it, empty on a short page. A first-pass failure returns without saving (nothing advanced); a later failure saves the last page that did advance. Proof: `TestTickCursorResumesAfterBound`, `TestTickFreshSweeperResumesFromStoredCursor` (a new `Sweeper` over the same fake claim reaches the 100 decayed rows behind 300 survivors; with the claimed cursor ignored it prunes 0), `TestTwoSweepersShareStoredCursorLive` (real store, batch 2, 60 survivors then 4 decayed rows: the first run cannot reach them, the second `Sweeper` removes all 4; with the cursor ignored it leaves 4).

**D6. A failed or cancelled save does not fail the run (measured).** A save error is logged once at error level by `tick` (the layer that decides) and is not returned; the attempt still records its prunes, so `Stats()` is unchanged. The stored cursor stays the older one, so the next run starts from it or from the front if none; it re-reads at most one run of pages, which prunes nothing already pruned. When `ctx` is cancelled the save is skipped and nothing is logged (a cancelled call is not a failure). Proof: `TestTickSaveFailureIsLoggedOnceAndRunRecords`, `TestTickCancelledSaveIsQuiet`.

**D7. A nil claim starts at the front and saves nothing (argued).** The stored cursor is the only cursor now. Tests and the eval pass a nil claim; the eval calls `SweepOnce`, which reads one page from the front and never used the cursor, so it does not move (measured: `go run ./cmd/eval --ci` prints "eval gate passed" and equals `main`'s output apart from p50/p95). `TestTickNilClaimStartsFromFront`.

Ports consumed: `sweep.Claim`, `sweep.SaveCursor`, `sweep.Pruner`. No new package or interface; `engram.go` is unchanged.

## Risks / Trade-offs

- [Cancellation mid-run skips the save] -> the next run starts from the older cursor and repeats at most one run of reads.
- [A run that dies before the save] -> same; the claim already consumed the window, so the next resume is a day later.
- [A cursor id past the last row] -> the next run reads one empty page, prunes nothing and clears it; accepted (as `sweep-candidate-paging` D4).
- [The race test is weak] -> the guard is proven by the deterministic test; the argument for the lock is as for `ClaimRun`'s.
