## 1. neo4j integration tests

- [x] 1.1 `uniqueID` adds an atomic counter and records its ids; `testStore` registers `removeWritten`. Proof: `go test -race -tags integration ./neo4j` leaves the counts flat (`TestStore*`).
- [x] 1.2 Entity names come from `uniqueID` in `TestStoreLinkEntities` and `TestStoreLinkEntitiesNotFound`; the stats fixture deletes entities by `e.id`. Proof: the same run.

## 2. mcp, sweep, cmd

- [x] 2.1 `uniqueNS` adds a counter and records; `liveHandlers` registers `removeWritten` (`TestM1*` to `TestM4*`). Proof: `go test -race -tags integration ./mcp`.
- [x] 2.2 `TestSweepOncePrunesDecayedLive` deletes its three ids by `Store.Delete`. `TestStdioAllTools` already deletes its row (no change). Proof: the suite run.

## 3. Proof

- [x] 3.1 Counts before and after the full suite, twice, are equal. Red first: the unfixed suite grew `:Memory` by 76.
- [x] 3.2 `gofmt -l .`, `go build ./...`, `go vet` (with and without the tag), `golangci-lint run ./...`: clean.
