Order: adapters (`neo4j`, `mock`, `sweep`) with the port change at the consumer, then docs. Every Go task runs under `go test -race`. RED means an assertion fails against the old code, not a compile error. Integration tasks run from Git Bash with the stack up and the schema applied; a `SKIP` naming `unavailable` proves nothing.

## 1. Port and sweep (`sweep/`)

- [x] 1.1 RED then GREEN: `Pruner.PruneCandidates(ctx, before, after, limit)`; `pass(ctx, now, after)` returns `(pruned, read, last, err)`; `tick` walks pages and ends on a short page or at 24 passes (design D2, D3, D4); `SweepOnce` reads one page (D5). Proof: `TestTickPagesPastSurvivors` (batch 10; 10 survivors ahead of 100 decayed; 9 ahead; survivors on every page; exact multiple; empty; only survivors) and `TestTickCursorResumesAfterBound` and `TestTickReachesRowsBehindMoreThanTheBoundOfSurvivors`, with `pagingPruner`; `TestTickDrain` row "survivor pages walk to the bound". RED measured on `main`'s `tick` with the same fake: 1 read, 0 pruned, 110 left; 24 reads, 24 pruned, 85 left; the spread, exact-multiple and survivors-only cases also fail. **Proof recorded:** DONE. GREEN: 12 reads, 100 pruned, 10 left; 11 reads, 100 pruned, 9 left; 21, 100, 100; 3, 10, 10; 1, 0, 0; 4, 0, 30. Second attempt of the 300-row backlog: 7 reads, 60 pruned, 0 left. Survivors beyond the bound: first attempt 0 pruned in 24 reads, second 100 pruned, 300 left (red without the resume: 0 pruned, 400 left). Commits d48751c and the resume fix.

## 2. Adapters (`neo4j/`, `mock/`)

- [x] 2.1 `(*neo4j.Store).PruneCandidates` takes `after`, orders by `id` and pages with `LIMIT $limit` (D1), all parameters bound. Proof: `TestStorePruneCandidatesPages` (integration; 5 rows written through `uniqueID`, a walk at limit 2: ids strictly increase, no page over 2, every row of the test reached), `TestStorePruneCandidates` unchanged. **Proof recorded:** DONE. Both pass against the real stack; `:Memory` 305 before and 305 after the whole integration run. Commit d48751c.
- [x] 2.2 `mock.MemStore.PruneCandidates` filters `id > after`, sorts by id, truncates (D6); `mock.FakeStore` records `PruneAfter`. Proof: `TestMemStorePruneCursor` (inserts out of order; cursor at a present, an absent and the last id), `TestMemStorePruneBoundary`, `TestMemStorePrunePinned`, `memstore_conformance_test.go`. **Proof recorded:** DONE.

## 3. Eval and gates

- [x] 3.1 The eval does not move (D5). Proof: `go run ./cmd/eval --ci` prints "eval gate passed" on this branch and on `main` (1779704) in a scratch worktree, and the two outputs are identical once the p50 and p95 columns are removed. **Proof recorded:** DONE (`diff` empty).
- [x] 3.2 Gates: `gofmt -l .` empty; `go build ./...`; `go vet ./...` and with `-tags integration`; `go test -race -count=1 ./sweep ./neo4j ./mock ./mcp ./cmd/engramd`; the integration run; `golangci-lint run ./...`. **Proof recorded:** DONE, all clean (verify.md).

## 4. Docs

- [x] 4.1 `openspec/specs/sweep-schedule` and `memory-store-fake` take the delta at archive. README, CLAUDE.md and docs/ do not describe the unordered read (`grep -rn "PruneCandidates" README.md CLAUDE.md docs/demo.md docs/engram-prd-v1.md` prints nothing); `docs/engram-m4-*` are dated plans and stay. **Proof recorded:** DONE.
