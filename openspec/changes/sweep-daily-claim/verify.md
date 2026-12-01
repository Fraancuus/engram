# Verification: sweep-daily-claim

**Change**: `sweep-daily-claim`
**Verified at**: `2026-12-02 00:05`
**Iteration**: `1` (from apply.md)
**Verifier**: a subagent (Claude Opus 5.5). It read the artifacts and the diff `git diff origin/main...HEAD`, ran the fast checks below and mapped the specs to the code. The slow gates, the integration run and the two-process run are quoted from the orchestrator, the implementers and the skeptic on HEAD `b3ddfa4`, and were not re-run.

### Summary

| Dimension | Status |
|---|---|
| Completeness | 16 of 16 tasks (6.2 with a deviation; 6.4 from the task 5.4 run). 2 capabilities: `ops-state` (3 ADDED requirements), `sweep-schedule` (2 MODIFIED, 3 ADDED). |
| Correctness | 8 of 8 requirements mapped to code. Of 27 scenarios: 23 are asserted by named tests, 2 by a manual run (schema applied twice, task 1.1; a session whose claim was denied, task 5.4), 1 by the shape check of `TestStdioAllTools` plus task 5.4 (a session longer than the first delay), and "Cancellation ends an attempt quietly" is asserted for a cancel between calls and for a delete or claim in flight (W1, fixed). |
| Coherence | D1 to D10 followed. The survivor caveat named "a follow-up issue" without its number (W2, fixed). Two Go comments said more than the code does (W3, fixed). design.md Risks now matches the code after the W1 fix. |

**Decision at verify time: pass with warnings, not archived.** No critical issue. W1 needed a `.go` change beyond comments, which this verify may not make. W2 and W3 were fixed in the verify commit; W1 was fixed afterwards in the commit `fix(sweep): a store call cancelled mid-flight logs nothing`.

### 1. Structural validation

- [x] All items `"valid": true`

`openspec validate sweep-daily-claim --strict`: valid, before and after the text fixes. `openspec validate --all --json`: 0 invalid.

### 2. Task completion

- [x] All `- [ ]` have been changed to `- [x]`

