# Verification: eval-external-benchmark

## LoCoMo run (tasks 10.2 to 10.5)

Facts of the run:

- Fetch: 2026-11-22, exit 0, sha256 equal to the pin.
- First embed attempt, 2026-11-22: stopped in `Load` (`results/locomo-embed-stop-stderr.txt`, design D4 record). The loader rule was amended in commit b4ae4b8. No arm had run.
- Embed: 2026-12-01, exit 0, 7,405 texts, one per call, `TEI_URL=http://localhost:8080`. Wall time about 2 min 15 s, taken from the file timestamps of the captured stderr; it includes compiling and was not timed directly. Cache sha256 `8f6fd8f4093684471d2c83ea2dcfe115a65497a537c2f1138a9b72066ffe6b5c`.
- `docker compose images tei`: `ghcr.io/huggingface/text-embeddings-inference`, tag `cpu-1.6`, linux/amd64, image id `66db77d7856c`, 914MB.
- Run: 2026-12-01, once, exit 0, wall 11 s, stderr empty. GOARCH amd64, GOAMD64 v1, go1.26.4. Results commit c0f3d38 (`results/locomo-run.txt`).
- The loader self-check passed: the counts in the header equal the expected Stats, including 16 date keys with no session.

Outcome, by the verdict rules of design.md "How the outcome is stated" (no significance test):

| Prediction | Verdict | Figures |
|---|---|---|
| P1 | held | 10 of 10 conversations: `present(none) = written(none)` and `present(type-aware) < present(uniform) < present(none)` in each |
| P2 (a) | held | age over 63 d: uniform 0.049918, type-aware 0.000000, both at most 0.05 |
| P2 (b) | NOT held | 9 d to 63 d: type-aware 0.066413, above 0.05 |
| P2 (c) | held | age up to 9 d: type-aware 0.703304 at least none 0.431044 |
| P2 (d) | held | 9 d to 63 d: uniform 0.614043 at least none 0.554963 |
| P3 | held | 10 of 10 conversations; means 0.523 > 0.262 > 0.094 |
| P4 | held | `merged(none)` = 319, within 287 to 351 |

Reference, not judged: 86 of 1,428 evidence turns merged under none, as the planning simulation found.

P2 (b) is contradicted and is stated as it is. No setting was changed.

P2 (c) and (d) say nothing about type-awareness. Overall: decay costs most of the long-range recall on this benchmark (for evidence older than 63 days, recall@5 is 0.525235 with no decay, 0.049918 with uniform decay and 0.000000 with type-aware decay; overall it is 0.523, 0.262 and 0.094). This is a negative result for forgetting on this kind of question, with these constants and no access between the evidence and the question.

---

## Verification report

**Change**: `eval-external-benchmark`
**Verified at**: `2026-12-01 16:57`
**Iteration**: `1` (from apply.md)
**Verifier**: a subagent (Claude Opus 5.5). It ran the read-only checks and the fast tests below and mapped the spec to the code. The slow gates are quoted from the orchestrator's run on HEAD `b578265` and were not re-run. The section above, "LoCoMo run", is the orchestrator's record and is left as it was.

### Summary

| Dimension | Status |
|---|---|
| Completeness | 44 of 44 tasks (10.6 is conditional and was not triggered). 24 of 24 ADDED requirements implemented. |
| Correctness | 24 of 24 requirements mapped to code. Of 64 scenarios: 58 are asserted by automated tests, 4 by commands run in this report, 1 by a code path and a grep (no wall-clock read). 1 is not verified here: "Gate output identical" (see W1). |
| Coherence | D1 to D14 followed. "Fixed before the first run" is byte-identical from `9d2f124`, before the embed stop, to HEAD. The D4 amendment is disclosed in D4, in the note under task 10.1 and in "LoCoMo run", but four other places still describe the old rule (W2). The spec's `-fetch` sentence drifts from the code (W3). The README excerpt equals `results/locomo-run.txt` lines 5 to 24, byte for byte. |

**Decision: pass with warnings.** No critical issue. Three warnings and four suggestions, below.

### 1. Structural validation (`openspec validate --all --json`)

- [x] All items `"valid": true`

14 items, 14 passed: 1 change (`eval-external-benchmark`, no issue) and 13 specs.

### 2. Task completion (`tasks.md`)

- [x] All `- [ ]` have been changed to `- [x]`

