# Apply Receipt

**Change**: `remember-error-hardening`
**Iteration**: `1`
**Applied at**: `2026-12-01 21:07` to `2026-12-01 21:28` (planning from 20:46)
**Executor**: `subagent-driven-development`. Every commit on the branch carries the trailer `Claude Fable 5.2`, so the trailers do not tell the implementers apart. The reviews were `reviewer` (Opus), `security-auditor` and a skeptic pass.

---

## Workspace

- **Worktree**: none. The main checkout.
- **Branch**: `feat/remember-error-hardening`, merge base with `origin/main` `11b57ca`. Pushed; upstream `origin/feat/remember-error-hardening`, equal to HEAD `040ffa6` when this was written.

---

## Commits

- **Range**: `de4d996..040ffa6`
- **Count**: `8` (`git log --oneline origin/main..HEAD`)

| Group | Commits |
|---|---|
| Planning | `de4d996` (brainstorm, proposal, design, specs, tasks, plan), `6528a9f` (visual plan), `d68b562` (Franco's rulings) |
| 1. Store (`neo4j/`) | `3d27258` (`entityNotFound`, the rerun in `Link`, `TestEntityNotFound`, `TestStoreLinkSkipsATargetDeletedMidStatement`) |
| 2. Handlers (`mcp/`) | `a287fe7` (`%.32q` for `type` and `mode`, the `forget` not-found wrap, three tests) |
| 3. Docs | `f784bf9` (`CONTRIBUTING.md`, one sentence) |
| 4. Review fixes | `fb0f48e` (bound changed from three to targets plus two; `TestStoreLinkHealsASweepPass`, `TestStoreLinkSourceDeletedMidStatement`; design, plan, proposal and spec updated), `040ffa6` (echo rows `invalid bytes` and `bidi override`; the no-store-call check covers `Superseded`) |

---

## Tasks

- **Completed**: `13 of 13` checkboxes in tasks.md are `- [x]`. 5.1 to 5.3 were ticked in the verify commit, 5.2 with a deviation (below).

---

## What was built

1. `neo4j/store.go`: `entityNotFound` (`:855-861`) finds a `*neo4jdriver.Neo4jError` with code `Neo.ClientError.Statement.EntityNotFound` through `errors.As`. `Link` (`:248-306`) runs its unchanged statement up to `len(links) + 2` times and reruns only on that error (`:282-288`). If it still ends on that error it returns `link %q: gave up after %d attempts: %w` (`:289-291`). Every other result is handled as before.
2. `neo4j/store_test.go`: `TestEntityNotFound`, a unit table that CI runs: the code wrapped twice is true; another client error, a transient error, a plain error with the code as its text, and nil are false.
3. `neo4j/graph_integration_test.go`: three race tests. `TestStoreLinkSkipsATargetDeletedMidStatement` runs 100 rounds against `Delete` and 100 against `DeleteIfStale`, one target deleted per round. `TestStoreLinkHealsASweepPass` runs 60 rounds with five stale targets deleted back to back by `DeleteIfStale`, as the sweep does. `TestStoreLinkSourceDeletedMidStatement` runs 60 rounds with the source deleted.
4. `mcp/remember.go:156` and `mcp/forget.go:60` quote an invalid `type` or `mode` with `%.32q`. `mcp/forget.go:65` answers `forget %q: %w` with `engram.ErrNotFound` itself.
5. `mcp/remember_test.go`: `TestDoRememberInvalidTypeEchoCapped`. `mcp/forget_test.go`: `TestDoForgetInvalidModeEchoCapped`, `TestDoForgetNotFoundHidesStoreText`.
6. `CONTRIBUTING.md:83-84`: names `TestStoreLinkSkipsATargetDeletedMidStatement` as the guard of the rerun, to rerun when the Neo4j image changes.
7. The handler, the domain package, `mock/`, `cmd/`, `eval/` and the schema do not change (design D8).

---

## Deviations from the plan

- **The bound is targets plus two, not three** (`fb0f48e`). Franco answered "three attempts, no backoff" on 2026-12-01. The skeptic review refuted the premise: a probe raced `Link` against `DeleteIfStale` called back to back over five targets, as the sweep does, and three attempts failed 39 of 60 rounds. The committed `TestStoreLinkHealsASweepPass` failed 29 of 60 against three attempts and 0 of 60 after, on three runs. Each `EntityNotFound` removes one matched node, so `len(links) + 2` attempts always end. The departure is recorded in design.md Open Question 2 and in the PR body. The first race test deletes one target per round, so it could not catch the wrong bound.
- **Two tests beyond the plan** (`fb0f48e`): `TestStoreLinkHealsASweepPass` (the bound) and `TestStoreLinkSourceDeletedMidStatement` (every result nil or `engram.ErrNotFound`). plan.md Review Focus 2 had said that no test races the source.
- **No `t.Parallel()` on the race subtests.** `uniqueID` (`neo4j/store_integration_test.go:43-45`) is `time.Now().UnixNano()`, which collides between parallel subtests on Windows. The subtests run one after the other.
- **Rows left in the local store were cleaned by pattern** (task 5.2). The first integration run failed in `TestStoreSearch` on 641 rows that earlier test runs had left. They were deleted by their 19-digit suffix, not by exact id as task 5.2 says. Filed as #44.
- **Echo rows added in review** (`040ffa6`): `invalid bytes` and `bidi override`. The `invalid bytes` row holds U+00FF (`ÿ`), which is valid UTF-8, not `\xff`; see verify.md W2.
- plan.md was not rewritten for these. It stays the record of what was planned, with notes on the bound (line 512) and on Review Focus 2.

---

## Evidence gathered during apply

From the implementers, recorded in tasks.md:

- `TestEntityNotFound`: red on `entity_not_found,_wrapped_twice` against the stub, green after.
- `TestStoreLinkSkipsATargetDeletedMidStatement`: red against the old `Link`, 76 of 100 rounds (`Delete`) and 44 of 100 (`DeleteIfStale`); green 0 of 100 in both on three runs.
- `TestStoreLinkHealsASweepPass`: red 29 of 60 at three attempts; 0 of 60 after on three runs.
- `TestStoreLinkSourceDeletedMidStatement`: every result nil or `engram.ErrNotFound`. The split between the two was not reported.
- The handler tests: red on `long_ascii` and `multi-byte` of both echo tests and on both subtests of `TestDoForgetNotFoundHidesStoreText`; green after.

Gate results on HEAD `040ffa6`, 2026-12-01, by the orchestrator:

- `go build ./...`: ok.
- `go test -race -coverprofile=cover.out ./...`: 11 packages ok. `./eval` 327.9 s. Coverage `mcp` 94.6%, `neo4j` 2.5% (unit only).
- `golangci-lint run ./...`: 0 issues.
- Integration, stack up, schema applied, `go test -race -count=1 -tags integration -p 2` over every package except `./eval`: the first run failed in `neo4j` at `TestStoreSearch` ("Search returned no results") on 641 leftover rows; `Search` is not touched by this branch. After the cleanup, all 10 packages ok, `neo4j` 66.3 s, no `SKIP` naming `unavailable`.
- `git diff --stat origin/main -- eval/ cmd/eval/ cmd/eval-locomo/`: nothing.
- Reviews: `reviewer` (Opus) nothing blocking, gaps closed in `fb0f48e` and `040ffa6`; `security-auditor` nothing blocking, one pre-existing LOW filed as #43; the skeptic refuted the three-attempt bound, fixed in `fb0f48e`.

---

## Next step

Read verify.md. It found two warnings that need a `.go` edit (W1, W2), so finalize and archive wait for the orchestrator's ruling.
