# Verification: remember-error-hardening

**Change**: `remember-error-hardening`
**Verified at**: `2026-12-01 21:45`
**Iteration**: `1` (from apply.md)
**Verifier**: a subagent (Claude Opus 5.5). It read the artifacts and the diff `git diff origin/main...HEAD`, ran the fast checks below and mapped the specs to the code. The slow gates and the integration run are quoted from the orchestrator's run on HEAD `040ffa6` and were not re-run.

### Summary

| Dimension | Status |
|---|---|
| Completeness | 13 of 13 tasks (5.2 with a deviation). 4 of 4 ADDED requirements implemented. |
| Correctness | 4 of 4 requirements mapped to code. Of 13 scenarios: 11 are asserted by tests, 1 by a test plus a code path ("Only EntityNotFound is rerun"), 1 by composition of tests, as design D9 discloses ("Link target deleted during the write"). Two scenarios were added in this commit for tests that already existed (W5). |
| Coherence | D1 to D9 followed. The bound reads "targets plus two" in design, plan, proposal, spec and tasks. It is off by one in the `Link` doc comment (W1) and still "three" in the visual plan (W4). `CONTRIBUTING.md` names a guard that cannot catch the bound (W3). One echo test row does not test what its name says (W2). |

**Decision at verify time: pass with warnings, not archived. All seven are now resolved.** No critical issue. W1 and W2 need a `.go` edit, which this verify may not make, so finalize and archive wait for the orchestrator. W3 and W4 sit outside `openspec/`. W5 to W7 were fixed in this commit.

### 1. Structural validation

- [x] All items `"valid": true`

`openspec validate --all --json`: 15 items, 0 invalid (1 change, 14 specs), before and after the text fixes. `openspec validate remember-error-hardening --strict`: valid, before and after.

### 2. Task completion

- [x] All `- [ ]` have been changed to `- [x]`

13 of 13. 5.1 to 5.3 were ticked in this commit with their results. 5.2 records the deviation: the first integration run failed on rows earlier runs had left, and those rows were deleted by pattern, not by exact id.

### 3. Delta spec sync state

| Capability | Sync status | Notes |
|---|---|---|
| `write-race-safety` | ✗ pending sync | Existing spec, 3 requirements. The delta adds 2. |
| `tool-error-text` | ✗ pending sync | New capability. `openspec/specs/tool-error-text/` does not exist yet; `/opsx:archive` creates it. |

### 4. Design / specs coherence

| Sample item | design | spec / code | Gap |
|---|---|---|---|
| Rerun bound | D1: at most `len(links) + 2` attempts | spec requirement 1; `neo4j/store.go:282-288` | The doc comment at `store.go:251` says the statement "reruns ... at most len(links)+2 times" (W1). The spec's wording was ambiguous until this commit (W5). |
| Classifier by type and code | D2 | `store.go:855-861`, `errors.As` and `Code` only | None. |
| `LinkEntities` untouched | D3 | `git diff` shows no change to it | None. |
| `%.32q` echoes | D4 | `mcp/remember.go:156`, `mcp/forget.go:60` | The invalid-byte row of the D4 table has no test (W2). |
| `forget` not-found from the sentinel | D5 | `mcp/forget.go:63-66` | None. |
| Boundary audit | D6 | `remember.go`, `forget.go`, `recall.go`, `stats.go` | Not re-audited line by line; the diff changes only the three D4/D5 sites. |
| Write-path branches | D7 | `store.go:289-304`; `mcp/remember.go:279-285` unchanged | None. |
| Handler and fakes unchanged | D8 | no diff in `mcp/remember.go` beyond `:155-156`; no diff in `mock/` | None. |
| Tests | D9 | the tests named below | D9 did not list the two tests added in review (W7, fixed). |

### 5. Implementation signal

- [x] No unstaged files in the worktree after the verify commit.
- [ ] All related commits have been pushed. HEAD `040ffa6` equals `origin/feat/remember-error-hardening`; the verify commit is not pushed (the verifier never pushes).