44 of 44. 10.6 reads "Not triggered as of 2026-12-01". Checked: after `c0f3d38`, the only Go change is `b0e2e08`, which adds a test (`git diff --stat c0f3d38 HEAD -- '*.go'`). The wording of 10.6 is not committed yet.

### 3. Delta spec sync state

| Capability | Sync status | Notes |
|---|---|---|
| `eval-external-check` | ✗ pending sync | New capability. `openspec/specs/eval-external-check/` does not exist yet; `/opsx:archive` creates it. Fix W3 first, so the synced text matches the code. |

### 4. Design / specs coherence

| Sample item | design | spec / code | Gap |
|---|---|---|---|
| Loader rules, dangling date | D4 (design.md:305-310, :344-349) | spec "Memories and questions from the file"; `eval/locomo/locomo.go:168-172` | None in D4. Not carried through elsewhere (W2). |
| Self-check counts | D4 (design.md:335-341) | spec "Loader self-check"; `cmd/eval-locomo/main.go:46-50`, `:113` compares the whole struct | D10's sketch (design.md:663-666) lacks `DanglingDates: 16` (W2). |
| `-fetch` check | D3, D10 | spec.md:71-73 says `-fetch` calls `Load`; `main.go:123` calls `locomo.Verify` | Drift (W3). Intent kept. |
| Replay, sweep, questions | D6 (design.md:492-505) | `eval/locomo/run.go:143-178` | None. |
| Strict scoring | D8 (design.md:538-545) | `run.go:182-197`, `:222-227` | None. |
| Age buckets, 1/n weights | D8 (design.md:550-558), "Fixed before the first run" | `run.go:25-28`, `:199-208`, `:232-239`; `report.go:101-122` | None. |
| Report layout | D9 | `report.go:63-136` | None. |
| Docs | D12 | README.md:132-215, `CLAUDE.md:28-29`, `docs/engram-prd-v1.md:235` | None. The README's commands carry no `-dir`, and the sentence under them asks for it on all three, which is what D12 allows. |
| Synthetic path | D13 | `git diff` checks below | 9.3's gate-output and time records are missing (W1). |

### 5. Implementation signal

- [ ] No unstaged files in the worktree. `tasks.md` is modified (the 10.6 wording), and `apply.md` and this report are new or modified. None is committed yet.
- [ ] All related commits have been pushed. Not yet. The branch has no upstream, so CI (govulncheck, CodeQL, gitleaks, the eval gate) has not run on it.

**Commit range**: `7889466..b578265` on `feat/eval-external-benchmark`, 23 commits, merge base `9bd4192`. apply.md lists them by task group.

### Checks run in this report, on HEAD `b578265`

- `git branch --show-current`: `feat/eval-external-benchmark`.
- `go test -race -count=1 ./eval/locomo ./cmd/eval-locomo`: ok, 2.117 s and 2.213 s. Each is under 5 s (tasks 5.3, 6.5, 9.2).
- `go vet ./eval/... ./cmd/eval-locomo/`: ok. `gofmt -l eval cmd`: nothing.
- `grep -rnE 'time\.(Now|Since|Until)|go func' eval/locomo/ cmd/eval-locomo/`: nothing. No wall-clock read and no goroutine in the replay or the command.
- `grep -rln '"github.com/Fraancuus/engram/inference"' eval/ cmd/eval-locomo/`: only `cmd/eval-locomo/main.go`.
- `git diff --diff-filter=M --name-only origin/main...HEAD`: `.gitignore`, `CLAUDE.md`, `README.md`, `docs/engram-prd-v1.md`.
- `git diff --diff-filter=MDR --name-only origin/main...HEAD -- eval cmd/eval`: nothing. `git diff --quiet origin/main...HEAD -- eval/baseline.json`: exit 0. `git diff --stat origin/main...HEAD -- eval cmd/eval cmd/eval-locomo`: 10 added files, `eval/export.go` the only one in package `eval`, no test in it.
- `git diff --name-only origin/main...HEAD -- mcp mock sweep neo4j inference schema .github go.mod go.sum engram.go decay.go cmd/engramd`: nothing.
- `git ls-files | grep -E 'locomo10\.json|vectors\.json'`: nothing. `git check-ignore -q` on `x/locomo10.json`, `x/vectors.json` and `x/eval-locomo-1.tmp`: all three ignored. `git ls-files -ci --exclude-standard`: nothing.
- `gitleaks git --log-opts="origin/main..HEAD"`: 22 commits scanned, no leaks. The merge commit is not scanned.
- The README's fenced block under "The one recorded run" was compared with lines 5 to 24 of `results/locomo-run.txt` by `diff`: identical.
- The prediction outcomes recorded above were derived again from `results/locomo-run.txt`. P1: `present(none) = turns - merged(none)` and `present(type-aware) < present(uniform) < present(none)` in each of the 10 per-conversation rows. P3: `recall(none) > recall(uniform) > recall(type-aware)` in each of the 10 rows, with means 0.523, 0.262 and 0.094. P2 and P4 from the age table and the arm table. Column sums agree: `written + merged = 5882` in every arm, and `pruned = written - present`. Each outcome agrees with the table above.

