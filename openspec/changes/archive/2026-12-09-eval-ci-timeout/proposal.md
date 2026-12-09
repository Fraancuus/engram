## Why

`go test` kills a package at 10 minutes. `./eval` runs 270 to 490 s under `-race` on CI and timed out once at 600 s on PR #42, which added no test to it; it also timed out twice during M6. A runner-speed flake fails an unrelated PR and costs a rerun. Issue #45 asks for a longer timeout or a faster package.

## What Changes

**CI test step**
- From: `go test -race -coverprofile=cover.out ./...` with the 10-minute default.
- To: `go test -race -timeout 20m -coverprofile=cover.out ./...`, with a one-line comment giving the reason.
- Reason: remove the flake with one flag.
- Impact: non-breaking. A hung test now fails after 20 minutes, not 10.

**Docs**
- `CLAUDE.md`, Verification, "Slow package": one sentence naming the new CI timeout.

**Milestone.** No new milestone: post-M6 CI cleanup (PRD section 9). Out of scope: any change to the eval's dataset, scoring, arms, tests' assertions or `eval/baseline.json`; cutting the package's wall time (follow-up, see design.md); a coverage threshold.

## Capabilities

### New Capabilities
- `ci-gates`: what the CI test step MUST do so a slow package does not fail a change that did not slow it.

### Modified Capabilities
None. `eval-ci-gate` covers the `--ci` regression check, not the test step.

## Impact

`.github/workflows/ci.yml` (one flag, one comment) and `CLAUDE.md` (one sentence). No Go code, no eval file, no schema.
