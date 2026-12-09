# Apply: search-namespace-crowding

**Branch**: `fix/search-namespace-crowding` (cut with `--no-track` from `origin/main`).
**Iteration**: 1.

## Tasks

- 1.1, 1.2: probe and Neo4j check, recorded in brainstorm.md. The probe test was temporary and deleted.
- 2.1: `neo4j/crowding_integration_test.go`. Red on the old code: "returned 0 rows, want its 3".
- 2.2: `neo4j/search_fetch_test.go` (`TestFirstFetch`, `TestNextFetch`, `TestShouldWiden`).
- 2.3: `neo4j/store.go`: `maxFetch` 10,000, `firstFetch`, `nextFetch`, `shouldWiden`, the loop in `Search`, `searchResults`.
- 3.1, 3.2: see verify.md.

## Deviation

The first statement used `c.node {.id, ...}` (map projection on a property); Neo4j rejected it. The
final one projects through a nested comprehension, `[n IN [c IN kept | c.node] | n {...}]`. Found by the
first integration run.

## Commits

- `a2df5f0` fix(neo4j): widen the vector candidate set until a namespace filter yields k rows