### Gates, quoted from the orchestrator (HEAD `b578265`, 2026-12-01)

- `go build ./...`: ok.
- `go test -race -coverprofile=cover.out ./...`: 11 packages ok. `./eval` took 360.4 s. Coverage: `eval/locomo` 93.2%, `cmd/eval-locomo` 84.0%.
- `golangci-lint run ./...`: 0 issues.
- `go run ./cmd/eval --ci`: "eval gate passed", type-aware precision@5 0.179. The orchestrator reports that its output equalled `main`'s, timing columns removed, in a run before `b4ae4b8`. No file of the synthetic eval changed after that, which the `git diff` checks above confirm. That comparison is not recorded in any file (W1).
- `openspec validate eval-external-benchmark --strict`: valid.
- Integration tests: not run, and not required. The change touches none of `neo4j/`, `mcp/`, `sweep/`, `schema/` or `cmd/engramd/`.
- Reviews: branch `reviewer`, `security-auditor` and a skeptic pass before the run, with no critical finding (fixes in `d0ea3b0` and `9ee3d13`). A Haiku re-review of `b4ae4b8` asked for one test, added in `b0e2e08`. It also noted that the loader would collide `session_01` with `session_1` (S3). `scoping-ux` on the README found nothing blocking.

### Records for tasks 9.2 to 9.4 (added in the closing commit)

The A/B/C table of `go run ./cmd/eval --ci` on HEAD, 2026-12-01 (lines 16 to 36 of its captured output):

```
rerank: none, mix: agent, lambda: 0.1
arm         precision@5  recall@5     ndcg@5       mrr          procedural   semantic     episodic     bridge-link  bridge-entity  via-vector   via-link     via-entity   store   score  edges  bridges  p50         p95
none        0.210±0.000  0.975±0.000  0.949±0.000  0.957±0.000  1.000±0.000  1.000±0.000  0.944±0.000  1.000±0.000  0.500±0.000    0.907±0.000  0.093±0.000  0.000±0.000  5000±0  0.849  955±0  36043±0  2.5±0.0 ms  7.4±0.0 ms
uniform     0.204±0.000  0.952±0.000  0.937±0.000  0.948±0.000  0.989±0.000  1.000±0.000  0.902±0.000  0.860±0.000  0.460±0.000    0.926±0.000  0.074±0.000  0.000±0.000  3897±0  0.859  457±0  21994±0  2.0±0.0 ms  4.6±0.0 ms
type-aware  0.179±0.000  0.872±0.000  0.875±0.000  0.884±0.000  1.000±0.000  1.000±0.000  0.716±0.000  0.320±0.000  0.120±0.000    0.979±0.000  0.021±0.000  0.000±0.000  1146±0  0.852  112±0  2007±0   0.5±0.0 ms  1.5±0.0 ms

by query class (ndcg / mrr)
arm         topic-current  fact         episode-recent  episode-old  bridge-link  bridge-entity
none        1.000/1.000    0.852/0.800  0.998/0.997     0.970/0.960  1.000/1.000  0.613/1.000
uniform     0.989/0.989    0.900/0.865  0.998/0.997     0.800/0.800  0.865/0.880  0.564/0.920
type-aware  1.000/1.000    1.000/1.000  1.000/1.000     0.000/0.000  0.347/0.440  0.147/0.240

access hit rate (target ranked first)
arm         standard     fact         episode
none        0.876±0.000  0.724±0.000  0.989±0.000
uniform     0.876±0.000  0.761±0.000  0.991±0.000
type-aware  0.876±0.000  0.768±0.000  0.995±0.000

break-even lambda vs none: uniform 0.055, type-aware 0.096
recommended: uniform (ENGRAM_DECAY=uniform) on mix agent, lambda 0.1
eval gate passed
```

