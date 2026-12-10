## Decision

Add `AND b.namespace = a.namespace` to the `WHERE` of the unit `CALL` subquery in `Link`. A cross-namespace target then falls out of the `MATCH` like a missing one, so the `count(a)` check, the retry loop and the parameters stay as they are. `MemStore.Link` compares `Namespace` of the two stored memories.

## Rejected

- Return an error for a cross-namespace target: changes the `Link` contract and `remember` replies. The owner chose silent skip.
- Delete existing cross-namespace edges: a migration, out of scope. `Neighbors` filters by scope, so scoped recall is safe.
