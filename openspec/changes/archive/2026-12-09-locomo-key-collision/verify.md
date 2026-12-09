# Verification: locomo-key-collision

**Change**: `locomo-key-collision`
**Verified at**: `2026-12-09`
**Iteration**: `1`
**Verifier**: the implementer, self-check; no separate verifier for a one-function fix.

### Summary

| Dimension | Status |
|---|---|
| Completeness | 3 of 3 tasks. 1 capability, `eval-external-check` (1 MODIFIED requirement). |
| Correctness | The requirement maps to `sessionKeys` (`eval/locomo/locomo.go`). Scenario "Duplicate session number" is asserted by `TestLoadSessionsAndDates`; the date-key variant and the sorted-error case have their own rows. |
| Coherence | D1 and D2 followed. |

**Decision: pass.**

### 1. Structural validation

- [x] `openspec validate locomo-key-collision --strict`: valid.

### 2. Task completion

- [x] All tasks ticked.

### 3. Delta spec sync state

| Capability | Sync status | Notes |
|---|---|---|
| `eval-external-check` | pending sync | `/opsx:archive` merges the MODIFIED requirement. |

### Integrity of published results

The pinned `locomo10.json` (sha256 `79fa87e9...ea698ff4`, verified) was loaded with `locomo.Load` by a throwaway test, not committed. Its `Stats` equal `pinned.want`:
`{Conversations:10 Sessions:272 Turns:5882 Captioned:1226 Questions:1986 Category5:446 Category1To4:1540 NoEvidence:4 Scored:1536 Repaired:2 Dropped:3 DanglingDates:16}`.
No benchmark text was printed or stored. `cmd/eval-locomo` was not run; scoring, arms, eval, baseline and `results/` are untouched.

### Checks run

- `gofmt -l .`: empty. `go build ./...`, `go vet ./...`: ok.
- `go test -race -count=1 ./eval/locomo ./cmd/eval-locomo`: ok.
- `golangci-lint run ./...`: 0 issues.
- `./eval` tests were not run (not touched).

### Issues

**CRITICAL**: none. **WARNING**: none.

### Overall decision

- [x] PASS, ready for finalize and archive
- [ ] PASS WITH WARNINGS
- [ ] FAIL
