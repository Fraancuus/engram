## 1. Reproduce

- [x] 1.1 Probe the starvation on the real store at N = 10, 40, 100, 200, 2,000 and record rows returned (brainstorm.md)
- [x] 1.2 Check Neo4j 5.26.27 for a filtered vector search (none)

## 2. Fix

- [x] 2.1 Write the integration test `TestStoreSearchSmallNamespaceNextToLarge`; red on the old code (0 of 3)
- [x] 2.2 Write unit tests for `firstFetch`, `nextFetch`, `shouldWiden`
- [x] 2.3 Implement the widening loop in `Search` and `searchResults`; green

## 3. Verify

- [x] 3.1 Run the gates, the integration suites and `go run ./cmd/eval --ci`
- [x] 3.2 Count `:Memory` rows before and after (305, 305)
