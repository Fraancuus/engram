## Why

The sweep cursor lives in the memory of one `engramd` process (#53, design D4). An agent host starts one process per session, and the daily claim goes to whichever process asks first, so most granted runs start from the front of the id order. A store with more than 12,000 past-grace survivors sorting first by id can still hide decayed rows (#54).

## What Changes

**Milestone.** No new milestone. Follow-up to `sweep-candidate-paging` and `sweep-daily-claim`, post-M6 cleanup of M4's sweep (PRD section 9).

**Stored sweep cursor**
- From: `Sweeper.cursor`, in process memory; `Claim` returns `(granted, err)`.
- To: the cursor is a `cursor` property of the job's `:OpsState` node. `ClaimRun` returns it with a granted claim; the run saves where it stopped, or empty on a short page, through a new `sweep.SaveCursor` passed to `Run`; `SetRunCursor` writes it only while `last_run_at` is still the claim's time.
- Reason: whichever process wins the next claim resumes where the last run stopped; a late write from a superseded run cannot overwrite a newer cursor.
- Impact: `sweep.Claim` changes, `Run` gains a parameter, `(*neo4j.Store).ClaimRun` gains a result, `cmd/engramd` wires both. No change to any eval figure; no schema change.

**Out of scope**
- Writing the cursor after every page, a second node, or a file.
- Changing the 24-pass bound, the batch, the window or the candidate query.
- Anything on the v2 list.

## Capabilities

### New Capabilities
None.

### Modified Capabilities
- `ops-state`: the node may hold a `cursor`; `ClaimRun` returns it; `SetRunCursor` writes it under the claim's time.
- `sweep-schedule`: `Run` takes a save func; a granted attempt starts at the claimed cursor and saves where it stopped.

## Impact

`sweep/sweep.go`, `neo4j/store.go`, `cmd/engramd/main.go` and their tests; `openspec/specs/ops-state` and `openspec/specs/sweep-schedule`. No domain (`engram.go`) change. No schema change (`:OpsState` has no property constraint), so the README needs no migration note.
