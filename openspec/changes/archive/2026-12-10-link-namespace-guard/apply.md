# Apply Receipt

**Change**: `link-namespace-guard`
**Iteration**: `1`
**Applied at**: `2026-12-10`
**Executor**: one implementer. Written after merge (backfilled on 2026-12-10).

---

## Commits

| Group | Commits |
|---|---|
| Fix and tests | `5610493` Cypher filter in `neo4j/store.go` `Link`, parity in `mock/memstore.go`, tests |
| Review fix | `abc60b7` see Deviations |

## Order of work

1. `TestMemStoreLinkSkipsCrossNamespaceTarget` red first (EdgeCount 2, want 1).
2. The filter in `Link`, the same rule in `MemStore.Link`.
3. Integration test `TestStoreLinkSkipsTargetInAnotherNamespace`.

## Deviations

- `statsFixture` in `mock/memstore_test.go` and `neo4j/stats_integration_test.go` now seed their cross-namespace edge directly, because `Link` can no longer create it. `TestStoreCountsScopeEitherEndpoint` failed on the first integration run, which exposed this.
- Review (opus reviewer, no critical): `mcp/m2_integration_test.go` `TestM2ScopedRecallExcludesCrossNamespaceLink` had become vacuous, as its explicit cross-namespace link was no longer written, leaving the `Neighbors` scope filter on `LINKS` untested. Fixed in `abc60b7` by seeding the legacy edge with raw Cypher; shown to fail with the scope filter removed, then restored.
- Also from the review: comment rewraps; the `remember` `links` jsonschema text now reads "ids of existing memories in the same namespace to link this one to; others are ignored"; the mock test checks the `Neighbors` error.
- Not taken: moving the requirement out of `write-race-safety` into another capability.