The branch's `--ci` output was compared with `main`'s on 2026-11-22 and was equal apart from the p50 and p95 columns. It was not compared again on 2026-12-01; since then no file of the synthetic eval changed (`git diff --stat 9d2f124..HEAD -- eval/*.go cmd/eval eval/baseline.json` prints nothing; it printed nothing when run on 2026-12-01).

`./eval` under `-race` took 360.4 s on this branch on 2026-12-01 and 429 s on 2026-11-22. `main`'s wall time was not measured in this session; CLAUDE.md records 288 s and 384 s on CI.


### The loader amendment and the integrity of the run

The question: the loader rule changed after `-embed` stopped in `Load` and before any arm ran. Could that change have moved a score? It could not, for the reasons below.

1. **What the rule touches.** In `eval/locomo/locomo.go:168-172`, a date key with no session only increments `Stats.DanglingDates`. Date values are read only for a number that has a session (`:177-189`). Sessions, turns and dia ids come only from `session_<n>` keys. Questions and evidence do not depend on date keys (`:214-231`, `:238-264`).
2. **What the replay reads.** The first and last day and the time questions are asked come from `conv.Sessions` only (`eval/locomo/run.go:137`, `:145`, `:152`). The texts embedded and the cache come from sessions and questions only (`eval/locomo/vectors.go:53-66`). So a dangling key changes no memory, date, question, evidence id, vector or virtual instant.
3. **Before the rule, no score existed.** The old loader returned an error at the first dangling key (diff of `b4ae4b8`). The recorded stop (`results/locomo-embed-stop-stderr.txt`) is `-embed`, exit 1 in `Load`. That is before the self-check, and `-embed` runs no arm. So there is no earlier output a later choice could have been fitted to.
4. **Every other pre-registered count held.** The run's self-check passed with the eleven earlier counts unchanged (272 sessions, 5,882 turns, 1,536 scored, and so on) plus 16. The data the run scored is the data that planning counted before the pre-registration.
5. **The run used the amended code, and nothing scoring changed after it.** `b4ae4b8` was committed at 16:28:17. `results/locomo-run.txt` was written from 16:32:00 to 16:32:11, and `c0f3d38` was committed at 16:32:37. Line 6 of the output prints "date keys with no session skipped 16", which only the amended code prints. After `c0f3d38`, the only Go change is a test.
6. **The pre-registration did not move.** The section "Fixed before the first run" is byte-identical at `9d2f124` and at HEAD. The amendment is in D4, which that section cites for the self-check counts. It adds one count and changes none.

Not verified, because it needs the data file: whether the 16 dangling dates in `conv-26` fall after its last real session. This matters only for an alternative rule that is not implemented: treating each dangling key as an empty session. That rule would have moved `conv-26`'s last day, and with it the time its questions are asked. The chosen rule keeps the pre-registered meaning of a session, a `session_<n>` key with turns, and the pre-registered count of 272.

**Honesty of the records.** D4 (design.md:344-349) names the date, the conversation, the keys, the stderr file, the options put to Franco and his answer. The note under task 10.1 and the section "LoCoMo run" say the same. The P2 (b) contradiction is stated with its figure in "LoCoMo run" and in the README, without an excuse, and no setting changed. The README's explanation of (c) and (d) is labelled "Hypothesis", as "How the outcome is stated" requires. The README says that 16 date keys are skipped, but not that the rule was added after the first `-embed` stopped (S1).

### Requirement to implementation and proof

