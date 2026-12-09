# sweep-schedule Specification

## Purpose
When the decay sweep runs its passes (a first delay, then the interval), where each pass gets its time, and what a pass does with a row that is already gone.

## Requirements

### Requirement: First pass after the first delay
`Sweeper.Run(ctx, firstDelay, claim, save)` MUST make its first attempt once `firstDelay` has elapsed,
then one per interval. A pass runs only when `claim` grants it; a nil `claim` always
grants and starts at the front. A zero `firstDelay` MUST attempt at once. `Run` MUST return when `ctx` is cancelled, while
waiting for the first delay or a tick. `cmd/engramd` MUST use a first delay of one minute, an
interval of one hour and a window of 24 hours, and MUST name all three in its startup log.

#### Scenario: Delay boundary at fixed virtual time
- **WHEN** `Run` starts at virtual schedule time S with a first delay of one minute, an interval of one hour and a nil claim
- **THEN** no pass has run at S plus one minute minus one nanosecond, exactly one has run at S plus one minute, and exactly two at S plus one minute plus one hour

#### Scenario: Zero first delay
- **WHEN** `Run` starts with a first delay of zero and a nil claim
- **THEN** one pass completes before any schedule time elapses

#### Scenario: Cancelled during the first delay
- **WHEN** `ctx` is cancelled 30 seconds into a one-minute first delay
- **THEN** `Run` returns, the claim was never asked, no pass has run and `Stats()` is the zero value

#### Scenario: Cancelled between passes
- **WHEN** `ctx` is cancelled after the first pass and before the next tick
- **THEN** `Run` returns and exactly one pass has run

#### Scenario: Every attempt asks for the claim
- **WHEN** `Run` starts at virtual schedule time S with a first delay of one minute, and the claim is denied at the first attempt and granted at the second
- **THEN** at S plus one minute the claim was asked once and no pass has run, and at S plus one minute plus one hour it was asked twice and exactly one pass has run

#### Scenario: engramd names its schedule
- **WHEN** `engramd` starts
- **THEN** its startup log line names the first delay of one minute, the interval of one hour and the window of 24 hours

#### Scenario: A session longer than the first delay
- **WHEN** `engramd` has served for more than one minute, its first attempt was granted and its pass completed without error, and `memory_stats` is called
- **THEN** `sweep.last_run_at` is an RFC 3339 timestamp

#### Scenario: A session whose claim was denied
- **WHEN** `engramd` has served for more than one minute, another process swept the same store less than 24 hours earlier, and `memory_stats` is called
- **THEN** `sweep.last_run_at` is null and both counts are 0

### Requirement: Pass time comes from the injected clock
Each attempt that `Run` makes MUST read `now` once from the injected `engram.Clock`, and MUST give
that value to the claim and to every pass of the attempt. `sweep/sweep.go` MUST NOT call `time.Now`,
and the time at which a timer fired MUST NOT be used as `now`.

#### Scenario: Schedule time and decay time differ, at fixed virtual time
- **WHEN** the injected clock reads T throughout, and the first pass fires one minute of schedule time after `Run` starts
- **THEN** `Stats().LastRunAt` is T

#### Scenario: Floor boundary on the first pass
- **WHEN** the first pass runs at virtual time T on a candidate whose R is exactly the hard floor, and in another run on a candidate whose R is just below it
- **THEN** the first run records `LastPruned` 0 with `LastRunAt` T, and the second records `LastPruned` 1

#### Scenario: The claim and the pass share one now
- **WHEN** the injected clock reads T at a granted attempt with a grace period of 30 days
- **THEN** the claim is asked with T, `PruneCandidates` gets T minus 30 days, and `Stats().LastRunAt` is T

### Requirement: A row already deleted is not an error
When `DeleteIfStale` reports that it did not delete a candidate, because the memory is gone or is no
longer stale, `SweepOnce` MUST skip it: it MUST NOT count it as pruned, MUST NOT log it at error
level, and MUST continue with the next candidate. An error from `DeleteIfStale` MUST be logged at
error level and skipped. No delete error MUST be counted as pruned or returned from `SweepOnce`.

#### Scenario: Every candidate already gone, at fixed virtual time
- **WHEN** at virtual time T a pass has two candidates below the floor and `DeleteIfStale` returns false with no error for both
- **THEN** `SweepOnce` attempts both, returns 0 and no error, logs no error-level record, and the pass is recorded with `LastRunAt` T and `LastPruned` 0

#### Scenario: Another delete error is still reported
- **WHEN** `DeleteIfStale` returns an error for a candidate below the floor
- **THEN** `SweepOnce` returns 0 and no error, and one error-level record is logged

