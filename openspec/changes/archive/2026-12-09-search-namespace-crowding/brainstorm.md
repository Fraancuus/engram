## Design Summary

**What was asked.** Issue #44 part 2: `(*neo4j.Store).Search` may starve a small namespace that sits
next to a large one with similar vectors. Measure first, then fix if it is a bug. Franco delegated
the design rulings for this batch.

**Measured, 2026-12-09, local Neo4j 5.26.27, `memory_embedding` index, k=5.** The old code asked the
index for `max(50, 5k)` = 50 rows over all namespaces, then filtered. Namespace A held N rows closer
to the query direction than the 3 rows of namespace B. `Search([B], d, 5)`:

| N (rows of A) | B rows returned (of 3), before | after |
|---|---|---|
| 10 | 3 | 3 |
| 40 | 3 | 3 |
| 100 | 0 | 3 |
| 200 | 0 | 3 |
| 2,000 | 0 | 3 |

(Before: a throwaway probe test; after: `TestStoreSearchSmallNamespaceNextToLarge` at N=200 and, edited
to 2,000 for one run, at N=2,000. N=10 to 100 after was not re-probed, only N=200 and 2,000.)

The crossover is where A's rows reach the 50-row candidate window (about 47 of A beat B's 3). It is a
real production bug: namespaces are the product's universes, and `recall` seeds from `Search`.

**Filtered search in Neo4j 5.26.27: not available (measured).** `SHOW PROCEDURES` lists
`db.index.vector.queryNodes(indexName, numberOfNearestNeighbours, query)`: three arguments, and a fourth
(`{namespace: 'x'}`) is rejected with "too many arguments". The `SEARCH ... IN (VECTOR INDEX ...)`
clause is a parse error ("Invalid input 'SEARCH'"). So a pre-filter is not possible on the compose image.

**Alternatives.** (1) Widen geometrically until the filtered set has k rows or the index is exhausted,
with a hard cap: chosen. (2) A vector index per namespace, or a namespace label per index: needs a
schema change per universe and a migration; out of scope, and (1) works. (3) A larger fixed over-fetch:
moves the crossover, still starves, and costs every query.

**Design.** Start at `max(5k, 50)` (unchanged). The query now also returns the number of candidates the
index gave. If the filtered set is short of k and the index returned a full candidate set, repeat with 4x
the candidates, up to 10,000. A namespace with fewer than k rows in a store smaller than the window
stops after one query (the index returned less than it was asked for). Cap 10,000: 200 times the old
default, bounded node references per query, 5 times the largest measured neighbour. Scoring, order,
fields and the reranker are untouched; `mock/` is untouched.
