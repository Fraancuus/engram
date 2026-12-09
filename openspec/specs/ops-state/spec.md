# ops-state Specification

## Purpose
Cross-process operational state kept in the store, starting with the claim that lets only one process run the decay sweep per 24-hour window, and the cursor where the next granted run resumes.

## Requirements

### Requirement: Operational state is one node per job
Engram MUST keep the last run of a periodic job in one `(:OpsState {key, last_run_at})` node per
job, with an optional `cursor` property, and `schema/001_init.cypher` MUST create the uniqueness constraint `ops_state_key` on
`:OpsState(key)` with `IF NOT EXISTS`. A statement over `:Memory` MUST NOT read or write
`:OpsState`, and `memory_stats` MUST NOT read it.

#### Scenario: A claimed node holds its key and time
- **WHEN** `ClaimRun` is granted for a job that had no node
- **THEN** the job has exactly one `:OpsState` node, and its properties are exactly `key` and `last_run_at`

#### Scenario: Schema applied twice
- **WHEN** `schema/001_init.cypher` is applied to a volume that already has it
- **THEN** it succeeds and `SHOW CONSTRAINTS` lists `ops_state_key` once

### Requirement: A claim is granted at most once per window
`(*neo4j.Store).ClaimRun(ctx, job, now, window)` MUST return true, the stored cursor (empty when none)
and set `last_run_at` to `now` when no run of `job` is recorded or the recorded run is at or before `now` minus `window`.
Otherwise it MUST return false, no cursor and leave the record unchanged. `now` MUST come from the caller, and
the statement MUST NOT read the database clock. An error MUST be returned wrapped, with false.

#### Scenario: Window boundary at fixed virtual time
- **WHEN** a job is claimed at virtual time T, then at T plus one hour, at T plus 24 hours minus one nanosecond, and at T plus 24 hours, with a window of 24 hours
- **THEN** the answers are true, false, false, true, and `last_run_at` is T after each of the first three and T plus 24 hours after the last

#### Scenario: A run recorded by a clock ahead
- **WHEN** a job's run is recorded at T plus 72 hours and a caller claims it at T plus 24 hours
- **THEN** the claim is false and the record is unchanged

#### Scenario: A now in the local zone
- **WHEN** a job with no node is claimed with `now` at T expressed in `time.Local`
- **THEN** the claim is true and `last_run_at` is the same instant as T

#### Scenario: Cancelled context
- **WHEN** `ClaimRun` is called with a cancelled context
- **THEN** it returns false and an error

#### Scenario: A granted claim returns the stored cursor
- **WHEN** a job's node holds a cursor and a claim is granted, and another claim is denied inside the window
- **THEN** the granted claim returns the cursor, the denied one returns none, and the stored cursor is unchanged

### Requirement: The claim is exclusive under concurrency
With `ops_state_key` in place, when several callers claim the same job at once, exactly one MUST be
granted, whether the job has no node yet or holds a run older than the window. The statement MUST
take the node's write lock before it reads `last_run_at`, and MUST leave no property on the node
other than `key`, `last_run_at` and `cursor`.

#### Scenario: First claim of a job
- **WHEN** 20 callers through two drivers claim a job with no node at the same moment, in each of 50 rounds
- **THEN** in every round exactly one caller is granted, the job has exactly one node, and no caller gets an error

#### Scenario: A run older than the window
- **WHEN** a job holds a run recorded 25 hours before the callers' `now`, and 20 callers through two drivers claim it at the same moment with a 24-hour window, in each of 50 rounds
- **THEN** in every round exactly one caller is granted, and no caller gets an error

### Requirement: A cursor is written only by the run it belongs to
`(*neo4j.Store).SetRunCursor(ctx, job, claimedAt, cursor)` MUST set the job's `cursor`, and remove
the property when `cursor` is empty, only while `last_run_at` equals `claimedAt`. It MUST take the
node's write lock before it reads `last_run_at`, MUST NOT create a node, and a write that finds a
newer run MUST be a no-op, not an error.

#### Scenario: Set, clear and resume
- **WHEN** a granted run stores a cursor, the next granted claim reads it, and that run stores an empty cursor
- **THEN** the claim returned the stored cursor, and the node has no `cursor` property afterwards

#### Scenario: A superseded holder cannot overwrite
- **WHEN** a run claimed at T is followed by a claim at T plus 24 hours, which stores X, and the first run then stores Y
- **THEN** the call for Y returns no error and the stored cursor is X

#### Scenario: A job never claimed
- **WHEN** `SetRunCursor` is called for a job with no node
- **THEN** it returns no error and no node exists
