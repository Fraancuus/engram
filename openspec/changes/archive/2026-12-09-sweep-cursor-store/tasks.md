Order: sweep (consumer) with fakes, then the `neo4j` adapter, then `cmd/engramd`, then docs. Every Go task runs under `go test -race`. Integration tasks run from Git Bash with the stack up and the schema applied; a `SKIP` naming `unavailable` proves nothing.

## 1. Port and sweep (`sweep/`)

- [x] 1.1 `Claim` returns the cursor; `SaveCursor`; `Run(ctx, firstDelay, claim, save)`; `tick` starts at the claimed cursor and saves at the end; `Sweeper.cursor` removed (D4, D5, D6, D7). Proof: `TestTickCursorResumesAfterBound`, `TestTickFreshSweeperResumesFromStoredCursor`, `TestTickNilClaimStartsFromFront`, `TestTickSaveFailureIsLoggedOnceAndRunRecords`, `TestTickCancelledSaveIsQuiet`, `TestTickDeniedOrFailedLeavesCursor`, with `claimRec` as the shared fake store. **Proof recorded:** DONE. Red: the new signature does not compile against the old code; with the claimed cursor ignored, `TestTickFreshSweeperResumesFromStoredCursor` fails (0 pruned). Green: 100 pruned, 300 survivors left.

## 2. Adapter (`neo4j/`)

- [x] 2.1 `ClaimRun` returns the cursor; `SetRunCursor` writes under the claim's time (D2, D3). Proof: `TestStoreRunCursorRoundTrip`, `TestStoreSetRunCursorIgnoresSupersededHolder`, `TestStoreSetRunCursorRace` (integration, throwaway job keys deleted by exact key), `TestStoreClaimRunWindow`, `TestStoreClaimRunExclusive` (unchanged assertions). **Proof recorded:** DONE. Red: guard replaced by `WHERE true` fails the superseded-holder test; green with it.
- [x] 2.2 End to end: `TestTwoSweepersShareStoredCursorLive`. **Proof recorded:** DONE. Red with the claimed cursor ignored: 4 decayed rows left, 0 pruned; green: 0 left.

## 3. Wiring and eval

- [x] 3.1 `cmd/engramd` passes both closures over `sweepJob` (D4). Proof: `go build ./...`; `cmd/engramd` integration test. **Proof recorded:** DONE.
- [x] 3.2 The eval does not move (D7). Proof: `go run ./cmd/eval --ci` prints "eval gate passed" here and on `main` (f02b732) in a scratch worktree, equal apart from p50/p95. **Proof recorded:** DONE.
- [x] 3.3 Gates: `gofmt -l .` empty; `go build ./...`; both `go vet` forms; race tests; integration run; `golangci-lint run ./...`. **Proof recorded:** DONE (verify.md).

## 4. Docs

- [x] 4.1 `openspec/specs/ops-state` and `sweep-schedule` take the delta at archive. README, CLAUDE.md and docs describe the in-process cursor nowhere that needs a change (checked in verify.md); no schema change, so no migration note. **Proof recorded:** DONE.
