## Why

Integration tests leave their rows in the shared Neo4j store. After enough runs `TestStoreSearch` fails with "Search returned no results" on unchanged code, because old `mA`/`mC` rows fill the vector index candidates before the namespace filter runs (issue #44). CI does not run integration tests, so nothing catches the growth. Tests must leave the store as they found it.

## What Changes

**Integration tests**
- From: tests write memories, links and entities and keep them.
- To: each test deletes what it wrote, by exact id or exact namespace, when it ends.
- Reason: a run must not change the store, so the suite stays green on a long-lived dev stack.
- Impact: non-breaking; test files only.

**Test ids**
- From: `uniqueID` and `uniqueNS` use `time.Now().UnixNano()`, which collides on Windows.
- To: they add an atomic counter, so ids are unique within a run.

Out of scope: deleting the rows older runs already left; issue #44 part 2 (candidate over-fetch in `Search`); any production code. No effect on decay, recall or the eval, so none on the A/B/C table or the CI gate.

## Capabilities

### New Capabilities
- `integration-test-hygiene`: what an integration test run leaves in the shared store, and what makes its ids unique.

### Modified Capabilities

## Impact

`neo4j/*_integration_test.go`, `mcp/m1_integration_test.go`, `sweep/sweep_integration_test.go`. No exported API, no schema, no dependency change.