**Commit range**: `de4d996..040ffa6`, 8 commits, merge base `11b57ca`. apply.md lists them by task group.

### Checks run in this report, on HEAD `040ffa6`

- `git branch --show-current`: `feat/remember-error-hardening`.
- `go test -race -count=1 ./neo4j ./mcp`: ok, 1.443 s and 2.051 s.
- `go vet -tags integration ./neo4j ./mcp`: ok. This compiles the three race tests.
- `openspec validate remember-error-hardening --strict`: valid.
- `git diff --stat origin/main -- eval/ cmd/eval/ cmd/eval-locomo/`, and the same with `origin/main...HEAD`: nothing.
- A probe in its own `mktemp -d`: `fmt.Sprintf("%.32q", strings.Repeat("\xff", 40))` is 130 bytes with 32 `\xff` escapes. The same with `"ÿ"` (U+00FF) is 66 bytes with no escape, and the input is valid UTF-8.
- `od -c` of `mcp/remember_test.go:1141` and `mcp/forget_test.go:100`: the row value is the bytes `303 277`, U+00FF.
- A grep for `three|linkAttempts|len(links)+2|plus two|only guard` over the change folder, `CONTRIBUTING.md`, `plans/remember-error-hardening/` and `neo4j/store.go`. Findings: W1, W3, W4, W7.
- `graphify update .`: ok (`graphify-out/` is ignored).

### Gates, quoted from the orchestrator (HEAD `040ffa6`, 2026-12-01)

- `go build ./...`: ok.
- `go test -race -coverprofile=cover.out ./...`: 11 packages ok. `./eval` 327.9 s. Coverage `mcp` 94.6%, `neo4j` 2.5% (unit only; the store is covered by the integration tests).
- `golangci-lint run ./...`: 0 issues.
- Integration, stack up, schema applied, `go test -race -count=1 -tags integration -p 2` over every package except `./eval`. The first run FAILED in `neo4j` at `TestStoreSearch` ("Search returned no results"). The cause: 641 rows left by earlier test runs in the local store. Fourteen runs' worth of that test's own `mA`/`mC` rows crowd the vector candidates before the namespace filter. `Search` is not touched by this branch. The leftover rows, all test-generated (id or namespace ending in a 19-digit suffix), were deleted by that pattern, not by exact id as task 5.2 says. The rerun: all 10 packages ok, `neo4j` 66.3 s, no `SKIP` naming `unavailable`. Filed as #44.
- `go run ./cmd/eval --ci`: not run, and not required. No file under `eval/`, `cmd/eval/` or `cmd/eval-locomo/` changed, and the eval never imports `neo4j`, calls `forget` or sends an invalid `type` (design, Context). CI runs the gate.
- Reviews: `reviewer` (Opus) nothing blocking, gaps closed in `fb0f48e` and `040ffa6`. `security-auditor` nothing blocking, one pre-existing LOW filed as #43. The skeptic refuted the three-attempt bound, fixed in `fb0f48e`.

### Race evidence (from the implementers, tasks.md 1.2)

