## Why

`remember` can answer `remember: store unavailable` although it stored the memory (#40). If an auto-link or explicit link target is deleted while `Link` runs, Neo4j fails the statement with `EntityNotFound`, and the handler reports an outage after `Put` has committed. `supersedes` is then not applied, and an agent that does not retry believes the write failed. Separately, `remember` and `forget` quote an invalid `type` or `mode` back in full, with no length cap, across the MCP boundary (#41). Both are small, already measured, and on paths every agent uses.

## What Changes

**Milestone.** No new milestone. This corrects M2 (PRD section 9, "M2 — Graph": auto-linking on write) and the M1/M4 handler validation of `remember` and `forget`. It is post-M6 cleanup after `sweep-delete-recheck`.

**`Link` skips a target deleted during its statement**
- From: a target deleted while the `Link` statement runs fails it with `Neo.ClientError.Statement.EntityNotFound`, which the driver does not retry, and `remember` answers `remember: store unavailable`.
- To: `(*neo4j.Store).Link` reruns the statement on that error, at most the number of link targets plus two attempts in total. On the rerun the deleted target no longer matches and is skipped, as the doc comment already promises. A source that is gone still returns `engram.ErrNotFound`, and any other error is returned as before.
- Reason: the store promises that a target that does not exist is silently skipped. The handler is right to treat a `Link` error as an outage.
- Impact: non-breaking. `remember` answers with the new id where it used to answer with a false error. No MCP field, tool or description changes.

**Input errors quote at most 32 runes**
- From: `invalid type %q` (`remember`) and `invalid mode %q` (`forget`) echo the whole value.
- To: both use `%.32q`, which quotes at most the first 32 runes. A short wrong value reads exactly as before.
- Impact: only the message for a value longer than 32 runes changes.

**`forget` answers a missing memory without store text**
- From: `forget "x": pin "x": memory not found`. The store's own wording passes through `%w`.
- To: `forget "x": memory not found`, wrapping `engram.ErrNotFound` directly. `errors.Is` still matches.
- Impact: the message changes. It is found by the #41 audit; Open Question 3 in `design.md` asks Franco to keep or drop it.

**Out of scope**
- A lock-first `Link` (alternative B) and best-effort links in the handler (alternative C). Both are recorded in `design.md`.
- `LinkEntities`. Nothing deletes its `:Entity` targets, and its source is a row just written or just reinforced.
- The case where `Link` still fails after its retries, or the store is down. Today's reply stays: `remember: store unavailable`, the content stored without its links, and `supersedes` applied only when the same call is retried. Making that reply truthful is a contract change.
- Errors produced by the MCP SDK's own schema validation before a handler runs.
- Any change to the eval, the dataset, scoring or `eval/baseline.json`. No new MCP field or tool.

## Capabilities

### New Capabilities
- `tool-error-text`: what the MCP tool handlers put in the error text they return. It covers capped echoes of caller input and a `forget` not-found reply that carries no store text.

### Modified Capabilities
- `write-race-safety`: gains `Link` skipping a target deleted during its statement, and what `remember` answers when that happens.

## Impact

- `neo4j/store.go`: `Link` gets a bounded rerun and a small `entityNotFound` classifier. `neo4j/store_test.go` gets a unit test of the classifier. `neo4j/graph_integration_test.go` gets a 100-round race test against `Delete` and `DeleteIfStale`, and, from the branch review, `TestStoreLinkHealsASweepPass` (the bound) and `TestStoreLinkSourceDeletedMidStatement`.
- `mcp/remember.go` and `mcp/forget.go`: one format verb each, plus the `forget` not-found wrap. Their tests gain the capped-echo and not-found cases.
- `CONTRIBUTING.md`: one sentence that names the new race test as the only guard of the rerun.
- No change to the domain package, `mock/`, `cmd/`, `sweep/`, `inference/`, the schema or dependencies. No file under `eval/` or `cmd/eval/` changes. The eval drives `mock.MemStore`, never calls `forget`, and never sends an invalid type, so no figure can move.
