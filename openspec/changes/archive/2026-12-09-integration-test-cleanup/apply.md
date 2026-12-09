# Apply Receipt

**Change**: `integration-test-cleanup`
**Iteration**: `1`
**Applied at**: `2026-12-09`
**Executor**: one implementer subagent (Claude Opus 5.5), inline; no separate reviewers.

---

## Workspace

- **Worktree**: `.claude/worktrees/agent-af299e790c848cd32`.
- **Branch**: `fix/integration-test-cleanup`, cut with `--no-track` from `origin/main`. Not pushed.

---

## Commits

- **Range**: `origin/main..f9cd0b9` (the artifacts commit; the archive commits follow it)

| Group | Commits |
|---|---|
| 1. neo4j | `60e756a` (registry, `removeWritten`, unique entity names, `e.id`), `ccab9b0` (`TestUniqueIDDistinct`) |
| 2. mcp, sweep | `8934e1d`, `c93387b` |
| Planning | `f9cd0b9` (brainstorm, proposal, design, spec, tasks, plan) |

---

## Tasks

- **Completed**: `6 of 6` checkboxes in tasks.md are `- [x]`.

---

## What was built

1. `neo4j/store_integration_test.go`: `uniqueID` adds an atomic counter and records each id; `removeWritten` (called by `testStore`) deletes, when the test ends, memories whose id or namespace was made during it, then entities of those names that no memory mentions. `TestUniqueIDDistinct`.
2. `neo4j/mutate_integration_test.go`: entity names ("PortIQ", "Neo4j", "X") come from `uniqueID`, so a shared entity is never deleted.
3. `neo4j/stats_integration_test.go`: the fixture deleted entities by `e.name`; the property is `e.id`. One word.
4. `mcp/m1_integration_test.go`: `uniqueNS` adds a counter and records; `removeWritten` (called by `liveHandlers`) deletes the made namespaces and the entities left without a mention.
5. `sweep/sweep_integration_test.go`: a cleanup deletes the three fixture ids with `Store.Delete`.
6. `cmd/engramd/stdio_integration_test.go`: no change; it already deletes its one row.

No production code changed.

---

## Deviations from the plan

- None in scope. The 76 `:Memory` rows older runs left (and 1 `:Entity`, 46 relationships) are still in the store, as the brief said.

---

## Evidence

Counts of `:Memory`, `:Entity`, `:OpsState`, relationships:

- Before the red run: 229, 32, 0, 138.
- After one run of the unfixed suite: 305, 33, 0, 184. `+76`, `+1`, `0`, `+46`. `TestStoreSearch` also failed in that run ("Search returned no results").
- After the fixed suite, run 1 and run 2: 305, 33, 0, 184 both times. Flat. No `SKIP` naming `unavailable`.

Gates, on `ccab9b0`: `gofmt -l .` empty; `go build ./...`; `go vet ./...` and `go vet -tags integration ./neo4j ./mcp ./sweep ./cmd/engramd` ok; `golangci-lint run ./...` and with `--build-tags integration` 0 issues.

---

## Next step

Read verify.md.