16 of 16. 6.1 to 6.4 were ticked in this commit with their results. 6.2 records that the `:Memory` rows were not counted and cleaned by exact id (229 now, 153 in task 5.4; #44). 6.4 cites the task 5.4 run: the second of two `engramd` started together was denied seconds after the first claimed `"sweep"`, and its `memory_stats` after 80 s showed `sweep.last_run_at` null.

### 3. Delta spec sync state

| Capability | Sync status | Notes |
|---|---|---|
| `ops-state` | ✗ pending sync | New capability; `/opsx:archive` creates `openspec/specs/ops-state/`. |
| `sweep-schedule` | ✗ pending sync | Existing spec. The delta modifies 2 requirements and adds 3. |

### 4. Design / specs coherence

| Sample item | design | spec / code | Gap |
|---|---|---|---|
| One `:OpsState` node per job, constraint | D1 | `schema/001_init.cypher:23-26`; `neo4j/store.go:559` is the only `OpsState` in Go besides the key constant | None. No `:Memory` statement or `memory_stats` reads it (grep). |
| Claim statement, write lock first | D2 | `neo4j/store.go:558-565` | None. |
| Caller's `now`, UTC | D3 | `neo4j/store.go:567-569` | None. |
| `sweep.Claim` func type, domain unchanged | D4 | `sweep/sweep.go:28`; no diff in `engram.go` or `mock/` | None. |
| Denied silent, error logged once | D5 | `sweep/sweep.go:151-160` | None. A claim cancelled in flight is silent (W1, fixed). |
| Drain, at most 24 passes | D7 | `sweep/sweep.go:161-181`, `:32` | None. Survivor caveat now names #48 (W2). |
| Hourly tries, 24-hour window | D8 | `cmd/engramd/main.go:37-40`, `:85-87`, `:91` | None. |
| Sweep block per process | D9 | `mcp/stats.go` unchanged | None. |
| Re-apply by hand, no startup check | D10 | README, CLAUDE.md, `docs/demo.md`, PRD | None. |
| Shutdown in a drain | Risks | `sweep/sweep.go:95-97`, `:163-171` | None. A delete in flight is silent (W1, fixed). |

### 5. Implementation signal

- [x] No unstaged files in the worktree after the verify commit.
- [ ] All related commits have been pushed. The verify commit is not pushed (the verifier never pushes).

**Commit range**: `7bb8252..b3ddfa4`, 14 commits. apply.md lists them by task group.

### Checks run in this report

- `git branch --show-current`: `feat/sweep-daily-claim`.
- `go test -race -count=1 ./sweep ./neo4j ./cmd/engramd`: ok, 1.509 s, 1.514 s, 1.990 s; `./sweep` again after the comment fixes: ok.
- `go vet -tags integration ./neo4j ./sweep ./cmd/engramd`: ok.
- `golangci-lint run --build-tags integration ./neo4j/... ./cmd/engramd/...`: 0 issues.
- `openspec validate sweep-daily-claim --strict`: valid.
- `git diff --stat origin/main -- eval/ cmd/eval/ cmd/eval-locomo/`: nothing.
- On the local stack: 0 `:OpsState` nodes, 0 with a `claim-test-` key; 229 `:Memory` rows.
- Each test row read against its name: `TestTickDrain` (R 0.0199 just below the 0.02 floor, R 0.02 exactly at it, a single candidate for the short read, `failFrom` 2 for the later failure), `TestTickDrainCancelled` (batch 5, cancel after delete 8 and after delete 5), `TestStoreClaimRunWindow` (T, T+1h, T+24h-1ns, T+24h; T+72h then T+24h; `claimT0.In(time.Local)`; a cancelled context), `TestStoreClaimRunExclusive` (20 callers, `i%2` over two stores, 50 rounds, seed at T-25h). Each holds what its name says.
- `graphify update .`: ok.

### Gates, quoted from the orchestrator (HEAD `b3ddfa4`, 2026-12-01)

- `go build ./...`: ok.
- `go test -race -coverprofile=cover.out ./...`: 11 packages ok (`./eval` 391.8 s, `sweep` 100.0%, `cmd/engramd` 17.1%).
- `golangci-lint run ./...`: 0 issues.
- `go run ./cmd/eval --ci`: "eval gate passed".
- Integration after `c4fdd47`: `neo4j` (51 s), `sweep`, `cmd/engramd`, `mcp` ok, no `SKIP` naming `unavailable`.
- Skeptic: `--ci` output equal to `main`'s apart from p50/p95 and the exit-line format; exclusive claim 0 bad rounds over 30 + 30 rounds with 24 drivers; boundary denied at `t0+window-1ns`, granted at `t0+window`; 500 `DeleteIfStale` calls 3.46 s.
- Task 5.4: two real `engramd` processes on one store, `ENGRAM_DECAY=none`: exactly one swept; `:OpsState` 0, 1, 0; `:Memory` 153 before and after.
- Reviews: architect (Fable) sound; reviewer (Opus) nothing blocking, cancellation fixed in `c4fdd47`; security-auditor nothing blocking, README stuck-claim sentence added in `b3ddfa4`; skeptic no claim refuted, survivor caveat filed as #48.

### Requirement to implementation and proof

| Requirement | Code | Proof |
|---|---|---|
| `ops-state`: one node per job | `schema/001_init.cypher:23-26`; `neo4j/store.go:559-565` | "A claimed node holds its key and time": `TestStoreClaimRunWindow` (`neo4j/claim_integration_test.go:89-91`). "Schema applied twice": task 1.1, by hand (exit 0 twice, `ops_state_key` listed once) |
| `ops-state`: granted at most once per window | `neo4j/store.go:553-582` | `TestStoreClaimRunWindow` (`:63`): "Window boundary" (`:76-88`), "A run recorded by a clock ahead" (`:93`), "A now in the local zone" (`:104`), "Cancelled context" (`:113`) |
| `ops-state`: exclusive under concurrency | `neo4j/store.go:559-562` (lock), schema constraint | `TestStoreClaimRunExclusive` (`:122`), subtests `node missing` and `old run recorded`; red 50 of 50 without the lock lines |
| `sweep-schedule`: first pass after the first delay | `sweep/sweep.go:119-138`; `cmd/engramd/main.go:37-40`, `:91` | `TestRunFirstPassAfterFirstDelay` (`sweep/sweep_test.go:298`), `TestRunZeroFirstDelaySweepsAtStart` (`:327`), `TestRunCancelledDuringFirstDelay` (`:339`, claim never asked), `TestRunCancelledBetweenPasses` (`:355`), `TestRunAsksClaimEveryAttempt` (`:599`), `TestStdioAllTools` (`cmd/engramd/stdio_integration_test.go:168`). "A session longer than the first delay": the test only checks the shape (`:198-217`); task 5.4 saw an RFC 3339 `last_run_at` on the granted process. "A session whose claim was denied": task 5.4 (null on the denied process) |
| `sweep-schedule`: pass time from the injected clock | `sweep/sweep.go:150`, `:152`, `:166` | `TestRunPassTimeFromInjectedClock` (`:369`), `TestRunFirstPassFloorBoundary` (`:382`), `TestTickClaimGranted` (`:529`, claim asked with T, cutoff T-30d, `LastRunAt` T) |
| `sweep-schedule`: a pass needs the claim | `sweep/sweep.go:151-160`, recover `:145-149` | `TestTickClaimDenied` (`:547`, Debug logger, buffer empty), `TestTickClaimError` (`:568`, one Error naming the cause), `TestTickClaimPanicRecovered` (`:585`) |
| `sweep-schedule`: a granted attempt drains | `sweep/sweep.go:161-185` | `TestTickDrain` (`:635`): the four rows of the spec |
| `sweep-schedule`: cancellation ends an attempt quietly | `sweep/sweep.go:95-97`, `:163-171` | `TestTickDrainCancelled` (`:703`): `mid pass 2` (8 deletes, 2 reads, `LastPruned` 8, no Error) and `between passes`. `TestTickDeleteCancelledInFlight` and `TestTickClaimCancelledInFlight`: the call cancels `ctx` and returns the wrapped error, no Error record |

### Issues by priority

**CRITICAL**: none.

**WARNING**

- **W1. A statement in flight when ctx is cancelled still logs one Error record. Resolved in the commit `fix(sweep): a store call cancelled mid-flight logs nothing`.** The requirement "Cancellation ends an attempt quietly" says the attempt MUST NOT log an error-level record for the cancellation. Two paths do. (a) `sweep/sweep.go:102-105`: if the cancel lands while `DeleteIfStale` runs, the store returns the context error and `pass` logs `sweep: delete failed` at Error before the next loop check stops it. (b) `sweep/sweep.go:152-155`: if the cancel lands while the claim runs, `ClaimRun` returns a wrapped context error and `tick` logs `sweep claim failed`. Both are at most one line at shutdown, and no data is affected. `cancelPruner` cancels after a delete returns, so `TestTickDrainCancelled` cannot reach (a). design.md Risks ("a cancelled attempt logs no error") says more than the code does. Recommendation: in `pass`, return when `ctx.Err() != nil` after a failed delete instead of logging; in `tick`, return silently when the claim fails with `ctx.Err() != nil`; add a `TestTickDrainCancelled` row whose pruner cancels and returns `ctx.Err()` from the same delete, and a claim row that does the same. **Resolved:** `pass` and `tick` skip the log when `ctx.Err() != nil`; a real store error with a live `ctx` is still logged once (`TestSweepOnceOtherDeleteErrorStillLogged`, `TestTickClaimError`). Both new tests failed before the fix with one Error record each.
- **W2. The survivor caveat did not name its issue.** `specs/sweep-schedule/spec.md:84` and `design.md:357` said "a follow-up issue". Resolved in this commit: both name #48.
- **W3. Two sweep comments said more than the code does.** `sweep/sweep.go:188-189` said an attempt whose first pass returns an error never records; since `c4fdd47` one cancelled during its first pass does. `:196` said "completed passes"; stats are per attempt. Resolved in this commit (comment-only).

**SUGGESTION**

- **S1.** README and the PRD say one run per 24 hours but not that a run is up to 24 passes of 500. One clause would let an operator size the daily run (about 83 s or more, from the skeptic's 3.46 s per 500 deletes).
- **S2.** "A session longer than the first delay" has no automated assertion of a non-null `last_run_at`; `TestStdioAllTools` accepts null too. It needs more than a minute, so the manual run stands.
- **S3.** Integration tests leave `:Memory` rows (76 here). Tracked as #44.

### Not verified

- The slow gates, the integration run, the eval comparison with `main` and the two-process run: quoted, not re-run.
- The race and red counts: quoted from the implementers in tasks.md.
- The `:Memory` counts before and after the integration run, which task 6.2 asks for.
- CI and DeepSource on PR #49.

### Overall decision

- [x] ✅ PASS — ready to proceed via /opsx:continue to the finalize artifact, then /opsx:archive
- [ ] ⚠️ PASS WITH WARNINGS — can proceed but note: `none`
- [ ] ❌ FAIL — return to the failed artifact, fix, then re-run verify

No critical issues. 3 warnings resolved. Ready for archive.

**Next step**: write finalize.md and retrospective.md and run `/opsx:archive` on this branch.
