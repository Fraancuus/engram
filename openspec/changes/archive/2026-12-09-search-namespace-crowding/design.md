## Context

See brainstorm.md for the measurements. `Search` (`neo4j/store.go`) called `db.index.vector.queryNodes`
with `max(5k, 50)` and filtered by namespace in the same statement. Neo4j 5.26.27 has no filtered
vector search (measured).

## Goals / Non-Goals

Goal: a namespace is never starved while the store stays bounded. Non-goals: per-namespace indexes,
scoring changes, reranker changes, `mock/` changes.

## Decisions

- **D1. Widen, do not pre-filter (measured).** The procedure takes 3 arguments; `SEARCH` does not parse.
- **D2. Schedule: first `max(5k, 50)`, then x4, cap 10,000 (argued).** From 50 the rounds are 50, 200,
  800, 3200, 10000: at most 5 queries. The cap bounds one query to 10,000 node references. A neighbour of
  2,000 closer rows was fixed (measured). A namespace behind more than 10,000 closer rows is still
  short; accepted.
- **D3. Stop rule (argued).** Widen only if kept < k, the index returned all `fetch` rows it was asked
  for, and `fetch` is below the cap. If the index returned fewer, the store is exhausted and widening
  cannot help; the common small-store case stays at one query.
- **D4. One row back (argued, run on the live store).** The statement collects candidates, then returns
  `total`, the first k kept maps and their scores as parallel lists, so a round that keeps nothing still
  reports `total`. The index yields candidates best first, so the first k kept are the top k.
- **D5. Pure helpers `firstFetch`, `nextFetch`, `shouldWiden`** are unit-tested; `Search` stays under
  cyclomatic complexity 15.

## Risks / Trade-offs

- [A large store with a sparse namespace costs up to 5 queries] -> bounded by the cap. Cost case: a namespace that truly holds fewer than k rows, in a store larger
  than the cap, runs all 5 queries (up to a 10,000-row index search) on every remember and recall in
  that namespace; bounded, and a filtered vector search (not available in this Neo4j) would remove it.
- [HNSW is approximate; a wider query may return a slightly different top-k] -> accepted; widening only
  runs when the first query was short.
- [Ties in score may order differently than the old `ORDER BY score DESC`] -> accepted; tied rows carry
  no ranking meaning.

## Migration Plan

None: no schema or data change. Rollback is reverting the commit.

## Open Questions

None.