| Requirement | Code | Proof |
|---|---|---|
| Pinned data file | `cmd/eval-locomo/main.go:32-36`, `:121-162` | `TestFetchAcceptsPinnedBytes` (right bytes; a valid file already there), `TestFetchRefusesWrongBytes` (wrong bytes, one byte over, 404) |
| Data directory outside the checkout | `main.go:78-86`; `.gitignore` (three entries) | `TestFetchDefaultDir`; `git check-ignore` and `git ls-files -ci` in this report |
| No benchmark text in the repository | `.gitignore`; `eval/locomo/testdata/tiny.json` (hand-written, invented names and texts) | `git ls-files` check in this report. The fixture was not compared with the data file, which this report does not open. |
| No benchmark text in the cache, errors or report | `vectors.go:46-49`, `:72-88`; `run.go:86-91`, `:274-294` | `TestCacheRoundTrip`, `TestEmbedThenRun`, `TestRunRefusesMissingVector`, `TestWriteTable` (no fixture text) |
| Every run verifies the data file | `locomo.go:102-146`; `main.go:109`; `-fetch` uses `Verify` at `main.go:123` (W3) | `TestLoadRefusesWrongSHA` (edited; one byte over), `TestRunRefusesBadData` (missing file) |
| Memories and questions from the file | `locomo.go:149-233` (dangling dates `:168-172`, content `:200-204`, dates `:186`, order `:211-213`) | `TestLoadContent`, `TestLoadSessionsAndDates`, `TestLoadSkipsDanglingDates`, `TestLoadOnlyDanglingDatesHasNoSession`, `TestLoadSkipsAndCounts` |
| Evidence normalisation | `locomo.go:224-228`, `:238-264` | `TestNormaliseEvidence` (split, repairs, drops), `TestLoadSkipsAndCounts` (no evidence left) |
| Loader self-check | `main.go:46-50`, `:108-117` | `TestSelfCheckRefusesMismatch`, `TestEmbedThenRun` (match continues) |
| Building the vector cache | `vectors.go:53-111`; `main.go:165-183` | `TestTexts`, `TestEmbedOnePerCall`, `TestCacheRoundTrip` |
| Embed messages | `main.go:171`, `:175`; `vectors.go:83-85` | `TestEmbedThenRun`, `TestEmbedSidecarDown` |
| A run reads only the cache | `main.go:186-203`; `vectors.go:114-139`; `run.go:297-308` | `TestRunWithoutCacheNamesEmbed`, `TestReadCacheRefusesStale`, `TestRunRefusesMissingVector`, `TestRunRefusesConversationWithoutSession` |
| Replay on virtual time | `run.go:34-41`, `:79-94`, `:143-178` | `TestRunWriteBranches` (writes at 2023-01-01T00:29:00Z), `TestRunQuestionsAfterLastSession` (arms equal under 8 days), `TestRunSameInstantByNumber` |
| Shipped write defaults | `run.go:106-117` | `TestRunWriteBranches` (type episodic, namespace `conv-a`) |
| One sweep per virtual day | `run.go:120-128`, `:173` | `TestSweepGraceBoundary`, `TestRunSweepsOnGapDays` |
| Questions after the last session | `run.go:159-172` | `TestRunQuestionsAfterLastSession`, `TestRunSoftThresholdBoundary`, `TestRunQuestionsBeforeLastSweep`, `TestRunBlendOrderNoRerank`, `TestRunUniformHorizon` |
| Merged writes | `run.go:111-115`, `:154-156`, `:317` | `TestRunWriteBranches` (own, above, below the threshold), `TestRunSweepsOnGapDays` (pruned target) |
| Scoring | `run.go:182-197`, `:222-227` | `TestExportedMetricsKnownValues`, `TestRunMergedEvidence`, `TestRunPrunedEvidence`, `TestRunTopFiveScored` |
| Aggregates and the age table | `run.go:25-28`, `:199-208`, `:228-250`; `report.go:26-29`, `:101-122` | `TestRunAgeBuckets`, `TestRunAgeWeighting`, `TestWriteTable` (`0.667±0.471`) |
| Store columns | `run.go:219`, `:254-270`; `report.go:84-99` | `TestRunStoreColumns`, `TestWriteTable` |
| Report | `report.go:63-136` | `TestWriteTable` (header lines incl. line 6, columns, labels, formats), `TestWriteTableReturnsWriteError` |
| Caption | `report.go:16`, `:67` | `TestWriteTable` (line 2, once) |
| Deterministic output | `run.go` (no goroutine, no wall clock), `vectors.go:65`, `locomo.go:177`, `report.go` (arm order from `arms`) | `TestRunTwiceSameBytes`; grep in this report (wall clock does not matter) |
| Command surface | `main.go:61-105` | `TestFlags` (`-fetch -embed`, `-k 10`, positional arguments) |
| Not gated, and the synthetic eval unchanged | No CI or baseline file added; `eval/export.go` only adds wrappers | `git diff` checks in this report; package times 2.1 s and 2.2 s. Gate output identical: not verified here (W1). |

### Issues by priority

**CRITICAL**: none.

**WARNING**

