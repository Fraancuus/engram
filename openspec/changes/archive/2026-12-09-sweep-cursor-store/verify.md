# Verification: sweep-cursor-store

**Change**: `sweep-cursor-store`
**Verified at**: `2026-12-09`
**Iteration**: `1` (from apply.md)
**Verifier**: the implementer (Claude Opus 5.5), who ran every check below on HEAD. No independent reviewer ran; the agents of CLAUDE.md "Gates vs. agents" are left to the orchestrator.

### Summary

| Dimension | Status |
|---|---|
| Completeness | 5 of 5 tasks. 2 capabilities modified: `ops-state` (3 modified, 1 added), `sweep-schedule` (2 modified, 1 added). |
| Correctness | Each scenario of the deltas is asserted by a named test (table below). |
| Coherence | D1 to D7 followed. |

**Decision: pass.** No critical issue.

### 1. Structural validation

- `openspec validate sweep-cursor-store --strict`: valid before archive; `openspec validate --specs` after.

### 2. Task completion

5 of 5 ticked, each with its proof recorded in tasks.md.

### 3. Delta spec sync state

| Capability | Sync status | Notes |
|---|---|---|
| `ops-state` | synced at archive | 3 MODIFIED, 1 ADDED. |
| `sweep-schedule` | synced at archive | 2 MODIFIED, 1 ADDED. |

### 4. Design / specs coherence

| Item | design | code | Gap |
|---|---|---|---|
| `cursor` property, no schema change | D1 | `neo4j/store.go` | None. |
| `ClaimRun` returns the cursor | D2 | `ClaimRun` | None. |
| Guarded write | D3 | `SetRunCursor` | None. |
| Two funcs, `Sweeper.cursor` removed | D4 | `sweep/sweep.go`, `cmd/engramd/main.go` | None. |
| One save at the end | D5 | `tick` | None. |
| Failed or cancelled save | D6 | `tick` | None. |
| Nil claim | D7 | `tick` | None. |

### 5. Implementation signal

- [x] Worktree clean after the final commit.
- [ ] Not pushed (the orchestrator pushes).

### Checks run

- `gofmt -l .`: empty. `go build ./...`: ok. `go vet ./...` and `go vet -tags integration ./neo4j ./sweep ./cmd/engramd`: ok.
- `go test -race -count=1 ./sweep ./neo4j ./mock ./mcp ./cmd/engramd`: all ok.
- `go test -race -count=1 -tags integration -p 1 ./neo4j/... ./sweep/... ./cmd/engramd/...`: ok (80.0 s, 5.9 s, 4.7 s), no `SKIP`.
- `golangci-lint run ./...`: 0 issues.
- `go run ./cmd/eval --ci`: "eval gate passed" here and on `main` (f02b732); outputs equal once the p50 and p95 columns are removed (`type-aware` rows identical to the printed digits).
- Store counts, `cypher-shell`: `:OpsState` 0 before and 0 after; `:Memory` varied (575, 305, 583) while another agent shared the store, so equality is not claimed. Each new test deletes its rows by exact id and its node by exact key (`claimKeys`, `t.Cleanup`); the production key `sweep` was not touched.
- Red: claimed cursor ignored: `TestTickFreshSweeperResumesFromStoredCursor` fails, and `TestTwoSweepersShareStoredCursorLive` reports "fresh sweeper left 4 decayed rows (pruned 0)". Guard replaced by `WHERE true`: `TestStoreSetRunCursorIgnoresSupersededHolder` fails.
- Docs: README (migration note) and CONTRIBUTING (guard) lines updated; `grep` of README, CLAUDE.md, docs/ finds no other description of an in-process cursor. No schema change.

### Requirement to proof

| Scenario | Test |
|---|---|
| A granted claim returns the stored cursor | `TestStoreRunCursorRoundTrip` |
| Set, clear and resume | `TestStoreRunCursorRoundTrip` |
| A superseded holder cannot overwrite | `TestStoreSetRunCursorIgnoresSupersededHolder`, `TestStoreSetRunCursorRace` (smoke) |
| A job never claimed | `TestStoreSetRunCursorIgnoresSupersededHolder` |
| A claimed node holds its key and time; window; exclusive | `TestStoreClaimRunWindow`, `TestStoreClaimRunExclusive` |
| A backlog deeper than the bound | `TestTickCursorResumesAfterBound` |
| More than 24 pages of survivors, new process | `TestTickFreshSweeperResumesFromStoredCursor`, `TestTwoSweepersShareStoredCursorLive` |
| A reset cursor starts at the front | `TestTickCursorResumesAfterBound` (second run clears) |
| A nil claim starts at the front | `TestTickNilClaimStartsFromFront` |
| A failed save | `TestTickSaveFailureIsLoggedOnceAndRunRecords` |
| Cancelled before the save | `TestTickCancelledSaveIsQuiet` |
| Denied claim leaves the cursor | `TestTickDeniedOrFailedLeavesCursor` |

### Issues

**CRITICAL**: none. **WARNING**: none.

**SUGGESTION**
- S1. `TestStoreSetRunCursorRace` does not detect a missing guard; the deterministic test does.

### Not verified

- `go test ./eval` (CI runs it) and the full `go test -race ./...`.
- The `reviewer`, `security-auditor` agents; CI and DeepSource on the PR.

### Overall decision

- [x] PASS
