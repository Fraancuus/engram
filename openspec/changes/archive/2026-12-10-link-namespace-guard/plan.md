# Link namespace guard Implementation Plan

> Backfilled on 2026-12-10, after the merge. The plan was held in the session, not written to this folder; this records what it was.

**Goal:** `Link` never creates an edge into another namespace.

**Architecture:** `AND b.namespace = a.namespace` in the `WHERE` of the unit `CALL` subquery of `(*Store).Link`; `MemStore.Link` compares `Namespace`.

**Tech Stack:** Go, Neo4j (parameterized Cypher).

---

## Task 1: Fix (tasks 1.1 to 1.3)

- [x] **Step 1:** Red tests: `TestMemStoreLinkSkipsCrossNamespaceTarget` (mock) and `TestStoreLinkSkipsTargetInAnotherNamespace` (integration).
- [x] **Step 2:** The filter in `neo4j/store.go` and the same rule in `mock/memstore.go`; update comments.
- [x] **Step 3:** Fixtures that need a cross-namespace edge seed it directly; run the gates.