- **W1. verify.md lacks the records that tasks 9.2, 9.3 and 9.4 call for.** Location: tasks.md:69-78 asks for them in verify.md, and before this report it held only "LoCoMo run". This report now records the 9.2 package times and the file proofs of 9.3. Still missing: the main-against-branch `--ci` diff (9.3, D13 "Gate output"), the wall time of `go test -race ./eval/` on `main` (9.3, D13 "Time"), and the branch's A/B/C table (9.4; `CLAUDE.md` requires it for an eval change). Recommendation: paste the branch's `go run ./cmd/eval --ci` table into verify.md, with the date and result of the main-against-branch comparison. If `main`'s `./eval` time was never taken, say "not recorded" instead of leaving 9.3 to read as done. Resolved in this commit: the 9.2 to 9.4 records are in "Records for tasks 9.2 to 9.4" above.
- **W2. The D4 amendment is not carried through the rest of the artifacts.** design.md:278-288 (the `Stats` sketch has no `DanglingDates`), design.md:663-666 (D10's `pinned` has no `DanglingDates: 16`), design.md:737 (D11 says `TestLoadSessionsAndDates` makes "a date without a session" an error) and tasks.md:21 (task 2.4's proof says the same). The code and the test follow the new rule; these four texts follow the old one. Recommendation: amend the four, each with a pointer to the D4 note of 2026-12-01. No code change. Resolved in this commit: design.md (the Stats sketch, the D10 pinned literal, the D11 test row) and tasks.md line 21 now carry `DanglingDates` and the skip rule.
- **W3. The spec says `-fetch` calls `Load`; the code calls `Verify`.** spec.md:71-73 ("`-fetch`, `-embed` and a run MUST each call it"). `cmd/eval-locomo/main.go:123` calls `locomo.Verify` (`eval/locomo/locomo.go:95-98`), added in `d0ea3b0` and not described in D3 or D10. The intent holds: `-fetch` checks only the size and sha256, and never runs the self-check. Recommendation: before `/opsx:archive` syncs the spec, reword it, for example "`-fetch` MUST check the file with `locomo.Verify`, which reads and hashes as `Load` does without parsing", and add one line to D3. Resolved in this commit: spec.md and design.md D3 and the self-check say `-fetch` calls `locomo.Verify` (size and sha256 only).

**SUGGESTION**

- **S1.** README.md:156 says "16 date keys with no session are skipped and counted" but not that this rule was added after the first `-embed` stopped in `Load`, before any arm ran. Add that clause, with a pointer to design.md D4, so that a reader of the README alone knows that one loader rule was amended after the pre-registration.
- **S2.** The refusal of a qa item whose category is not 1 to 5 (`eval/locomo/locomo.go:220-222`) has no test; tasks.md:23 notes it. Add one case to `TestLoadSessionsAndDates`'s table or a test of its own.
- **S3.** `session_01` and `session_1` (and the matching date keys) map to the same number (`locomo.go:155-165`), so the later key silently replaces the earlier one. On the pinned file, the self-check would catch this through `Sessions` and `Turns`, and it passed. Refuse a session number with a leading zero, or a number seen twice.
- **S4.** `TestWriteTable` accepts any `n/a (<count> pairs)` cell (eval/locomo/run_test.go:836-842), while D11 (design.md:759) says it asserts `n/a (0 pairs)` for an empty bucket. Assert the fixture's empty `age>63d` cell exactly.

### Not verified

- "Gate output identical" (spec, "Not gated"). It was not re-run here, as the brief asked. The orchestrator's comparison predates `b4ae4b8` and is not recorded in a file (W1).
- Whether the fixture shares any text with the benchmark. Its names and texts are invented, and `img_url` points at `example.com`. The data file was not opened.
- Where the 16 dangling dates fall in time. Not needed for the integrity conclusion above.
- CI: the branch is not pushed.

### Overall decision

- [ ] ✅ PASS — ready to proceed via /opsx:continue to the finalize artifact, then /opsx:archive
- [x] ⚠️ PASS WITH WARNINGS — can proceed but note: `three warnings (W1 to W3), all in artifacts; none changes code or a number`
- [ ] ❌ FAIL — return to the failed artifact, fix, then re-run verify

No critical issues. 3 warnings resolved in the same commit. Ready for archive.

**Next step**: fix W1 to W3 in verify.md, design.md, tasks.md and spec.md (text only). Commit those with `tasks.md`, `apply.md` and this file. Then run `/opsx:continue` to push and open the PR, and `/opsx:archive` on the same branch.
