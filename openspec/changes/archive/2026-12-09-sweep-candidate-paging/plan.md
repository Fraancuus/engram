# Sweep candidate paging Implementation Plan

> **For agentic workers:** Use superpowers:subagent-driven-development to implement this plan task-by-task.

**Goal:** A granted sweep attempt reaches decayed rows behind above-floor survivors, within the existing 24-pass bound.

**Architecture:** `sweep.Pruner.PruneCandidates` gains an id cursor and returns rows ordered by id. `tick` carries the last id of each page into the next pass and stops on a short page. `SweepOnce` reads the first page. Decay, the clock and the schema are untouched.

**Tech Stack:** Go, Neo4j (Cypher, parameterized), `testing/synctest`-free unit fakes.

---

## Task 1: Sweep and port (tasks 1.1)

- [x] **Step 1:** In `sweep/sweep_test.go` add `pagingPruner` (sorted rows, honours `after` and `limit`, deletes), `importanceDecay`, `TestTickPagesPastSurvivors` and `TestTickCursorResetsEachAttempt`; copy the new fake onto `main` in a scratch worktree with the old signature and run it: record the red numbers.
- [x] **Step 2:** Change `Pruner`, `pass`, `tick` in `sweep/sweep.go`; `go test -race ./sweep`.
- [x] **Step 3:** Update `TestTickDrain` ("a pass that prunes nothing ends it" becomes "survivor pages walk to the bound": the shared `FakeStore` ignores the cursor).

## Task 2: Adapters (tasks 2.1, 2.2)

- [x] **Step 1:** `neo4j/store.go`: `AND m.id > $after`, `WITH m ORDER BY m.id LIMIT $limit`; add `TestStorePruneCandidatesPages`; run it with `-tags integration` and count `:Memory` before and after.
- [x] **Step 2:** `mock/memstore.go` and `mock/fakes.go`; add `TestMemStorePruneCursor`; fix call sites in `mock` tests.

## Task 3: Eval and gates (tasks 3.1, 3.2)

- [x] **Step 1:** `go run ./cmd/eval --ci` here and on `main` in a scratch worktree; diff with p50/p95 stripped.
- [x] **Step 2:** the gates of CLAUDE.md "Verification", plus the integration run.
- [x] **Step 3:** commit points: `fix(sweep): ...` (code and tests), `test(mock): ...`, `docs(openspec): ...`.
