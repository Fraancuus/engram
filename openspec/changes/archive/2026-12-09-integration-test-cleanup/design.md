## Context

The dev stack is shared and long-lived. Tests write through the real `Store` and, for `mcp`, through `remember`. `Store.Delete` removes one memory and leaves entities behind; entities are global (`:Entity {id}`). All integration tests run sequentially (no `t.Parallel()` in the four packages). No domain port changes; no new package or interface.

## Goals / Non-Goals

**Goals:**
- A suite run changes no count of `:Memory`, `:Entity`, `:OpsState` or relationships.
- Unique ids within a run, also on Windows.

**Non-Goals:**
- Cleaning rows older runs left.
- Production code, `Search` over-fetch, `t.Parallel()` support.

## Decisions

**D1. Registry behind the generators.** `uniqueID` (neo4j) and `uniqueNS` (mcp) append each name to a mutex-guarded slice. `testStore` and `liveHandlers` record the slice length at test start and register a cleanup deleting the names added since. Alternative: a delete next to each Put (about 40 sites; a missed one leaks again). Sequential tests make "added since start" exact.

**D2. Exact match only.** neo4j: `MATCH (m:Memory) WHERE m.id IN $n OR m.namespace IN $n DETACH DELETE m`, then entities whose `id` is in the list and that no memory mentions. mcp: delete the memories of the made namespaces and, in the same statement, the entities they mentioned that no remaining memory mentions. Parameters only.

**D3. Entities.** Tests that used fixed entity names ("PortIQ", "Neo4j", "X") take them from `uniqueID`, so a pre-existing entity is never deleted. In mcp the names ("France", "Kafka") are fixed by the test's meaning, so only entities left without any mention are deleted; one another memory still mentions stays.

**D4. A raw driver for cleanup.** `Store` has no delete-by-namespace and none is added (no new exported API). `testStore` opens the existing `testDriver`; `mcp` opens a driver of its own.

**D5. A latent bug.** The stats fixture deleted entities by `e.name`; the property is `e.id`, so it deleted nothing. Fixed.

## Risks / Trade-offs

- [A future `t.Parallel()` would mix tests' names in one range, and a cleanup could delete a running test's rows] -> documented on the helper.
- [A crash before cleanup leaves rows] -> ids are run-unique so leftovers never mask a test; the cleanup reports its own error with `t.Errorf`.
