## Design Summary

Every integration test (`//go:build integration`) in `neo4j/`, `mcp/`, `sweep/` and `cmd/engramd/` removes the rows it wrote, by exact id or exact namespace, in `t.Cleanup`. A run leaves the shared dev store as it found it. Test files only: no production code changes, no new exported API. Source: GitHub issue #44, part 1. Part 2 of the issue (candidate crowding in `Search`) is a separate question and is not touched here.

The brief was written by the orchestrator; this brainstorm was not interactive.

## Alternatives Considered

### Alternative A: a delete call beside every Put
- **Approach**: each test registers `t.Cleanup(Delete(id))` for each id it writes, as `stale_integration_test.go` and `stats_integration_test.go` already do.
- **Pros**: explicit, nothing hidden.
- **Cons**: about 40 write sites; one forgotten site leaks silently again. Namespaces and entities need their own deletes.
- **Why not chosen**: the leak returns with the next test someone adds.

### Alternative B: one registry behind the id generators
- **Approach**: `uniqueID` (neo4j) and `uniqueNS` (mcp) record every name they hand out. One call in `testStore` / `liveHandlers` registers a cleanup that deletes the memories whose id or namespace is among the names made during that test, then the entities no memory mentions any more.
- **Pros**: a new test that takes its ids from the generator is cleaned for free. One helper per package.
- **Cons**: tests run sequentially, so "made since this test began" is the test's own set; a future `t.Parallel()` would break that and must be noticed.
- **Why not chosen**: chosen.

### Alternative C: wipe by id prefix, or truncate the store
- **Approach**: delete every row whose id looks like a test id.
- **Pros**: also cleans old leaks.
- **Cons**: matches rows the test did not write; the store also holds the user's 229 non-test memories. A prefix match is not an exact id.
- **Why not chosen**: violates "exact id or exact namespace".

## Agreed Approach

Alternative B, plus a counter inside the generators so ids stay unique where `time.Now().UnixNano()` collides (Windows). `sweep` deletes its three fixed ids by exact id with `Store.Delete`; `cmd/engramd` already deletes its one row.

## Key Decisions

- Delete by `m.id IN $names OR m.namespace IN $names`: both lists come from the generator, never from a pattern.
- Entities are deleted only if the test's names or its memories reached them and no `:Memory` still mentions them.
- The 76 rows older runs left are not deleted by this change.

## Open Questions

None.