### Requirement: The eval does not move
This capability MUST NOT change `sweep.New`, any eval constant or `eval/baseline.json`, and MUST NOT
move any eval figure. On a store that no other caller writes to during the pass, `SweepOnce` MUST
return the same count and error as it did with the unconditional delete. The eval MUST keep driving
the sweep through `SweepOnce` with virtual time and MUST NOT call `Run`.

#### Scenario: Eval sweeps on virtual time only
- **WHEN** an eval arm advances one virtual day
- **THEN** it calls `SweepOnce` with that day's virtual `now`, and no code under `eval/` or `cmd/eval/` calls `Run`

#### Scenario: Gate with zero drift
- **WHEN** verify runs `go run ./cmd/eval --ci` and `git diff origin/main -- eval/ cmd/eval/`
- **THEN** the gate passes, the type-aware precision and nDCG equal `eval/baseline.json` at the three decimals the report prints and not merely within the 0.02 tolerance, every figure of every arm equals the output of `main` once the p50 and p95 columns are removed, and the diff is empty

### Requirement: A pass deletes only rows that are still stale
`SweepOnce` MUST delete a candidate through `DeleteIfStale(ctx, id, before)`, and MUST count it as
pruned only when that call reports it deleted. `before` MUST be `now` minus the grace period, and one
value MUST be used for the candidate read and for every delete of the pass. The unconditional
`Delete` MUST remain for `forget` with mode hard.

#### Scenario: One cutoff per pass, at fixed virtual time
- **WHEN** `SweepOnce` runs at virtual time T with a grace period of 30 days
- **THEN** the `before` given to `PruneCandidates` and to every `DeleteIfStale` is T minus 30 days

#### Scenario: A kept candidate is not counted
- **WHEN** a pass has two candidates below the floor, and `DeleteIfStale` reports the first deleted and the second kept
- **THEN** `SweepOnce` returns 1

### Requirement: The stale delete re-checks under the row lock
On the Neo4j store, `DeleteIfStale` MUST take the write lock of the memory before it reads the
memory's `last_accessed` and `pinned`, and MUST delete only when the memory is unpinned and its
`last_accessed` is before `before`.
It MUST return false and no error for a memory that is no longer stale or that does not exist, and
MUST leave no property behind on a memory it keeps.

#### Scenario: Pinned after the candidate read, at fixed virtual time
- **WHEN** at virtual time T a pass has read a memory as a candidate, and the memory is pinned before the pass deletes it
- **THEN** `DeleteIfStale` returns false, and the memory exists and is pinned

#### Scenario: Reinforced after the candidate read
- **WHEN** a pass has read a memory as a candidate, and a `Reinforce` commits on it before the pass deletes it
- **THEN** `DeleteIfStale` returns false and the memory exists with the new `last_accessed`

#### Scenario: Cutoff boundary
- **WHEN** one memory has `last_accessed` exactly equal to `before`, and another has it one millisecond earlier
- **THEN** `DeleteIfStale` keeps the first and deletes the second

#### Scenario: Nothing left on a kept memory
- **WHEN** `DeleteIfStale` keeps a memory
- **THEN** the memory has no `sweep_check` property

#### Scenario: Relationships go with the memory
- **WHEN** `DeleteIfStale` deletes a memory that has link edges in both directions and an entity mention
- **THEN** no relationship to it remains

#### Scenario: Unknown id
- **WHEN** `DeleteIfStale` is called with an id no memory has
- **THEN** it returns false and no error

### Requirement: A pass needs the claim
When `claim` is not granted, the attempt MUST run no pass, MUST leave `Stats()` unchanged and MUST
NOT log. When `claim` returns an error, the attempt MUST run no pass, MUST leave `Stats()` unchanged
and MUST log one error-level record naming the cause; the next attempt asks again. A panic in
`claim` MUST be recovered as a panic in a pass is.

#### Scenario: Denied at fixed virtual time
- **WHEN** the injected clock reads T and the claim answers false
- **THEN** `PruneCandidates` is not called, `Stats()` is the zero value, and no record is logged at any level

#### Scenario: Claim error
- **WHEN** the claim returns an error
- **THEN** `PruneCandidates` is not called, `Stats()` is unchanged, and exactly one error-level record is logged, naming the error

#### Scenario: Claim panics
- **WHEN** the claim panics at one attempt and is granted at the next
- **THEN** the first attempt runs no pass and records nothing, and the next attempt runs its pass

