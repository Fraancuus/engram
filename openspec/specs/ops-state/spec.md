# ops-state Specification

## Purpose
Cross-process operational state kept in the store, starting with the claim that lets only one process run the decay sweep per 24-hour window.

## Requirements

### Requirement: Operational state is one node per job
Engram MUST keep the last run of a periodic job in one `(:OpsState {key, last_run_at})` node per
job, and `schema/001_init.cypher` MUST create the uniqueness constraint `ops_state_key` on
`:OpsState(key)` with `IF NOT EXISTS`. A statement over `:Memory` MUST NOT read or write
`:OpsState`, and `memory_stats` MUST NOT read it.

#### Scenario: A claimed node holds its key and time
- **WHEN** `ClaimRun` is granted for a job that had no node
- **THEN** the job has exactly one `:OpsState` node, and its properties are exactly `key` and `last_run_at`

#### Scenario: Schema applied twice
- **WHEN** `schema/001_init.cypher` is applied to a volume that already has it
- **THEN** it succeeds and `SHOW CONSTRAINTS` lists `ops_state_key` once

### Requirement: A claim is granted at most once per window
`(*neo4j.Store).ClaimRun(ctx, job, now, window)` MUST return true and set `last_run_at` to `now`
when no run of `job` is recorded or the recorded run is at or before `now` minus `window`.
Otherwise it MUST return false and leave the record unchanged. `now` MUST come from the caller, and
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

### Requirement: The claim is exclusive under concurrency
With `ops_state_key` in place, when several callers claim the same job at once, exactly one MUST be
granted, whether the job has no node yet or holds a run older than the window. The statement MUST
take the node's write lock before it reads `last_run_at`, and MUST leave no property on the node
other than `key` and `last_run_at`.

#### Scenario: First claim of a job
- **WHEN** 20 callers through two drivers claim a job with no node at the same moment, in each of 50 rounds
- **THEN** in every round exactly one caller is granted, the job has exactly one node, and no caller gets an error

#### Scenario: A run older than the window
- **WHEN** a job holds a run recorded 25 hours before the callers' `now`, and 20 callers through two drivers claim it at the same moment with a 24-hour window, in each of 50 rounds
- **THEN** in every round exactly one caller is granted, and no caller gets an error
