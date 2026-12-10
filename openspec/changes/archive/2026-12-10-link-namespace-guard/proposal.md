## Why

`Link` matches its source and targets by id only, so `remember` with explicit `links` can create a `LINKS` edge into another namespace, and an unscoped recall then follows it (issue #43). The owner chose to skip such a target, as `Link` already skips a missing one.

## What Changes

- `(*Store).Link` in `neo4j` skips a target whose namespace differs from the source's. No error, no API change.
- `MemStore.Link` in `mock` does the same.

## Capabilities

### New Capabilities
None.

### Modified Capabilities
- `write-race-safety`: gains the requirement "Link skips a target in another namespace".

## Impact

`neo4j/store.go`, `mock/memstore.go` and their tests. Out of scope: migrating cross-namespace edges that exist already (`Neighbors` keeps its scope filter), an error variant for a refused target, the eval (its links never cross namespaces), baseline.