### Requirement: Cancellation ends an attempt quietly
When `ctx` is cancelled during an attempt, the attempt MUST start no further delete and no further
pass, MUST NOT log an error-level record for the cancellation, and MUST record the rows pruned
before it. A store error with `ctx` still live MUST still be logged once.

#### Scenario: Cancelled inside a drain
- **WHEN** with a batch of 5 the context is cancelled after the third delete of the second pass
- **THEN** exactly 8 deletes were made, the attempt runs 2 passes, records `LastPruned` 8, and logs no error-level record

### Requirement: A granted attempt walks the backlog page by page
After a granted claim, the attempt MUST read candidates a page per pass with the same `now`, each page starting after the last id of the one before, until a page is shorter than the batch or 24 passes have run. A page that prunes nothing MUST NOT end the walk. Its cursor is stored as in "The cursor travels through the claim and save". `Stats()` MUST record the attempt once; a failed first pass records nothing.

#### Scenario: Full pages stop at the bound
- **WHEN** at virtual time T every page holds a full batch of 2 candidates whose R is just below the floor, and the store ignores the cursor
- **THEN** the attempt runs 24 passes and records `LastPruned` 48 with `LastRunAt` T

#### Scenario: A short page ends the attempt
- **WHEN** with a batch of 2 a pass reads one candidate below the floor
- **THEN** the attempt runs one pass and records `LastPruned` 1

#### Scenario: A page of survivors does not end the attempt
- **WHEN** with a batch of 10 the first 10 candidates by id have R above the floor, followed by 100 below it
- **THEN** the attempt runs 12 passes (the last page empty), records `LastPruned` 100, and 10 rows remain

#### Scenario: Survivors fill the page just short
- **WHEN** with a batch of 10 the first 9 candidates by id have R above the floor, followed by 100 below it
- **THEN** the attempt runs 11 passes, records `LastPruned` 100, and 9 rows remain

#### Scenario: Survivors on every page
- **WHEN** with a batch of 10 every other candidate by id has R above the floor, 200 candidates in all
- **THEN** the attempt runs 21 passes and records `LastPruned` 100

#### Scenario: Page size equals the backlog
- **WHEN** with a batch of 10 there are exactly 20 candidates, the first 10 survivors
- **THEN** the attempt runs 3 passes, the last page empty, and records `LastPruned` 10

#### Scenario: Nothing past grace
- **WHEN** the store has no candidate
- **THEN** the attempt runs one pass and records `LastPruned` 0 with `LastRunAt` T

#### Scenario: A backlog deeper than the bound
- **WHEN** with a batch of 10 there are 300 candidates below the floor and two attempts are granted in turn
- **THEN** the first runs 24 passes, prunes 240 and saves the last id it read, and the second starts after it, runs 7 passes, prunes 60 and saves empty

#### Scenario: More than 24 pages of survivors ahead
- **WHEN** with a batch of 10 the first 300 candidates by id have R above the floor, followed by 100 below it, and two attempts are granted in turn, the second by a new `Sweeper` over the same claim and save
- **THEN** the first runs 24 passes and prunes 0, and the second starts after the 240th id, prunes 100 and leaves the 300 survivors

#### Scenario: A reset cursor starts at the front
- **WHEN** an attempt has reached a short page and saved empty, and a further attempt is granted
- **THEN** its first read has an empty cursor

#### Scenario: A later pass fails
- **WHEN** with a batch of 2 the first pass prunes 2 rows and the second pass fails
- **THEN** the attempt runs two passes, records `LastPruned` 2, and logs exactly one error-level record

### Requirement: The cursor travels through the claim and save
A granted attempt MUST start after the cursor its claim returned. An attempt that stops at the bound MUST give `save` the last id it reached; one that reaches a short page MUST give it empty. A failed `save` MUST be logged once at error level and MUST NOT fail the attempt or change what `Stats()` records. A cancelled attempt MUST NOT call `save`. With a nil `claim` or `save` nothing is stored. `Sweeper` MUST keep no cursor itself.

#### Scenario: A nil claim starts at the front
- **WHEN** attempts run with a nil claim and a backlog deeper than the bound
- **THEN** every attempt starts with an empty cursor and `save` is not called

#### Scenario: A failed save
- **WHEN** a granted attempt prunes rows and `save` returns an error
- **THEN** exactly one error-level record is logged, `Stats()` records the attempt with its prunes, and the next claim returns the older stored cursor

#### Scenario: Cancelled before the save
- **WHEN** `ctx` is cancelled during a granted attempt
- **THEN** `save` is not called and no error-level record is logged
