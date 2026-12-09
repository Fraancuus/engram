# Verification: integration-test-cleanup

**Change**: `integration-test-cleanup`
**Verified at**: `2026-12-09`
**Iteration**: `1` (from apply.md)
**Verifier**: the implementer, reading its own diff. No independent reviewer ran.

### Summary

| Dimension | Status |
|---|---|
| Completeness | 6 of 6 tasks. 1 capability `integration-test-hygiene`, 2 ADDED requirements. |
| Correctness | 2 of 2 requirements mapped. Of 4 scenarios: "A full run changes no count" is asserted by the before/after counts of two runs; "Ids made back to back" by `TestUniqueIDDistinct`; "A test that fails still cleans up" by construction (`t.Cleanup` runs after `t.Fatalf`), not run; "An entity another memory mentions stays" by the `NOT EXISTS` clause, not run against a shared entity. |
| Coherence | D1 to D5 followed. |

**Decision: pass with warnings.**

### 1. Structural validation

- [x] `openspec validate integration-test-cleanup --strict`: valid.

### 2. Task completion

- [x] All `- [ ]` have been changed to `- [x]`

### 3. Delta spec sync state

| Capability | Sync status | Notes |
|---|---|---|
| `integration-test-hygiene` | pending sync | New capability; archive creates `openspec/specs/integration-test-hygiene/`. |

### 4. Design / specs coherence

| Item | design | code | Gap |
|---|---|---|---|
| Exact match only | D2 | `removeWritten` in neo4j and mcp take `$n` / `$ns` parameters | None |
| Unique entity names | D3 | `mutate_integration_test.go` | mcp keeps "France", "Kafka"; only unmentioned entities go |
| Raw driver | D4 | `testDriver` in neo4j, own driver in mcp | None |
| `e.id` | D5 | `stats_integration_test.go` | None |

### 5. Implementation signal

- [x] No unstaged files after the last commit.
- [ ] Not pushed (the orchestrator pushes).

### Warnings

- W1: the two scenarios marked "not run" have no test. The failing-test case is a property of `t.Cleanup`; the shared-entity case would need a test that plants a second memory. Left as is for a test-only change.
- W2: `TestStoreSearch` passed after the fix although the 76 old rows are still there; it depends on vector index candidate order. The crowding in issue #44 part 2 is not fixed here.
- W3: cleanup assumes sequential tests (design Risks).

### Checks run

- `git branch --show-current`: `fix/integration-test-cleanup`.
- `go test -race -count=1 -tags integration -p 1 ./neo4j/... ./mcp/... ./sweep/... ./cmd/engramd/...`: ok, twice, counts flat.
- `golangci-lint run ./...`: 0 issues.
