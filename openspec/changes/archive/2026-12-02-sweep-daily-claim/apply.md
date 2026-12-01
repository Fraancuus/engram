# Apply Receipt

**Change**: `sweep-daily-claim`
**Iteration**: `1`
**Applied at**: `2026-12-01` (planning from 2026-12-01; the brainstorm and proposal date from 2026-11-15)
**Executor**: `subagent-driven-development`. The reviews were `architect` (Fable), `reviewer` (Opus), `security-auditor` and a whole-branch skeptic pass.

---

## Workspace

- **Worktree**: none. The main checkout.
- **Branch**: `feat/sweep-daily-claim`. Pushed; PR #49 open. HEAD `b3ddfa4` when this was written.

---

## Commits

- **Range**: `7bb8252..b3ddfa4`
- **Count**: `14` (`git log --oneline origin/main..HEAD`)

| Group | Commits |
|---|---|
| Planning | `7bb8252` (brainstorm, proposal), `98e7ef6` (design, specs, tasks, plan), `586f6f3` (visual plan), `4c64613` (Franco's rulings) |
| 1. Schema and store (`schema/`, `neo4j/`) | `b7cfe38` (`ops_state_key`), `077c63f` (`ClaimRun`, `TestStoreClaimRunWindow`), `452a294` (`TestStoreClaimRunExclusive`) |
| 2. Sweep (`sweep/`) | `707aa75` (`Claim`, `Run(ctx, firstDelay, claim)`, the claim branch in `tick`), `19a6ffe` (the drain, `pass`, `maxPassesPerRun`) |
| 3. Command (`cmd/engramd/`) | `3d0755c` (`sweepWindow`, `sweepJob`, the closure, `sweep_window` in the startup log) |
| 4. Docs | `94e6ec3` (re-apply step, take turns once a day), `1ae270c` (tasks ticked with proofs) |
| 5. Review fixes | `c4fdd47` (cancellation inside a drain, `TestTickDrainCancelled`), `b3ddfa4` (README stuck-claim recovery, review records) |

---

## Tasks

- **Completed**: `16 of 16` checkboxes in tasks.md are `- [x]`. 6.1 to 6.4 were ticked in the verify commit; 6.2 with a deviation (below), 6.4 from the task 5.4 run.

---

## What was built

1. `schema/001_init.cypher:23-26`: the uniqueness constraint `ops_state_key` on `:OpsState(key)`, `IF NOT EXISTS`.
2. `neo4j/store.go:548-582`: `(*Store).ClaimRun(ctx, job, now, window)`. One parameterized statement: `MERGE` the node, take its write lock with `SET o.claim_lock = true` / `REMOVE o.claim_lock`, then set `last_run_at = $now` only when it is null or at or before `$notBefore`. `now` and `now - window` are sent `.UTC()`, because the driver refuses the `Local` zone. Errors are wrapped `claim run %q: %w`.
3. `neo4j/claim_integration_test.go`: `TestStoreClaimRunWindow` (boundary rows, a clock ahead, a `Local` now, a cancelled context, the node's properties) and `TestStoreClaimRunExclusive` (20 callers through two drivers, 50 rounds, node missing and old run recorded).
4. `sweep/sweep.go`: `type Claim` (`:28`), `maxPassesPerRun = 24` (`:32`), `pass` (`:88-113`, which checks `ctx` before each delete), `Run(ctx, firstDelay, claim)` (`:119-138`), and `tick` (`:144-186`): `now` read once, the claim asked with it, a denied claim silent, a claim error logged once, then up to 24 passes while the last read a full batch and pruned something; cancellation breaks the loop and records what was pruned.
5. `sweep/sweep_test.go`: `TestTickClaimGranted`, `TestTickClaimDenied`, `TestTickClaimError`, `TestTickClaimPanicRecovered`, `TestRunAsksClaimEveryAttempt`, `TestTickDrain`, `TestTickDrainCancelled`; `TestRunCancelledDuringFirstDelay` also checks the claim was never asked. Existing tests pass a nil claim.
6. `cmd/engramd/main.go:37-40` and `:85-87`: the constants and the closure over `store.ClaimRun`; `:91` logs `sweep_window`. `cmd/engramd/stdio_integration_test.go:168` checks it.
7. Docs: `README.md`, `CLAUDE.md`, `CONTRIBUTING.md`, `docs/demo.md`, `docs/engram-prd-v1.md`.
8. The domain package and `mock/` do not change (design D4).

---

## Deviations from the plan

- **The drain is new against the 2026-11-15 proposal.** The proposal claimed only one run a day. The planner's probes showed that one 500-row pass a day is a throughput loss against the hourly passes on `main`, so design D7 added a drain of at most 24 passes per granted attempt. Franco approved it (design Open Question 1).
- **A denied claim logs nothing.** Neither a granted nor a denied claim writes a record, so the two-process check (task 5.4) had to read `memory_stats`, not the logs.
- **Cancellation handling was added after review** (`c4fdd47`). The plan did not say how the drain stops on cancellation. Before the fix, a cancel inside a pass left one Error line per remaining id, up to 500. The fix checks `ctx` before each delete and between passes, and records the rows pruned. A requirement "Cancellation ends an attempt quietly" and `TestTickDrainCancelled` were added. verify.md W1 finds two paths it still misses.
- **No `t.Parallel()` on the integration subtests.** `uniqueID` (`neo4j/store_integration_test.go`) is `time.Now().UnixNano()`, which collides between parallel subtests on Windows.
- **76 `:Memory` rows left by older tests** were seen during the integration run: 229 rows against 153 in task 5.4. Task 6.2 asked for a cleanup by exact id; it was not done. Tracked as #44.
- **Task 1.2 RED** failed first on the node check, not the T+1h row, because the stub writes nothing. Recorded in tasks.md.

---

## Evidence gathered during apply

From the implementers and reviewers, recorded in tasks.md:

- `TestStoreClaimRunWindow`: red against the stub, red without `.UTC()` (`Illegal zone identifier: "Local"`), green after.
- `TestStoreClaimRunExclusive`: with the lock lines removed, `old_run_recorded` failed 50 of 50 rounds; green on `-count=3` (11.2 s, 14.4 s, 12.1 s).
- The five claim tests in `sweep`: red with the claim ignored, green after. `TestTickDrain`: red with the bound at 1, green after.
- `TestStdioAllTools`: red without `sweep_window`, green after, TEI up.
- Skeptic: the exclusive claim had 0 bad rounds over 30 + 30 rounds with 24 separate drivers; the boundary is denied at `t0+window-1ns` and granted at `t0+window`; 500 `DeleteIfStale` calls took 3.46 s.
- Task 5.4: two real `engramd` processes on one store, `ENGRAM_DECAY=none`: exactly one swept (`last_run_at` on one, null on the other); `:OpsState` 0, then 1, then 0 after cleanup; `:Memory` 153 before and after.

Gate results on HEAD `b3ddfa4`, 2026-12-01, by the orchestrator:

- `go build ./...`: ok.
- `go test -race -coverprofile=cover.out ./...`: 11 packages ok. `./eval` 391.8 s. Coverage `sweep` 100.0%, `cmd/engramd` 17.1%.
- `golangci-lint run ./...`: 0 issues.
- `go run ./cmd/eval --ci`: "eval gate passed".
- Integration after `c4fdd47`: `neo4j` (51 s), `sweep`, `cmd/engramd`, `mcp` ok with the stack up, no `SKIP` naming `unavailable`.

---

## Next step

Read verify.md. W1 needs a `.go` change, so finalize and archive wait for the orchestrator.
