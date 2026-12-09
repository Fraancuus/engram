## MODIFIED Requirements

### Requirement: Lifecycle and prune semantics
`Reinforce` MUST increment `AccessCount` and set `LastAccessed = now`. `PropagateReinforce`
MUST set `LastAccessed = now` on up to 20 non-superseded link neighbors with weight ≥ threshold,
heaviest first; a superseded neighbor MUST be skipped and MUST NOT count toward the 20. `Supersede`
MUST set `Superseded` and be idempotent for unknown ids. `SetForgotten`,
`Pin` and `Delete` MUST return `engram.ErrNotFound` for an unknown id. `Delete` MUST remove
the memory, every link edge touching it, and its entity mentions. `PruneCandidates` MUST follow
"Prune candidates are paged by id". `DeleteIfStale(id, before)` MUST delete a memory exactly as
`Delete` does, but only when `PruneCandidates(before)` would still return it; it MUST report whether
it deleted, and MUST return false and no error for an unknown id. The check and the delete MUST
happen under one lock.

#### Scenario: Delete cascades
- **WHEN** memory X with one link edge and one entity mention is deleted
- **THEN** `Neighbors` no longer returns X, the edge is gone, and the entity no longer bridges to X

#### Scenario: Prune predicate at the boundary
- **WHEN** a memory has `LastAccessed` exactly equal to `before`
- **THEN** `PruneCandidates(before, "", n)` does not return it

#### Scenario: Pinned never a candidate
- **WHEN** a pinned memory has `LastAccessed` long before `before`
- **THEN** `PruneCandidates` does not return it

#### Scenario: Propagation skips superseded neighbors
- **WHEN** at virtual time T a memory has one strong edge to a superseded neighbor and one to a live neighbor
- **THEN** only the live neighbor's `LastAccessed` becomes T

#### Scenario: DeleteIfStale cascades like Delete
- **WHEN** a stale memory X with one link edge and one entity mention is passed to `DeleteIfStale`
- **THEN** it returns true, `Neighbors` no longer returns X, the edge is gone, and the entity no longer bridges to X

#### Scenario: DeleteIfStale at the boundary, at fixed virtual time
- **WHEN** at virtual time T a memory has `LastAccessed` exactly equal to `before`
- **THEN** `DeleteIfStale(id, before)` returns false and the memory is still there

#### Scenario: DeleteIfStale keeps a pinned or reinforced memory
- **WHEN** a memory read as a candidate is pinned, or reinforced at a time not before `before`, and is then passed to `DeleteIfStale`
- **THEN** it returns false and the memory is still there

#### Scenario: DeleteIfStale on an unknown id
- **WHEN** `DeleteIfStale` is called with an id no memory has
- **THEN** it returns false and no error

## ADDED Requirements

### Requirement: Prune candidates are paged by id
`PruneCandidates(before, after, limit)` MUST return up to `limit` unpinned memories with `LastAccessed < before` and `ID > after`, ordered by ID ascending, without embeddings. An empty `after` MUST start from the smallest ID. `FakeStore` MUST record `after` in `PruneAfter` and return its configured candidates whatever the cursor.

#### Scenario: Out-of-order inserts come back by id
- **WHEN** memories "c", "a", "d", "b" are stored, all past `before`, and `PruneCandidates` is called with an empty cursor and limit 3
- **THEN** it returns "a", "b", "c"

#### Scenario: Cursor boundary
- **WHEN** the cursor is "b", an existing id, then "bz", an id no memory has, then "d", the last id
- **THEN** the first two calls return "c" and "d", and the third returns nothing
