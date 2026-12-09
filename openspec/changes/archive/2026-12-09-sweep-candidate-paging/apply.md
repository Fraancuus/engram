# Apply Receipt

**Change**: `sweep-candidate-paging`
**Iteration**: `1`
**Applied at**: `2026-12-09`
**Executor**: one implementer (Claude Opus 5.5), inline. No subagent was dispatched; the `.claude/agents/` reviews are left to the orchestrator (verify.md, Not verified).

---

## Workspace

- **Worktree**: `.claude/worktrees/agent-adcfa23b9836400b4`
- **Branch**: `fix/sweep-candidate-paging`, cut with `--no-track` from `origin/main` (1779704). Not pushed.

---

## Commits

| Group | Commits |
|---|---|
| 1 and 2. Port, sweep, `neo4j`, `mock` | `d48751c` `fix(sweep): page candidates by id so survivors cannot block the drain` |
| 2.2. Mock cursor test | `60212a6` `test(mock): MemStore.PruneCandidates honours the id cursor` |
| Planning, archive, docs | `docs(openspec): ...` (this change's artifacts and the synced specs) |

## Order of work

1. Wrote `TestTickPagesPastSurvivors` and ran it against `main`'s `tick` in a scratch worktree with the old signature: red, 1 read / 0 pruned / 110 left and 24 / 24 / 85 for the issue's two cases (also red: spread, exact multiple, survivors only).
2. Changed `Pruner`, `pass`, `tick`; the neo4j query; the mocks. Green.
3. Integration test for the real store; `:Memory` 305 before and after the full integration run.
4. Eval on both trees; outputs equal apart from p50/p95.

## Deviations

- `TestTickDrain`'s row "a pass that prunes nothing ends it" was replaced by "survivor pages walk to the bound": `mock.FakeStore` ignores the cursor, so a pass of survivors now reads on to the 24-pass bound. The spec scenario that said so is gone.
- The scratch worktree for `main` was created under the session scratchpad; it is removed at the end.

## Review fixes (PR #53)

- The cursor now persists on `Sweeper` across granted runs: a run that stops at the bound resumes there, one that reaches a short page resets it (design D4). Red for `TestTickReachesRowsBehindMoreThanTheBoundOfSurvivors` without the resume: second attempt pruned 0, 400 left; green: 100 pruned, 300 left.
- `MemStore.PruneCandidates` clamps a negative limit (`TestMemStorePruneCursor` rows "a zero limit", "a negative limit").
- `TestTickDrain` asserts the cursor of the last read (`countingPruner.lastAfter`).
- `TestStorePruneCandidatesPages` is scoped to rows dated 2000-01-01, deletes each by exact id (`cleanupRow`), and no longer walks the shared database. `:Memory` 305 before and after two runs of `./neo4j/...`.
