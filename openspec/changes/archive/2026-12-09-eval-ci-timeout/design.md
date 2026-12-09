## Context

`.github/workflows/ci.yml` runs `go test -race -coverprofile=cover.out ./...` with Go's default 10-minute per-package timeout. `./eval` runs 270 to 490 s on CI and timed out once at 600 s (PR #42, run 46693740624; the rerun took 270 s). Measured locally this month: 328 s, 360 s and 392 s. No domain port is consumed and no package is added: this is a CI flag.

## Goals / Non-Goals

**Goals:**
- A slow runner does not fail a PR that did not slow the package.

**Non-Goals:**
- Any change to the eval's dataset, scoring, arms, tests' assertions or `eval/baseline.json`. The A/B/C table and the `--ci` gate are unaffected, and `git diff origin/main -- eval/ cmd/eval/` is empty.
- Cutting the package's wall time (follow-up below).

## Decisions

**D1. `-timeout 20m` on the CI test step, with a one-line YAML comment.** About twice the slowest observed run (600 s, a timeout). The flag applies to every package, so a hung test in another package fails after 20 minutes, not 10. Alternatives: a separate CI job for `./eval` (a second job and coverage file for one flag); cutting the package's time (D3).

**D2. No other place changes.** `grep "go test"` finds the CI step, `CLAUDE.md`, `CONTRIBUTING.md` (local commands) and `openspec/config.yaml` (verify rules). `lefthook.yml` has no test hook. `CLAUDE.md` "Slow package" gets one sentence.

**D3. Where the time goes (measured, read-only).** `go test -race -count=1 -v ./eval/` on this machine, 2026-12-09, no code changed: the package took 102.5 s, much faster than CI's 270 to 490 s (this machine has more cores; the tests run in parallel). The five slowest tests:

| Test | Time |
|---|---|
| `TestGenerateDeterministic` | 99.68 s |
| `TestNoLabelOnSupersededMemory` | 52.60 s |
| `TestMixKeepsCorpus` | 52.51 s |
| `TestQueryMixStress` | 51.92 s |
| `TestHubFanoutUnderCap` | 51.41 s |

Many tests sit near 50 s because they wait on the shared floor-size dataset (`floorDS`), which is generated once. `TestGenerateDeterministic` takes about twice that: it waits for the shared one and then generates a second floor dataset (`Generate(p)` with seed 42) to compare hashes. On a CI runner with fewer cores the parallel tests queue, so wall time is the sum over cores, not the maximum.

**Follow-up, not implemented.** The second floor-size `Generate` in `TestGenerateDeterministic` is the one place a floor dataset is built beside the shared one. It cannot be dropped without weakening what the test proves (same seed, same hash at floor size); using `tinyParams()` for it would change that assertion. So no cut is both cheap and assertion-preserving, and it is left to a separate issue if the timeout proves not enough.

## Risks / Trade-offs

- [A hung test is noticed after 20 minutes, not 10] → CI minutes only; the job still fails.
- [The package keeps growing and reaches 20 minutes] → `CLAUDE.md` still asks to check wall time before adding tests; the follow-up above is the next step.
