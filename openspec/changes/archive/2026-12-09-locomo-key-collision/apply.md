# Apply Receipt

**Change**: `locomo-key-collision`
**Iteration**: `1`
**Applied at**: `2026-12-09`
**Executor**: a single implementer subagent (Claude Sonnet 5.5), inline TDD.

## Workspace

- **Worktree**: `.claude/worktrees/agent-a12ff4a450f6aecf7`
- **Branch**: `fix/locomo-key-collision`, cut with `--no-track` from `origin/main`.

## Commits

- `98352fd` fix(eval/locomo): refuse two session keys that parse to the same number

## Tasks

3 of 3. Red: `TestLoadSessionsAndDates/duplicate_session_number` and `/duplicate_date_number` failed with "Load accepted the conversation" against the old code. The "two bad keys" row passed by chance on that run (map order) and passes always after the fix (20 runs, `-count=20`). Green after the fix.
