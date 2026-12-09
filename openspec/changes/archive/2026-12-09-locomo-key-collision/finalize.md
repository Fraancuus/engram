# Finalize Receipt

**Change**: `locomo-key-collision`
**Finalized at**: `2026-12-09`
**Outcome**: `ready-to-push`

## Branch state

- **Branch**: `fix/locomo-key-collision`
- **Base branch**: `main`
- **Final state**: committed locally, not pushed. The orchestrator pushes and opens the PR.
- **Merge**: not merged. Franco merges.
- **Closes**: #46.

## Workspace

- **Worktree**: `.claude/worktrees/agent-a12ff4a450f6aecf7`
- **Cleanup**: left to the orchestrator.

## PR comment

Fixes #46. `sessionKeys` now walks keys in sorted order and refuses two `session_<n>` (or `session_<n>_date_time`) keys with the same number, naming the conversation and both keys. A bad key among several gives one error every run. The pinned `locomo10.json` loads to the same `Stats` as `pinned.want`; no benchmark run, no change to scoring or `results/`.
