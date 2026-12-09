# Verification: sweep-candidate-paging

**Change**: `sweep-candidate-paging`
**Verified at**: `2026-12-09`
**Iteration**: `1` (from apply.md)
**Verifier**: the implementer (Claude Opus 5.5), who ran every check below on HEAD. No independent reviewer ran; the agents of CLAUDE.md "Gates vs. agents" are left to the orchestrator.

### Summary

| Dimension | Status |
|---|---|
| Completeness | 5 of 5 tasks. 2 capabilities modified: `sweep-schedule` (1 requirement), `memory-store-fake` (1 modified, 1 added). |
| Correctness | Each scenario of the two deltas is asserted by a named test (table below). |
| Coherence | D1 to D6 followed. The survivor caveat naming #48 is gone from the drain requirement. |

**Decision: pass.** No critical issue.

### 1. Structural validation

- `openspec validate sweep-candidate-paging --strict`: valid before archive; `openspec validate --specs` after.

### 2. Task completion

5 of 5 ticked, each with its proof recorded in tasks.md.

### 3. Delta spec sync state

| Capability | Sync status | Notes |
|---|---|---|
| `sweep-schedule` | synced at archive | 1 MODIFIED requirement. |
| `memory-store-fake` | synced at archive | 1 MODIFIED, 1 ADDED. |

### 4. Design / specs coherence

| Item | design | code | Gap |
|---|---|---|---|
| id keyset, bound params | D1 | `neo4j/store.go` `PruneCandidates` | None. `after` and `limit` are parameters. |
| Walk until a short page | D2 | `sweep/sweep.go` `tick` | None. |
| Cursor only increases | D3 | `tick` sets `after = last` | None. |
| Cursor resumes across runs | D4 | `Sweeper.cursor`, `after := s.cursor` and `s.cursor = after` in `tick` | None. |
| `SweepOnce` one page | D5 | `pass(ctx, now, "")` | None. |
| Mock by id | D6 | `mock/memstore.go` | None. |

### 5. Implementation signal

- [x] Worktree clean after the final commit.
- [ ] Not pushed (the orchestrator pushes).

### Checks run

- `gofmt -l .`: empty. `go build ./...`: ok. `go vet ./...` and `go vet -tags integration ./neo4j ./sweep ./cmd/engramd`: ok.
- `go test -race -count=1 ./sweep ./neo4j ./mock ./mcp ./cmd/engramd`: all ok.
- `go test -race -count=1 -tags integration -p 1 ./neo4j/... ./sweep/... ./cmd/engramd/...`: ok (37.4 s, 2.1 s, 3.6 s), no `SKIP`. `:Memory` rows 305 before and 305 after (counted with `cypher-shell`); the new test removes its rows through `uniqueID` and `removeWritten`.
- `golangci-lint run ./...` and with `--build-tags integration ./neo4j/...`: 0 issues.
- `go run ./cmd/eval --ci`: "eval gate passed" on this branch and on `main` (1779704); outputs identical once the p50 and p95 columns are removed.
- Red (on `main`'s `tick`, same fake): issue case 1 read 1, pruned 0, left 110; case 2 read 24, pruned 24, left 85. Green: 12, 100, 10 and 11, 100, 9.

### Requirement to proof

| Scenario | Test |
|---|---|
| Full pages stop at the bound | `TestTickDrain/full_batches_stop_at_the_bound` |
| A short page ends the attempt | `TestTickDrain/a_short_read_ends_the_attempt` |
| A page of survivors does not end it; just short; every page | `TestTickPagesPastSurvivors` (rows 1, 2, 3) |
| Page size equals the backlog; nothing past grace | `TestTickPagesPastSurvivors` (rows 4, 5) |
| A backlog deeper than the bound | `TestTickCursorResetsEachAttempt` |
| A later pass fails; cancellation | `TestTickDrain/a_later_pass_fails`, `TestTickDrainCancelled` (unchanged, green) |
| Out-of-order inserts; cursor boundary | `TestMemStorePruneCursor` |
| Real store order and cursor | `TestStorePruneCandidatesPages` |

### Issues

**CRITICAL**: none. **WARNING**: none.

**SUGGESTION**
- S1. The cursor is in process memory; a restart starts from the front (design D4, Risks). Not measured on a real store.

### Not verified

- `go test ./eval` (CI runs it) and the full `go test -race ./...`.
- The `reviewer`, `security-auditor` agents; CI and DeepSource on the PR.

### Overall decision

- [x] PASS

### Re-verification after the PR #53 review fixes

`gofmt`, `go build`, both `go vet` forms, the race tests of `./sweep ./neo4j ./mock ./mcp ./cmd/engramd`, the integration run (`./neo4j/... ./sweep/... ./cmd/engramd/...`, no `SKIP`), and `golangci-lint run ./...` (0 issues) pass. `go run ./cmd/eval --ci` prints "eval gate passed" and equals `main`'s output apart from p50/p95. `:Memory` rows: 305 before and after two runs of `./neo4j/...`. `openspec validate --specs`: 18 passed.
