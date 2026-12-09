# Apply Receipt

**Change**: `sweep-cursor-store`
**Iteration**: `1`
**Applied at**: `2026-12-09`
**Executor**: one implementer (Claude Opus 5.5), inline. No subagent was dispatched; the `.claude/agents/` reviews are left to the orchestrator (verify.md, Not verified).

---

## Workspace

- **Worktree**: `.claude/worktrees/agent-a3642e5ff018d975f`
- **Branch**: `fix/sweep-cursor-store`, cut with `--no-track` from `origin/main` (f02b732). Not pushed.

---

## Commits

| Group | Commits |
|---|---|
| 1 to 3. `sweep`, `neo4j`, `cmd/engramd`, tests | `6632dbe` `feat(sweep): store the sweep cursor on the OpsState node` |
| Planning, archive, docs | `docs(openspec): ...` (this change's artifacts, the synced specs, README and CONTRIBUTING lines) |

## Order of work

1. Rewrote the sweep tests against the new `Claim`/`SaveCursor` shape (shared fake `claimRec`); with the claimed cursor ignored `TestTickFreshSweeperResumesFromStoredCursor` fails (0 pruned).
2. Changed `sweep.go`, then `neo4j/store.go` and `cmd/engramd/main.go`.
3. Integration tests on the real store; two mutations for red: the claimed cursor ignored (end-to-end test leaves 4 decayed rows) and the `last_run_at` guard replaced by `WHERE true` (superseded-holder test fails).
4. Eval on both trees (the `main` one in a scratch worktree, removed): outputs equal apart from p50/p95.

## Deviations

- The brief said to prefer returning the cursor from the claim and writing it back; that is what was done, with `save` as a second func passed to `Run` rather than a change of `Claim` alone.
- `TestStoreSetRunCursorRace` did not fail with the guard removed, so it is kept as a smoke test and the deterministic test is the proof (design D3).
- Store counts: `:Memory` moved (575, 305, 583) during the session while another agent used the same Neo4j; `:OpsState` was 0 before and 0 after, with one transient node of another session seen once. This change's tests delete their rows by exact id and key.