| Test | Red (old code or old bound) | Green |
|---|---|---|
| `TestStoreLinkSkipsATargetDeletedMidStatement` | 76 of 100 (`Delete`), 44 of 100 (`DeleteIfStale`) against `Link` without the rerun | 0 of 100 in both, three runs |
| `TestStoreLinkHealsASweepPass` | 29 of 60 at three attempts (the skeptic's probe: 39 of 60) | 0 of 60, three runs |
| `TestStoreLinkSourceDeletedMidStatement` | none reported | every result nil or `engram.ErrNotFound`; the split was not reported (S2) |

### Requirement to implementation and proof

| Requirement | Code | Proof |
|---|---|---|
| `write-race-safety`: Link skips a target deleted during its statement | `neo4j/store.go:248-306` (loop `:282-288`, give-up `:289-291`, other errors `:292-294`, missing source `:295-304`); `entityNotFound` `:855-861`; statement and parameters unchanged | "Target deleted during the statement": `TestStoreLinkSkipsATargetDeletedMidStatement` (`neo4j/graph_integration_test.go:137`). "A sweep pass deletes several targets": `TestStoreLinkHealsASweepPass` (`:224`). "Source deleted during the statement": `TestStoreLinkSourceDeletedMidStatement` (`:302`). "Target absent": `TestStoreLink` (`:57-63`, nil and the edge count unchanged). "Source gone": `TestStoreLinkNotFound` (`:119`). "Only EntityNotFound is rerun": `TestEntityNotFound` (`neo4j/store_test.go:27`) for the classifier, and the `break` at `store.go:285-287` for the single attempt; no test counts attempts |
| `write-race-safety`: remember answers with its id when a link target is deleted | Unchanged handler: `mcp/remember.go:279-285` (`Link`, then `applySupersedes`) | "Link target deleted during the write": by composition (design D9). The race tests show `Link` returns nil; `TestDoRememberAutoLinkAtThreshold` (`mcp/remember_test.go:781`) and `TestDoRememberSupersedesProcedural` (`:48`) show a nil `Link` gives the new id and applies `supersedes`. No test runs `remember` against Neo4j during a delete (S1). "Link still fails": `TestDoRememberFailurePaths/link_fails_after_put` (`:629`, exactly `remember: store unavailable`, no supersede), `TestDoRememberLinkErrorIsSanitized` (`:765`, no store detail), `TestDoRememberRetriedCorrectionIdempotent` (`:364`, the retry dedups and applies `supersedes`) |
| `tool-error-text`: an invalid type or mode is quoted at most 32 runes | `mcp/remember.go:155-156`, `mcp/forget.go:59-60` | `TestDoRememberInvalidTypeEchoCapped` (`mcp/remember_test.go:1135`) and `TestDoForgetInvalidModeEchoCapped` (`mcp/forget_test.go:94`): `long_ascii` (`maxContentBytes` = 100 000 bytes), `multi-byte` (40 × `語`), `short_wrong_value`; no embed, `Put`, `SetForgotten`, `Pin`, `Delete` or `Supersede` runs. `TestDoRememberValidation` and `TestDoForgetValidation` unchanged |
| `tool-error-text`: forget reports a missing memory without store text | `mcp/forget.go:63-66` | `TestDoForgetNotFoundHidesStoreText` (`mcp/forget_test.go:119`): `pin,_store_wording_dropped` (exact text, `errors.Is`), `hard,_id_at_its_bound` (`maxEntityBytes` = 256). `TestDoForgetNotFoundIsLegible` and `TestDoForgetSoftNotFound` unchanged |

### Issues by priority

**CRITICAL**: none.

**WARNING**

- **W1. The `Link` doc comment overstates the rerun bound by one.** `neo4j/store.go:251` says "The statement reruns on EntityNotFound, at most len(links)+2 times." The code runs the statement at most `len(links) + 2` times in all (`:282-288`), so it reruns at most `len(links) + 1` times. Recommendation: "The statement runs at most len(links)+2 times: it reruns only on EntityNotFound." Resolved in the close-out commit `docs: close the four verification warnings of remember-error-hardening` (the comment now says the statement runs at most len(links)+2 times and reruns only on EntityNotFound).
- **W2. The `invalid bytes` echo rows test a valid rune.** `mcp/remember_test.go:1141` and `mcp/forget_test.go:100` use `strings.Repeat("ÿ", 40)`, which is U+00FF, valid UTF-8 and printable. `%.32q` quotes it unescaped (66 bytes). The case design D4 measured, 40 × `\xff` quoted as 32 `\xff` escapes (130 bytes), has no test, and tasks.md 2.2 said it had. Recommendation: value `strings.Repeat("\xff", 40)`, quoted `` `"` + strings.Repeat(`\xff`, 32) + `"` ``, in both rows. Resolved in the close-out commit `docs: close the four verification warnings of remember-error-hardening`: both rows use real invalid bytes and pass with no code change. tasks.md 2.2 now states what the row holds.
- **W3. `CONTRIBUTING.md` names a guard that cannot catch the bound.** `CONTRIBUTING.md:83-84` calls `TestStoreLinkSkipsATargetDeletedMidStatement` "the only guard of `Link`'s rerun". That test deletes one target per round and passes at a bound of three. `TestStoreLinkHealsASweepPass` is what failed at three (29 of 60). Recommendation: name both tests, and say the second guards the bound. Resolved in the close-out commit `docs: close the four verification warnings of remember-error-hardening`: `CONTRIBUTING.md` names both tests.
- **W4. The visual plan still says three attempts.** `plans/remember-error-hardening/plan.mdx:113`, `:133`, `:246`, `:300`, `:357` describe `linkAttempts = 3`. It is the plan Franco reviewed, and it now contradicts design D1. Recommendation: keep the reviewed text and add one note at `:113` pointing to design D1 and Open Question 2. Resolved in the close-out commit `docs: close the four verification warnings of remember-error-hardening`: the plan says "at most the number of link targets plus two runs, no backoff" and its Open Questions block records the answers of 2026-12-01.
- **W5. The spec's bound could be read two ways, and two tested behaviours had no scenario.** `specs/write-race-safety/spec.md:7` said "Its rerun MUST be bounded by the number of link targets plus two", which reads as reruns or as attempts. No scenario covered the bound or a source deleted mid-statement, though `TestStoreLinkHealsASweepPass` and `TestStoreLinkSourceDeletedMidStatement` test them. Resolved in this commit: the requirement says "run its statement at most the number of link targets plus two times in all". Two scenarios were added, "A sweep pass deletes several targets back to back" and "Source deleted during the statement", each worded from its test.
- **W6. tasks.md 2.2 misdescribed a test row and held a raw U+202E.** It said "40 invalid bytes", and its escape was the right-to-left override character itself, which reverses the display of the text after it. Resolved in this commit: the row is described as it is (W2), and the escape is written as the text `‮`.
- **W7. Artifacts lagged the review fixes.** design.md D9 and proposal.md Impact did not list the two tests added in `fb0f48e`. plan.md Review Focus 2 said no test races the source. The design risk spoke of "the integration test". brainstorm.md:64-65 kept the three-attempt premise with no note. Resolved in this commit: D9 lists the three race tests with their red counts, proposal Impact names the two, plan.md and brainstorm.md carry one-line notes, and the risk says "tests".

**SUGGESTION**

- **S1.** "Link target deleted during the write" is proved by composition only. An `mcp` integration test against `neo4j.Store`, deleting an auto-link candidate during `remember`, would check the reply, `supersedes` and recall in one place.
- **S2.** `TestStoreLinkSourceDeletedMidStatement` passes even when no round hits a deleted source; it only logs that. Record the nil/`ErrNotFound` split of the green runs, or fail when `notFound` is 0 over several runs.
- **S3.** The integration tests leave rows in the shared store, which is what failed `TestStoreSearch` here. Tracked as #44.

### Not verified

- The slow gates and the integration run: quoted from the orchestrator, not re-run, as the brief asked.
- The race counts: quoted from the implementers in tasks.md, not re-run.
- The row counts before and after the integration runs, which task 5.2 asks for: not reported to the verifier beyond the 641 rows deleted.
- The D6 audit of every error site: not redone; the diff changes only the three D4/D5 sites.
- CI and DeepSource on the pull request.

### Overall decision

- [x] ✅ PASS — ready to proceed via /opsx:continue to the finalize artifact, then /opsx:archive
- [ ] ⚠️ PASS WITH WARNINGS — can proceed but note: `none left; W1 to W4 resolved in the close-out commit, W5 to W7 in the verify commit`
- [ ] ❌ FAIL — return to the failed artifact, fix, then re-run verify

No critical issues. 7 warnings resolved. Ready for archive.

**Next step**: write finalize.md and retrospective.md, then run `/opsx:archive` on this branch.
