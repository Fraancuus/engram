## Why

`(*neo4j.Store).Search` asks the vector index for 50 or more rows across all namespaces, then filters by
namespace. A small namespace next to a large one with closer vectors gets fewer than k rows, or none, so
`recall` fails inside its own universe (#44; measured in brainstorm.md: 0 of 3 rows at 100 rows of a
neighbour). Neo4j 5.26 has no filtered vector search.

## What Changes

- `Search` widens its candidate count 4x per round while the namespace-filtered set is short of k and the
  index returned a full candidate set, up to 10,000.
- The query returns the candidate count with the kept rows, so a small store stops after one query.
- Tests: an integration test that fails on the old code (0 of 3), unit tests for the widening schedule.
- No change to scoring, result order, fields, `mock/`, the reranker or the eval.

## Out of scope

A per-namespace index or label (needs a schema migration; widening works). Any v2 feature.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `recall-ranking`: adds a requirement that a namespace filter does not starve the candidate set.

## Impact

`neo4j/store.go` (`Search`); new tests in `neo4j/`. Closes #44.
