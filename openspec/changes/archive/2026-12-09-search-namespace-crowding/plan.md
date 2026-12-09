# Plan: search-namespace-crowding

Small change; tasks.md is the plan. TDD order.

1. `neo4j/crowding_integration_test.go`: 200 rows of namespace big near a random unit vector d, 3 rows of
   small slightly farther; `Search([small], d, 5)` must return 3. With `-tags integration`: red (0).
2. `neo4j/search_fetch_test.go`: table tests for `firstFetch`, `nextFetch`, `shouldWiden` (cap, exhausted
   index, short result).
3. `neo4j/store.go`: `maxFetch`, the three helpers, the loop in `Search`, `searchResults`. The query
   returns `total`, `ms`, `scores` in one row. Green.
4. Gates: gofmt, build, vet (both tags), `go test -race ./neo4j ./mcp ./mock`, integration with `-p 1`,
   golangci-lint, `go run ./cmd/eval --ci`.
5. Commit the fix, then the OpenSpec artifacts, archive.
