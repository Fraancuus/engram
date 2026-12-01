# Apply Receipt

**Change**: `eval-external-benchmark`
**Iteration**: `1`
**Applied at**: `2026-11-22 11:04` to `2026-12-01 16:40` (build and reviews on 2026-11-22; the loader amendment, the one real run and the docs on 2026-12-01)
**Executor**: `subagent-driven-development`. By the commit trailers: Sonnet implemented groups 1 to 6 and the review fix round `d0ea3b0`, Haiku group 7, and the session model (Claude Fable 5.2) made the review rulings, the loader amendment, the run record and the docs.

---

## Workspace

- **Worktree**: none. The main checkout.
- **Branch**: `feat/eval-external-benchmark`, merge base with `origin/main` `9bd4192`; `origin/main` was merged in at `f76de8a`. Not pushed; no upstream is set.

---

## Commits

- **Range**: `7889466..b578265`
- **Count**: `23` (`git log --oneline origin/main..HEAD`)

| Group | Commits |
|---|---|
| Planning | `7889466` (brainstorm, proposal, design, spec, tasks), `9a9370f` (plan, visual plan), `c6f1111` (plan review answers) |
| 1. `eval/export.go` | `ceaec27` |
| 2. Loader | `ae643a2` |
| 3. Vector cache | `b1e756f` |
| 4. Replay and scoring | `26e029f` |
| 5. Report | `e107550`, `e3f641c` |
| 6. `cmd/eval-locomo` | `e8dfc30` |
| 7. `.gitignore` | `1e3d028` |
| Merge, ticks | `f76de8a` (merge of `origin/main`), `2ddbc14` (ticks groups 1 to 7) |
| 8. Review fixes | `d0ea3b0` (gaps the branch review found), `9ee3d13` (`GOAMD64` and the Go version on the settings line; the dedup path named in design.md), `de42538` (spec requirement length) |
| 9. Ticks | `9d2f124` (ticks groups 8 and 9) |
| 10. The run | `bd9a30a` (record of the embed step that stopped in `Load`, 2026-11-22), `b4ae4b8` (loader amendment, 2026-12-01), `c0f3d38` (the run's output) |
| 11. Docs | `f39a07a` (README, `CLAUDE.md`, PRD, the run record in verify.md, one design risk), `b0e2e08` (test asked for by the re-review of `b4ae4b8`), `b578265` (README after `scoping-ux`) |

Not committed when this was written: the 10.6 wording in tasks.md (marked not triggered), this file and the verification report in verify.md.

---

## Tasks

- **Completed**: `44 of 44` checkboxes in tasks.md are `- [x]`.
- **Remaining**: none. 10.6 is conditional and was not triggered: no defect found after the run changed a number, so there is no `results/locomo-run-2.txt`.

---

## What was built

1. `eval/export.go`: seven one-line exported wrappers: `PrecisionAt`, `RecallAt`, `NDCGAt`, `ReciprocalRank`, `Aggregate`, `SweepGrace`, `SweepHardFloor`. No existing file of package `eval` was edited.
2. `eval/locomo/locomo.go`: `Load` (reads at most `size + 1` bytes, refuses a wrong size or sha256 before parsing), the content string, UTC dates, session order by time then number, the seven evidence rules of D4, and `Stats`. `testdata/tiny.json` is hand-written.
3. `eval/locomo/vectors.go`: `Texts`, `Embed` (one call per text, in sorted order), `WriteCache` through a temporary file and a rename, and `ReadCache` with the header check. Keys are the sha256 of each text; the file holds no text.
4. `eval/locomo/run.go`: one pipeline per arm and conversation that mirrors `buildArm`; the replay on UTC days with one sweep at the end of each day, gap days included; questions on the last day, after its sessions and before its sweep, at k 5 with no rerank; strict scoring, the age buckets with 1/n weights, and the store columns.
5. `eval/locomo/report.go`: `WriteTable`: title, caption, header lines, arm table, merged-evidence line, age table, per-conversation table.
6. `cmd/eval-locomo/main.go`: `-fetch`, `-embed`, `-dir`, the pin, the loader self-check and `TEI_URL`. It is the only new non-test file that imports `inference`.
7. `.gitignore`: `locomo10.json`, `vectors.json` and `eval-locomo-*.tmp`, unanchored.
8. Reviews: `reviewer` (Opus), `security-auditor` (Fable) and a skeptic pass (Opus). None filed a critical finding. The fixes are in `d0ea3b0` and `9ee3d13`.
9. Gates before the run. See "Evidence".
10. One run, 2026-12-01. Its facts and the prediction outcomes are in verify.md, section "LoCoMo run".
11. Docs: the README subsection "External check: LoCoMo (not gated)", two lines in the `CLAUDE.md` repo map, one clause in `docs/engram-prd-v1.md` section 10 item 4. `scoping-ux` (Opus) on the README found nothing blocking; its five wording findings were applied in `b578265`.

---

## Deviations from the plan

- **`WriteTable` returns an error** (`e3f641c`). plan.md:2591 and :2604 give it no error return. It now returns the first error its writer gave, so a cut-off report is not taken for a whole one. design.md D9 (design.md:605) says so; `TestWriteTableReturnsWriteError` covers it.
- **The settings line prints `GOAMD64` and the Go version** (`9ee3d13`). Franco ruled this at the branch review, before any run, because at `GOAMD64=v3` the compiler fuses the cosine's multiply-add. design.md D9 and the spec's Report requirement were updated; plan.md was not.
- **`-fetch` checks the file with `locomo.Verify`, not `Load`** (`d0ea3b0`). `Verify` reads and hashes the same way but does not parse, so a loader defect cannot trigger a second download. `TestFetchKeepsUnparsableButPinnedFile` covers it. The spec text still names `Load`; see verify.md, warning W3.
- **The loader rule was amended** (`b4ae4b8`). On 2026-11-22, `-embed` stopped in `Load` on `conv-26`: 16 keys `session_<n>_date_time` have no `session_<n>`. No arm had run. Franco answered "continue" on 2026-12-01. The new rule skips such a key and counts it in `Stats.DanglingDates`; its value is never read. The expected `Stats` gained `DanglingDates: 16`, and report line 6 prints the count. Recorded in design.md D4 and in the note under task 10.1.
- **TDD order not strict in `b4ae4b8`**. The rule and its test `TestLoadSkipsDanglingDates` landed in one commit, with no separate RED step. The Haiku re-review of that commit asked for one more test, added in `b0e2e08` (`TestLoadOnlyDanglingDatesHasNoSession`).
- **The embed-stop stderr was renamed** (`c0f3d38`). `bd9a30a` had saved it as `results/locomo-run-stderr.txt`, the path the plan reserves for the run's stderr. `c0f3d38` moved it to `results/locomo-embed-stop-stderr.txt`, so the run's empty stderr did not replace it. The D4 note points to the new name.
- **Embed wall time** was read from the file timestamps of the captured stderr: about 2 min 15 s, compile included. It was not timed directly (the note on task 10.3).
- plan.md was not updated for any of these. It stays the record of what was planned.

---

## Evidence gathered during apply

Gate results on HEAD `b578265`, 2026-12-01, as run by the orchestrator:

- `go build ./...`: ok.
- `go test -race -coverprofile=cover.out ./...`: 11 packages ok. `./eval` took 360.4 s. Coverage: `eval/locomo` 93.2%, `cmd/eval-locomo` 84.0%.
- `golangci-lint run ./...`: 0 issues.
- `go run ./cmd/eval --ci`: "eval gate passed"; type-aware precision@5 0.179. Its output was found equal to `main`'s, timing columns removed, earlier on this branch, before `b4ae4b8`. No file of the synthetic eval changed after that.
- `openspec validate eval-external-benchmark --strict`: valid.
- Integration tests: not run. The change touches none of `neo4j/`, `mcp/`, `sweep/`, `schema/` or `cmd/engramd/`.

Re-run by the verifier on the same HEAD:

- `go test -race -count=1 ./eval/locomo ./cmd/eval-locomo`: ok, 2.1 s and 2.2 s.
- `go vet ./eval/... ./cmd/eval-locomo/`: ok. `gofmt -l eval cmd`: nothing.
- `gitleaks git --log-opts="origin/main..HEAD"`: 22 commits scanned, no leaks.

---

## Next step

Read the verification report appended to verify.md. Then run `/opsx:continue` to push and open the PR, and `/opsx:archive` on this branch.
