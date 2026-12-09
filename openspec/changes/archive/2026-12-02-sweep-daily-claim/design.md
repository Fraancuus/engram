## Context

Franco decided on 2026-11-15 that one decay sweep a day is enough for the whole store, and that the
time of the last sweep is kept in Neo4j as operational state (brainstorm.md). This design is written
on 2026-12-01 against `main` at `7b0c24d`, after `sweep-on-start`, `sweep-delete-recheck` (#39),
`eval-external-benchmark` (#42) and `remember-error-hardening` (#47) merged.

Every claim below is marked **measured** (with the numbers, probes of 2026-12-01 on the dev stack,
Neo4j 5.26.27 community, Go driver v5.28.5) or **argued**.

**Today's sweep.** `cmd/engramd/main.go:74-84` builds the sweeper and runs
`sweeper.Run(ctx, sweepFirstDelay)`. `Run` (`sweep/sweep.go:99-118`) waits one minute, ticks, then
ticks every hour. `tick` (`sweep/sweep.go:120-136`) reads `now` from the injected `engram.Clock`,
calls `SweepOnce`, and records the pass in the per-process stats. `SweepOnce`
(`sweep/sweep.go:72-94`) reads at most `batch` candidates through `Pruner.PruneCandidates` and
deletes each one below the floor through `Pruner.DeleteIfStale`, which re-checks the row under its
write lock (#39). An agent host starts one `engramd` per session, so every session sweeps one minute
in and then hourly, all against one store.

**The candidate read.** `(*Store).PruneCandidates` (`neo4j/store.go:518-546`) has no `ORDER BY`.
Its plan is `NodeByLabelScan <- Filter <- Limit <- Projection` with no `Sort` (**measured**,
`EXPLAIN` of the exact statement). It projects `content` (up to 100 000 bytes,
`mcp/remember.go:55`). `engramd` reads 500 per pass (`sweepBatch`, `cmd/engramd/main.go:40`).
The eval builds its sweeper with a batch of the whole store (`eval/arm.go:215`,
`eval/locomo/run.go:122`) and calls `SweepOnce` directly; it never calls `Run`.

**Ports.** The domain package (`engram.go`) does not change. `sweep` consumes `engram.Clock`,
`engram.DecayModel` and its own `Pruner`, and gains its own `Claim` (D4). `neo4j` implements the
claim as a method; `cmd/engramd` wires the two by hand. No domain port and no package is added.

**Eval.** No eval parameter, constant, mix or prediction is introduced or moved, so nothing is
preregistered. `SweepOnce` keeps its signature and its results. **Measured:** `go run ./cmd/eval --ci`
on a scratch copy with the code of plan.md gives output equal to `main` once the p50 and p95
columns are removed (all three arms, 21 lines), and the gate passes on both.

**Write paths.** No memory write path changes (`remember`, dedup, auto-link, supersede). The only
memory delete, `DeleteIfStale`, is unchanged; what changes is how often and by which process it runs.

## Goals / Non-Goals

**Goals:**
- Processes that share a store take turns: at most one granted run per 24 hours for the whole store.
- The turn is decided by one atomic statement in Neo4j, exclusive under concurrency.
- The sweep keeps its injected clock: the claim, the candidate cutoff and the stats use one `now`.
- One run a day can do at least the pruning that 24 hourly passes did (Open Question 1, answered yes).

**Non-Goals:**
- Persisting or reporting sweep stats store-wide. `memory_stats` is unchanged.
- A general key-value API for operational state, leases, or releasing a claim.
- Ordering or paging `PruneCandidates`, and the crowding of its read by rows above the floor (D7).
- A flag or environment variable for the window, the interval or the pass bound.
- Any eval, dataset, scoring or `eval/baseline.json` change, and anything on the v2 list.

## Decisions

### D1. State: one `:OpsState` node per job, with a uniqueness constraint

`schema/001_init.cypher` gains:

```cypher
// Operational state beside the memories: one node per periodic job, keyed by job name (the
// sweep's last run). Not a memory; no query over :Memory reads it.
CREATE CONSTRAINT ops_state_key IF NOT EXISTS
  FOR (o:OpsState) REQUIRE o.key IS UNIQUE;
```

A claimed node holds exactly `key` and `last_run_at` (**measured**: `keys(o)` after a claim is
`[last_run_at, key]`). The file stays idempotent (**measured**: applied twice from Git Bash, both
exit 0, `SHOW CONSTRAINTS` lists `ops_state_key` once). No statement over `:Memory` matches
`:OpsState`, so `Counts`, `LiveMemories`, `PruneCandidates` and the vector index never see it
(**argued**: every such statement starts `MATCH (m:Memory ...)`).

### D2. The claim is one lock-first statement

```cypher
MERGE (o:OpsState {key: $key})
SET o.claim_lock = true
REMOVE o.claim_lock
WITH o
WHERE o.last_run_at IS NULL OR o.last_run_at <= $notBefore
SET o.last_run_at = $now
RETURN count(o) AS claimed
```

`$notBefore` is `now - window`, so a run exactly `window` old is claimable. The `SET`/`REMOVE` pair is
the dummy write of `DeleteIfStale` (`neo4j/store.go:482-498`): Neo4j takes a node's write lock at the
first write, not at the match, so the `WHERE` after it reads the committed `last_run_at`. `MERGE`
under the constraint makes the first claim of a job exclusive too.

**Measured**, 50 rounds per cell, callers released together over two drivers (as two processes),
each caller with its own `now` 1 ms apart:

| Statement | Constraint | Node before the round | 20 callers | 50 callers |
|---|---|---|---|---|
| lock-first (chosen) | yes | missing | exactly one in 50/50 | exactly one in 50/50 |
| lock-first (chosen) | yes | run older than window | exactly one in 50/50 | exactly one in 50/50 |
| lock-first, auto-commit, no driver retry | yes | missing / older | exactly one in 50/50 each | exactly one in 50/50 each |
| without `SET`/`REMOVE` | yes or no | run older than window | all 20 granted, 50/50 | all 50 granted, 50/50 |
| without `SET`/`REMOVE` | yes | missing | exactly one in 50/50 | exactly one in 50/50 |
| lock-first | no | missing | all 20 granted, 20 nodes, 50/50 | all 50 granted, 50 nodes, 50/50 |
| lock-first | no | run older than window | exactly one in 50/50 | exactly one in 50/50 |
| lock-first | no | two duplicate nodes, older | exactly one in 50/50 | exactly one in 50/50 |

No error of any class was returned in any cell: no deadlock, no constraint violation on the first
create, no transient error. The auto-commit rows rule out a retry hidden by `ExecuteQuery`. Latency
per call was 7 to 26 ms at the median without retry and 15 to 173 ms through `ExecuteQuery` under
this contention; production has one caller per process per hour. The brainstorm's result of
2026-11-15 (300 rounds, 2 and 8 callers) still holds.

**Measured, sequential:** first claim true; one hour later false; `window - 1ns` later false;
exactly `window` later true; later still true.

The same statement was dry-run as `(*Store).ClaimRun` in a scratch copy (plan.md Task 1):
`TestStoreClaimRunExclusive` passed, and with the `SET`/`REMOVE` lines removed its "old run
recorded" subtest failed in 50 of 50 rounds (**measured**). That is its red state.

### D3. `now` is the caller's, from the injected clock; the database clock is never read

`tick` reads `now` once from `engram.Clock` and gives it to the claim and to every pass. `ClaimRun`
stores that value and compares against `now - window`; the statement never calls `datetime()`.

Why the caller's `now`:
- **The rule.** No `time.Now()` in decay logic, and time is an input. The claim decides when decay
  runs; keeping it on the injected clock lets the boundary be tested at fixed virtual time
  (`TestStoreClaimRunWindow` claims at T, T+1h, T+24h-1ns, T+24h without waiting).
- **One clock per run.** The recorded `last_run_at` equals the `now` the pass computed
  retrievability with and the `LastRunAt` in `memory_stats`.
- **The database clock is not better.** **Measured:** Neo4j's `datetime()` read 22 to 108 ms behind
  the host across four probes (round trip 5 to 8 ms). Docker Desktop's VM clock drifts from the
  host's; it is a second clock, not a truer one.

Skew between hosts, **argued**. v1 runs every `engramd` on the user's machine, so they share one
clock and skew is zero. If two hosts with skew Δ shared a store: a host ahead by Δ records a time Δ
in the future, and the others wait `window + Δ`; a host behind claims `Δ` early. The claim stays
exclusive in every case, because exclusivity comes from the lock, not the clock. Only the spacing of
runs moves. **Measured:** a run recorded 72 hours ahead of the caller blocks the claim until the
caller's `now` reaches it plus the window (`+1d` false, `+3d` false, `+4d` true). A host whose clock
is days ahead already computes retrievability days ahead and prunes early, which is worse than a
delayed turn, so the claim adds no new failure. Recovery from a bad future record is deleting the
node (Migration Plan).

**Measured:** the driver refuses a `time.Time` in the `Local` zone (`Neo.ClientError.Request.Invalid
... Illegal zone identifier: "Local"`), and `systemClock` returns `time.Now()`, which is `Local`. So
`ClaimRun` passes `now.UTC()` and `now.Add(-window).UTC()`, as every other store method does.
Removing the `.UTC()` fails `TestStoreClaimRunWindow/a_now_in_the_local_zone` (dry run).

### D4. The port: a func type defined in `sweep`, implemented by a closure in `cmd/engramd`

```go
// Claim asks whether this process may sweep at now. ...
type Claim func(ctx context.Context, now time.Time) (granted bool, err error)
```

`sweep` consumes the claim, so `sweep` defines its type. A func type is flatter than a one-method
interface here: `(*neo4j.Store).ClaimRun(ctx, job, now, window)` does not have the `Claim` shape,
because the job key and window belong to the wiring, not the store. A one-method interface would
need an adapter struct in `main` to bind them; a func type takes a closure:

```go
sweeper.Run(ctx, sweepFirstDelay, func(ctx context.Context, now time.Time) (bool, error) {
	return store.ClaimRun(ctx, sweepJob, now, sweepWindow)
})
```

`ClaimRun` takes the job key so integration tests use throwaway keys and never touch the `"sweep"`
node, and takes `window time.Duration`, not a second `time.Time`, because two adjacent `time.Time`
arguments swap silently. `context.Context` comes first in both. No `Manager`, `Locker` or `Service`
type. Why not a third `Pruner` method (brainstorm Alternative A): `mock.MemStore`, `mock.FakeStore`
and `panicPruner` would implement a claim that `SweepOnce`, the only path the eval runs, never calls.
`Pruner`, `New`, `SweepOnce` and `mock/` do not change.

A nil `Claim` is always granted. The existing `Run` tests pass nil and keep their meaning.

### D5. What an attempt does with each answer, and who logs

`tick` is one attempt:

| Claim answer | Pass | `Stats()` | Log |
|---|---|---|---|
| granted (or nil claim) | yes (D7) | recorded at `now` | Info with the count when it pruned something, as today |
| denied | no | unchanged | nothing |
| error | no | unchanged | one Error record, `sweep claim failed`, with the wrapped cause |
| panic | no | unchanged | one Error record, `sweep: recovered panic`; the next attempt runs |

A claim error skips the pass, **argued**. The claim is a write to the same Neo4j the pass reads and
deletes from; an error almost always means Neo4j is unreachable, and the pass would fail too.
Sweeping anyway would turn every failed claim into an unclaimed pass, which is the thing the gate
exists to stop. The cost is one hour: the next tick asks again.

A denied claim logs nothing, **argued**. It is the normal answer, 23 of 24 tries a day for a process
that runs all day. `engramd` logs at Info and has no debug switch (`sweep-delete-recheck`
retrospective), so a debug line would never be seen, and an Info line every hour is noise.

`ClaimRun` wraps and returns its error (`claim run %q: %w`) and never logs. `tick` decides and logs
once. The claim runs inside `tick`'s existing panic recovery. No error crosses the MCP boundary.

### D6. The claim is taken before the run, and a failed run uses up the day

**Argued.** If the pass fails after a granted claim, or the session ends right after it, that day's
run is lost; the next granted claim is the first try at least 24 hours after the claimed one. Worst
case for one failure: the next run comes 24 hours plus up to one tick (1 hour) later while some
process is up, or whenever the next process starts plus one minute. For a store whose runs keep
failing, nothing is pruned, which is also what hourly failing passes do today; the claim changes how
often the failure is retried (daily instead of hourly), not whether it heals.

A row becomes prunable after 30 idle days and R below 0.02. One lost day keeps it about 3% longer
than the grace. While it stays, recall drops it anyway: recall filters rows below
`defaultSoftThresh = 0.05` (`mcp/recall.go:40`, `:259`) unless `include_forgotten` is set. So a
lost day costs storage and one more row in `memory_stats`, not a recall answer.

The alternative, write the timestamp after a successful pass, lets two processes both pass the check
before either records, so both sweep. Since #39 that is safe: each delete re-checks the row under
its lock, and a row the other pass already deleted is `(false, nil)`, neither counted nor logged
(`sweep-schedule`, "A row already deleted is not an error"). But it needs two statements, and it
does not deliver "one process sweeps", which is what Franco asked for. Rejected.

### D7. A granted run drains a backlog within its claim (Open Question 1, answered yes)

**The cap, measured and argued.** One pass reads at most 500 candidates in label-scan order, with
no `ORDER BY` (measured plan, Context). Rows above the floor are read, kept, and read again next
pass, so they hold slots. With K kept rows in the read and N prunable rows, a pass prunes at most
`min(N, 500 - K)` (argued from the code).

Passes per day today, argued from `Run`: each process sweeps once a minute in, then hourly. One 8-hour
session is 8 passes; three 2-hour sessions are 6; a process kept up all day is 24. After this change,
without a drain, the store gets 1.

| Backlog N (K = 0) | Passes | Today, 8 passes a day | Today, 24 a day | One pass a day | Drain, up to 24 per run |
|---|---|---|---|---|---|
| 2 000 | 4 | half a day | 4 hours | 4 days | 1 run |
| 10 000 | 20 | 2.5 days | 20 hours | 20 days | 1 run |
| 50 000 | 100 | 12.5 days | 4.2 days | 100 days | 5 runs |

With a steady inflow I of newly prunable rows per day, one pass a day falls behind by `I - 500` rows
a day once I exceeds 500. Today's ceiling is `500 x passes`. Nobody has measured I for a real store;
an agent that writes a few hundred memories a day reaches it.

So the out-of-scope line of the proposal is not defensible as written: this change is what cuts the
throughput, by the number of passes a day. The smallest in-scope answer:

```go
for i := range maxPassesPerRun {
	n, read, err := s.pass(ctx, now)
	...
	total += n
	if read < s.batch || n == 0 {
		break
	}
}
```

- Same `now` for every pass, so the cutoff `before` is fixed and the candidate set can only shrink:
  each pass that continues has deleted at least one row (**argued**).
- A short read is the end of the backlog. A pass that pruned nothing would read the same rows again,
  so it stops (the crowding case: no worse than today, and still its own change).
- At most `maxPassesPerRun = 24` passes, a day of today's hourly passes, so a run never does more
  than a process up all day did. The bound also ends the loop against a store that reports deletes
  but keeps returning the rows, as `mock.FakeStore` does (**measured** in the dry run:
  `TestTickDrain/full batches stop at the bound` reads 24 times).
- `SweepOnce` keeps its signature and result. Its body moves to an unexported
  `pass(ctx, now) (pruned, read int, err error)`, and `SweepOnce` returns `pruned, err` from it, so
  the eval path is the same code (measured: eval output equal to `main`).
- Stats: one record per run, at `now`, with the sum of its passes. If the first pass fails, nothing
  is recorded, as today. If a later pass fails, one Error record names it, and the passes before it
  are recorded: their rows are gone and `TotalPruned` should say so.

Rejected: raising `sweepBatch` to 12 000. One read would project up to 12 000 x 100 000 bytes of
`content`, 1.2 GB in the worst case; the drain keeps each read at 500 rows, 50 MB worst case
(**argued** from `maxContentBytes`). Rejected: looping while `pruned > 0` without the read count. It
needs no refactor but runs 24 passes on every tick of every existing `Run` test, whose fake returns
the same candidate forever, and it cannot tell a full read from a short one.

If Franco had answered no, `tick` calls `SweepOnce` once as today, `pass` and `maxPassesPerRun` are not
added, and tasks 2.2 and the requirement "A granted attempt drains the backlog" are dropped.

### D8. `engramd` wiring

```go
sweepInterval   = time.Hour      // how often each process asks for the claim
sweepWindow     = 24 * time.Hour // a store is swept at most once per window, by whichever process claims it first
sweepJob        = "sweep"        // the :OpsState key of the sweep's last run
```

The interval stays one hour and becomes how often each process tries; the window is separate.
One 24-hour constant for both would put each renewal on the boundary: the ticker fires on monotonic
time and `tick` reads wall time after scheduling jitter, so "24 hours have passed" becomes a coin
flip, and a process denied by a few milliseconds would wait a full day (**argued**, brainstorm). The
startup log line adds `sweep_window=24h0m0s` (**measured** in the dry run: the scratch binary,
started with stdin closed, printed `sweep_first_delay=1m0s sweep_interval=1h0m0s
sweep_window=24h0m0s` and made no claim).

### D9. `memory_stats` does not change

The sweep block stays per process and in memory and never reads `:OpsState`. With the gate it reads
null and 0 in most sessions; the description already says "only this server process's passes; null
and 0 say nothing about the store" (`mcp/server.go:149`). `TestStdioAllTools` already accepts null
or RFC 3339 for `last_run_at` (`cmd/engramd/stdio_integration_test.go:200-217`). README and
`docs/demo.md` say why the block is usually empty (task 4.1).

### D10. Migration: the schema is applied again by hand; the binary does not check

`engramd` does not check for `ops_state_key`, **measured** to be safe enough:
- Without the constraint the claim statement runs and returns no error. Claims on an existing node
  stay exclusive (50/50, with one node and with two duplicates).
- The only gap is the first claim on a volume. Every caller that makes it at the same moment creates
  its own node and is granted (20 of 20, 50 of 50). After that the duplicates are claimed together
  and exactly one caller wins. Two first passes overlapping is safe since #39 (D6).
- Applying the schema over duplicates fails, legibly: `Neo.DatabaseError.Schema.ConstraintCreationFailed
  (Unable to create Constraint( name='ops_state_key', ... ): Both Node(..) and Node(..) have the
  label OpsState and property key = '...'`. The fix is `MATCH (o:OpsState) DETACH DELETE o` and
  applying the schema again; losing the record costs at most one extra run.

A startup check (`SHOW CONSTRAINTS` in `main`) would add a store method and a startup failure mode to
close a race that needs two processes making the volume's first claim within milliseconds, with a
harmless outcome. Not added. `TestStoreClaimRunExclusive` checks the constraint first and fails with
`constraint ops_state_key is missing: apply schema/001_init.cypher`, so a test stack without it is
named, not mysterious (**measured** in the dry run).

### D11. Tests

- `TestStoreClaimRunWindow` (`neo4j/claim_integration_test.go`, integration): the sequential rows of
  D2 at virtual T, a run recorded 72 hours ahead, a `Local` `now`, a cancelled context, and the
  properties of a claimed node. Red against a stub that returns `(true, nil)`, and against
  `ClaimRun` without `.UTC()` (both measured in the dry run).
- `TestStoreClaimRunExclusive` (integration): two stores (two drivers), 20 callers released
  together, 50 rounds, node missing and node holding a run older than the window. Exactly one
  granted, one node, no error, every round. Red with the `SET`/`REMOVE` pair removed: 50 of 50 rounds
  (measured). Wall time 6 s (measured). Rows are deleted by exact key in `t.Cleanup`.
- `sweep/sweep_test.go`, unit, on `stepClock`/`fixedClock`, under `-race`: `TestTickClaimGranted`
  (the claim and the pass get the clock's `now`), `TestTickClaimDenied` (no pass, no stats, no log
  at any level), `TestTickClaimError` (no pass, one Error record), `TestTickClaimPanicRecovered`,
  `TestRunAsksClaimEveryAttempt` (synctest: denied at +1m, granted at +1m+1h, one pass), and
  `TestRunCancelledDuringFirstDelay` gains "the claim was never asked". `TestTickDrain` covers D7:
  the bound, a short read, a pass that prunes nothing at R exactly 0.02, and a later pass that fails.
  The existing `Run` and `tick` tests pass nil. Red states measured in the dry run: with the claim
  ignored, five tests fail; with one pass per tick, two `TestTickDrain` rows fail.
- `TestStdioAllTools` (integration): the startup log names `sweep_window=24h0m0s`.

## Risks / Trade-offs

- [The exclusivity proof is an integration test, and CI does not run integration tests] →
  `CONTRIBUTING.md` names `TestStoreClaimRunExclusive` with the other race tests to rerun when the
  Neo4j image changes, with its break check (remove the `SET`/`REMOVE` pair; it must fail).
- [A forgotten schema step leaves the first claim on a volume shared] → Measured harmless (D10);
  the re-apply step is in README, CLAUDE.md, `docs/demo.md` and the PR body.
- [A host clock far ahead blocks other hosts' runs] → v1 runs on one host. Measured behaviour in D3;
  recovery is deleting the node.
- [A failed run loses a day] → Argued harmless in D6: the row is already invisible to recall.
- [A drained run is long: up to 24 passes of 500 deletes once a day] → Not measured. Each delete is
  one short statement on one row, and recall does not wait for the sweep. The bound keeps the run
  within what a process up all day already did.
- [Rows above the floor can fill every 500-row read, so nothing is pruned] → Pre-existing and
  unchanged (D7). Its own change: ordering or paging `PruneCandidates`. Measured caveat on "drains a
  backlog": `PruneCandidates` has no ordering, so rows past grace but above the floor can fill a
  batch; a full batch of survivors stops the drain (`n == 0`) and the rows behind it are not reached,
  and a batch with one decayed row prunes one row per pass. This is unchanged from `main` and out of
  scope here; follow-up issue #48 covers it.
- [Shutdown in the middle of a drain] → Fixed in this change: the delete loop and the drain loop
  check `ctx`, the rows pruned before the cancel are recorded, and a delete or claim that fails
  while `ctx` is cancelled is not logged (only an error with a live `ctx` is). Tests:
  `TestTickDrainCancelled`, `TestTickDeleteCancelledInFlight`, `TestTickClaimCancelledInFlight`.
  Before the fix a cancel left one Error line per remaining id, up to 500.
- [Most sessions now show a null sweep block] → Documented (D9); the description already says so.

Review records. Architect: sound. Reviewer and security: nothing blocking. Skeptic: no claim
refuted, two weakened (the survivor caveat above; cancellation, fixed here). Measured: the exclusive
claim had 0 bad rounds over 30 + 30 rounds with 24 separate drivers; the boundary is denied at
`t0+window-1ns` and granted at `t0+window`; 500 `DeleteIfStale` calls took 3.46 s, so a 24-pass
drain is about 83 s or more; eval `--ci` equals `main` apart from p50/p95.

## Migration Plan

1. After merge, apply `schema/001_init.cypher` again on every existing volume, from Git Bash:
   `docker compose exec -T neo4j cypher-shell < schema/001_init.cypher`. It is idempotent.
2. If it fails with `ConstraintCreationFailed` naming `OpsState`, run
   `MATCH (o:OpsState) DETACH DELETE o` and apply it again.
3. Rollback: revert the commit. The old binary never reads `:OpsState`. To remove the state too:
   `MATCH (o:OpsState) DETACH DELETE o` and `DROP CONSTRAINT ops_state_key IF EXISTS`.

## Open Questions

Closed by Franco on 2026-12-01, all as recommended. Each says which premises are measured and which are argued.

1. **Drain within a granted run, at most 24 passes (D7)?** Answer: yes, in this change.
   Measured: the read has no order and a cap of 500; the drain's code passes its tests and leaves
   the eval unchanged. Argued: the inflow of prunable rows that would outrun one pass a day; nobody
   has measured it.
2. **Try every hour with a 24-hour window (D8)?** Answer: yes. Argued: one 24-hour interval for
   both lets runs drift up to 48 hours apart.
3. **The sweep block of `memory_stats` stays per process (D9)?** Answer: yes. A store-wide
   view means persisting sweep stats, which M6 left out for the same reason.
4. **Existing volumes get `schema/001_init.cypher` applied again by hand, with no startup check
   (D10)?** Answer: yes. Measured: the binary works without it, and only a simultaneous first
   claim is shared, harmlessly.
