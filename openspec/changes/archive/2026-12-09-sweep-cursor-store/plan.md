# Sweep cursor store Implementation Plan

> **For agentic workers:** Use superpowers:subagent-driven-development to implement this plan task-by-task.

**Goal:** A granted sweep run resumes where the last granted run stopped, whichever process ran it.

**Architecture:** The cursor is a `cursor` property on the job's `:OpsState` node. `ClaimRun` returns it with a granted claim; `tick` saves where it stopped through `SaveCursor`, and `SetRunCursor` writes only while `last_run_at` is still the claim's time. `Sweeper.cursor` goes away.

**Tech Stack:** Go, Neo4j (Cypher, parameterized), `testing/synctest`-free unit fakes.

---

## Task 1: Sweep and port (tasks 1.1)

- [x] **Step 1:** In `sweep/sweep_test.go` extend `claimRec` into a shared fake store (`cursor`, `save`), add the tests of task 1.1, run them red.
- [x] **Step 2:** Change `Claim`, add `SaveCursor`, `Run`, `tick`; remove `Sweeper.cursor`; `go test -race ./sweep`.

## Task 2: Adapter (tasks 2.1, 2.2)

- [x] **Step 1:** `neo4j/store.go`: `ClaimRun` returns the cursor; add `SetRunCursor`; update `claim_integration_test.go` call sites; add `cursor_integration_test.go`; record `:Memory` and `:OpsState` counts.
- [x] **Step 2:** `sweep/cursor_integration_test.go`: two `Sweeper`s over one real store.

## Task 3: Wiring, eval, gates (tasks 3.1 to 3.3)

- [x] **Step 1:** `cmd/engramd/main.go` closures over `sweepJob`.
- [x] **Step 2:** `go run ./cmd/eval --ci` here and on `main` in a scratch worktree; compare with p50/p95 ignored.
- [x] **Step 3:** the gates of CLAUDE.md "Verification" and the integration run.
- [x] **Step 4:** commit points: `feat(sweep): ...` (code and tests), `docs(openspec): ...`.
