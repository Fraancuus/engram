## Design Summary

**What Franco asked for.** One decay sweep a day is enough for the whole store. An agent host
starts one `engramd` process per session, so several processes share one Neo4j over a day. After
the change `sweep-on-start`, each of them sweeps one minute after it starts. Franco wants the
processes to take turns: the first one of the day sweeps, the others do not. The time of the last
sweep is kept in Neo4j, in a place for operational state.

**This change builds on `sweep-on-start`.** That change gives `Run` its first delay. It is merged
and archived (`openspec/changes/archive/2026-11-15-sweep-on-start/`), and so is
`sweep-delete-recheck` (#39), which made `sweep.Pruner` `PruneCandidates` plus `DeleteIfStale`
and added two requirements to `openspec/specs/sweep-schedule/spec.md`. Design, specs, tasks and the
plan were written on 2026-12-01 against that code and spec. This brainstorm records the direction
and the evidence gathered on 2026-11-15; where it is no longer true it is corrected in place.

**The design.**

- **State.** One node per periodic job: `(:OpsState {key: 'sweep', last_run_at: <datetime>})`,
  with a uniqueness constraint on `key`. It is not a memory, and no query over `:Memory` touches
  it. The constraint is appended to `schema/001_init.cypher`, which is idempotent and applied by
  hand.
- **Claim.** `(*neo4j.Store).ClaimRun(ctx, job string, now time.Time, window time.Duration) (bool, error)`.
  In one statement: if no run of `job` is recorded, or the recorded one is at least `window` old,
  record `now` and return true. Otherwise return false. `now` is a parameter; the query never
  calls Cypher `datetime()`.
- **Sweeper.** `Run` takes the claim as a function:
  `Run(ctx, firstDelay, claim func(ctx context.Context, now time.Time) (bool, error))`. `tick`
  reads `now` from the injected clock once, asks for the claim with it, and sweeps with the same
  `now` only if the claim was granted. A nil claim sweeps on every tick. `Pruner`, `New`,
  `SweepOnce` and `mock/` do not change, so the eval is untouched.
- **`engramd`.** `sweepInterval` stays one hour and becomes the moment each process tries.
  `sweepWindow = 24 * time.Hour` is how old the last run must be. `main.go` passes a closure that
  calls `store.ClaimRun(ctx, "sweep", now, sweepWindow)`.
- **`memory_stats`.** No change. The sweep block stays per process and in memory, and never reads
  `:OpsState`. `sweep-on-start` already words the description so it stays true: null and 0 say
  nothing about the store (`mcp/server.go:149`).

**The claim statement, proved on the live Neo4j.**

```cypher
MERGE (o:OpsState {key: $key})
SET o.lock = true
WITH o
WHERE o.last_run_at IS NULL OR o.last_run_at <= $notBefore
SET o.last_run_at = $now
RETURN count(o) AS claimed
```

Neo4j evaluates a `WHERE` before it takes the write lock. The dummy write `SET o.lock = true`
takes the node's lock first, so the comparison that follows reads the committed value. A probe ran
300 rounds per cell with 2 and 8 simultaneous callers, through one driver and through two:

| Statement | Constraint, node missing | Constraint, node exists | No constraint, node missing | No constraint, node exists |
|---|---|---|---|---|
| Without the lock write | exactly one claim in 300 of 300 | more than one claim in 300 of 300 | more than one in 298 to 300 | more than one in 299 to 300 |
| With the lock write (chosen) | exactly one in 300 of 300 | exactly one in 300 of 300 | more than one in 300 of 300 | exactly one in 300 of 300 |

So the statement needs both parts. The lock write makes the claim exact on an existing node. The
constraint makes it exact for the very first claim, when concurrent `MERGE`s would otherwise each
create their own node. The sequential checks also passed: first claim true, second claim in the
same window false, a claim exactly at the boundary true, a claim after the window true. No
deadlock, transient error or driver retry was seen.

Correction, 2026-12-01: `SET o.lock = true` leaves a `lock` property on the node. The design uses
the form of `DeleteIfStale` (#39) instead, `SET o.claim_lock = true` then `REMOVE o.claim_lock`,
which leaves only `key` and `last_run_at`. The probe was redone on Neo4j 5.26.27 with 20 and 50
callers, 50 rounds per cell, and the result above still holds (design D2).

## Alternatives Considered

### Alternative A: A third method on `sweep.Pruner`

- **Approach**: `Pruner` gains `ClaimRun`, and `tick` calls it on the store it already holds.
- **Pros**: no new parameter on `Run`; the store is already there.
- **Cons**:
  - `mock.MemStore`, `mock.FakeStore` and the test `panicPruner` (`sweep/sweep_test.go:166`) must implement a claim that
    `SweepOnce` never calls, and `SweepOnce` is the only path the eval runs.
  - It edits `mock/`, which the eval links, for a capability the eval does not use.
- **Why not chosen**: it widens an interface for all its implementers to serve one caller.

### Alternative B: The claim is a function passed to `Run` (chosen)

- **Approach**: `Run(ctx, firstDelay, claim)`. `main.go` builds the closure over the store.
- **Pros**:
  - Only `Run` needs the claim, and `Run` has one caller. That is the reasoning that put
    `firstDelay` on `Run`.
  - `Pruner`, `New`, `SweepOnce` and `mock/` are untouched. No new interface.
  - Unit tests pass a fake function; nothing needs a store.
- **Cons**: `Run` takes a third argument, and the closure in `main.go` has no automated test.
- **Why chosen**: the smallest surface, and the eval cannot be affected.

### Alternative C: Check, sweep, then record

- **Approach**: read the last run, sweep if it is old enough, then write the new time.
- **Pros**: a failed pass does not use up the day.
- **Cons**: two store methods instead of one, and two processes can both pass the check before
  either records, so both sweep.
- **Why not chosen**: it does not deliver "one process sweeps". Losing a day to a failed pass
  costs nothing when rows become prunable only after 30 idle days.

### Alternative D: No gate

- **Approach**: leave `sweep-on-start` as it is. Each process sweeps one minute after it
  starts, then hourly.
- **Pros**: no schema, no store method, no shared state. An extra pass costs milliseconds, and
  overlapping passes are safe: since #39 each delete re-checks its row under the row lock.
- **Cons**: several sessions a day mean several passes a day.
- **Why not chosen**: Franco decided he wants one sweep a day for the whole store, with the state
  in Neo4j.

### Also dropped

- **A lock file on disk.** It is not smaller once it is keyed per store, and Franco wants the
  state in Neo4j.
- **One 24-hour interval for both the tick and the window.** A renewal would sit exactly on the
  boundary: the ticker fires on monotonic time and `tick` reads wall time after scheduling
  jitter, so "24 hours have passed" becomes a coin flip, and a long-lived process whose claim was
  denied would wait another full day. Two constants avoid both.
- **Releasing the claim when a pass fails.** One more method and one more race, to win back a day
  that does not matter.

## Agreed Approach

Alternative B with the claim statement above. Franco decided the direction on 2026-11-15: one
sweep a day for the whole store, state in Neo4j, as its own change after `sweep-on-start`. He has
not yet reviewed this design; the open questions below go into its visual plan.

**What "one a day" means.** At most one pass per 24 hours for the whole store, not at least one.
Each process tries one minute after it starts and then every hour. A try costs one small write.
The pass happens at the first try made at least 24 hours after the last claim.

**Claim first.** The claim is taken before the pass. If the pass then fails, or the session ends
right after the claim, that day's pass is lost and the next one is a day later.

**The clock stays injected.** `tick` reads `now` once from `engram.Clock`. The same value goes to
the claim and to `SweepOnce`. The adapter stores that value and never asks the database for the
time.

**The eval does not move.** It calls `sweep.New` and `SweepOnce` only. Neither changes, and
nothing under `mock/` or `eval/` is edited.

## Key Decisions

1. Label `OpsState`, properties `key` and `last_run_at`, constraint `ops_state_key`. The job key
   `"sweep"` is a constant in `cmd/engramd/main.go` beside the other sweep constants.
2. `ClaimRun` takes a job key so integration tests can use throwaway keys and never touch the
   production node. It takes a `window time.Duration`, not a second `time.Time`, because two
   adjacent time arguments swap silently.
3. The claim is a function argument to `Run`. A nil claim sweeps on every tick.
4. A denied claim is not a pass: nothing is recorded in the stats, and one debug line says the
   run was skipped. A claim error is logged at error level and there is no pass. The claim runs
   under the panic recovery `tick` already has.
5. `sweepInterval` stays one hour. `sweepWindow` is 24 hours.
6. The constraint goes into `schema/001_init.cypher`. `engramd` does not check for it. Without
   it, the first concurrent claim on a volume creates one node per simultaneous caller, and each
   of them is granted (measured 2026-12-01: 20 of 20 and 50 of 50 callers); the adapter treats any
   returned claim as true and never assumes a single record.
7. `memory_stats` does not read `:OpsState`. Persisting or surfacing sweep stats store-wide is a
   different change, and it was out of scope in M6 for the same reason.
8. Integration tests for `ClaimRun` use throwaway keys, delete them in `t.Cleanup`, and include a
   concurrent case: several callers through two drivers, exactly one true.

## Open Questions

1. **Try every hour, with a 24-hour window?** Recommended: yes. The alternative, one 24-hour
   interval for both, lets two passes drift up to 48 hours apart.
2. **Does the sweep block in `memory_stats` stay per process?** Recommended: yes. With the gate
   it reads null in most sessions, and the description says that null says nothing about the
   store. Showing the store-wide time would mean persisting sweep stats.
3. **Existing volumes need `schema/001_init.cypher` applied again by hand before the new binary
   runs.** Franco confirms that step is acceptable. It goes in the PR body, `README.md`,
   `CLAUDE.md` and `docs/demo.md`, which today say "once per fresh volume".
4. **One pass a day makes the candidate cap matter more.** A pass examines at most 500 candidates
   in no set order, so a backlog above 500 takes several days, and rows above the floor can
   crowd out rows below it. Recommended: fix the cap in its own change before or after this one,
   not inside it.

## Updates on 2026-12-01

The design (`design.md`) keeps the direction above and revises four points, each with its reason
there:
- Open question 4 is answered differently: the throughput this change removes is restored inside
  it, by repeating the pass within a granted run (design D7, Open Question 1). Ordering and paging
  `PruneCandidates` stay their own change.
- Key decision 4: a denied claim logs nothing. `engramd` logs at Info and has no debug switch, so a
  debug line would never be seen (design D5).
- Key decision 3: the claim has a named type, `sweep.Claim` (design D4).
- Key decision 6: the constraint closes the first-claim race only; the binary works without it
  (design D10).
- Note, 2026-12-01: design D5 supersedes Key decision 4 as written above. A denied claim logs nothing, not a debug line.
- Note, 2026-12-01: design D7 supersedes the out-of-scope view of the drain in Open question 4 and Key decision 7. The drain is in scope, and Franco confirmed it on 2026-12-01 (design Open Question 1).
