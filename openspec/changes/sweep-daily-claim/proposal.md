## Why

After `sweep-on-start`, every `engramd` process sweeps one minute after it starts, and an agent host starts one process per session. Several sessions in a day mean several passes over the same store, although a row only becomes prunable after 30 idle days. Franco decided on 2026-11-15 that one sweep a day is enough for the whole store, and that the time of the last sweep is kept in Neo4j as operational state, so processes sharing a store take turns.

## What Changes

**Milestone.** No new milestone. This continues the correction of M4's scheduled sweep (PRD section 9, "M4 — Type-aware decay") as post-M6 cleanup. It depends on `sweep-on-start`, which must be merged and archived first.

**Operational state in Neo4j**
- A node per periodic job, `(:OpsState {key, last_run_at})`, with a uniqueness constraint on `key`, appended to `schema/001_init.cypher`.
- It is not a memory. No query over `:Memory` reads or writes it.
- Impact: existing volumes need `schema/001_init.cypher` applied again by hand before the new binary runs.

**A claim on the day's run**
- `(*neo4j.Store).ClaimRun(ctx, job, now, window)` records `now` and returns true if no run of the job is recorded or the recorded one is at least `window` old. Otherwise it returns false. One statement, exact under concurrency (probed on the live Neo4j, see brainstorm.md).

**The sweep asks before it sweeps**
- From: after `sweep-on-start`, `Run(ctx, firstDelay)` sweeps on every tick.
- To: `Run(ctx, firstDelay, claim)` asks for the claim on every tick and sweeps only when it is granted. A nil claim sweeps on every tick.
- `engramd` keeps the one-hour tick as the moment each process tries, and uses a 24-hour window.
- Impact: at most one pass per 24 hours for the whole store, not at least one. A pass that fails after its claim uses up that day.

**Out of scope**
- Persisting or reporting sweep stats store-wide. `memory_stats` keeps its per-process block and never reads `:OpsState`.
- A general key-value API for operational state. There is one method, for one job.
- Releasing a claim, leases, or any coordination beyond the single claim.
- Ordering or paging `PruneCandidates` (the 500-candidate cap). It matters more with one pass a day and is listed for Franco as its own change.
- A flag or environment variable for the window or the interval.
- Anything on the v2 list: per-namespace behaviour, consolidation, web UI, GPU/NPU, LLM extraction.

## Capabilities

### New Capabilities
- `ops-state`: the operational state Engram keeps in Neo4j beside its memories, and the atomic claim on a periodic job.

### Modified Capabilities
- `sweep-schedule`: a tick is an attempt, and a pass needs the claim. (The capability is created by `sweep-on-start`; this delta is written after that change is archived.)

## Impact

- `schema/001_init.cypher`: one constraint.
- `neo4j/store.go`: `ClaimRun`. New `neo4j/claim_integration_test.go` with throwaway keys.
- `sweep/sweep.go`: `Run` and `tick` take the claim. `sweep/sweep_test.go`: claim granted, denied, failing, nil.
- `cmd/engramd/main.go`: `sweepWindow`, `sweepJob`, the closure passed to `Run`.
- `README.md`, `CLAUDE.md`, `docs/demo.md`, `docs/engram-prd-v1.md`: the schema must be applied again on existing volumes; processes take turns.
- No change to the domain package, `mock/`, `mcp/`, `inference/` or dependencies.
- Eval: no change expected. The eval calls `sweep.New` and `SweepOnce`, which do not change, and nothing under `mock/` or `eval/` is edited. `go run ./cmd/eval --ci` is run as a check, and any difference from the baseline stops the work.
