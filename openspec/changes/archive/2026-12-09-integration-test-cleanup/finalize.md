# Finalize

**Change**: `integration-test-cleanup`
**Branch**: `fix/integration-test-cleanup`

## State

- The PR is not open. The branch is not pushed.
- The orchestrator pushes with `git push -u origin fix/integration-test-cleanup` and opens the PR, which carries the code, the archive and the synced spec `integration-test-hygiene`.

## For the PR body

- Closes the first half of #44: tests delete what they write. Part 2 (candidate over-fetch in `Search`) is not addressed; measure it first.
- The 76 rows older runs left are not deleted here.
- Test files only; no eval or decay effect; `go run ./cmd/eval --ci` not needed.
