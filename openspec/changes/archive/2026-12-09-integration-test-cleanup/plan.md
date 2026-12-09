# Integration test cleanup Implementation Plan

> **For agentic workers:** Use superpowers:subagent-driven-development to implement this plan task-by-task.

**Goal:** an integration run leaves the shared Neo4j store as it found it.

**Architecture:** see design.md D1 to D5: one registry behind the id generators per package, one cleanup per test, exact-match deletes.

**Tech Stack:** Go, neo4j-go-driver v5, the existing `testDriver`.

---

## Task 1: neo4j package
- [x] **Step 1:** Record the counts of `:Memory`, `:Entity`, `:OpsState`, relationships; run the suite on the unfixed tree (red: counts grow).
- [x] **Step 2:** `neo4j/store_integration_test.go`: counter and registry in `uniqueID`, `removeWritten`, call it in `testStore`.
- [x] **Step 3:** `neo4j/mutate_integration_test.go`: entity names from `uniqueID`. `neo4j/stats_integration_test.go`: `e.id`.
- [x] **Step 4:** run `./neo4j`; counts flat. Commit `test(neo4j): ...`.

## Task 2: mcp and sweep
- [x] **Step 1:** `mcp/m1_integration_test.go`: counter, registry, `removeWritten`, call it in `liveHandlers`. Commit.
- [x] **Step 2:** `sweep/sweep_integration_test.go`: cleanup of the three ids. Commit.

## Task 3: proof
- [x] **Step 1:** run the full suite twice; counts equal before and after.
- [x] **Step 2:** `gofmt`, `go build`, `go vet`, `golangci-lint`.
