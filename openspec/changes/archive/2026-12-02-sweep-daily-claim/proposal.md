## Why

Since `sweep-on-start` (merged, archived 2026-11-15), every `engramd` process sweeps one minute after it starts and then hourly, and an agent host starts one process per session. Several sessions in a day mean several passes over the same store, although a row only becomes prunable after 30 idle days. Franco decided on 2026-11-15 that one sweep a day is enough for the whole store, and that the time of the last sweep is kept in Neo4j as operational state, so processes sharing a store take turns.

## What Changes

**Milestone.** No new milestone. This continues the correction of M4's scheduled sweep (PRD section 9, "M4 — Type-aware decay") as post-M6 cleanup. It builds on `sweep-on-start` (first delay, archived 2026-11-15) and `sweep-delete-recheck` (#39: `Pruner` is `PruneCandidates` plus `DeleteIfStale`, and a delete re-checks the row under its lock), both merged.

**Operational state in Neo4j**
- A node per periodic job, `(:OpsState {key, last_run_at})`, with a uniqueness constraint on `key`, appended to `schema/001_init.cypher`.
- It is not a memory. No query over `:Memory` reads or writes it.
- Impact: existing volumes need `schema/001_init.cypher` applied again by hand. Measured on 2026-12-01: without the constraint the binary still runs and later claims stay exclusive, but the very first claim on a volume is granted to every caller that makes it at the same moment (design D10).

**A claim on the day's run**
- `(*neo4j.Store).ClaimRun(ctx, job, now, window)` records `now` and returns true if no run of the job is recorded or the recorded one is at least `window` old. Otherwise it returns false. One statement, exact under concurrency: probed on 2026-11-15 (brainstorm.md) and again on 2026-12-01 on Neo4j 5.26.27 with 20 and 50 callers (design D2).

**The sweep asks before it sweeps**
- From: `Run(ctx, firstDelay)` (`sweep/sweep.go:99`) sweeps on every tick.
- To: `Run(ctx, firstDelay, claim)` asks for the claim on every tick and sweeps only when it is granted. A nil claim sweeps on every tick.
- Confirmed by Franco on 2026-12-01 (design Open Question 1): a granted tick repeats the pass while the last one read a full batch of 500 and pruned something, at most 24 passes, so one run a day can clear what 24 hourly passes cleared before.
- `engramd` keeps the one-hour tick as the moment each process tries, and uses a 24-hour window.
- Impact: at most one granted run per 24 hours for the whole store, not at least one. A run that fails after its claim uses up that day.

**Out of scope**
- Persisting or reporting sweep stats store-wide. `memory_stats` keeps its per-process block and never reads `:OpsState`.
- A general key-value API for operational state. There is one method, for one job.
- Releasing a claim, leases, or any coordination beyond the single claim.
- Ordering or paging `PruneCandidates`. Its read has no `ORDER BY`, so 500 stale rows above the floor can fill every read and block pruning, today as after this change. That stays its own change. The drain of a backlog within a granted run is not out of scope: it is in (design D7, confirmed by Franco on 2026-12-01), and only the ordering or paging of the read stays out.
- A flag or environment variable for the window or the interval.
- Anything on the v2 list: per-namespace behaviour, consolidation, web UI, GPU/NPU, LLM extraction.

## Capabilities

### New Capabilities
- `ops-state`: the operational state Engram keeps in Neo4j beside its memories, and the atomic claim on a periodic job.

### Modified Capabilities
- `sweep-schedule` (`openspec/specs/sweep-schedule/spec.md`, from `sweep-on-start` and `sweep-delete-recheck`): a tick is an attempt, and a pass needs the claim.

## Impact

- `schema/001_init.cypher`: one constraint.
- `neo4j/store.go`: `ClaimRun`. New `neo4j/claim_integration_test.go` with throwaway keys.
- `sweep/sweep.go`: `type Claim`; `Run` and `tick` take the claim; `SweepOnce` keeps its signature and behaviour. `sweep/sweep_test.go`: claim granted, denied, failing, panicking, nil; the drain if Franco keeps it.
- `cmd/engramd/stdio_integration_test.go`: the startup log line names the window.
- `CONTRIBUTING.md`: the claim's race test joins the tests rerun when the Neo4j image changes.
- `cmd/engramd/main.go`: `sweepWindow`, `sweepJob`, the closure passed to `Run`.
- `README.md`, `CLAUDE.md`, `docs/demo.md`, `docs/engram-prd-v1.md`: the schema must be applied again on existing volumes; processes take turns.
- No change to the domain package, `mock/`, `mcp/`, `inference/` or dependencies.
- Eval: no change expected. The eval calls `sweep.New` and `SweepOnce` (`eval/arm.go:215`, `eval/locomo/run.go:122`), whose signatures and results do not change, and nothing under `mock/` or `eval/` is edited. `go run ./cmd/eval --ci` is run as a check, and any difference from the baseline stops the work.
