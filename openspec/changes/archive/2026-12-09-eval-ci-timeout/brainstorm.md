## Design Summary

**What was asked.** Issue #45: `./eval` takes 270 to 490 s on CI under `-race` and timed out once at 600 s on PR #42 (run 46693740624), although that PR added no test to the package; the rerun took 270 s. It also timed out twice during M6. Go's default per-package timeout is 10 minutes. Fix the flake with the smallest change, and leave the eval's dataset, scoring, arms, assertions and `eval/baseline.json` alone.

**The design.** The CI test step passes `-timeout 20m`, with a one-line comment giving the reason. `CLAUDE.md` (Verification, "Slow package") says so in one sentence. Where the time goes is measured read-only and written into design.md; any cut to the package is a follow-up, not part of this change.

## Alternatives Considered

### Alternative A: Raise the timeout on the CI step
- **Approach**: `-timeout 20m` on `go test` in `.github/workflows/ci.yml`.
- **Pros**: one line; removes the runner-variance flake; touches nothing the eval measures.
- **Cons**: the package stays slow.
- **Why not chosen**: chosen.

### Alternative B: Cut the package's wall time
- **Approach**: share datasets between tests instead of generating floor-size ones.
- **Pros**: faster CI for every PR.
- **Cons**: edits tests that guard the eval; each cut needs proof that the assertions are unchanged; the 10-minute limit would still be reachable on a slow runner.
- **Why not chosen**: larger and riskier than the flake needs. Described in design.md as a follow-up.

### Alternative C: Run `./eval` in its own CI job
- **Approach**: a separate job with its own timeout.
- **Pros**: the other packages report sooner.
- **Cons**: a second job and a second coverage file for one flag.
- **Why not chosen**: more machinery than a flag.

## Agreed Approach

Alternative A. A fix to the runner, not to the eval: no decay, recall or eval file changes, so the A/B/C comparison and the `--ci` gate are unaffected.

## Key Decisions

- 20 minutes is about twice the slowest observed run (600 s, a timeout).
- Only the CI step changes. `lefthook.yml` has no test hook, and `CONTRIBUTING.md` shows local commands where a developer can pass `-timeout` themselves.

## Open Questions

- None.
