# Eval External Benchmark Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development to implement this plan task-by-task, with superpowers:test-driven-development inside each task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A second binary, `cmd/eval-locomo`, replays LoCoMo's ten conversations under the eval's three forgetting policies on virtual time and prints a report that is not gated, while the synthetic eval, its gate and its output stay as they are.

**Architecture:** `eval/export.go` exports four metric functions, the aggregate helper and the two sweep constants as one-line wrappers; it is the only addition to package `eval`. A new package `eval/locomo` holds the loader with its sha256 check, the vector cache keyed by the sha256 of each text, the replay (a fresh `mcp.Tools` over `mock.MemStore` per conversation and arm, one sweep at the end of every UTC day, the questions after the last session) and the text report. `cmd/eval-locomo` wires `-fetch`, `-embed` and the run by hand in `main`, and is the only new file that imports `inference`.

**Tech Stack:** Go 1.26, standard library only (`crypto/sha256`, `encoding/json`, `net/http`, `text/tabwriter`; `net/http/httptest` in tests). No new dependency.

**Spec:** `openspec/changes/eval-external-benchmark/design.md` (D1 to D14 and "Fixed before the first run"), the delta spec `openspec/changes/eval-external-benchmark/specs/eval-external-check/spec.md`, and `tasks.md` and `proposal.md` in the same directory. "Task N" below is group N of `tasks.md`.

**Plan review, 2026-11-22.** Franco chose the recommended option for each open question of design.md and "Apply with my answers above": build this cut version; fetch through the Go flag `-fetch`; keep the thresholds 0.05 and 319 ± 10%; score a merged evidence turn as a miss; commit the README table and the recorded output with the attribution and no data text. Nothing in "Fixed before the first run" changed. Where Tasks 10 and 11 describe an alternative for uncommitted results, it does not apply.

## Global Constraints

- **The integrity rule, above every other line of this plan.** The change is an experiment whose design is fixed before its one run. Until Franco has approved the design and Task 10 is reached, nobody downloads `locomo10.json`, nobody embeds its text and nobody runs an arm on it. Tasks 1 to 9 use only `eval/locomo/testdata/tiny.json` and vectors set in test code. Before Task 10, do not run `go run ./cmd/eval-locomo` in any mode, do not look for the data file on the machine, and do not compute any score for a real benchmark question. If a step would produce such a number, stop, do not look at it, and report.
- Branch `feat/eval-external-benchmark`. Confirm with `git branch --show-current` before the first edit. Stage files by name. Never push, rebase, amend or switch branch.
- Edited existing files: `.gitignore` (Task 7), and after the run `README.md`, `CLAUDE.md` and `docs/engram-prd-v1.md` (Task 11). Nothing else that exists is edited: no existing file of package `eval`, nothing under `cmd/eval/`, not `eval/baseline.json`, `mcp/`, `mock/`, `sweep/`, `neo4j/`, `inference/`, `schema/`, `.github/workflows/` or `go.mod`. If a step seems to need that, stop and report.
- Among the new files, only `cmd/eval-locomo/main.go` imports `inference`.
- No benchmark text anywhere: not in a fixture, a test, a doc, an error, a log line or a recorded output. Dates, dialog ids, counts and hashes may be quoted. The fixture is hand-written with invented speakers (Ana, Ben) and invented sentences.
- No wall-clock read in `eval/locomo/` or `cmd/eval-locomo/`: `grep -rnE 'time\.(Now|Since|Until)' eval/locomo/ cmd/eval-locomo/` prints nothing. Every virtual instant comes from the session dates.
- RED means an assertion fails against code that compiles, not a compile error. Each task stubs its new names first for that reason.
- Each new package's tests finish in under 5 seconds under `-race` (dry run on the fixture: `eval/locomo` about 2.1 s, `cmd/eval-locomo` about 2.3 s, under `-race`, as `go test` reports them). Every test passes its own `t.TempDir()`; only `TestFetchDefaultDir` reaches the default data directory, through the variable `os.UserCacheDir` reads (`LocalAppData` on Windows, `HOME` on macOS, `XDG_CACHE_HOME` elsewhere), set with `t.Setenv` to a temporary directory.
- Memory on the dev machine is short: run one `go test` at a time, only the packages a step names, and never `./eval` except in Task 1 Step 6, which selects no test, and in Task 9.
- After every edit, `gofmt -l` on the package prints nothing. Write files with LF line endings (the Write and Edit tools; no shell redirect that converts them).
- Run `graphify update .` after each task that changes Go code.
- Commit messages end with a blank line and `Co-Authored-By:` for the model that writes the commit.
- Do not edit `design.md`, `tasks.md`, `proposal.md`, the delta spec or anything under `openspec/changes/archive/`.

## Review Focus

The places most likely to be wrong, each pinned by a named test in the task that owns the code:

1. **Day arithmetic, and a clock that never goes back.** A sweep at the end of every UTC day, gap days included, at `first + (d+1)×24h`, which is also the start of day `d+1`. Task 4: `TestRunSweepsOnGapDays` (a near-duplicate on day 40; at 23:59:59 on day 30, before that day's sweep; at 00:00:00 on day 31, the instant of that sweep; and the clock after the replay equals the end of the last day) and `TestSweepGraceBoundary` (idle exactly 30 days kept, 30 days and 1 s deleted under type-aware).
2. **The questions come after the last day's sessions and before its sweep.** Task 4: `TestRunQuestionsBeforeLastSweep` (a recall that refreshes a strong neighbour keeps it through the last sweep; without the question the sweep deletes it), `TestRunSoftThresholdBoundary`, and `TestRunWriteBranches` (last access still equals the session time).
3. **The strict relevant set and its placeholder.** Task 4: `TestRunMergedEvidence` (the set is exactly `{merged:D1:2}`) and `TestRunPrunedEvidence` (the set is exactly the pruned memory's own store id).
4. **The 1/n weighting and the bucket edges at exactly 9 and 63 days.** Task 4: `TestRunAgeWeighting` (0.625 over 5 pairs) and `TestRunAgeBuckets` (pairs 1, 2, 1).
5. **Determinism of the output.** Task 5: `TestRunTwiceSameBytes`, and the wall-clock grep of Task 5 Step 6 and Task 6 Step 6.
6. **The cache refusing a stale header.** Task 3: `TestReadCacheRefusesStale` (each field by name with both values; a short vector; a missing file naming `-embed`).
7. **The fetch refusing wrong bytes and leaving no partial file.** Task 6: `TestFetchRefusesWrongBytes` (wrong bytes, one byte too many, a 404; the directory stays empty) and `TestFetchAcceptsPinnedBytes` (no `eval-locomo-*.tmp` left).
8. **No text in errors.** Task 4: `TestRunRefusesMissingVector`; Task 3: `TestEmbedOnePerCall` ("wrong width refused by index") and `TestCacheRoundTrip`; Task 6: `TestEmbedThenRun` (stdout, stderr and `vectors.json`).
9. **The fixed settings of the pipeline.** Task 4: `TestRunUniformHorizon` (uniform's model: evidence aged 40 days returned by none and uniform and a miss under type-aware; aged 70 days returned by none and a miss under uniform), `TestRunBlendOrderNoRerank` (no rerank: the blend's order, where a cosine rerank would differ), `TestRunTopFiveScored` (k 5: five of six retrievable memories returned and scored), `TestSweepGraceBoundary` (two prunable turns, one sweep deletes both, so the batch is not 1) and `TestRunSameInstantByNumber` (two sessions at one instant written in order of their number).
10. **The printed report.** Task 5: `TestWriteTable` asserts the store cells of each arm row, one mean±std over a conversation with more than one question, the merged-evidence line word for word, a six-decimal age cell with its pair count, the arm labels and order in the arm and age tables, and the order of the sections.
11. **Checked by eye, not by a test.** The pinned constants of `cmd/eval-locomo/main.go`: `dataURL`, `dataSHA256` and `dataSize` against design.md D3, and the expected `Stats` of `pinned` against D4. A test would only repeat them. Also checked by review: `Run` looks up every vector before it starts any replay (`vectors` is called for every conversation before the first `replay`); `TestRunRefusesMissingVector` sees only the error and that no results come back.

In the dry run each of these mutations of `run.go` made its pinning test fail: `<` instead of `<=` at 9 days and at 63 days (`TestRunAgeBuckets`); the sweep one second before the day's end (`TestRunSweepsOnGapDays`); sessions played one day late (`TestRunWriteBranches`, `TestRunSweepsOnGapDays`); weight 1 instead of 1/n (`TestRunAgeWeighting`); the merge target's id instead of the placeholder (`TestRunMergedEvidence`); `Within30` strict (`TestRunStoreColumns`); the last sweep before the questions, with the clock at the end of the day (`TestRunQuestionsBeforeLastSweep`, `TestRunSoftThresholdBoundary`, `TestRunWriteBranches`), with the clock set back to the latest session (`TestRunQuestionsBeforeLastSweep`, `TestRunSweepsOnGapDays`), and with the clock also set forward again afterwards (`TestRunQuestionsBeforeLastSweep` alone).

The final edit of the plan ran these mutations one at a time, each against the test named, and each failed it: uniform's model swapped for `engram.NullDecay{}` (`TestRunUniformHorizon`: "uniform: evidence D1:1 (memory "m000001") returned true, want false") and for `engram.TypeAwareDecay{}` ("uniform: evidence D2:1 (memory "m000002") returned false, want true"); `mcp.WithoutRerank()` removed (`TestRunBlendOrderNoRerank`: "type-aware: results [m000001 m000002], want [m000002 m000001]"); `k := 10` in `replay` (`TestRunTopFiveScored`: "6 memories stored, 6 returned; want 6 and 5"); the four metrics at k 10 in `score` ("precision@5 0.5"); a sweep batch of 1 (`TestSweepGraceBoundary`: "type-aware: 1 memories after the sweep at 30 days and 1 s idle, want 0"); the session tie-break reversed in `locomo.go` (`TestRunSameInstantByNumber`: "own map[D1:1:m000002 D2:1:m000001]"); a `write` that stores nothing (`TestRunQuestionsAfterLastSession`: "own map[], ids [[] [] []]"; the test without its non-empty check passed this mutation); and in `report.go`, the merged turns printed in place of the merged evidence, `pruned` printed as 0, the pair counts not summed over conversations, the age rows in reverse order, and the merged-evidence line moved after the age table (`TestWriteTable` each time). Dropping the session tie-break changes nothing and passes: `parse` appends sessions in number order and the sort is stable.

## Deviations from the design, disclosed

Each was found while building the change in a scratch copy. None changes a choice of "Fixed before the first run".

1. D5: "An error names the text's index, never the text." `Embed` prints the 0-based index (`embed text index 3 of 5`) and wraps the embedder's error with `%w`. `inference.Client` errors carry no text (`inference/client.go:57-91`); the test fakes' errors carry none either.
2. D11: "Vectors are hand-made and 3-dimensional, set in test code." The replay tests list theirs by hand with the cosines in comments. For the fixture's 14 texts, `fixtureVectors` (and `spiralEmbedder` in `main_test.go`) place them on a golden-angle spiral in sorted order; the `apart` helper asserts the below-0.85 rule on them, and it held.
3. `TestRunTwiceSameBytes` also fails on an empty report; against the stub, two empty reports would compare equal.

---

### Task 1: Package `eval`: the export file

**Files:**
- Create: `eval/export.go`
- Create: `eval/locomo/locomo.go` (package clause and doc comment only; Task 2 fills it)
- Test: `eval/locomo/run_test.go`

**Interfaces:**
- Consumes: `precisionAt`, `recallAt`, `ndcgAt`, `reciprocalRank` (`eval/metrics.go:24`, `:34`, `:43`, `:62`), `aggregate(xs []float64) Stats` (`:77`), `Stats{Mean, Std}` (`:73`), `sweepGrace = 30 * 24 * time.Hour` and `sweepHardFloor = 0.02` (`eval/arm.go:18-19`).
- Produces: `eval.PrecisionAt`, `eval.RecallAt`, `eval.NDCGAt`, `eval.ReciprocalRank`, each `func(ret []string, rel map[string]bool, k int) float64`; `eval.Aggregate(xs []float64) eval.Stats`; `eval.SweepGrace` (a `time.Duration`, 720h) and `eval.SweepHardFloor` (untyped, 0.02). The package `github.com/Fraancuus/engram/eval/locomo` exists.

- [ ] **Step 1: Stub the exports and the new package**

`eval/export.go`, behaviour wrong on purpose:

```go
package eval

import "time"

// Exported for eval/locomo, so that the external check scores with the same definitions.

// PrecisionAt is the fraction of the top k results that are relevant.
func PrecisionAt(ret []string, rel map[string]bool, k int) float64 { return 0 }

// RecallAt is the fraction of relevant items found in the top k results.
func RecallAt(ret []string, rel map[string]bool, k int) float64 { return 0 }

// NDCGAt is binary-gain nDCG over the top k results.
func NDCGAt(ret []string, rel map[string]bool, k int) float64 { return 0 }

// ReciprocalRank is 1/rank of the first relevant result in the top k, or 0.
func ReciprocalRank(ret []string, rel map[string]bool, k int) float64 { return 0 }

// Aggregate returns the mean and sample (n-1) standard deviation of xs.
func Aggregate(xs []float64) Stats { return Stats{} }

// SweepGrace and SweepHardFloor are the sweep settings every eval arm uses.
const (
	SweepGrace     time.Duration = 0
	SweepHardFloor               = 0.0
)
```

`eval/locomo/locomo.go`:

```go
// Package locomo is the LoCoMo external check: it loads the pinned benchmark file, reads its
// vector cache, replays each conversation under the eval's three decay models on virtual time,
// and scores recall against the benchmark's evidence labels. It is not gated.
package locomo
```

Run: `go build ./... && go vet ./eval/ ./eval/locomo/`
Expected: no output.

- [ ] **Step 2: Write the failing test**

`eval/locomo/run_test.go`:

```go
package locomo

import (
	"math"
	"testing"
	"time"

	"github.com/Fraancuus/engram/eval"
)

// TestExportedMetricsKnownValues checks the eval-harness known values through the wrappers
// eval/export.go adds, so both tables score with one definition of each metric.
func TestExportedMetricsKnownValues(t *testing.T) {
	t.Parallel()
	ret := []string{"a", "x", "b", "y", "z"}
	rel := map[string]bool{"a": true, "b": true, "c": true}
	if got := eval.PrecisionAt(ret, rel, 5); math.Abs(got-0.4) > 1e-9 {
		t.Errorf("PrecisionAt = %v, want 0.4", got)
	}
	if got := eval.RecallAt(ret, rel, 5); math.Abs(got-0.6667) > 1e-4 {
		t.Errorf("RecallAt = %v, want 0.6667", got)
	}
	if got := eval.ReciprocalRank(ret, rel, 5); got != 1 {
		t.Errorf("ReciprocalRank = %v, want 1", got)
	}
	want := (1 + 1/math.Log2(4)) / (1 + 1/math.Log2(3) + 1/math.Log2(4))
	if got := eval.NDCGAt(ret, rel, 5); math.Abs(got-want) > 1e-9 {
		t.Errorf("NDCGAt = %v, want %v", got, want)
	}
	if s := eval.Aggregate([]float64{1, 2, 3}); s.Mean != 2 || math.Abs(s.Std-1) > 1e-9 {
		t.Errorf("Aggregate([1 2 3]) = %+v, want mean 2, std 1", s)
	}
	if eval.SweepGrace != 720*time.Hour || eval.SweepHardFloor != 0.02 {
		t.Errorf("SweepGrace %v, SweepHardFloor %v, want 720h0m0s and 0.02", eval.SweepGrace, eval.SweepHardFloor)
	}
}
```

- [ ] **Step 3: Run it and see the assertions fail**

Run: `go test -race -count=1 -run TestExportedMetricsKnownValues ./eval/locomo/`
Expected: FAIL, with these six lines:

```
run_test.go:18: PrecisionAt = 0, want 0.4
run_test.go:21: RecallAt = 0, want 0.6667
run_test.go:24: ReciprocalRank = 0, want 1
run_test.go:28: NDCGAt = 0, want 0.7039180890341348
run_test.go:31: Aggregate([1 2 3]) = {Mean:0 Std:0}, want mean 2, std 1
run_test.go:34: SweepGrace 0s, SweepHardFloor 0, want 720h0m0s and 0.02
```

- [ ] **Step 4: Write the real `eval/export.go`**

Replace the stub with the wrappers of design.md D2, the file as D2 gives it (`ReciprocalRank` on three lines, because `gofmt` keeps a one-line function body only within 100 columns):

```go
package eval

// Exported for eval/locomo, so that the external check scores with the same definitions.

// PrecisionAt is the fraction of the top k results that are relevant.
func PrecisionAt(ret []string, rel map[string]bool, k int) float64 { return precisionAt(ret, rel, k) }

// RecallAt is the fraction of relevant items found in the top k results.
func RecallAt(ret []string, rel map[string]bool, k int) float64 { return recallAt(ret, rel, k) }

// NDCGAt is binary-gain nDCG over the top k results.
func NDCGAt(ret []string, rel map[string]bool, k int) float64 { return ndcgAt(ret, rel, k) }

// ReciprocalRank is 1/rank of the first relevant result in the top k, or 0.
func ReciprocalRank(ret []string, rel map[string]bool, k int) float64 {
	return reciprocalRank(ret, rel, k)
}

// Aggregate returns the mean and sample (n-1) standard deviation of xs.
func Aggregate(xs []float64) Stats { return aggregate(xs) }

// SweepGrace and SweepHardFloor are the sweep settings every eval arm uses.
const (
	SweepGrace     = sweepGrace
	SweepHardFloor = sweepHardFloor
)
```

- [ ] **Step 5: Run it and see it pass**

Run: `go test -race -count=1 -run TestExportedMetricsKnownValues -v ./eval/locomo/ && gofmt -l eval/ && go vet ./eval/ ./eval/locomo/`
Expected: `--- PASS: TestExportedMetricsKnownValues`, `ok  	github.com/Fraancuus/engram/eval/locomo`, and nothing from `gofmt` or `vet`.

- [ ] **Step 6: Package `eval` builds with the new file under `-race`**

Run: `go test -race -count=1 -run 'TestExported' ./eval/`
Expected: `ok  	github.com/Fraancuus/engram/eval	... [no tests to run]`. This selects no test, so it takes seconds, not the package's minutes. It shows that package `eval` compiles and links under `-race` with `eval/export.go`. That no test lands in package `eval` is shown by the `--stat` of Task 9 Step 3, which lists only added files; the full `go test -race ./eval/` runs in Task 9.

- [ ] **Step 7: Commit, then check the synthetic path is untouched**

```bash
graphify update .
git add eval/export.go eval/locomo/locomo.go eval/locomo/run_test.go
git commit -m "feat(eval): export the metrics and sweep settings for the external check"
git diff --diff-filter=MDR --name-only origin/main...HEAD -- eval cmd/eval
```

Expected: the last command prints nothing.

---

### Task 2: `eval/locomo`: the loader

**Files:**
- Modify: `eval/locomo/locomo.go` (replace the whole file)
- Create: `eval/locomo/testdata/tiny.json`
- Test: `eval/locomo/locomo_test.go`

**Interfaces:**
- Consumes: nothing from Task 1 except the package.
- Produces: `Turn{ID, Content string}`, `Session{N int; At time.Time; Turns []Turn}`, `Question{Text string; Category int; Evidence []string}`, `Conversation{ID string; Sessions []Session; Questions []Question}`, `Stats{Conversations, Sessions, Turns, Captioned, Questions, Category5, Category1To4, NoEvidence, Scored, Repaired, Dropped int}`, `func Load(path, wantSHA string, size int64) ([]Conversation, Stats, error)`, and the unexported `evidence(entries []string, turns map[string]bool, st *Stats) []string`. Test helpers later tasks use: `fixturePath`, `fixtureStats`, `fixture(t) (path, sha string, size int64)`, `writeData(t, body []byte) (path, sha string, size int64)`, `loadFixture(t) ([]Conversation, Stats)`.

- [ ] **Step 1: Stub the types and `Load`**

Replace `eval/locomo/locomo.go`:

```go
// Package locomo is the LoCoMo external check: it loads the pinned benchmark file, reads its
// vector cache, replays each conversation under the eval's three decay models on virtual time,
// and scores recall against the benchmark's evidence labels. It is not gated.
package locomo

import "time"

// Turn is one dialog turn: one memory.
type Turn struct {
	ID      string // dia_id, e.g. "D3:12"
	Content string // the benchmark's own retrieval string
}

// Session is one dated session of a conversation.
type Session struct {
	N     int       // the n of session_<n>
	At    time.Time // session_<n>_date_time, read as UTC
	Turns []Turn    // in file order
}

// Question is one scored question.
type Question struct {
	Text     string
	Category int      // 1 to 4
	Evidence []string // distinct normalised dia ids, at least one, in first-seen order
}

// Conversation is one LoCoMo sample: one namespace, one independent replay.
type Conversation struct {
	ID        string     // sample_id, used as the namespace
	Sessions  []Session  // sorted by At, then N
	Questions []Question // scored questions, in file order
}

// Stats counts what Load read, skipped, repaired and dropped.
type Stats struct {
	Conversations, Sessions, Turns int
	Captioned                      int // turns with a blip_caption key
	Questions                      int // every qa item
	Category5                      int // skipped: adversarial
	Category1To4                   int
	NoEvidence                     int // categories 1 to 4, skipped: no evidence id left
	Scored                         int
	Repaired                       int // evidence ids changed by a rule below that then match a turn
	Dropped                        int // evidence ids that match no turn
}

// Load reads the LoCoMo file at path, at most size+1 bytes. It refuses the file unless it is
// at most size bytes and its sha256 is wantSHA, then parses the same bytes and returns its
// conversations and the counts of what it read.
func Load(path, wantSHA string, size int64) ([]Conversation, Stats, error) {
	return nil, Stats{}, nil
}

// evidence normalises one question's evidence entries against the conversation's turn ids
// and counts repairs and drops in st.
func evidence(entries []string, turns map[string]bool, st *Stats) []string {
	return nil
}
```

- [ ] **Step 2: Write the fixture by hand**

`eval/locomo/testdata/tiny.json`, in the benchmark's JSON shape, with invented speakers and sentences. It is never an excerpt of the benchmark. It holds: two conversations; a turn with `blip_caption`, `img_url`, `query` and `re-download`; sessions 1 and 2 of `conv-a` on one day, numbers and times in opposite order; a gap of 48 days between `conv-a`'s sessions of 3 March and 20 April 2023; a category 5 question with `adversarial_answer`; a category 3 question with empty evidence; a numeric `answer`; the evidence entries `D1:1; D2:2`, `D1:2 D2:1`, `D:2:1`, `D2:01`, `D` and `D9:9`. Its hand count is `fixtureStats` in Step 3.

```json
[
  {
    "qa": [
      {"question": "What did Ana and Ben talk about first?", "answer": "the hike", "evidence": ["D1:1; D2:2", "D1:2 D2:1"], "category": 1},
      {"question": "In which year did Ana hike?", "answer": 2023, "evidence": ["D:2:1", "D2:01"], "category": 2},
      {"question": "Where did Ben's sister move?", "answer": "Lisbon", "evidence": ["D", "D9:9", "D3:2"], "category": 4},
      {"question": "Where did Ana's sister move?", "adversarial_answer": "Porto", "evidence": ["D:2:1", "D9:9"], "category": 5},
      {"question": "Why does Ben like his boots?", "answer": "comfort", "evidence": [], "category": 3}
    ],
    "conversation": {
      "speaker_a": "Ana",
      "speaker_b": "Ben",
      "session_1_date_time": "8:00 pm on 3 March, 2023",
      "session_1": [
        {"speaker": "Ana", "dia_id": "D1:1", "text": "Hi Ben!"},
        {"speaker": "Ben", "dia_id": "D1:2", "text": "Hello Ana, how was the hike?"}
      ],
      "session_2_date_time": "8:00 am on 3 March, 2023",
      "session_2": [
        {"speaker": "Ana", "dia_id": "D2:1", "text": "The trail was muddy but fun."},
        {"speaker": "Ben", "dia_id": "D2:2", "text": "I bought new boots yesterday."}
      ],
      "session_3_date_time": "9:15 am on 20 April, 2023",
      "session_3": [
        {"speaker": "Ana", "dia_id": "D3:1", "text": "Hi Ben!"},
        {"speaker": "Ben", "dia_id": "D3:2", "text": "My sister moved to Lisbon."}
      ]
    },
    "event_summary": {},
    "observation": {},
    "session_summary": {},
    "sample_id": "conv-a"
  },
  {
    "qa": [
      {"question": "What did Ana share with Ben?", "answer": "a photo of a red kite", "evidence": ["D1:1"], "category": 4},
      {"question": "Where did Ben fly the kite?", "answer": "at the beach", "evidence": ["D2:1", "D1:2"], "category": 1}
    ],
    "conversation": {
      "speaker_a": "Ana",
      "speaker_b": "Ben",
      "session_1_date_time": "10:30 am on 1 June, 2023",
      "session_1": [
        {"speaker": "Ana", "dia_id": "D1:1", "text": "Hi Ben!", "img_url": ["https://example.com/kite.jpg"], "blip_caption": "a photo of a red kite", "query": "red kite", "re-download": true},
        {"speaker": "Ben", "dia_id": "D1:2", "text": "What a bright kite."}
      ],
      "session_2_date_time": "4:45 pm on 5 June, 2023",
      "session_2": [
        {"speaker": "Ben", "dia_id": "D2:1", "text": "I flew it at the beach."},
        {"speaker": "Ana", "dia_id": "D2:2", "text": "Next time I will come too."}
      ]
    },
    "event_summary": {},
    "observation": {},
    "session_summary": {},
    "sample_id": "conv-b"
  }
]
```

- [ ] **Step 3: Write the failing loader tests**

`eval/locomo/locomo_test.go`:

```go
package locomo

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

const fixturePath = "testdata/tiny.json"

// fixtureStats is tiny.json counted by hand. conv-a: sessions 1 to 3 with 2 turns each; 5 qa
// items: q1 category 1 (split only), q2 category 2 (D:2:1 and D2:01, 2 repaired, numeric
// answer), q3 category 4 (D and D9:9 dropped, D3:2 kept), q4 category 5 (skipped before its
// evidence is read), q5 category 3 with empty evidence. conv-b: sessions 1 and 2 with 2 turns
// each, one captioned; 2 qa items, both scored.
var fixtureStats = Stats{
	Conversations: 2, Sessions: 5, Turns: 10, Captioned: 1, Questions: 7,
	Category5: 1, Category1To4: 6, NoEvidence: 1, Scored: 5, Repaired: 2, Dropped: 2,
}

// fixture returns tiny.json's path, sha256 and size, computed from its bytes so a checkout
// that converts line endings still passes.
func fixture(t *testing.T) (path, sha string, size int64) {
	t.Helper()
	data, err := os.ReadFile(fixturePath)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(data)
	return fixturePath, hex.EncodeToString(sum[:]), int64(len(data))
}

// writeData writes body to a file in a new temporary directory and returns its path,
// sha256 and size.
func writeData(t *testing.T, body []byte) (path, sha string, size int64) {
	t.Helper()
	path = filepath.Join(t.TempDir(), "locomo10.json")
	if err := os.WriteFile(path, body, 0o600); err != nil { // #nosec G703 -- test temp path
		t.Fatal(err)
	}
	sum := sha256.Sum256(body)
	return path, hex.EncodeToString(sum[:]), int64(len(body))
}

// loadFixture loads tiny.json and stops the test on any error.
func loadFixture(t *testing.T) ([]Conversation, Stats) {
	t.Helper()
	path, sha, size := fixture(t)
	convs, st, err := Load(path, sha, size)
	if err != nil {
		t.Fatalf("Load(tiny.json): %v", err)
	}
	if len(convs) != 2 {
		t.Fatalf("Load(tiny.json) returned %d conversations, want 2", len(convs))
	}
	return convs, st
}

func TestLoadRefusesWrongSHA(t *testing.T) {
	t.Parallel()
	_, sha, size := fixture(t)
	data, err := os.ReadFile(fixturePath)
	if err != nil {
		t.Fatal(err)
	}
	changed := slices.Clone(data)
	changed[len(changed)/2] ^= 1
	changedPath, _, _ := writeData(t, changed)
	longerPath, _, _ := writeData(t, append(slices.Clone(data), '\n'))
	for _, tc := range []struct {
		name, path, want string
	}{
		{"all-zero hash", fixturePath, strings.Repeat("0", 64)},
		{"one byte changed", changedPath, sha},
		{"one byte over the size", longerPath, sha},
	} {
		t.Run(tc.name, func(t *testing.T) {
			convs, _, err := Load(tc.path, tc.want, size)
			if err == nil {
				t.Fatalf("Load accepted %s", tc.path)
			}
			for _, part := range []string{tc.path, tc.want, "go run ./cmd/eval-locomo -fetch"} {
				if !strings.Contains(err.Error(), part) {
					t.Errorf("error %q does not name %q", err, part)
				}
			}
			if convs != nil {
				t.Errorf("Load returned %d conversations with its error", len(convs))
			}
		})
	}
}

func TestLoadContent(t *testing.T) {
	t.Parallel()
	convs, _ := loadFixture(t)
	for _, tc := range []struct {
		conv, id, want string
	}{
		{"conv-a", "D1:1", `Ana said, "Hi Ben!"`},
		// img_url, query and re-download sit on the same turn and change nothing.
		{"conv-b", "D1:1", `Ana said, "Hi Ben!" and shared a photo of a red kite`},
		{"conv-b", "D2:1", `Ben said, "I flew it at the beach."`},
	} {
		got, ok := turnContent(convs, tc.conv, tc.id)
		if !ok || got != tc.want {
			t.Errorf("%s %s content = %q (found %v), want %q", tc.conv, tc.id, got, ok, tc.want)
		}
	}
}

// turnContent finds one turn's content by conversation and dia id.
func turnContent(convs []Conversation, conv, id string) (string, bool) {
	for _, c := range convs {
		if c.ID != conv {
			continue
		}
		for _, s := range c.Sessions {
			for _, tr := range s.Turns {
				if tr.ID == id {
					return tr.Content, true
				}
			}
		}
	}
	return "", false
}

func TestLoadSessionsAndDates(t *testing.T) {
	t.Parallel()
	convs, _ := loadFixture(t)
	type sess struct {
		n  int
		at time.Time
	}
	var got []sess
	for _, s := range convs[0].Sessions {
		if s.At.Location() != time.UTC {
			t.Errorf("session %d at %v is not UTC", s.N, s.At)
		}
		got = append(got, sess{s.N, s.At})
	}
	// Sessions 1 and 2 share a day; session 2 is earlier, so it comes first.
	want := []sess{
		{2, time.Date(2023, 3, 3, 8, 0, 0, 0, time.UTC)},
		{1, time.Date(2023, 3, 3, 20, 0, 0, 0, time.UTC)},
		{3, time.Date(2023, 4, 20, 9, 15, 0, 0, time.UTC)},
	}
	if !slices.Equal(got, want) {
		t.Errorf("conv-a sessions = %v, want %v", got, want)
	}

	turn := `[{"speaker": "Ana", "dia_id": "D1:1", "text": "x"}]`
	for _, tc := range []struct {
		name, conversation, key string
	}{
		{"session without a date", `"session_1": ` + turn, "session_1"},
		{"date without a session", `"session_1": ` + turn + `, "session_1_date_time": "8:00 pm on 3 March, 2023", "session_2_date_time": "8:00 pm on 4 March, 2023"`, "session_2_date_time"},
		{"unparseable date", `"session_1": ` + turn + `, "session_1_date_time": "noon, 3 March 2023"`, "session_1_date_time"},
		{"repeated dia_id", `"session_1": ` + turn + `, "session_1_date_time": "8:00 pm on 3 March, 2023", "session_2": ` + turn + `, "session_2_date_time": "8:00 pm on 4 March, 2023"`, "session_2"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := `[{"qa": [], "conversation": {` + tc.conversation + `}, "sample_id": "conv-x"}]`
			path, sha, size := writeData(t, []byte(body))
			_, _, err := Load(path, sha, size)
			if err == nil {
				t.Fatal("Load accepted the conversation")
			}
			for _, part := range []string{"conv-x", tc.key} {
				if !strings.Contains(err.Error(), part) {
					t.Errorf("error %q does not name %q", err, part)
				}
			}
		})
	}
}

func TestNormaliseEvidence(t *testing.T) {
	t.Parallel()
	turns := map[string]bool{"D1:1": true, "D1:2": true, "D2:1": true, "D2:2": true, "D3:2": true}
	for _, tc := range []struct {
		name              string
		entries, want     []string
		repaired, dropped int
	}{
		{"split on ; and on spaces", []string{"D1:1; D2:2", "D1:2 D2:1"}, []string{"D1:1", "D2:2", "D1:2", "D2:1"}, 0, 0},
		{"colon after the D", []string{"D:2:1"}, []string{"D2:1"}, 1, 0},
		{"leading zeros of the turn", []string{"D2:01"}, []string{"D2:1"}, 1, 0},
		{"both repairs kept once", []string{"D:2:1", "D2:01"}, []string{"D2:1"}, 2, 0},
		{"a repeated id kept once, not repaired", []string{"D1:1", "D1:1"}, []string{"D1:1"}, 0, 0},
		{"bare D and an unknown id dropped", []string{"D", "D9:9", "D3:2"}, []string{"D3:2"}, 0, 2},
		{"nothing left", []string{"D", "D9:9"}, nil, 0, 2},
		{"empty", nil, nil, 0, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var st Stats
			got := evidence(tc.entries, turns, &st)
			if !slices.Equal(got, tc.want) || st.Repaired != tc.repaired || st.Dropped != tc.dropped {
				t.Errorf("evidence(%q) = %q, repaired %d, dropped %d; want %q, %d, %d",
					tc.entries, got, st.Repaired, st.Dropped, tc.want, tc.repaired, tc.dropped)
			}
		})
	}
}

func TestLoadSkipsAndCounts(t *testing.T) {
	t.Parallel()
	convs, st := loadFixture(t)
	if st != fixtureStats {
		t.Errorf("Stats = %+v, want %+v", st, fixtureStats)
	}
	type q struct {
		text     string
		category int
		evidence []string
	}
	want := map[string][]q{
		"conv-a": {
			{"What did Ana and Ben talk about first?", 1, []string{"D1:1", "D2:2", "D1:2", "D2:1"}},
			{"In which year did Ana hike?", 2, []string{"D2:1"}},
			{"Where did Ben's sister move?", 4, []string{"D3:2"}},
		},
		"conv-b": {
			{"What did Ana share with Ben?", 4, []string{"D1:1"}},
			{"Where did Ben fly the kite?", 1, []string{"D2:1", "D1:2"}},
		},
	}
	for _, c := range convs {
		var got []q
		for _, qq := range c.Questions {
			got = append(got, q{qq.Text, qq.Category, qq.Evidence})
		}
		if !slices.EqualFunc(got, want[c.ID], func(a, b q) bool {
			return a.text == b.text && a.category == b.category && slices.Equal(a.evidence, b.evidence)
		}) {
			t.Errorf("%s questions = %v, want %v", c.ID, got, want[c.ID])
		}
	}
}
```

- [ ] **Step 4: Run them and see the assertions fail**

Run: `go vet ./eval/locomo/ && go test -race -count=1 -run 'TestLoad|TestNormaliseEvidence' ./eval/locomo/`
Expected: FAIL in all five tests:

```
--- FAIL: TestNormaliseEvidence
    locomo_test.go:204: evidence(["D1:1; D2:2" "D1:2 D2:1"]) = [], repaired 0, dropped 0; want ["D1:1" "D2:2" "D1:2" "D2:1"], 0, 0
    ... (seven cases; "empty" passes on the stub)
--- FAIL: TestLoadContent
    locomo_test.go:101: Load(tiny.json) returned 0 conversations, want 2
--- FAIL: TestLoadSessionsAndDates
    locomo_test.go:136: Load(tiny.json) returned 0 conversations, want 2
--- FAIL: TestLoadSkipsAndCounts
    locomo_test.go:213: Load(tiny.json) returned 0 conversations, want 2
--- FAIL: TestLoadRefusesWrongSHA
    locomo_test.go:85: Load accepted testdata/tiny.json
    ... (and the two temporary files)
```

- [ ] **Step 5: Implement the loader**

Replace `eval/locomo/locomo.go`. The parsing rules are design.md D4's; the seven evidence rules are in `evidence`; the open carries the `#nosec G304` comment as `eval/baseline.go:66` does.

```go
// Package locomo is the LoCoMo external check: it loads the pinned benchmark file, reads its
// vector cache, replays each conversation under the eval's three decay models on virtual time,
// and scores recall against the benchmark's evidence labels. It is not gated.
package locomo

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// Turn is one dialog turn: one memory.
type Turn struct {
	ID      string // dia_id, e.g. "D3:12"
	Content string // the benchmark's own retrieval string
}

// Session is one dated session of a conversation.
type Session struct {
	N     int       // the n of session_<n>
	At    time.Time // session_<n>_date_time, read as UTC
	Turns []Turn    // in file order
}

// Question is one scored question.
type Question struct {
	Text     string
	Category int      // 1 to 4
	Evidence []string // distinct normalised dia ids, at least one, in first-seen order
}

// Conversation is one LoCoMo sample: one namespace, one independent replay.
type Conversation struct {
	ID        string     // sample_id, used as the namespace
	Sessions  []Session  // sorted by At, then N
	Questions []Question // scored questions, in file order
}

// Stats counts what Load read, skipped, repaired and dropped.
type Stats struct {
	Conversations, Sessions, Turns int
	Captioned                      int // turns with a blip_caption key
	Questions                      int // every qa item
	Category5                      int // skipped: adversarial
	Category1To4                   int
	NoEvidence                     int // categories 1 to 4, skipped: no evidence id left
	Scored                         int
	Repaired                       int // evidence ids changed by a rule below that then match a turn
	Dropped                        int // evidence ids that match no turn
}

// dateLayout reads a session date such as "1:56 pm on 8 May, 2023"; with no zone, as UTC.
const dateLayout = "3:04 pm on 2 January, 2006"

var (
	sessionKey = regexp.MustCompile(`^session_(\d+)$`)
	dateKey    = regexp.MustCompile(`^session_(\d+)_date_time$`)
)

// The JSON shapes Load reads. Every other key of the file is ignored, and so is answer,
// which can be a number.
type (
	rawSample struct {
		SampleID     string                     `json:"sample_id"`
		Conversation map[string]json.RawMessage `json:"conversation"`
		QA           []rawQA                    `json:"qa"`
	}
	rawTurn struct {
		Speaker     string  `json:"speaker"`
		DiaID       string  `json:"dia_id"`
		Text        string  `json:"text"`
		BlipCaption *string `json:"blip_caption"`
	}
	rawQA struct {
		Question string   `json:"question"`
		Evidence []string `json:"evidence"`
		Category int      `json:"category"`
	}
)

// Load reads the LoCoMo file at path, at most size+1 bytes. It refuses the file unless it is
// at most size bytes and its sha256 is wantSHA, then parses the same bytes and returns its
// conversations and the counts of what it read.
func Load(path, wantSHA string, size int64) ([]Conversation, Stats, error) {
	const fetch = "fetch it with go run ./cmd/eval-locomo -fetch"
	f, err := os.Open(path) // #nosec G304 -- operator-supplied path
	if err != nil {
		return nil, Stats{}, fmt.Errorf("data file: %w; want sha256 %s, %s", err, wantSHA, fetch) // the error names path
	}
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(io.LimitReader(f, size+1))
	if err != nil {
		return nil, Stats{}, fmt.Errorf("read %s: %w", path, err)
	}
	if int64(len(data)) > size {
		return nil, Stats{}, fmt.Errorf("%s is over %d bytes; want sha256 %s, %s", path, size, wantSHA, fetch)
	}
	sum := sha256.Sum256(data)
	if got := hex.EncodeToString(sum[:]); got != wantSHA {
		return nil, Stats{}, fmt.Errorf("%s has sha256 %s; want %s, %s", path, got, wantSHA, fetch)
	}
	var samples []rawSample
	if err := json.Unmarshal(data, &samples); err != nil {
		return nil, Stats{}, fmt.Errorf("parse %s: %w", path, err)
	}
	var st Stats
	convs := make([]Conversation, 0, len(samples))
	for _, s := range samples {
		c, err := parse(s, &st)
		if err != nil {
			return nil, Stats{}, fmt.Errorf("parse %s: %w", path, err)
		}
		convs = append(convs, c)
	}
	st.Conversations = len(convs)
	return convs, st, nil
}

// parse turns one sample into a conversation and adds its counts to st.
func parse(s rawSample, st *Stats) (Conversation, error) {
	c := Conversation{ID: s.SampleID}
	turnsByN := map[int]json.RawMessage{}
	dateByN := map[int]json.RawMessage{}
	for k, v := range s.Conversation {
		if m := sessionKey.FindStringSubmatch(k); m != nil {
			n, err := strconv.Atoi(m[1])
			if err != nil {
				return Conversation{}, fmt.Errorf("conversation %s: key %s: %w", c.ID, k, err)
			}
			turnsByN[n] = v
		} else if m := dateKey.FindStringSubmatch(k); m != nil {
			n, err := strconv.Atoi(m[1])
			if err != nil {
				return Conversation{}, fmt.Errorf("conversation %s: key %s: %w", c.ID, k, err)
			}
			dateByN[n] = v
		}
	}
	for _, n := range slices.Sorted(maps.Keys(dateByN)) {
		if _, ok := turnsByN[n]; !ok {
			return Conversation{}, fmt.Errorf("conversation %s: key session_%d_date_time has no session_%d", c.ID, n, n)
		}
	}
	if len(turnsByN) == 0 {
		return Conversation{}, fmt.Errorf("conversation %s has no session", c.ID)
	}
	seen := map[string]bool{}
	for _, n := range slices.Sorted(maps.Keys(turnsByN)) {
		rawDate, ok := dateByN[n]
		if !ok {
			return Conversation{}, fmt.Errorf("conversation %s: key session_%d has no session_%d_date_time", c.ID, n, n)
		}
		var date string
		if err := json.Unmarshal(rawDate, &date); err != nil {
			return Conversation{}, fmt.Errorf("conversation %s: key session_%d_date_time: %w", c.ID, n, err)
		}
		at, err := time.Parse(dateLayout, date)
		if err != nil {
			return Conversation{}, fmt.Errorf("conversation %s: key session_%d_date_time: %w", c.ID, n, err)
		}
		var raw []rawTurn
		if err := json.Unmarshal(turnsByN[n], &raw); err != nil {
			return Conversation{}, fmt.Errorf("conversation %s: key session_%d: %w", c.ID, n, err)
		}
		sess := Session{N: n, At: at, Turns: make([]Turn, 0, len(raw))}
		for _, t := range raw {
			if seen[t.DiaID] {
				return Conversation{}, fmt.Errorf("conversation %s: key session_%d: dia_id %s seen twice", c.ID, n, t.DiaID)
			}
			seen[t.DiaID] = true
			content := t.Speaker + " said, \"" + t.Text + "\""
			if t.BlipCaption != nil {
				content += " and shared " + *t.BlipCaption
				st.Captioned++
			}
			sess.Turns = append(sess.Turns, Turn{ID: t.DiaID, Content: content})
		}
		st.Sessions++
		st.Turns += len(sess.Turns)
		c.Sessions = append(c.Sessions, sess)
	}
	slices.SortStableFunc(c.Sessions, func(a, b Session) int {
		return cmp.Or(a.At.Compare(b.At), cmp.Compare(a.N, b.N))
	})
	for i, q := range s.QA {
		st.Questions++
		if q.Category == 5 {
			st.Category5++ // adversarial: skipped before its evidence is read
			continue
		}
		if q.Category < 1 || q.Category > 4 {
			return Conversation{}, fmt.Errorf("conversation %s: qa item %d has category %d, want 1 to 5", c.ID, i, q.Category)
		}
		st.Category1To4++
		ev := evidence(q.Evidence, seen, st)
		if len(ev) == 0 {
			st.NoEvidence++
			continue
		}
		st.Scored++
		c.Questions = append(c.Questions, Question{Text: q.Question, Category: q.Category, Evidence: ev})
	}
	return c, nil
}

// evidence normalises one question's evidence entries against the conversation's turn ids
// and counts repairs and drops in st: split on ';' and whitespace, drop a colon right after
// the leading D, drop leading zeros of the turn number, keep each matching id once.
func evidence(entries []string, turns map[string]bool, st *Stats) []string {
	var out []string
	for _, e := range entries {
		for _, id := range strings.FieldsFunc(e, func(r rune) bool { return r == ';' || unicode.IsSpace(r) }) {
			fixed := id
			if strings.HasPrefix(fixed, "D:") {
				fixed = "D" + fixed[2:]
			}
			if sess, num, ok := strings.Cut(fixed, ":"); ok {
				if trimmed := strings.TrimLeft(num, "0"); trimmed != num {
					fixed = sess + ":" + cmp.Or(trimmed, "0")
				}
			}
			if !turns[fixed] {
				st.Dropped++
				continue
			}
			if fixed != id {
				st.Repaired++
			}
			if !slices.Contains(out, fixed) {
				out = append(out, fixed)
			}
		}
	}
	return out
}
```

- [ ] **Step 6: Run them and see them pass**

Run: `go test -race -count=1 -run 'TestLoad|TestNormaliseEvidence' -v ./eval/locomo/ && gofmt -l eval/ && go vet ./eval/locomo/`
Expected: `--- PASS` for `TestLoadContent`, `TestNormaliseEvidence` (8 subtests), `TestLoadSkipsAndCounts`, `TestLoadRefusesWrongSHA` (3 subtests) and `TestLoadSessionsAndDates` (4 subtests); `ok  	github.com/Fraancuus/engram/eval/locomo`; nothing from `gofmt` or `vet`.

- [ ] **Step 7: Commit**

```bash
graphify update .
git add eval/locomo/locomo.go eval/locomo/locomo_test.go eval/locomo/testdata/tiny.json
git commit -m "feat(eval/locomo): load the pinned LoCoMo file and normalise its evidence"
```

---

### Task 3: `eval/locomo`: the vector cache

**Files:**
- Create: `eval/locomo/vectors.go`
- Test: `eval/locomo/locomo_test.go` (replace the import block, append the cache tests)

**Interfaces:**
- Consumes: `Conversation`, `Turn`, `Question` (Task 2); `loadFixture(t)`; `engram.Embedder` (`Embed(ctx context.Context, text string) (engram.Vector, error)`, `engram.go:125`), `engram.Vector` (`[]float32`).
- Produces: `const Model = "BAAI/bge-small-en-v1.5"`, `const Dim = 384`, `Header{DataSHA256, Model string; Dim int}` (JSON `data_sha256`, `model`, `dim`), `Cache{Header Header; Vectors map[string]engram.Vector; SHA256 string}`, `func Texts(convs []Conversation) []string`, `func Embed(ctx context.Context, e engram.Embedder, h Header, texts []string, progress io.Writer) (*Cache, error)`, `func WriteCache(path string, c *Cache) error`, `func ReadCache(path string, want Header) (*Cache, error)`, and the unexported `key(text string) string` (lowercase hex sha256). Test helpers: `fixtureStrings`, `countingEmbedder`, `textKey`.

- [ ] **Step 1: Stub the cache**

`eval/locomo/vectors.go`:

```go
package locomo

import (
	"context"
	"io"

	"github.com/Fraancuus/engram"
)

// Model and Dim are what the cache header declares for the real run. The sidecar does not
// attest them: Model is this code's statement of what the compose file serves.
const (
	Model = "BAAI/bge-small-en-v1.5"
	Dim   = 384
)

// Header says which data and which model a cache was built from.
type Header struct {
	DataSHA256 string `json:"data_sha256"`
	Model      string `json:"model"`
	Dim        int    `json:"dim"`
}

// Cache maps the lowercase hex sha256 of each embedded text, exactly as embedded, to its
// vector. It holds no benchmark text.
type Cache struct {
	Header  Header                   `json:"header"`
	Vectors map[string]engram.Vector `json:"vectors"`
	SHA256  string                   `json:"-"` // of the cache file, set by ReadCache
}

// Texts returns every text a run embeds, distinct and sorted: each turn's content and each
// scored question's text.
func Texts(convs []Conversation) []string { return nil }

// Embed embeds texts in order, one per call to e, and returns them as a cache under h, keyed by
// the sha256 of each text. It writes a progress line to progress every 500 texts and after the
// last. A vector whose length is not h.Dim is an error. An error names the text's index, never
// the text.
func Embed(ctx context.Context, e engram.Embedder, h Header, texts []string, progress io.Writer) (*Cache, error) {
	return &Cache{}, nil
}

// WriteCache writes c to path through a temporary file in the same directory.
func WriteCache(path string, c *Cache) error { return nil }

// ReadCache reads the cache at path and refuses it unless its header equals want.
func ReadCache(path string, want Header) (*Cache, error) { return &Cache{}, nil }
```

- [ ] **Step 2: Write the failing cache tests**

In `eval/locomo/locomo_test.go`, replace the import block with:

```go
import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Fraancuus/engram"
)
```

and append:

```go

// fixtureStrings are the turn, question, answer and caption strings of tiny.json that no
// cache, error or report may print.
var fixtureStrings = []string{
	"Hi Ben!", "Hello Ana, how was the hike?", "The trail was muddy but fun.",
	"I bought new boots yesterday.", "My sister moved to Lisbon.", "What a bright kite.",
	"I flew it at the beach.", "Next time I will come too.", "a photo of a red kite",
	"What did Ana and Ben talk about first?", "In which year did Ana hike?",
	"Where did Ben's sister move?", "Where did Ana's sister move?", "Why does Ben like his boots?",
	"What did Ana share with Ben?", "Where did Ben fly the kite?", "the hike", "Lisbon", "Porto",
	"comfort", "at the beach",
}

// countingEmbedder records every text it is asked for. vec gives the vector of the i-th call;
// err, when set, fails every call.
type countingEmbedder struct {
	calls []string
	vec   func(i int, text string) engram.Vector
	err   error
}

func (e *countingEmbedder) Embed(_ context.Context, text string) (engram.Vector, error) {
	e.calls = append(e.calls, text)
	if e.err != nil {
		return nil, e.err
	}
	return e.vec(len(e.calls)-1, text), nil
}

func textKey(text string) string {
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:])
}

func TestTexts(t *testing.T) {
	t.Parallel()
	convs, _ := loadFixture(t)
	want := []string{
		`Ana said, "Hi Ben!"`, // D1:1 and D3:1 of conv-a: once
		`Ben said, "Hello Ana, how was the hike?"`,
		`Ana said, "The trail was muddy but fun."`,
		`Ben said, "I bought new boots yesterday."`,
		`Ben said, "My sister moved to Lisbon."`,
		`Ana said, "Hi Ben!" and shared a photo of a red kite`,
		`Ben said, "What a bright kite."`,
		`Ben said, "I flew it at the beach."`,
		`Ana said, "Next time I will come too."`,
		"What did Ana and Ben talk about first?",
		"In which year did Ana hike?",
		"Where did Ben's sister move?",
		"What did Ana share with Ben?",
		"Where did Ben fly the kite?",
	} // not the category 5 question, not the question without evidence
	slices.Sort(want)
	if got := Texts(convs); !slices.Equal(got, want) {
		t.Errorf("Texts = %q\nwant %q", got, want)
	}
}

func TestEmbedOnePerCall(t *testing.T) {
	t.Parallel()
	h := Header{DataSHA256: "abc", Model: "m", Dim: 3}
	texts := []string{"alpha", "bravo", "charlie", "delta", "echo"}
	vec := func(i int, _ string) engram.Vector { return engram.Vector{float32(i), 1, 0} }

	t.Run("one call per text, in order", func(t *testing.T) {
		e := &countingEmbedder{vec: vec}
		var progress bytes.Buffer
		c, err := Embed(context.Background(), e, h, texts, &progress)
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(e.calls, texts) {
			t.Errorf("calls = %q, want %q", e.calls, texts)
		}
		if c.Header != h || len(c.Vectors) != len(texts) {
			t.Fatalf("cache header %+v with %d vectors, want %+v with %d", c.Header, len(c.Vectors), h, len(texts))
		}
		for i, text := range texts {
			if got := c.Vectors[textKey(text)]; !slices.Equal(got, vec(i, text)) {
				t.Errorf("vector of text %d = %v, want %v", i, got, vec(i, text))
			}
		}
		if got := progress.String(); got != "embedded 5 of 5\n" {
			t.Errorf("progress = %q, want one line after the last text", got)
		}
	})

	t.Run("a progress line every 500 texts", func(t *testing.T) {
		many := make([]string, 1001)
		for i := range many {
			many[i] = fmt.Sprintf("t%04d", i)
		}
		var progress bytes.Buffer
		if _, err := Embed(context.Background(), &countingEmbedder{vec: vec}, h, many, &progress); err != nil {
			t.Fatal(err)
		}
		want := "embedded 500 of 1001\nembedded 1000 of 1001\nembedded 1001 of 1001\n"
		if got := progress.String(); got != want {
			t.Errorf("progress = %q, want %q", got, want)
		}
	})

	t.Run("wrong width refused by index", func(t *testing.T) {
		e := &countingEmbedder{vec: func(i int, text string) engram.Vector {
			if i == 3 {
				return engram.Vector{1, 0}
			}
			return vec(i, text)
		}}
		_, err := Embed(context.Background(), e, h, texts, io.Discard)
		if err == nil {
			t.Fatal("Embed accepted a 2-dim vector under dim 3")
		}
		for _, part := range []string{"text index 3", "2-dim", "want 3"} {
			if !strings.Contains(err.Error(), part) {
				t.Errorf("error %q does not name %q", err, part)
			}
		}
		if strings.Contains(err.Error(), "delta") {
			t.Errorf("error %q quotes the text", err)
		}
	})
}

func TestCacheRoundTrip(t *testing.T) {
	t.Parallel()
	convs, _ := loadFixture(t)
	texts := Texts(convs)
	h := Header{DataSHA256: "abc", Model: Model, Dim: 3}
	// Thirds and a tiny value check that a float32 reads back exactly.
	vec := func(i int, _ string) engram.Vector { return engram.Vector{float32(i) / 3, 0.1, -1e-7} }
	c, err := Embed(context.Background(), &countingEmbedder{vec: vec}, h, texts, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "vectors.json")
	if err := WriteCache(path, c); err != nil {
		t.Fatal(err)
	}
	got, err := ReadCache(path, h)
	if err != nil {
		t.Fatal(err)
	}
	if got.Header != h || len(got.Vectors) != len(texts) || !maps.EqualFunc(got.Vectors, c.Vectors, slices.Equal) {
		t.Errorf("read back %+v with %d vectors, want %+v with %d", got.Header, len(got.Vectors), h, len(texts))
	}
	for i, text := range texts {
		if v, ok := got.Vectors[textKey(text)]; !ok || !slices.Equal(v, vec(i, text)) {
			t.Errorf("text %d: vector %v (found %v), want %v under its sha256", i, v, ok, vec(i, text))
		}
	}
	data, err := os.ReadFile(path) // #nosec G304 -- test temp path
	if err != nil {
		t.Fatal(err)
	}
	if want := textKey(string(data)); got.SHA256 != want {
		t.Errorf("Cache.SHA256 = %q, want the file's %q", got.SHA256, want)
	}
	for _, s := range fixtureStrings {
		if bytes.Contains(data, []byte(s)) {
			t.Errorf("cache file holds fixture text %q", s)
		}
	}
	if tmp, _ := filepath.Glob(filepath.Join(dir, "eval-locomo-*.tmp")); len(tmp) > 0 {
		t.Errorf("temporary files left: %v", tmp)
	}
}

func TestReadCacheRefusesStale(t *testing.T) {
	t.Parallel()
	h := Header{DataSHA256: "aaa", Model: "model-x", Dim: 3}
	path := filepath.Join(t.TempDir(), "vectors.json")
	if err := WriteCache(path, &Cache{Header: h, Vectors: map[string]engram.Vector{"k": {1, 2, 3}}}); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name  string
		want  Header
		parts []string
	}{
		{"data_sha256", Header{DataSHA256: "bbb", Model: "model-x", Dim: 3}, []string{"data_sha256", `"aaa"`, `"bbb"`, "-embed"}},
		{"model", Header{DataSHA256: "aaa", Model: "model-y", Dim: 3}, []string{"model", `"model-x"`, `"model-y"`, "-embed"}},
		{"dim", Header{DataSHA256: "aaa", Model: "model-x", Dim: 4}, []string{"dim", `"3"`, `"4"`, "-embed"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := ReadCache(path, tc.want)
			if err == nil {
				t.Fatal("ReadCache accepted a stale header")
			}
			for _, part := range tc.parts {
				if !strings.Contains(err.Error(), part) {
					t.Errorf("error %q does not name %s", err, part)
				}
			}
		})
	}

	t.Run("vector shorter than dim", func(t *testing.T) {
		short := filepath.Join(t.TempDir(), "vectors.json")
		if err := WriteCache(short, &Cache{Header: h, Vectors: map[string]engram.Vector{"k": {1, 2}}}); err != nil {
			t.Fatal(err)
		}
		if _, err := ReadCache(short, h); err == nil || !strings.Contains(err.Error(), "2-dim") {
			t.Fatalf("ReadCache error = %v, want one naming the 2-dim vector", err)
		}
	})

	t.Run("missing file", func(t *testing.T) {
		_, err := ReadCache(filepath.Join(t.TempDir(), "vectors.json"), h)
		if !errors.Is(err, fs.ErrNotExist) || !strings.Contains(err.Error(), "go run ./cmd/eval-locomo -embed") {
			t.Fatalf("ReadCache error = %v, want fs.ErrNotExist naming go run ./cmd/eval-locomo -embed", err)
		}
	})
}
```

- [ ] **Step 3: Run them and see the assertions fail**

Run: `go vet ./eval/locomo/ && go test -race -count=1 -run 'TestTexts|TestEmbedOnePerCall|TestCacheRoundTrip|TestReadCacheRefusesStale' ./eval/locomo/`
Expected: FAIL in all four tests:

```
--- FAIL: TestTexts
    locomo_test.go:309: Texts = []
--- FAIL: TestEmbedOnePerCall
        locomo_test.go:327: calls = [], want ["alpha" "bravo" "charlie" "delta" "echo"]
        locomo_test.go:353: progress = "", want "embedded 500 of 1001\nembedded 1000 of 1001\nembedded 1001 of 1001\n"
        locomo_test.go:366: Embed accepted a 2-dim vector under dim 3
--- FAIL: TestCacheRoundTrip
    locomo_test.go:400: read back {DataSHA256: Model: Dim:0} with 0 vectors, want {DataSHA256:abc Model:BAAI/bge-small-en-v1.5 Dim:3} with 0
    locomo_test.go:409: open ...\vectors.json: The system cannot find the file specified.
--- FAIL: TestReadCacheRefusesStale
        locomo_test.go:443: ReadCache accepted a stale header   (data_sha256, model, dim)
        locomo_test.go:459: ReadCache error = <nil>, want one naming the 2-dim vector
        locomo_test.go:466: ReadCache error = <nil>, want fs.ErrNotExist naming go run ./cmd/eval-locomo -embed
```

(The "cannot find the file" wording is Windows'; elsewhere it reads `no such file or directory`.)

- [ ] **Step 4: Implement the cache**

Replace `eval/locomo/vectors.go`. `ReadCache`'s read carries the same `#nosec G304` comment as `Load`'s open.

```go
package locomo

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"

	"github.com/Fraancuus/engram"
)

// Model and Dim are what the cache header declares for the real run. The sidecar does not
// attest them: Model is this code's statement of what the compose file serves.
const (
	Model = "BAAI/bge-small-en-v1.5"
	Dim   = 384
)

// embedHint ends every error that a rebuilt cache fixes.
const embedHint = "rebuild it with go run ./cmd/eval-locomo -embed"

// Header says which data and which model a cache was built from.
type Header struct {
	DataSHA256 string `json:"data_sha256"`
	Model      string `json:"model"`
	Dim        int    `json:"dim"`
}

// Cache maps the lowercase hex sha256 of each embedded text, exactly as embedded, to its
// vector. It holds no benchmark text.
type Cache struct {
	Header  Header                   `json:"header"`
	Vectors map[string]engram.Vector `json:"vectors"`
	SHA256  string                   `json:"-"` // of the cache file, set by ReadCache
}

// key is the cache key of a text: the lowercase hex sha256 of its bytes.
func key(text string) string {
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:])
}

// Texts returns every text a run embeds, distinct and sorted: each turn's content and each
// scored question's text.
func Texts(convs []Conversation) []string {
	set := map[string]bool{}
	for _, c := range convs {
		for _, s := range c.Sessions {
			for _, t := range s.Turns {
				set[t.Content] = true
			}
		}
		for _, q := range c.Questions {
			set[q.Text] = true
		}
	}
	return slices.Sorted(maps.Keys(set))
}

// Embed embeds texts in order, one per call to e, and returns them as a cache under h, keyed by
// the sha256 of each text. It writes a progress line to progress every 500 texts and after the
// last. A vector whose length is not h.Dim is an error. An error names the text's index, never
// the text.
func Embed(ctx context.Context, e engram.Embedder, h Header, texts []string, progress io.Writer) (*Cache, error) {
	c := &Cache{Header: h, Vectors: make(map[string]engram.Vector, len(texts))}
	for i, text := range texts {
		v, err := e.Embed(ctx, text)
		if err != nil {
			return nil, fmt.Errorf("embed text index %d of %d: %w", i, len(texts), err)
		}
		if len(v) != h.Dim {
			return nil, fmt.Errorf("embed text index %d of %d: got a %d-dim vector, want %d", i, len(texts), len(v), h.Dim)
		}
		c.Vectors[key(text)] = v
		if n := i + 1; n%500 == 0 || n == len(texts) {
			_, _ = fmt.Fprintf(progress, "embedded %d of %d\n", n, len(texts))
		}
	}
	return c, nil
}

// WriteCache writes c to path through a temporary file in the same directory.
func WriteCache(path string, c *Cache) error {
	data, err := json.Marshal(c) // map keys come out sorted, so the same vectors give the same file
	if err != nil {
		return fmt.Errorf("encode vector cache: %w", err)
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), "eval-locomo-*.tmp")
	if err != nil {
		return fmt.Errorf("write vector cache %s: %w", path, err)
	}
	_, werr := tmp.Write(data)
	cerr := tmp.Close()
	if err := errors.Join(werr, cerr); err != nil {
		_ = os.Remove(tmp.Name())
		return fmt.Errorf("write vector cache %s: %w", path, err)
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		_ = os.Remove(tmp.Name())
		return fmt.Errorf("write vector cache %s: %w", path, err)
	}
	return nil
}

// ReadCache reads the cache at path and refuses it unless its header equals want.
func ReadCache(path string, want Header) (*Cache, error) {
	data, err := os.ReadFile(path) // #nosec G304 -- operator-supplied path
	if err != nil {
		return nil, fmt.Errorf("read vector cache %s: %w; %s", path, err, embedHint)
	}
	var c Cache
	if err := json.Unmarshal(data, &c); err != nil {
		return nil, fmt.Errorf("parse vector cache %s: %w; %s", path, err, embedHint)
	}
	for _, f := range []struct{ name, got, want string }{
		{"data_sha256", c.Header.DataSHA256, want.DataSHA256},
		{"model", c.Header.Model, want.Model},
		{"dim", strconv.Itoa(c.Header.Dim), strconv.Itoa(want.Dim)},
	} {
		if f.got != f.want {
			return nil, fmt.Errorf("vector cache %s: header %s is %q, want %q; %s", path, f.name, f.got, f.want, embedHint)
		}
	}
	for _, k := range slices.Sorted(maps.Keys(c.Vectors)) {
		if len(c.Vectors[k]) != want.Dim {
			return nil, fmt.Errorf("vector cache %s: vector %s is %d-dim, want %d; %s", path, k, len(c.Vectors[k]), want.Dim, embedHint)
		}
	}
	c.SHA256 = key(string(data))
	return &c, nil
}
```

- [ ] **Step 5: Run them and see them pass**

Run: `go test -race -count=1 -run 'TestTexts|TestEmbedOnePerCall|TestCacheRoundTrip|TestReadCacheRefusesStale' -v ./eval/locomo/ && gofmt -l eval/ && go vet ./eval/locomo/`
Expected: `--- PASS` for `TestTexts`, `TestEmbedOnePerCall` (3 subtests), `TestCacheRoundTrip` and `TestReadCacheRefusesStale` (5 subtests); `ok`; nothing from `gofmt` or `vet`.

- [ ] **Step 6: Commit**

```bash
graphify update .
git add eval/locomo/vectors.go eval/locomo/locomo_test.go
git commit -m "feat(eval/locomo): a vector cache keyed by the sha256 of each text"
```

---

### Task 4: `eval/locomo`: the replay and scoring

**Files:**
- Create: `eval/locomo/run.go`
- Test: `eval/locomo/run_test.go` (replace the whole file; it keeps `TestExportedMetricsKnownValues`)

**Interfaces:**
- Consumes: Task 2's types, Task 3's `Cache`, `Header`, `Model` and `key`; Task 1's `eval.PrecisionAt`, `eval.RecallAt`, `eval.NDCGAt`, `eval.ReciprocalRank`, `eval.Aggregate`, `eval.SweepGrace`, `eval.SweepHardFloor`; `eval.Clock` with `Set(time.Time)` and `Now()` (`eval/clock.go:16-33`); `mcp.NewTools(embedder, reranker, decay, store mcp.ServerStore, clock, opts ...mcp.Option) *mcp.Tools`, `mcp.WithIDGenerator`, `mcp.WithoutRerank`, `(*mcp.Tools).Remember(ctx, mcp.RememberInput) (mcp.RememberOutput, error)` (`MemoryID`, `Deduped`), `(*mcp.Tools).Recall(ctx, mcp.RecallInput) (mcp.RecallOutput, error)` (`mcp/server.go:41-102`); `mock.NewLookupEmbedder`, `mock.CosineReranker`, `mock.NewMemStore`, `(*mock.MemStore).Len`, `(*mock.MemStore).Snapshot`, `mock.Cosine`; `sweep.New(p, d, c, interval, grace, hardFloor, batch, log) *sweep.Sweeper` and `SweepOnce(ctx, now) (int, error)` (`sweep/sweep.go:43`, `:69`); `engram.NullDecay`, `engram.UniformDecay`, `engram.TypeAwareDecay` and the names `engram.DecayNone`, `DecayUniform`, `DecayTypeAware` (`decay.go:97-113`).
- Produces: `const K = 5`; `Results{Header Header; CacheSHA256 string; Stats Stats; Conversations []ConvInfo; Arms map[string][]ConvResult}`; `ConvInfo{ID string; Turns, Within30, Within82 int}`; `ConvResult{Precision, Recall, NDCG, MRR float64; Written, Merged, Present int; EvidenceTurns, EvidenceMerged int; AgeHit, AgeWeight [3]float64; AgePairs [3]int}`; `func Run(ctx context.Context, convs []Conversation, st Stats, c *Cache) (*Results, error)`. Unexported, used by Task 5 and the tests: `arms` (name and decay model, in report order), `const day`, `arm`, `newArm`, `sequentialIDs`, `(*arm).write(ctx, ns string, t Turn) error`, `(*arm).sweepAt(ctx, now time.Time) error`, `replay(ctx, conv, decay, byText) (*arm, [][]string, error)`, `relevant(a *arm, q Question) map[string]bool`. Test helpers: `unit`, `tr`, `question`, `apart`, `cacheOf`, `fixtureVectors`, `replayArms`, `runOne`, `first`.

- [ ] **Step 1: Stub the replay**

`eval/locomo/run.go`. `newArm` is wiring with no branch, so the stub has it whole; everything else returns nothing.

```go
package locomo

import (
	"context"
	"time"

	"github.com/Fraancuus/engram"
	"github.com/Fraancuus/engram/eval"
	"github.com/Fraancuus/engram/mcp"
	"github.com/Fraancuus/engram/mock"
)

// K is the result count per question: the synthetic run's default, fixed so it is not a knob.
const K = 5

const day = 24 * time.Hour

// arms are the three decay models, in report order. They differ only in the decay model.
var arms = []struct {
	name  string
	decay engram.DecayModel
}{
	{engram.DecayNone, engram.NullDecay{}},
	{engram.DecayUniform, engram.UniformDecay{}},
	{engram.DecayTypeAware, engram.TypeAwareDecay{}},
}

// Results is every arm's result on every conversation of one run.
type Results struct {
	Header        Header // data sha256, model, dim, from the cache
	CacheSHA256   string
	Stats         Stats
	Conversations []ConvInfo              // file order
	Arms          map[string][]ConvResult // arm name -> one result per conversation, file order
}

// ConvInfo is what the per-conversation table prints beside the arms.
type ConvInfo struct {
	ID                        string
	Turns, Within30, Within82 int // Within82: at most 21 × ln 50 = 82.15 days before the last sweep
}

// ConvResult is one arm's result on one conversation.
type ConvResult struct {
	Precision, Recall, NDCG, MRR  float64    // means over the scored questions
	Written, Merged, Present      int        // own memories created, turns merged at write, store size after the last sweep
	EvidenceTurns, EvidenceMerged int        // distinct evidence turns, and those merged
	AgeHit, AgeWeight             [3]float64 // by age bucket: summed 1/n weights of the pairs in the top 5, and of all pairs
	AgePairs                      [3]int     // by age bucket: the raw number of pairs
}

// arm is one decay model's live pipeline over one conversation.
type arm struct {
	decay  engram.DecayModel
	store  *mock.MemStore
	tools  *mcp.Tools
	clock  *eval.Clock
	own    map[string]string // turn id -> store id of the turn's own memory
	merged map[string]string // turn id -> store id the turn was merged into
}

// newArm builds one arm. byText maps each text of the conversation to its vector, built by Run
// from the cache.
func newArm(decay engram.DecayModel, byText map[string]engram.Vector) *arm {
	emb := mock.NewLookupEmbedder()
	for text, v := range byText { // registration order does not matter: a map lookup
		emb.Register(text, v)
	}
	store := mock.NewMemStore()
	clock := &eval.Clock{}
	tools := mcp.NewTools(emb, mock.CosineReranker{Embedder: emb}, decay, store, clock,
		mcp.WithIDGenerator(sequentialIDs()), mcp.WithoutRerank())
	return &arm{decay: decay, store: store, tools: tools, clock: clock,
		own: map[string]string{}, merged: map[string]string{}}
}

// sequentialIDs yields m000001, m000002 and so on, as the eval's arms do.
func sequentialIDs() func() (engram.MemoryID, error) { return nil }

// write stores one turn through Remember and records whether it got its own memory or merged.
func (a *arm) write(ctx context.Context, ns string, t Turn) error { return nil }

// sweepAt runs one sweep pass at now, built as the eval builds it (eval/arm.go:215-217).
func (a *arm) sweepAt(ctx context.Context, now time.Time) error { return nil }

// replay runs one conversation under one decay model. It returns the arm after the last sweep
// and, for each scored question in file order, the ids recall returned in rank order. Run
// scores from it; the tests use it to inspect an arm's store and the returned ids.
func replay(ctx context.Context, conv Conversation, decay engram.DecayModel, byText map[string]engram.Vector) (*arm, [][]string, error) {
	return newArm(decay, byText), nil, nil
}

// relevant is q's relevant set in a: per distinct evidence turn, its own store id, or
// merged:<dia_id> when it was merged at write, which no recall can return.
func relevant(a *arm, q Question) map[string]bool { return nil }

// Run replays every conversation under each arm on the cache's vectors and scores the questions.
func Run(ctx context.Context, convs []Conversation, st Stats, c *Cache) (*Results, error) {
	return &Results{}, nil
}
```

- [ ] **Step 2: Write the failing replay tests**

Replace `eval/locomo/run_test.go`. Every test lists its vectors with the cosines worked out in a comment, and calls `apart`, which fails the test if two distinct turns sit at raw cosine 0.85 or more, except the pairs the test names on purpose.

```go
package locomo

import (
	"context"
	"maps"
	"math"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Fraancuus/engram"
	"github.com/Fraancuus/engram/eval"
	"github.com/Fraancuus/engram/mock"
)

// TestExportedMetricsKnownValues checks the eval-harness known values through the wrappers
// eval/export.go adds, so both tables score with one definition of each metric.
func TestExportedMetricsKnownValues(t *testing.T) {
	t.Parallel()
	ret := []string{"a", "x", "b", "y", "z"}
	rel := map[string]bool{"a": true, "b": true, "c": true}
	if got := eval.PrecisionAt(ret, rel, 5); math.Abs(got-0.4) > 1e-9 {
		t.Errorf("PrecisionAt = %v, want 0.4", got)
	}
	if got := eval.RecallAt(ret, rel, 5); math.Abs(got-0.6667) > 1e-4 {
		t.Errorf("RecallAt = %v, want 0.6667", got)
	}
	if got := eval.ReciprocalRank(ret, rel, 5); got != 1 {
		t.Errorf("ReciprocalRank = %v, want 1", got)
	}
	want := (1 + 1/math.Log2(4)) / (1 + 1/math.Log2(3) + 1/math.Log2(4))
	if got := eval.NDCGAt(ret, rel, 5); math.Abs(got-want) > 1e-9 {
		t.Errorf("NDCGAt = %v, want %v", got, want)
	}
	if s := eval.Aggregate([]float64{1, 2, 3}); s.Mean != 2 || math.Abs(s.Std-1) > 1e-9 {
		t.Errorf("Aggregate([1 2 3]) = %+v, want mean 2, std 1", s)
	}
	if eval.SweepGrace != 720*time.Hour || eval.SweepHardFloor != 0.02 {
		t.Errorf("SweepGrace %v, SweepHardFloor %v, want 720h0m0s and 0.02", eval.SweepGrace, eval.SweepHardFloor)
	}
}

// unit is the unit vector (c, sign·√(1−c²), 0): its raw cosine to (1, 0, 0) is c.
func unit(c, sign float64) engram.Vector {
	return engram.Vector{float32(c), float32(sign * math.Sqrt(1-c*c)), 0}
}

// tr is a turn whose content is "turn <id>".
func tr(id string) Turn { return Turn{ID: id, Content: "turn " + id} }

// question is a scored question of category 1.
func question(text string, evidence ...string) Question {
	return Question{Text: text, Category: 1, Evidence: evidence}
}

// apart fails the test unless every pair of distinct turn contents of conv has raw cosine
// below 0.85, the auto-link point, except the pairs "id|id" a test sets on purpose.
func apart(t *testing.T, conv Conversation, byText map[string]engram.Vector, onPurpose ...string) {
	t.Helper()
	var turns []Turn
	for _, s := range conv.Sessions {
		turns = append(turns, s.Turns...)
	}
	for i, a := range turns {
		for _, b := range turns[i+1:] {
			if a.Content == b.Content || slices.Contains(onPurpose, a.ID+"|"+b.ID) {
				continue
			}
			if c := mock.Cosine(byText[a.Content], byText[b.Content]); c >= 0.85 {
				t.Fatalf("turns %s and %s: raw cosine %.4f, want below 0.85", a.ID, b.ID, c)
			}
		}
	}
}

// cacheOf keys byText by sha256, as -embed would.
func cacheOf(byText map[string]engram.Vector) *Cache {
	c := &Cache{Header: Header{DataSHA256: "test-data", Model: Model, Dim: 3}, SHA256: "test-cache",
		Vectors: map[string]engram.Vector{}}
	for text, v := range byText {
		c.Vectors[key(text)] = v
	}
	return c
}

// fixtureVectors gives each text of tiny.json a 3-dim unit vector on a golden-angle spiral, in
// sorted text order. apart checks that distinct turns stay below raw cosine 0.85; the two
// turns of conv-a that share a content share a vector on purpose.
func fixtureVectors(t *testing.T, convs []Conversation) map[string]engram.Vector {
	t.Helper()
	texts := Texts(convs)
	m := make(map[string]engram.Vector, len(texts))
	for i, text := range texts {
		z := 1 - (2*float64(i)+1)/float64(len(texts))
		r, phi := math.Sqrt(1-z*z), float64(i)*math.Pi*(3-math.Sqrt(5))
		m[text] = engram.Vector{float32(r * math.Cos(phi)), float32(r * math.Sin(phi)), float32(z)}
	}
	for _, c := range convs {
		apart(t, c, m)
	}
	return m
}

// replayed is one arm's replay of a test conversation.
type replayed struct {
	a   *arm
	ids [][]string
}

// replayArms replays conv under each of the three arms.
func replayArms(t *testing.T, conv Conversation, byText map[string]engram.Vector) map[string]replayed {
	t.Helper()
	out := map[string]replayed{}
	for _, am := range arms {
		a, ids, err := replay(context.Background(), conv, am.decay, byText)
		if err != nil {
			t.Fatalf("arm %s: %v", am.name, err)
		}
		if len(ids) != len(conv.Questions) {
			t.Fatalf("arm %s: %d id lists, want one per question (%d)", am.name, len(ids), len(conv.Questions))
		}
		out[am.name] = replayed{a, ids}
	}
	return out
}

// runOne runs Run over one conversation and returns each arm's result on it.
func runOne(t *testing.T, conv Conversation, byText map[string]engram.Vector) map[string]ConvResult {
	t.Helper()
	r, err := Run(context.Background(), []Conversation{conv}, Stats{}, cacheOf(byText))
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]ConvResult{}
	for _, am := range arms {
		if len(r.Arms[am.name]) != 1 {
			t.Fatalf("arm %s: %d results, want 1", am.name, len(r.Arms[am.name]))
		}
		out[am.name] = r.Arms[am.name][0]
	}
	return out
}

func first(ids []string) string {
	if len(ids) == 0 {
		return ""
	}
	return ids[0]
}

func TestRunRefusesMissingVector(t *testing.T) {
	t.Parallel()
	convs, st := loadFixture(t)
	for _, tc := range []struct {
		name, text string
		parts      []string
	}{
		{"question", "Where did Ben fly the kite?", []string{"conv-b", "scored question 1", "go run ./cmd/eval-locomo -embed"}},
		{"turn", `Ben said, "I bought new boots yesterday."`, []string{"conv-a", "turn D2:2", "go run ./cmd/eval-locomo -embed"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := cacheOf(fixtureVectors(t, convs))
			delete(c.Vectors, key(tc.text))
			r, err := Run(context.Background(), convs, st, c)
			if err == nil || r != nil {
				t.Fatalf("Run = (%v, %v), want no results and an error", r, err)
			}
			for _, part := range tc.parts {
				if !strings.Contains(err.Error(), part) {
					t.Errorf("error %q does not name %q", err, part)
				}
			}
			for _, s := range fixtureStrings {
				if strings.Contains(err.Error(), s) {
					t.Errorf("error %q quotes fixture text %q", err, s)
				}
			}
		})
	}
}

func TestRunWriteBranches(t *testing.T) {
	t.Parallel()
	at := time.Date(2023, 1, 1, 0, 29, 0, 0, time.UTC)
	// Raw cosines to A = (1, 0, 0): B 0.9001, index score (1 + 0.9001)/2 = 0.95005 >= 0.95, a
	// merge; C 0.8999, index score 0.94995 < 0.95, a memory of its own. B and C sit on either
	// side of the x axis: cos(B, C) = 0.9001×0.8999 − 0.4357×0.4361 = 0.6200.
	byText := map[string]engram.Vector{
		"turn D1:1": {1, 0, 0}, "turn D1:2": unit(0.9001, 1), "turn D1:3": unit(0.8999, -1),
	}
	conv := Conversation{
		ID:       "conv-a",
		Sessions: []Session{{N: 1, At: at, Turns: []Turn{tr("D1:1"), tr("D1:2"), tr("D1:3")}}},
		// Each question's text is a turn's content, so it embeds to that turn's vector.
		Questions: []Question{question("turn D1:1", "D1:1"), question("turn D1:3", "D1:3"), question("turn D1:2", "D1:2")},
	}
	apart(t, conv, byText, "D1:1|D1:2", "D1:1|D1:3")
	for name, rp := range replayArms(t, conv, byText) {
		a := rp.a
		if len(a.own) != 2 || a.own["D1:1"] == "" || a.own["D1:3"] == "" || a.merged["D1:2"] != a.own["D1:1"] {
			t.Fatalf("%s: own %v, merged %v; want D1:1 and D1:3 own, D1:2 merged into D1:1", name, a.own, a.merged)
		}
		for _, id := range a.own {
			m, ok := a.store.Snapshot(engram.MemoryID(id))
			if !ok {
				t.Fatalf("%s: memory %s missing", name, id)
			}
			if !m.CreatedAt.Equal(at) || !m.LastAccessed.Equal(at) || m.Type != engram.Episodic || m.Namespace != "conv-a" {
				t.Errorf("%s: memory %s created %v, accessed %v, type %s, namespace %s; want %v, %v, episodic, conv-a",
					name, id, m.CreatedAt, m.LastAccessed, m.Type, m.Namespace, at, at)
			}
			if m.Content == "turn D1:2" {
				t.Errorf("%s: memory %s holds the merged turn's content", name, id)
			}
		}
		if m, _ := a.store.Snapshot(engram.MemoryID(a.own["D1:1"])); m.Content != "turn D1:1" {
			t.Errorf("%s: merge target content = %q, want it unchanged", name, m.Content)
		}
		if first(rp.ids[0]) != a.own["D1:1"] || first(rp.ids[1]) != a.own["D1:3"] || first(rp.ids[2]) != a.own["D1:1"] {
			t.Errorf("%s: first results %v, want D1:1's, D1:3's, then D1:1's memory for the merged text", name, rp.ids)
		}
	}
}

func TestSweepGraceBoundary(t *testing.T) {
	t.Parallel()
	at := time.Date(2023, 1, 1, 12, 0, 0, 0, time.UTC)
	// Two turns on one day, so one sweep must delete both: a batch of 1 would leave one.
	byText := map[string]engram.Vector{"turn D1:1": {1, 0, 0}, "turn D1:2": {0, 1, 0}}
	// After 30 days and 1 s idle, type-aware R = e^(-30/3) = 0.000045 < 0.02 and uniform
	// R = e^(-30/21) = 0.24 >= 0.02; at exactly 30 days no row is a candidate.
	want := map[string]int{engram.DecayNone: 2, engram.DecayUniform: 2, engram.DecayTypeAware: 0}
	ctx := context.Background()
	for _, am := range arms {
		a := newArm(am.decay, byText)
		a.clock.Set(at)
		for _, id := range []string{"D1:1", "D1:2"} {
			if err := a.write(ctx, "conv-a", tr(id)); err != nil {
				t.Fatal(err)
			}
		}
		if err := a.sweepAt(ctx, at.Add(30*day)); err != nil {
			t.Fatal(err)
		}
		if n := a.store.Len(); n != 2 {
			t.Errorf("%s: %d memories after the sweep at exactly 30 days idle, want 2", am.name, n)
		}
		if err := a.sweepAt(ctx, at.Add(30*day+time.Second)); err != nil {
			t.Fatal(err)
		}
		if n := a.store.Len(); n != want[am.name] {
			t.Errorf("%s: %d memories after the sweep at 30 days and 1 s idle, want %d", am.name, n, want[am.name])
		}
	}
}

func TestRunSweepsOnGapDays(t *testing.T) {
	t.Parallel()
	a0 := time.Date(2023, 1, 1, 10, 0, 0, 0, time.UTC) // day 0
	// B is at raw cosine 0.95 to A: index score 0.975, a merge whenever A is still stored.
	byText := map[string]engram.Vector{"turn D1:1": {1, 0, 0}, "turn D2:1": unit(0.95, 1)}
	// Type-aware deletes A at the first sweep more than 30 days after 10:00 on day 0: the end
	// of day 30, 2023-02-01T00:00:00Z. The end of day 29 is 29 days 14 hours after A.
	for _, tc := range []struct {
		name  string
		b     time.Time
		owned map[string]bool // arm -> B gets its own memory
	}{
		{"day 40", time.Date(2023, 2, 10, 10, 0, 0, 0, time.UTC),
			map[string]bool{engram.DecayNone: false, engram.DecayUniform: false, engram.DecayTypeAware: true}},
		{"23:59:59 on day 30, before that day's sweep", time.Date(2023, 1, 31, 23, 59, 59, 0, time.UTC),
			map[string]bool{engram.DecayNone: false, engram.DecayUniform: false, engram.DecayTypeAware: false}},
		{"00:00:00 on day 31, the instant of day 30's sweep", time.Date(2023, 2, 1, 0, 0, 0, 0, time.UTC),
			map[string]bool{engram.DecayNone: false, engram.DecayUniform: false, engram.DecayTypeAware: true}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			conv := Conversation{
				ID:        "conv-a",
				Sessions:  []Session{{N: 1, At: a0, Turns: []Turn{tr("D1:1")}}, {N: 2, At: tc.b, Turns: []Turn{tr("D2:1")}}},
				Questions: []Question{question("turn D2:1", "D2:1")},
			}
			apart(t, conv, byText, "D1:1|D2:1")
			lastSweep := time.Date(tc.b.Year(), tc.b.Month(), tc.b.Day()+1, 0, 0, 0, 0, time.UTC)
			for name, rp := range replayArms(t, conv, byText) {
				a := rp.a
				if tc.owned[name] {
					if a.own["D2:1"] == "" || first(rp.ids[0]) != a.own["D2:1"] {
						t.Errorf("%s: own %v, merged %v, first result %q; want D2:1 its own memory, returned first",
							name, a.own, a.merged, first(rp.ids[0]))
					}
					if m, ok := a.store.Snapshot(engram.MemoryID(a.own["D2:1"])); !ok || !m.CreatedAt.Equal(tc.b) {
						t.Errorf("%s: D2:1 created %v, want %v", name, m.CreatedAt, tc.b)
					}
				} else if a.merged["D2:1"] == "" || a.merged["D2:1"] != a.own["D1:1"] {
					t.Errorf("%s: own %v, merged %v; want D2:1 merged into D1:1", name, a.own, a.merged)
				}
				if got := a.clock.Now(); !got.Equal(lastSweep) {
					t.Errorf("%s: clock after the replay %v, want the end of the last day %v", name, got, lastSweep)
				}
			}
		})
	}
}

func TestRunSoftThresholdBoundary(t *testing.T) {
	t.Parallel()
	// Type-aware hides an unaccessed episodic turn once R = e^(-dt/3 days) < 0.05: A is 9 days
	// old at the questions (R = e^-3 = 0.0498), B 8 days 23 h 31 min (R = 0.0501).
	aAt := time.Date(2023, 1, 1, 0, 0, 0, 0, time.UTC)
	bAt := time.Date(2023, 1, 1, 0, 29, 0, 0, time.UTC)
	last := time.Date(2023, 1, 10, 0, 0, 0, 0, time.UTC)
	byText := map[string]engram.Vector{
		"turn D1:1": {1, 0, 0}, "turn D2:1": {0, 1, 0}, "turn D3:1": {0, 0, 1},
		"question A": {1, 0, 0}, "question B": {0, 1, 0},
	}
	conv := Conversation{
		ID: "conv-a",
		Sessions: []Session{
			{N: 1, At: aAt, Turns: []Turn{tr("D1:1")}},
			{N: 2, At: bAt, Turns: []Turn{tr("D2:1")}},
			{N: 3, At: last, Turns: []Turn{tr("D3:1")}},
		},
		Questions: []Question{question("question A", "D1:1"), question("question B", "D2:1")},
	}
	apart(t, conv, byText)
	rps := replayArms(t, conv, byText)
	ta := rps[engram.DecayTypeAware]
	aID, bID := ta.a.own["D1:1"], ta.a.own["D2:1"]
	if slices.Contains(ta.ids[0], aID) || slices.Contains(ta.ids[1], aID) {
		t.Errorf("type-aware returned A, 9 days old: %v", ta.ids)
	}
	if !slices.Contains(ta.ids[1], bID) {
		t.Errorf("type-aware did not return B, 8 days 23 h 31 min old, for its question: %v", ta.ids[1])
	}
	if _, ok := ta.a.store.Snapshot(engram.MemoryID(aID)); !ok {
		t.Error("type-aware: A is no longer in the store; the soft threshold must hide it, not delete it")
	}
	none := rps[engram.DecayNone]
	if !slices.Contains(none.ids[0], none.a.own["D1:1"]) || !slices.Contains(none.ids[1], none.a.own["D2:1"]) {
		t.Errorf("none: results %v, want A and B returned for their questions", none.ids)
	}
}

func TestRunQuestionsAfterLastSession(t *testing.T) {
	t.Parallel()
	// Unit vectors with every turn pair below raw cosine 0.85 and every query's similarities
	// at least 0.112 apart (index score 0.056), so the blend's 0.01×R cannot reorder them.
	// cos: T1·T2 0.6, T1·T3 0.28, T1·T4 0, T2·T3 0.168, T2·T4 0.48, T3·T4 0.768.
	byText := map[string]engram.Vector{
		"turn D1:1": {1, 0, 0}, "turn D1:2": {0.6, 0.8, 0}, "turn D2:1": {0.28, 0, 0.96}, "turn D2:2": {0, 0.6, 0.8},
		"question 1": {0.28, 0, 0.96}, "question 2": {1, 0, 0}, "question 3": {0.6, 0.8, 0},
	}
	conv := Conversation{
		ID: "conv-a",
		Sessions: []Session{ // six days apart: under 8, so type-aware still returns day 0's turns
			{N: 1, At: time.Date(2023, 1, 1, 9, 0, 0, 0, time.UTC), Turns: []Turn{tr("D1:1"), tr("D1:2")}},
			{N: 2, At: time.Date(2023, 1, 7, 9, 0, 0, 0, time.UTC), Turns: []Turn{tr("D2:1"), tr("D2:2")}},
		},
		Questions: []Question{question("question 1", "D2:1"), question("question 2", "D1:1"), question("question 3", "D1:2")},
	}
	apart(t, conv, byText)
	rps := replayArms(t, conv, byText)
	for name, rp := range rps {
		want := []string{rp.a.own["D2:1"], rp.a.own["D1:1"], rp.a.own["D1:2"]}
		// Non-empty ids, so that two empty results cannot compare equal.
		if slices.Contains(want, "") || slices.ContainsFunc(rp.ids, func(ids []string) bool { return len(ids) == 0 }) {
			t.Fatalf("%s: own %v, ids %v; want every evidence turn stored and every question answered", name, rp.a.own, rp.ids)
		}
		got := []string{first(rp.ids[0]), first(rp.ids[1]), first(rp.ids[2])}
		if !slices.Equal(got, want) {
			t.Errorf("%s: first results %v, want %v (the latest session's evidence first, questions in file order)", name, got, want)
		}
		if !slices.EqualFunc(rp.ids, rps[engram.DecayNone].ids, slices.Equal) {
			t.Errorf("%s: ids %v differ from none's %v", name, rp.ids, rps[engram.DecayNone].ids)
		}
	}
}

func TestRunQuestionsBeforeLastSweep(t *testing.T) {
	t.Parallel()
	// A is at raw cosine 0.87 to B: index score (1 + 0.87)/2 = 0.935, at or above the auto-link
	// and propagation point 0.925 and below the dedup point 0.95, so writing B links A to it. A
	// is 29 days 18 hours idle at the questions and 30 days 6 hours at the last sweep,
	// 2023-02-11T00:00:00Z: type-aware hides it from recall, and only that sweep can delete it.
	byText := map[string]engram.Vector{"turn D1:1": unit(0.87, 1), "turn D2:1": {1, 0, 0}, "question B": {1, 0, 0}}
	sessions := []Session{
		{N: 1, At: time.Date(2023, 1, 11, 18, 0, 0, 0, time.UTC), Turns: []Turn{tr("D1:1")}},
		{N: 2, At: time.Date(2023, 2, 10, 12, 0, 0, 0, time.UTC), Turns: []Turn{tr("D2:1")}},
	}
	for _, tc := range []struct {
		name      string
		questions []Question
		present   int
	}{
		// Recall returns B and refreshes the last access of its strong neighbour A, so the
		// sweep that follows the questions keeps A.
		{"a question before the last sweep", []Question{question("question B", "D2:1")}, 2},
		{"no question", nil, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			conv := Conversation{ID: "conv-a", Sessions: sessions, Questions: tc.questions}
			apart(t, conv, byText, "D1:1|D2:1")
			a, _, err := replay(context.Background(), conv, engram.TypeAwareDecay{}, byText)
			if err != nil {
				t.Fatal(err)
			}
			if n := a.store.Len(); n != tc.present {
				t.Errorf("type-aware: %d memories after the last sweep, want %d", n, tc.present)
			}
		})
	}
}

func TestRunMergedEvidence(t *testing.T) {
	t.Parallel()
	at := time.Date(2023, 1, 1, 12, 0, 0, 0, time.UTC)
	// B is at raw cosine 0.95 to A, index score 0.975: B merges into A.
	byText := map[string]engram.Vector{"turn D1:1": {1, 0, 0}, "turn D1:2": unit(0.95, 1)}
	conv := Conversation{
		ID:        "conv-a",
		Sessions:  []Session{{N: 1, At: at, Turns: []Turn{tr("D1:1"), tr("D1:2")}}},
		Questions: []Question{question("turn D1:2", "D1:2")},
	}
	apart(t, conv, byText, "D1:1|D1:2")
	for name, rp := range replayArms(t, conv, byText) {
		if got := relevant(rp.a, conv.Questions[0]); !maps.Equal(got, map[string]bool{"merged:D1:2": true}) {
			t.Errorf("%s: relevant set %v, want only the placeholder merged:D1:2", name, got)
		}
		if first(rp.ids[0]) != rp.a.own["D1:1"] {
			t.Errorf("%s: first result %q, want A's memory %q", name, first(rp.ids[0]), rp.a.own["D1:1"])
		}
	}
	for name, res := range runOne(t, conv, byText) {
		if res.Recall != 0 || res.EvidenceTurns != 1 || res.EvidenceMerged != 1 {
			t.Errorf("%s: recall@5 %v, evidence turns %d, merged %d; want 0, 1, 1", name, res.Recall, res.EvidenceTurns, res.EvidenceMerged)
		}
	}
}

func TestRunPrunedEvidence(t *testing.T) {
	t.Parallel()
	byText := map[string]engram.Vector{"turn D1:1": {1, 0, 0}, "turn D2:1": {0, 1, 0}, "question A": {1, 0, 0}}
	conv := Conversation{
		ID: "conv-a",
		Sessions: []Session{ // the evidence is written 40 days before the latest session
			{N: 1, At: time.Date(2023, 1, 1, 12, 0, 0, 0, time.UTC), Turns: []Turn{tr("D1:1")}},
			{N: 2, At: time.Date(2023, 2, 10, 12, 0, 0, 0, time.UTC), Turns: []Turn{tr("D2:1")}},
		},
		Questions: []Question{question("question A", "D1:1")},
	}
	apart(t, conv, byText)
	rps := replayArms(t, conv, byText)
	ta := rps[engram.DecayTypeAware]
	aID := ta.a.own["D1:1"]
	if got := relevant(ta.a, conv.Questions[0]); !maps.Equal(got, map[string]bool{aID: true}) || aID == "" {
		t.Errorf("type-aware relevant set %v, want only A's store id %q", got, aID)
	}
	if _, ok := ta.a.store.Snapshot(engram.MemoryID(aID)); ok {
		t.Error("type-aware kept A, 40 days old")
	}
	if none := rps[engram.DecayNone]; first(none.ids[0]) != none.a.own["D1:1"] {
		t.Errorf("none: first result %q, want A's memory", first(none.ids[0]))
	}
	res := runOne(t, conv, byText)
	if res[engram.DecayTypeAware].Recall != 0 || res[engram.DecayNone].Recall != 1 {
		t.Errorf("recall@5 type-aware %v, none %v; want 0 and 1", res[engram.DecayTypeAware].Recall, res[engram.DecayNone].Recall)
	}
}

func TestRunAgeBuckets(t *testing.T) {
	t.Parallel()
	last := time.Date(2023, 6, 1, 12, 0, 0, 0, time.UTC)
	// cos: D4 to D2 0.8, D5 to D3 0.8, D5 to D4 0.48, D4 to D1 0.6; every other pair 0.
	byText := map[string]engram.Vector{
		"turn D1:1": {1, 0, 0}, "turn D2:1": {0, 1, 0}, "turn D3:1": {0, 0, 1}, "turn D4:1": {0.6, 0.8, 0},
		"turn D5:1": {0, 0.6, 0.8}, "question": {0.28, 0, 0.96},
	}
	conv := Conversation{
		ID: "conv-a",
		Sessions: []Session{
			{N: 4, At: last.Add(-63*day - time.Second), Turns: []Turn{tr("D4:1")}},
			{N: 3, At: last.Add(-63 * day), Turns: []Turn{tr("D3:1")}},
			{N: 2, At: last.Add(-9*day - time.Second), Turns: []Turn{tr("D2:1")}},
			{N: 1, At: last.Add(-9 * day), Turns: []Turn{tr("D1:1")}},
			{N: 5, At: last, Turns: []Turn{tr("D5:1")}},
		},
		Questions: []Question{question("question", "D1:1", "D2:1", "D3:1", "D4:1")},
	}
	apart(t, conv, byText)
	res := runOne(t, conv, byText)[engram.DecayNone]
	// Exactly 9 days: age<=9d. 9 days and 1 s, and exactly 63 days: 9d<age<=63d. 63 days and 1 s: age>63d.
	if want := [3]int{1, 2, 1}; res.AgePairs != want {
		t.Errorf("pairs by bucket %v, want %v", res.AgePairs, want)
	}
	if want := [3]float64{0.25, 0.5, 0.25}; res.AgeWeight != want {
		t.Errorf("weights by bucket %v, want %v", res.AgeWeight, want)
	}
}

func TestRunAgeWeighting(t *testing.T) {
	t.Parallel()
	at := time.Date(2023, 1, 1, 12, 0, 0, 0, time.UTC)
	// X = (1,0,0) and Y = (0,1,0) are stored. X' and X'' are at raw cosine 0.95 to X, and Y' at
	// 0.95 to Y, so the three merge and can never be returned. cos(X', X'') = 0.95² − 0.3122² =
	// 0.805; every other pair is at most 0.312.
	byText := map[string]engram.Vector{
		"turn D1:1": {1, 0, 0}, "turn D1:2": {0, 1, 0}, "turn D1:3": unit(0.95, 1), "turn D1:4": unit(0.95, -1),
		"turn D1:5": {0, 0.95, float32(math.Sqrt(1 - 0.95*0.95))}, "question 1": {0, 1, 0}, "question 2": {1, 0, 0},
	}
	conv := Conversation{
		ID:       "conv-a",
		Sessions: []Session{{N: 1, At: at, Turns: []Turn{tr("D1:1"), tr("D1:2"), tr("D1:3"), tr("D1:4"), tr("D1:5")}}},
		Questions: []Question{
			question("question 1", "D1:2"),                         // its one evidence turn, Y, returned: weight 1
			question("question 2", "D1:1", "D1:3", "D1:4", "D1:5"), // X returned, three merged: 1/4 of 4
		},
	}
	apart(t, conv, byText, "D1:1|D1:3", "D1:1|D1:4", "D1:2|D1:5")
	res := runOne(t, conv, byText)[engram.DecayNone]
	if got := res.AgeHit[0] / res.AgeWeight[0]; got != 0.625 || res.AgePairs[0] != 5 {
		t.Errorf("age<=9d figure %v over %d pairs, want (1 + 1/4) / (1 + 1) = 0.625 over 5", got, res.AgePairs[0])
	}
}

func TestRunStoreColumns(t *testing.T) {
	t.Parallel()
	// The last sweep is at 2023-02-11T00:00:00Z, the end of the latest session's day.
	// F: 82.5 days before it. A, B: 40.5 days. E: exactly 30 days. C, D: half a day; D is at
	// raw cosine 0.95 to C and merges. Other pairs: E·B 0.8, F·C 0.8, F·D 0.76, at most 0.6 else.
	byText := map[string]engram.Vector{
		"turn D1:1": {0.6, 0, 0.8}, "turn D2:1": {1, 0, 0}, "turn D2:2": {0, 1, 0}, "turn D3:1": {0.6, 0.8, 0},
		"turn D4:1": {0, 0, 1}, "turn D4:2": {0, float32(math.Sqrt(1 - 0.95*0.95)), 0.95},
	}
	conv := Conversation{
		ID: "conv-a",
		Sessions: []Session{
			{N: 1, At: time.Date(2022, 11, 20, 12, 0, 0, 0, time.UTC), Turns: []Turn{tr("D1:1")}},
			{N: 2, At: time.Date(2023, 1, 1, 12, 0, 0, 0, time.UTC), Turns: []Turn{tr("D2:1"), tr("D2:2")}},
			{N: 3, At: time.Date(2023, 1, 12, 0, 0, 0, 0, time.UTC), Turns: []Turn{tr("D3:1")}},
			{N: 4, At: time.Date(2023, 2, 10, 12, 0, 0, 0, time.UTC), Turns: []Turn{tr("D4:1"), tr("D4:2")}},
		},
	}
	apart(t, conv, byText, "D4:1|D4:2")
	r, err := Run(context.Background(), []Conversation{conv}, Stats{}, cacheOf(byText))
	if err != nil {
		t.Fatal(err)
	}
	if want := (ConvInfo{ID: "conv-a", Turns: 6, Within30: 3, Within82: 5}); len(r.Conversations) != 1 || r.Conversations[0] != want {
		t.Errorf("conversations %+v, want [%+v]", r.Conversations, want)
	}
	for _, am := range arms {
		if len(r.Arms[am.name]) != 1 {
			t.Fatalf("arm %s: %d results, want 1", am.name, len(r.Arms[am.name]))
		}
		res := r.Arms[am.name][0]
		if res.Written+res.Merged != 6 || res.Merged != 1 {
			t.Errorf("%s: written %d + merged %d, want 5 + 1 = 6 turns", am.name, res.Written, res.Merged)
		}
	}
	if res := r.Arms[engram.DecayNone][0]; res.Present != res.Written {
		t.Errorf("none: present %d, written %d; want all it wrote kept", res.Present, res.Written)
	}
	// Type-aware deletes what sat idle strictly more than 30 days: F, A and B.
	if res := r.Arms[engram.DecayTypeAware][0]; res.Present != 2 || res.Written-res.Present != 3 {
		t.Errorf("type-aware: present %d, pruned %d; want 2 and 3", res.Present, res.Written-res.Present)
	}
	ta := replayArms(t, conv, byText)[engram.DecayTypeAware].a
	for id, kept := range map[string]bool{"D1:1": false, "D2:1": false, "D2:2": false, "D3:1": true, "D4:1": true} {
		if _, ok := ta.store.Snapshot(engram.MemoryID(ta.own[id])); ok != kept {
			t.Errorf("type-aware: turn %s in the store %v, want %v", id, ok, kept)
		}
	}
}

func TestRunUniformHorizon(t *testing.T) {
	t.Parallel()
	// Uniform gives an unaccessed episodic turn S = 21 days: at 40 days R = e^(-40/21) =
	// 0.149, returned; at 70 days R = e^(-70/21) = 0.036 < 0.05, hidden, and still kept, since
	// the sweep needs R < 0.02. Type-aware deletes both once they are idle over 30 days.
	last := time.Date(2023, 6, 1, 12, 0, 0, 0, time.UTC)
	byText := map[string]engram.Vector{
		"turn D1:1": {1, 0, 0}, "turn D2:1": {0, 1, 0}, "turn D3:1": {0, 0, 1},
		"question 40": {0, 1, 0}, "question 70": {1, 0, 0},
	}
	conv := Conversation{
		ID: "conv-a",
		Sessions: []Session{
			{N: 1, At: last.Add(-70 * day), Turns: []Turn{tr("D1:1")}},
			{N: 2, At: last.Add(-40 * day), Turns: []Turn{tr("D2:1")}},
			{N: 3, At: last, Turns: []Turn{tr("D3:1")}},
		},
		Questions: []Question{question("question 40", "D2:1"), question("question 70", "D1:1")},
	}
	apart(t, conv, byText)
	rps := replayArms(t, conv, byText)
	for _, tc := range []struct {
		arm      string
		q        int    // the question's index
		turn     string // its evidence turn
		returned bool
	}{
		{engram.DecayNone, 0, "D2:1", true}, {engram.DecayNone, 1, "D1:1", true},
		{engram.DecayUniform, 0, "D2:1", true}, {engram.DecayUniform, 1, "D1:1", false},
		{engram.DecayTypeAware, 0, "D2:1", false},
	} {
		rp := rps[tc.arm]
		id := rp.a.own[tc.turn]
		if got := id != "" && slices.Contains(rp.ids[tc.q], id); got != tc.returned {
			t.Errorf("%s: evidence %s (memory %q) returned %v, want %v; results %v", tc.arm, tc.turn, id, got, tc.returned, rp.ids[tc.q])
		}
	}
}

func TestRunSameInstantByNumber(t *testing.T) {
	t.Parallel()
	// Sessions 1 and 2 share one instant, so only the session number orders them.
	body := `[{"qa": [], "conversation": {` +
		`"session_2": [{"speaker": "Ben", "dia_id": "D2:1", "text": "y"}], "session_2_date_time": "8:00 pm on 3 March, 2023", ` +
		`"session_1": [{"speaker": "Ana", "dia_id": "D1:1", "text": "x"}], "session_1_date_time": "8:00 pm on 3 March, 2023"` +
		`}, "sample_id": "conv-x"}]`
	path, sha, size := writeData(t, []byte(body))
	convs, _, err := Load(path, sha, size)
	if err != nil {
		t.Fatal(err)
	}
	byText := map[string]engram.Vector{`Ana said, "x"`: {1, 0, 0}, `Ben said, "y"`: {0, 1, 0}}
	a, _, err := replay(context.Background(), convs[0], engram.NullDecay{}, byText)
	if err != nil {
		t.Fatal(err)
	}
	if a.own["D1:1"] != "m000001" || a.own["D2:1"] != "m000002" {
		t.Errorf("own %v, want session 1's turn written first (m000001), then session 2's (m000002)", a.own)
	}
}

func TestRunTopFiveScored(t *testing.T) {
	t.Parallel()
	// Six turns on the six axis directions, all stored and retrievable, and one question whose
	// evidence is all six: recall returns five, and the metrics count five, so precision@5 is
	// 1 and recall@5 is 5/6.
	at := time.Date(2023, 1, 1, 12, 0, 0, 0, time.UTC)
	byText := map[string]engram.Vector{
		"turn D1:1": {1, 0, 0}, "turn D1:2": {0, 1, 0}, "turn D1:3": {0, 0, 1},
		"turn D1:4": {-1, 0, 0}, "turn D1:5": {0, -1, 0}, "turn D1:6": {0, 0, -1}, "question": {1, 1, 1},
	}
	conv := Conversation{
		ID:        "conv-a",
		Sessions:  []Session{{N: 1, At: at, Turns: []Turn{tr("D1:1"), tr("D1:2"), tr("D1:3"), tr("D1:4"), tr("D1:5"), tr("D1:6")}}},
		Questions: []Question{question("question", "D1:1", "D1:2", "D1:3", "D1:4", "D1:5", "D1:6")},
	}
	apart(t, conv, byText)
	for name, rp := range replayArms(t, conv, byText) {
		if len(rp.a.own) != 6 || len(rp.ids[0]) != K {
			t.Errorf("%s: %d memories stored, %d returned; want 6 and %d", name, len(rp.a.own), len(rp.ids[0]), K)
		}
	}
	if res := runOne(t, conv, byText)[engram.DecayNone]; res.Precision != 1 || math.Abs(res.Recall-5.0/6) > 1e-9 {
		t.Errorf("none: precision@5 %v, recall@5 %v; want 1 and 5/6", res.Precision, res.Recall)
	}
}

func TestRunBlendOrderNoRerank(t *testing.T) {
	t.Parallel()
	// Under type-aware, A is 4 days old at the question (R = e^(-4/3) = 0.264) and B is new
	// (R = 1). Raw cosines to the query: A 0.80, B 0.79, index scores 0.900 and 0.895. The
	// blend adds 0.01×R, 0.0026 and 0.0100, so B ranks first; a cosine rerank would put A
	// first. Under none both R are 1 and A ranks first. cos(A, B) = 0.264.
	last := time.Date(2023, 1, 5, 12, 0, 0, 0, time.UTC)
	byText := map[string]engram.Vector{"turn D1:1": unit(0.80, 1), "turn D2:1": unit(0.79, -1), "question": {1, 0, 0}}
	conv := Conversation{
		ID: "conv-a",
		Sessions: []Session{
			{N: 1, At: last.Add(-4 * day), Turns: []Turn{tr("D1:1")}},
			{N: 2, At: last, Turns: []Turn{tr("D2:1")}},
		},
		Questions: []Question{question("question", "D2:1")},
	}
	apart(t, conv, byText)
	rps := replayArms(t, conv, byText)
	ta, none := rps[engram.DecayTypeAware], rps[engram.DecayNone]
	if want := []string{ta.a.own["D2:1"], ta.a.own["D1:1"]}; ta.a.own["D1:1"] == "" || !slices.Equal(ta.ids[0], want) {
		t.Errorf("type-aware: results %v, want %v, B then A: the blend's order, not a rerank's", ta.ids[0], want)
	}
	if want := []string{none.a.own["D1:1"], none.a.own["D2:1"]}; none.a.own["D1:1"] == "" || !slices.Equal(none.ids[0], want) {
		t.Errorf("none: results %v, want %v, A then B", none.ids[0], want)
	}
}
```

- [ ] **Step 3: Run them and see the assertions fail**

Run: `go vet ./eval/locomo/ && go test -race -count=1 -run 'TestRun|TestSweepGraceBoundary' ./eval/locomo/`
Expected: FAIL in all sixteen tests, each on an assertion. The final edit of the plan ran this against the stub; one line per test, the first assertion it reports:

```
--- FAIL: TestRunRefusesMissingVector      run_test.go:167: Run = (&{{  0}  {0 0 0 0 0 0 0 0 0 0 0} [] map[]}, <nil>), want no results and an error   (both subtests)
--- FAIL: TestRunWriteBranches             run_test.go:199: arm none: 0 id lists, want one per question (3)
--- FAIL: TestSweepGraceBoundary           run_test.go:247: none: 0 memories after the sweep at exactly 30 days idle, want 2
--- FAIL: TestRunSweepsOnGapDays           run_test.go:285: arm none: 0 id lists, want one per question (1)   (all three subtests)
--- FAIL: TestRunSoftThresholdBoundary     run_test.go:327: arm none: 0 id lists, want one per question (2)
--- FAIL: TestRunQuestionsAfterLastSession run_test.go:363: arm none: 0 id lists, want one per question (3)
--- FAIL: TestRunQuestionsBeforeLastSweep  run_test.go:409: type-aware: 0 memories after the last sweep, want 2   (and want 1)
--- FAIL: TestRunMergedEvidence            run_test.go:426: arm none: 0 id lists, want one per question (1)
--- FAIL: TestRunPrunedEvidence            run_test.go:453: arm none: 0 id lists, want one per question (1)
--- FAIL: TestRunAgeBuckets                run_test.go:491: arm none: 0 results, want 1
--- FAIL: TestRunAgeWeighting              run_test.go:520: arm none: 0 results, want 1
--- FAIL: TestRunStoreColumns              run_test.go:550: conversations [], want [{ID:conv-a Turns:6 Within30:3 Within82:5}]
--- FAIL: TestRunUniformHorizon            run_test.go:596: arm none: 0 id lists, want one per question (2)
--- FAIL: TestRunSameInstantByNumber       run_test.go:633: own map[], want session 1's turn written first (m000001), then session 2's (m000002)
--- FAIL: TestRunTopFiveScored             run_test.go:653: arm none: 0 id lists, want one per question (1)
--- FAIL: TestRunBlendOrderNoRerank        run_test.go:680: arm none: 0 id lists, want one per question (1)
```

(Line numbers are those of the file after Step 2. Go prints the tests in the order they finish, which varies under `t.Parallel`; the list above is in file order.)

- [ ] **Step 4: Implement the replay and scoring**

Replace `eval/locomo/run.go`. The wiring mirrors `buildArm` (`eval/arm.go:142-162`) by public constructor calls only; the day loop is design.md D6; the writes are D7; the scoring is D8. No goroutine and no wall-clock read; maps reach no output except through sorted or fixed-order slices.

```go
package locomo

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"math"
	"time"

	"github.com/Fraancuus/engram"
	"github.com/Fraancuus/engram/eval"
	"github.com/Fraancuus/engram/mcp"
	"github.com/Fraancuus/engram/mock"
	"github.com/Fraancuus/engram/sweep"
)

// K is the result count per question: the synthetic run's default, fixed so it is not a knob.
const K = 5

const day = 24 * time.Hour

// Age bucket edges, the whole days just above recall's two horizons for an unaccessed
// episodic turn: 3 × ln 20 = 8.99 days under type-aware, 21 × ln 20 = 62.9 under uniform.
const (
	ageEdge1 = 9 * day
	ageEdge2 = 63 * day
)

// within82 is 21 × ln 50 = 82.15 days: past it, uniform's sweep deletes an unaccessed turn.
var within82 = time.Duration(21 * math.Log(50) * float64(day))

// arms are the three decay models, in report order. They differ only in the decay model.
var arms = []struct {
	name  string
	decay engram.DecayModel
}{
	{engram.DecayNone, engram.NullDecay{}},
	{engram.DecayUniform, engram.UniformDecay{}},
	{engram.DecayTypeAware, engram.TypeAwareDecay{}},
}

// Results is every arm's result on every conversation of one run.
type Results struct {
	Header        Header // data sha256, model, dim, from the cache
	CacheSHA256   string
	Stats         Stats
	Conversations []ConvInfo              // file order
	Arms          map[string][]ConvResult // arm name -> one result per conversation, file order
}

// ConvInfo is what the per-conversation table prints beside the arms.
type ConvInfo struct {
	ID                        string
	Turns, Within30, Within82 int // Within82: at most 21 × ln 50 = 82.15 days before the last sweep
}

// ConvResult is one arm's result on one conversation.
type ConvResult struct {
	Precision, Recall, NDCG, MRR  float64    // means over the scored questions
	Written, Merged, Present      int        // own memories created, turns merged at write, store size after the last sweep
	EvidenceTurns, EvidenceMerged int        // distinct evidence turns, and those merged
	AgeHit, AgeWeight             [3]float64 // by age bucket: summed 1/n weights of the pairs in the top 5, and of all pairs
	AgePairs                      [3]int     // by age bucket: the raw number of pairs
}

// arm is one decay model's live pipeline over one conversation.
type arm struct {
	decay  engram.DecayModel
	store  *mock.MemStore
	tools  *mcp.Tools
	clock  *eval.Clock
	own    map[string]string // turn id -> store id of the turn's own memory
	merged map[string]string // turn id -> store id the turn was merged into
}

// newArm builds one arm. byText maps each text of the conversation to its vector, built by Run
// from the cache.
func newArm(decay engram.DecayModel, byText map[string]engram.Vector) *arm {
	emb := mock.NewLookupEmbedder()
	for text, v := range byText { // registration order does not matter: a map lookup
		emb.Register(text, v)
	}
	store := mock.NewMemStore()
	clock := &eval.Clock{}
	tools := mcp.NewTools(emb, mock.CosineReranker{Embedder: emb}, decay, store, clock,
		mcp.WithIDGenerator(sequentialIDs()), mcp.WithoutRerank())
	return &arm{decay: decay, store: store, tools: tools, clock: clock,
		own: map[string]string{}, merged: map[string]string{}}
}

// sequentialIDs yields m000001, m000002 and so on, as the eval's arms do.
func sequentialIDs() func() (engram.MemoryID, error) {
	n := 0
	return func() (engram.MemoryID, error) {
		n++
		return engram.MemoryID(fmt.Sprintf("m%06d", n)), nil
	}
}

// write stores one turn through Remember and records whether it got its own memory or merged.
func (a *arm) write(ctx context.Context, ns string, t Turn) error {
	out, err := a.tools.Remember(ctx, mcp.RememberInput{Content: t.Content, Type: string(engram.Episodic), Namespace: ns})
	if err != nil {
		return fmt.Errorf("turn %s: %w", t.ID, err)
	}
	if out.Deduped {
		a.merged[t.ID] = out.MemoryID
	} else {
		a.own[t.ID] = out.MemoryID
	}
	return nil
}

// sweepAt runs one sweep pass at now, built as the eval builds it (eval/arm.go:215-217).
func (a *arm) sweepAt(ctx context.Context, now time.Time) error {
	a.clock.Set(now)
	sw := sweep.New(a.store, a.decay, a.clock, time.Hour, eval.SweepGrace, eval.SweepHardFloor,
		max(a.store.Len(), 1), slog.New(slog.NewTextHandler(io.Discard, nil)))
	if _, err := sw.SweepOnce(ctx, now); err != nil {
		return fmt.Errorf("sweep at %s: %w", now.Format(time.RFC3339), err)
	}
	return nil
}

// midnight is the UTC start of t's day.
func midnight(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}

// lastSweep is the end of the latest session's day, when the replay's last sweep runs.
func lastSweep(conv Conversation) time.Time {
	return midnight(conv.Sessions[len(conv.Sessions)-1].At).Add(day)
}

// replay runs one conversation under one decay model. It returns the arm after the last sweep
// and, for each scored question in file order, the ids recall returned in rank order. Run
// scores from it; the tests use it to inspect an arm's store and the returned ids.
func replay(ctx context.Context, conv Conversation, decay engram.DecayModel, byText map[string]engram.Vector) (*arm, [][]string, error) {
	a := newArm(decay, byText)
	first, end := midnight(conv.Sessions[0].At), lastSweep(conv)
	var ids [][]string
	next := 0 // the first session not yet written
	for start := first; start.Before(end); start = start.Add(day) {
		dayEnd := start.Add(day) // the end of day d is the start of day d+1: the clock never goes back
		for ; next < len(conv.Sessions) && conv.Sessions[next].At.Before(dayEnd); next++ {
			s := conv.Sessions[next]
			a.clock.Set(s.At)
			for _, t := range s.Turns {
				if err := a.write(ctx, conv.ID, t); err != nil {
					return nil, nil, err
				}
			}
		}
		if dayEnd.Equal(end) { // the last day: questions after its sessions, before its sweep
			k := K
			for i, q := range conv.Questions {
				out, err := a.tools.Recall(ctx, mcp.RecallInput{Query: q.Text, Namespaces: []string{conv.ID}, K: &k})
				if err != nil {
					return nil, nil, fmt.Errorf("scored question %d: %w", i, err)
				}
				ret := make([]string, len(out.Results))
				for j, h := range out.Results {
					ret[j] = h.ID
				}
				ids = append(ids, ret)
			}
		}
		if err := a.sweepAt(ctx, dayEnd); err != nil {
			return nil, nil, err
		}
	}
	return a, ids, nil
}

// relevant is q's relevant set in a: per distinct evidence turn, its own store id, or
// merged:<dia_id> when it was merged at write, which no recall can return.
func relevant(a *arm, q Question) map[string]bool {
	rel := make(map[string]bool, len(q.Evidence))
	for _, e := range q.Evidence {
		rel[relID(a, e)] = true
	}
	return rel
}

// relID is the id an evidence turn counts as in a's relevant sets. A pruned turn keeps its
// store id, which recall simply never returns.
func relID(a *arm, turn string) string {
	if id, ok := a.own[turn]; ok {
		return id
	}
	return "merged:" + turn
}

// bucket is the age bucket of evidence aged age when asked: age<=9d, 9d<age<=63d, age>63d.
func bucket(age time.Duration) int {
	switch {
	case age <= ageEdge1:
		return 0
	case age <= ageEdge2:
		return 1
	}
	return 2
}

// score scores one replayed arm over its conversation's scored questions.
func score(conv Conversation, a *arm, ids [][]string) ConvResult {
	latest := conv.Sessions[len(conv.Sessions)-1].At
	at := map[string]time.Time{} // turn id -> its session's time
	for _, s := range conv.Sessions {
		for _, t := range s.Turns {
			at[t.ID] = s.At
		}
	}
	res := ConvResult{Written: len(a.own), Merged: len(a.merged), Present: a.store.Len()}
	var prec, rec, ndcg, mrr []float64
	evidence := map[string]bool{}
	for i, q := range conv.Questions {
		ret, rel := ids[i], relevant(a, q)
		prec = append(prec, eval.PrecisionAt(ret, rel, K))
		rec = append(rec, eval.RecallAt(ret, rel, K))
		ndcg = append(ndcg, eval.NDCGAt(ret, rel, K))
		mrr = append(mrr, eval.ReciprocalRank(ret, rel, K))
		top := map[string]bool{}
		for _, id := range ret[:min(K, len(ret))] {
			top[id] = true
		}
		w := 1 / float64(len(q.Evidence))
		for _, e := range q.Evidence {
			b := bucket(latest.Sub(at[e]))
			res.AgePairs[b]++
			res.AgeWeight[b] += w
			if top[relID(a, e)] {
				res.AgeHit[b] += w
			}
			if !evidence[e] {
				evidence[e] = true
				if _, ok := a.merged[e]; ok {
					res.EvidenceMerged++
				}
			}
		}
	}
	res.EvidenceTurns = len(evidence)
	res.Precision, res.Recall = eval.Aggregate(prec).Mean, eval.Aggregate(rec).Mean
	res.NDCG, res.MRR = eval.Aggregate(ndcg).Mean, eval.Aggregate(mrr).Mean
	return res
}

// info counts a conversation's turns, and those whose session is at most 30 and at most
// 82.15 days before its last sweep.
func info(conv Conversation) ConvInfo {
	ci := ConvInfo{ID: conv.ID}
	end := lastSweep(conv)
	for _, s := range conv.Sessions {
		n := len(s.Turns)
		ci.Turns += n
		if end.Sub(s.At) <= 30*day {
			ci.Within30 += n
		}
		if end.Sub(s.At) <= within82 {
			ci.Within82 += n
		}
	}
	return ci
}

// vectors maps every text of conv to its vector in c. A missing vector names the turn's
// dia_id or the question's index, never the text.
func vectors(conv Conversation, c *Cache) (map[string]engram.Vector, error) {
	const hint = "run go run ./cmd/eval-locomo -embed"
	m := map[string]engram.Vector{}
	for _, s := range conv.Sessions {
		for _, t := range s.Turns {
			v, ok := c.Vectors[key(t.Content)]
			if !ok {
				return nil, fmt.Errorf("conversation %s: no vector for turn %s; %s", conv.ID, t.ID, hint)
			}
			m[t.Content] = v
		}
	}
	for i, q := range conv.Questions {
		v, ok := c.Vectors[key(q.Text)]
		if !ok {
			return nil, fmt.Errorf("conversation %s: no vector for scored question %d; %s", conv.ID, i, hint)
		}
		m[q.Text] = v
	}
	return m, nil
}

// Run replays every conversation under each arm on the cache's vectors and scores the questions.
func Run(ctx context.Context, convs []Conversation, st Stats, c *Cache) (*Results, error) {
	byText := make([]map[string]engram.Vector, len(convs))
	for i, conv := range convs { // every vector is checked before any replay starts
		m, err := vectors(conv, c)
		if err != nil {
			return nil, err
		}
		byText[i] = m
	}
	r := &Results{Header: c.Header, CacheSHA256: c.SHA256, Stats: st, Arms: map[string][]ConvResult{}}
	for _, conv := range convs {
		r.Conversations = append(r.Conversations, info(conv))
	}
	for _, am := range arms {
		for i, conv := range convs {
			a, ids, err := replay(ctx, conv, am.decay, byText[i])
			if err != nil {
				return nil, fmt.Errorf("conversation %s, arm %s: %w", conv.ID, am.name, err)
			}
			r.Arms[am.name] = append(r.Arms[am.name], score(conv, a, ids))
		}
	}
	return r, nil
}
```

- [ ] **Step 5: Run them and see them pass**

Run: `go test -race -count=1 -run 'TestRun|TestSweepGraceBoundary' -v ./eval/locomo/ && gofmt -l eval/ && go vet ./eval/locomo/`
Expected: `--- PASS` for all sixteen (`TestRunSweepsOnGapDays` with 3 subtests, `TestRunQuestionsBeforeLastSweep` with 2, `TestRunRefusesMissingVector` with 2); `ok  	github.com/Fraancuus/engram/eval/locomo	2.094s` in the final edit's run; nothing from `gofmt` or `vet`.

- [ ] **Step 6: Commit**

```bash
graphify update .
git add eval/locomo/run.go eval/locomo/run_test.go
git commit -m "feat(eval/locomo): replay each conversation on virtual days and score the evidence"
```

---

### Task 5: `eval/locomo`: the report

**Files:**
- Create: `eval/locomo/report.go`
- Test: `eval/locomo/run_test.go` (replace the import block, append the report tests)

**Interfaces:**
- Consumes: `Results`, `ConvInfo`, `ConvResult`, `arms`, `K` (Task 4); `eval.Aggregate` (Task 1); `fixtureStrings` (Task 3); `loadFixture`, `fixtureVectors`, `cacheOf` (Tasks 2 and 4).
- Produces: `func WriteTable(w io.Writer, r *Results)`, text only, no error return; the unexported `caption`, `label` and `meanStd`.

- [ ] **Step 1: Stub the report**

`eval/locomo/report.go`:

```go
package locomo

import "io"

// WriteTable prints the external check's report: the header lines, the arm table, the
// merged-evidence line, the age table and the per-conversation table.
func WriteTable(w io.Writer, r *Results) {}
```

- [ ] **Step 2: Write the failing report tests**

In `eval/locomo/run_test.go`, replace the import block with:

```go
import (
	"bytes"
	"context"
	"maps"
	"math"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Fraancuus/engram"
	"github.com/Fraancuus/engram/eval"
	"github.com/Fraancuus/engram/mock"
)
```

and append:

```go

// fixtureReport runs the check over tiny.json and returns the printed report.
func fixtureReport(t *testing.T) string {
	t.Helper()
	convs, st := loadFixture(t)
	r, err := Run(context.Background(), convs, st, cacheOf(fixtureVectors(t, convs)))
	if err != nil {
		t.Fatal(err)
	}
	var b bytes.Buffer
	WriteTable(&b, r)
	return b.String()
}

func TestWriteTable(t *testing.T) {
	t.Parallel()
	out := fixtureReport(t)
	lines := strings.Split(out, "\n")
	if len(lines) < 7 {
		t.Fatalf("report has %d lines:\n%s", len(lines), out)
	}
	const caption = "With every turn typed episodic, the type-aware arm differs from the uniform arm only by its rate constant (2 days against 14). This table shows what forgetting changes on text this project did not generate. It does not test whether type-aware decay beats uniform decay."
	head := []string{
		"external check: LoCoMo (not gated, not part of the CI baseline)",
		caption,
		"data: locomo10.json sha256 test-data",
		"vectors: model BAAI/bge-small-en-v1.5, dim 3, cache sha256 test-cache",
		"k 5, rerank none; every turn typed episodic; questions asked after the last session; GOARCH " + runtime.GOARCH,
		"conversations 2, sessions 5, turns 10 (1 with a caption)",
		"questions 7: category 5 skipped 1, categories 1 to 4 6, no evidence 1, scored 5; evidence ids repaired 2, dropped 2",
	}
	for i, want := range head {
		if lines[i] != want {
			t.Errorf("line %d = %q\nwant %q", i+1, lines[i], want)
		}
	}
	if n := strings.Count(out, caption); n != 1 {
		t.Errorf("caption appears %d times, want once", n)
	}

	// The four sections after the header lines, found by their first line and then checked in
	// order: the arm table, the merged-evidence line, the age table, the per-conversation table.
	// The fixture's merged-evidence counts are 0: none and uniform merge one turn (conv-a's
	// D3:1), which is not evidence, so a line that printed the merged turns would show 1.
	const mergedLine = "evidence turns with no memory of their own (merged at write): none 0, uniform 0, type-aware (episodic only) 0, of 8"
	find := func(name string, match func(string) bool) int {
		i := slices.IndexFunc(lines, match)
		if i < 0 || i+3 >= len(lines) {
			t.Fatalf("no %s:\n%s", name, out)
		}
		return i
	}
	at := find("arm table", func(l string) bool { return strings.HasPrefix(l, "arm ") && strings.Contains(l, "precision@5") })
	me := find("merged-evidence line", func(l string) bool { return l == mergedLine })
	ag := find("age table", func(l string) bool { return strings.HasPrefix(l, "arm ") && strings.Contains(l, "age<=9d") })
	pc := find("per-conversation table", func(l string) bool { return l == "per conversation" })
	if at < len(head) || me <= at+3 || ag <= me || pc <= ag+3 {
		t.Errorf("sections at lines %d (arm table), %d (merged evidence), %d (age table), %d (per conversation); want them in that order after the %d header lines",
			at+1, me+1, ag+1, pc+1, len(head))
	}

	// The arm table: columns, then rows none, uniform, type-aware (episodic only), each with
	// four mean±std cells and the store columns written, merged, pruned and present. The
	// fixture's known recall@5 of type-aware, 0.667±0.471, is the mean and sample deviation of
	// conv-a's 1/3 (the mean of its three questions) and conv-b's 1 (of its two).
	if got, want := strings.Fields(lines[at]), []string{"arm", "precision@5", "recall@5", "ndcg@5", "mrr", "written", "merged", "pruned", "present"}; !slices.Equal(got, want) {
		t.Errorf("arm table columns %q, want %q", got, want)
	}
	meanStd := regexp.MustCompile(`^\d\.\d{3}±\d\.\d{3}$`)
	for i, row := range []struct {
		label, recall string
		store         []string
	}{
		{"none", "1.000±0.000", []string{"9", "1", "0", "9"}},
		{"uniform", "1.000±0.000", []string{"9", "1", "0", "9"}},
		{"type-aware (episodic only)", "0.667±0.471", []string{"10", "0", "4", "6"}},
	} {
		line := lines[at+1+i]
		cells := strings.Fields(strings.TrimPrefix(line, row.label))
		if !strings.HasPrefix(line, row.label+" ") || len(cells) != 8 || cells[1] != row.recall || !slices.Equal(cells[4:], row.store) {
			t.Errorf("arm table row %d = %q, want %s, recall@5 %s, written, merged, pruned and present %q", i+1, line, row.label, row.recall, row.store)
			continue
		}
		for _, c := range cells[:4] {
			if !meanStd.MatchString(c) {
				t.Errorf("arm table row %d: cell %q is not mean±std with three decimals", i+1, c)
			}
		}
	}

	// The age table: rows none, uniform, type-aware (episodic only), each cell a six-decimal
	// figure and the raw pair count. none's age<=9d cell pools both conversations: conv-a's
	// one pair and conv-b's three, all returned.
	if got, want := strings.Fields(lines[ag]), []string{"arm", "age<=9d", "9d<age<=63d", "age>63d"}; !slices.Equal(got, want) {
		t.Errorf("age table columns %q, want %q", got, want)
	}
	cell := regexp.MustCompile(`(\d\.\d{6}|n/a) \(\d+ pairs\)`)
	for i, label := range []string{"none", "uniform", "type-aware (episodic only)"} {
		line := lines[ag+1+i]
		if !strings.HasPrefix(line, label+" ") || len(cell.FindAllString(line, -1)) != 3 {
			t.Errorf("age table row %d = %q, want %s with three figure-and-count cells", i+1, line, label)
		}
	}
	if got := cell.FindString(lines[ag+1]); got != "1.000000 (4 pairs)" {
		t.Errorf("none's age<=9d cell %q, want 1.000000 (4 pairs)", got)
	}

	// The per-conversation table names its arms in rows, two conversations by three arms.
	if pc+7 >= len(lines) {
		t.Fatalf("per-conversation table too short:\n%s", out)
	}
	if got, want := strings.Fields(lines[pc+1]), []string{"conversation", "arm", "turns", "turns<=30d", "turns<=82d", "present", "merged", "recall@5"}; !slices.Equal(got, want) {
		t.Errorf("per-conversation columns %q, want %q", got, want)
	}
	i := 0
	for _, conv := range []string{"conv-a", "conv-b"} {
		for _, label := range []string{"none", "uniform", "type-aware (episodic only)"} {
			row := regexp.MustCompile(`^` + conv + ` +` + regexp.QuoteMeta(label) + ` +\d`)
			if !row.MatchString(lines[pc+2+i]) {
				t.Errorf("per-conversation row %d = %q, want %s then %s", i+1, lines[pc+2+i], conv, label)
			}
			i++
		}
	}

	// Outside the caption, the third arm is never labelled type-aware alone.
	for i, l := range lines {
		if i != 1 && strings.Count(l, "type-aware") != strings.Count(l, "type-aware (episodic only)") {
			t.Errorf("line %d labels the third arm without (episodic only): %q", i+1, l)
		}
	}
	if regexp.MustCompile(`\bms\b`).MatchString(out) {
		t.Error("report prints a latency")
	}
	for _, s := range fixtureStrings {
		if strings.Contains(out, s) {
			t.Errorf("report prints fixture text %q", s)
		}
	}
}

func TestRunTwiceSameBytes(t *testing.T) {
	t.Parallel()
	a, b := fixtureReport(t), fixtureReport(t)
	if a == "" {
		t.Fatal("the report is empty")
	}
	if a != b {
		t.Errorf("two runs printed different reports:\n%s\n----\n%s", a, b)
	}
}
```

- [ ] **Step 3: Run them and see the assertions fail**

Run: `go vet ./eval/locomo/ && go test -race -count=1 -run 'TestWriteTable|TestRunTwiceSameBytes' ./eval/locomo/`
Expected:

```
--- FAIL: TestWriteTable
    run_test.go:711: report has 1 lines:
--- FAIL: TestRunTwiceSameBytes
    run_test.go:837: the report is empty
```

- [ ] **Step 4: Implement the report**

Replace `eval/locomo/report.go`. The layout, title and caption are design.md D9's, with the `tabwriter` settings of `eval.WriteTable` (`eval/report.go:97`). The age figures print with six decimals and an empty bucket prints `n/a (0 pairs)` (D9). In the final edit of the plan, `TestWriteTable` failed against this file with `%.3f` age figures ("age table row 1 = ... want none with three figure-and-count cells"; "none's age<=9d cell ... want 1.000000 (4 pairs)") and passed with `%.6f`.

```go
package locomo

import (
	"fmt"
	"io"
	"runtime"
	"strings"
	"text/tabwriter"

	"github.com/Fraancuus/engram"
	"github.com/Fraancuus/engram/eval"
)

// caption is the report's second line, so a pasted header keeps the disclaimer.
const caption = "With every turn typed episodic, the type-aware arm differs from the uniform arm only by its rate constant (2 days against 14). This table shows what forgetting changes on text this project did not generate. It does not test whether type-aware decay beats uniform decay."

// label is an arm's name in every table: the third arm always carries "(episodic only)".
func label(name string) string {
	if name == engram.DecayTypeAware {
		return name + " (episodic only)"
	}
	return name
}

func meanStd(xs []float64) string {
	s := eval.Aggregate(xs)
	return fmt.Sprintf("%.3f±%.3f", s.Mean, s.Std)
}

// WriteTable prints the external check's report: the header lines, the arm table, the
// merged-evidence line, the age table and the per-conversation table.
func WriteTable(w io.Writer, r *Results) {
	p := func(format string, a ...any) { _, _ = fmt.Fprintf(w, format, a...) }
	st := r.Stats
	p("external check: LoCoMo (not gated, not part of the CI baseline)\n%s\n", caption)
	p("data: locomo10.json sha256 %s\n", r.Header.DataSHA256)
	p("vectors: model %s, dim %d, cache sha256 %s\n", r.Header.Model, r.Header.Dim, r.CacheSHA256)
	p("k %d, rerank none; every turn typed episodic; questions asked after the last session; GOARCH %s\n", K, runtime.GOARCH)
	p("conversations %d, sessions %d, turns %d (%d with a caption)\n", st.Conversations, st.Sessions, st.Turns, st.Captioned)
	p("questions %d: category 5 skipped %d, categories 1 to 4 %d, no evidence %d, scored %d; evidence ids repaired %d, dropped %d\n",
		st.Questions, st.Category5, st.Category1To4, st.NoEvidence, st.Scored, st.Repaired, st.Dropped)

	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	_, _ = fmt.Fprintf(tw, "\narm\tprecision@%d\trecall@%d\tndcg@%d\tmrr\twritten\tmerged\tpruned\tpresent\n", K, K, K)
	var merged []string
	evidenceTurns := 0
	for _, am := range arms {
		var prec, rec, ndcg, mrr []float64
		var written, mergedTurns, present, mergedEvidence int
		evidenceTurns = 0
		for _, c := range r.Arms[am.name] {
			prec, rec = append(prec, c.Precision), append(rec, c.Recall)
			ndcg, mrr = append(ndcg, c.NDCG), append(mrr, c.MRR)
			written, mergedTurns, present = written+c.Written, mergedTurns+c.Merged, present+c.Present
			mergedEvidence, evidenceTurns = mergedEvidence+c.EvidenceMerged, evidenceTurns+c.EvidenceTurns
		}
		_, _ = fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%d\t%d\t%d\t%d\n", label(am.name),
			meanStd(prec), meanStd(rec), meanStd(ndcg), meanStd(mrr), written, mergedTurns, written-present, present)
		merged = append(merged, fmt.Sprintf("%s %d", label(am.name), mergedEvidence))
	}
	_ = tw.Flush() // a failing w fails the next write too; WriteTable has no error return

	p("\nevidence turns with no memory of their own (merged at write): %s, of %d\n", strings.Join(merged, ", "), evidenceTurns)

	p("\nrecall@%d of evidence by age when asked (pooled; each pair weighs 1/n, n the evidence turns of its question)\n", K)
	tw = tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	_, _ = fmt.Fprint(tw, "arm\tage<=9d\t9d<age<=63d\tage>63d\n")
	for _, am := range arms {
		var hit, weight [3]float64
		var pairs [3]int
		for _, c := range r.Arms[am.name] {
			for b := range 3 {
				hit[b], weight[b], pairs[b] = hit[b]+c.AgeHit[b], weight[b]+c.AgeWeight[b], pairs[b]+c.AgePairs[b]
			}
		}
		_, _ = fmt.Fprint(tw, label(am.name))
		for b := range 3 {
			figure := "n/a"
			if weight[b] > 0 {
				figure = fmt.Sprintf("%.6f", hit[b]/weight[b]) // six decimals: P2 is judged on the printed figure
			}
			_, _ = fmt.Fprintf(tw, "\t%s (%d pairs)", figure, pairs[b])
		}
		_, _ = fmt.Fprintln(tw)
	}
	_ = tw.Flush()

	p("\nper conversation\n")
	tw = tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	_, _ = fmt.Fprint(tw, "conversation\tarm\tturns\tturns<=30d\tturns<=82d\tpresent\tmerged\trecall@5\n")
	for i, ci := range r.Conversations {
		for _, am := range arms {
			c := r.Arms[am.name][i]
			_, _ = fmt.Fprintf(tw, "%s\t%s\t%d\t%d\t%d\t%d\t%d\t%.3f\n", ci.ID, label(am.name),
				ci.Turns, ci.Within30, ci.Within82, c.Present, c.Merged, c.Recall)
		}
	}
	_ = tw.Flush()
}
```

On the fixture the report reads, in the final edit's run (vectors from `fixtureVectors`, so the figures say nothing about the benchmark):

```
external check: LoCoMo (not gated, not part of the CI baseline)
With every turn typed episodic, the type-aware arm differs from the uniform arm only by its rate constant (2 days against 14). This table shows what forgetting changes on text this project did not generate. It does not test whether type-aware decay beats uniform decay.
data: locomo10.json sha256 test-data
vectors: model BAAI/bge-small-en-v1.5, dim 3, cache sha256 test-cache
k 5, rerank none; every turn typed episodic; questions asked after the last session; GOARCH amd64
conversations 2, sessions 5, turns 10 (1 with a caption)
questions 7: category 5 skipped 1, categories 1 to 4 6, no evidence 1, scored 5; evidence ids repaired 2, dropped 2

arm                         precision@5  recall@5     ndcg@5       mrr          written  merged  pruned  present
none                        0.350±0.071  1.000±0.000  0.694±0.022  0.639±0.039  9        1       0       9
uniform                     0.350±0.071  1.000±0.000  0.694±0.022  0.639±0.039  9        1       0       9
type-aware (episodic only)  0.183±0.165  0.667±0.471  0.522±0.266  0.500±0.236  10       0       4       6

evidence turns with no memory of their own (merged at write): none 0, uniform 0, type-aware (episodic only) 0, of 8

recall@5 of evidence by age when asked (pooled; each pair weighs 1/n, n the evidence turns of its question)
arm                         age<=9d             9d<age<=63d         age>63d
none                        1.000000 (4 pairs)  1.000000 (5 pairs)  n/a (0 pairs)
uniform                     1.000000 (4 pairs)  1.000000 (5 pairs)  n/a (0 pairs)
type-aware (episodic only)  1.000000 (4 pairs)  0.000000 (5 pairs)  n/a (0 pairs)

per conversation
conversation  arm                         turns  turns<=30d  turns<=82d  present  merged  recall@5
conv-a        none                        6      2           6           5        1       1.000
conv-a        uniform                     6      2           6           5        1       1.000
conv-a        type-aware (episodic only)  6      2           6           2        0       0.333
conv-b        none                        4      4           4           4        0       1.000
conv-b        uniform                     4      4           4           4        0       1.000
conv-b        type-aware (episodic only)  4      4           4           4        0       1.000
```

- [ ] **Step 5: Run them and see them pass**

Run: `go test -race -count=1 -run 'TestWriteTable|TestRunTwiceSameBytes' -v ./eval/locomo/ && gofmt -l eval/`
Expected: `--- PASS: TestWriteTable`, `--- PASS: TestRunTwiceSameBytes`, `ok`, nothing from `gofmt`.

- [ ] **Step 6: The package is fast and reads no wall clock (tasks.md 5.3)**

Run: `go test -race -count=1 ./eval/locomo/ && grep -rnE 'time\.(Now|Since|Until)' eval/locomo/`
Expected: `ok  	github.com/Fraancuus/engram/eval/locomo` in under 5 s (2.123s in the final edit's run, 28 tests), and the grep prints nothing.

- [ ] **Step 7: Commit**

```bash
graphify update .
git add eval/locomo/report.go eval/locomo/run_test.go
git commit -m "feat(eval/locomo): print the external check's report"
```

---

### Task 6: Command: `cmd/eval-locomo`

**Files:**
- Create: `cmd/eval-locomo/main.go`
- Test: `cmd/eval-locomo/main_test.go`

**Interfaces:**
- Consumes: `locomo.Load`, `locomo.Stats`, `locomo.Texts`, `locomo.Embed`, `locomo.Header`, `locomo.Model`, `locomo.Dim`, `locomo.Cache`, `locomo.WriteCache`, `locomo.ReadCache`, `locomo.Run`, `locomo.WriteTable` (Tasks 2 to 5); `inference.New(baseURL string) *inference.Client` (`inference/client.go:40`); `engram.Embedder`.
- Produces: the binary, with flags `-fetch`, `-embed`, `-dir` and exits 0 (success), 2 (flag error, `-fetch` with `-embed`), 1 (anything else). Inside: `type pin struct{ url, sha256 string; size int64; want locomo.Stats }`, `var pinned` (the URL, sha256 and size of D3 and the counts of D4), and `func run(args []string, stdout, stderr io.Writer, p pin, teiURL string, newEmbedder func(url string) engram.Embedder) int`.

- [ ] **Step 1: Stub the command**

`cmd/eval-locomo/main.go`, with the real pin and `main`, and a `run` that does nothing:

```go
// Command eval-locomo runs the LoCoMo external check: -fetch downloads the pinned data file,
// -embed builds its vector cache through the inference sidecar, and a plain run replays the
// benchmark under the eval's three decay models and prints the report. It is not gated.
package main

import (
	"cmp"
	"io"
	"os"

	"github.com/Fraancuus/engram"
	"github.com/Fraancuus/engram/eval/locomo"
	"github.com/Fraancuus/engram/inference"
)

const (
	dataURL    = "https://raw.githubusercontent.com/snap-research/locomo/3eb6f2c585f5e1699204e3c3bdf7adc5c28cb376/data/locomo10.json"
	dataSHA256 = "79fa87e90f04081343b8c8debecb80a9a6842b76a7aa537dc9fdf651ea698ff4"
	dataSize   = 2_805_274
)

// pin names the data file a run accepts and what the loader must find in it.
type pin struct {
	url, sha256 string
	size        int64
	want        locomo.Stats
}

// pinned is the real file: the constants above and the counts design.md D4 expects.
var pinned = pin{url: dataURL, sha256: dataSHA256, size: dataSize, want: locomo.Stats{
	Conversations: 10, Sessions: 272, Turns: 5882, Captioned: 1226, Questions: 1986,
	Category5: 446, Category1To4: 1540, NoEvidence: 4, Scored: 1536, Repaired: 2, Dropped: 3,
}}

func main() {
	teiURL := cmp.Or(os.Getenv("TEI_URL"), "http://localhost:8080")
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr, pinned, teiURL, func(url string) engram.Embedder {
		return inference.New(url)
	}))
}

// run is the whole command, with its inputs as parameters so main_test.go can drive it over
// the fixture and an httptest server. teiURL is only printed and passed to newEmbedder.
func run(args []string, stdout, stderr io.Writer, p pin, teiURL string, newEmbedder func(url string) engram.Embedder) int {
	return 0
}
```

Run: `go build ./... && go vet ./cmd/eval-locomo/`
Expected: no output. Do not run the binary.

- [ ] **Step 2: Write the failing command tests**

`cmd/eval-locomo/main_test.go`. The fetch tests serve the fixture from `httptest`; nothing reaches the network.

```go
package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/Fraancuus/engram"
	"github.com/Fraancuus/engram/eval/locomo"
)

const teiURL = "http://example.test:8080"

// fixtureStrings are the turn, question, answer and caption strings of tiny.json that no
// output may print.
var fixtureStrings = []string{
	"Hi Ben!", "Hello Ana, how was the hike?", "The trail was muddy but fun.",
	"I bought new boots yesterday.", "My sister moved to Lisbon.", "What a bright kite.",
	"I flew it at the beach.", "Next time I will come too.", "a photo of a red kite",
	"What did Ana and Ben talk about first?", "In which year did Ana hike?",
	"Where did Ben's sister move?", "Where did Ana's sister move?", "Why does Ben like his boots?",
	"What did Ana share with Ben?", "Where did Ben fly the kite?", "the hike", "Lisbon", "Porto",
	"comfort", "at the beach",
}

// fixture returns tiny.json's bytes and a pin for them with no URL: its sha256 and size,
// computed from the bytes, and the counts Load finds in it, so the self-check passes.
func fixture(t *testing.T) ([]byte, pin) {
	t.Helper()
	path := filepath.Join("..", "..", "eval", "locomo", "testdata", "tiny.json")
	data, err := os.ReadFile(path) // #nosec G304 -- test fixture path
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(data)
	p := pin{sha256: hex.EncodeToString(sum[:]), size: int64(len(data))}
	if _, p.want, err = locomo.Load(path, p.sha256, p.size); err != nil {
		t.Fatal(err)
	}
	return data, p
}

// dataDir returns a new temporary data directory holding data as locomo10.json.
func dataDir(t *testing.T, data []byte) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "locomo10.json"), data, 0o600); err != nil { // #nosec G703 -- test temp path
		t.Fatal(err)
	}
	return dir
}

// noEmbedder fails the test if the command constructs an embedder.
func noEmbedder(t *testing.T) func(string) engram.Embedder {
	return func(string) engram.Embedder {
		t.Error("the command constructed an embedder")
		return nil
	}
}

// server serves body with status and counts the requests it receives.
func server(t *testing.T, status int, body []byte) (*httptest.Server, *atomic.Int32) {
	t.Helper()
	var n atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		n.Add(1)
		w.WriteHeader(status)
		_, _ = w.Write(body)
	}))
	t.Cleanup(srv.Close)
	return srv, &n
}

// spiralEmbedder returns, for the i-th of n sorted texts, the 3-dim golden-angle point that
// eval/locomo's fixtureVectors checks apart, padded with zeros to 384: padding changes no
// cosine. err, when set, fails every call.
type spiralEmbedder struct {
	index map[string]int
	err   error
}

func newSpiralEmbedder(t *testing.T, p pin, dir string) *spiralEmbedder {
	t.Helper()
	convs, _, err := locomo.Load(filepath.Join(dir, "locomo10.json"), p.sha256, p.size)
	if err != nil {
		t.Fatal(err)
	}
	e := &spiralEmbedder{index: map[string]int{}}
	for i, text := range locomo.Texts(convs) {
		e.index[text] = i
	}
	return e
}

func (e *spiralEmbedder) Embed(_ context.Context, text string) (engram.Vector, error) {
	if e.err != nil {
		return nil, e.err
	}
	i, ok := e.index[text]
	if !ok {
		return nil, errors.New("text not in the fixture")
	}
	n := float64(len(e.index))
	z := 1 - (2*float64(i)+1)/n
	r, phi := math.Sqrt(1-z*z), float64(i)*math.Pi*(3-math.Sqrt(5))
	v := make(engram.Vector, locomo.Dim)
	v[0], v[1], v[2] = float32(r*math.Cos(phi)), float32(r*math.Sin(phi)), float32(z)
	return v, nil
}

// noTemp fails the test if dir holds a temporary file of the command.
func noTemp(t *testing.T, dir string) {
	t.Helper()
	if tmp, _ := filepath.Glob(filepath.Join(dir, "eval-locomo-*.tmp")); len(tmp) > 0 {
		t.Errorf("temporary files left: %v", tmp)
	}
}

func TestFlags(t *testing.T) {
	t.Parallel()
	for _, args := range [][]string{{"-fetch", "-embed"}, {"-k", "10"}} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			srv, requests := server(t, http.StatusOK, nil)
			_, p := fixture(t)
			p.url = srv.URL
			dir := t.TempDir()
			var out, errb bytes.Buffer
			if code := run(append(args, "-dir", dir), &out, &errb, p, teiURL, noEmbedder(t)); code != 2 {
				t.Errorf("exit %d, want 2; stderr %q", code, errb.String())
			}
			if n := requests.Load(); n != 0 {
				t.Errorf("%d requests, want none", n)
			}
			if entries, _ := os.ReadDir(dir); len(entries) > 0 || out.Len() > 0 {
				t.Errorf("wrote %d files and stdout %q, want nothing", len(entries), out.String())
			}
		})
	}
	t.Run("-h", func(t *testing.T) {
		_, p := fixture(t)
		var out, errb bytes.Buffer
		if code := run([]string{"-h"}, &out, &errb, p, teiURL, noEmbedder(t)); code != 2 {
			t.Errorf("exit %d, want 2", code)
		}
		var names []string
		for _, m := range regexp.MustCompile(`(?m)^  -(\w+)`).FindAllStringSubmatch(errb.String(), -1) {
			names = append(names, m[1])
		}
		if want := []string{"dir", "embed", "fetch"}; !slices.Equal(names, want) {
			t.Errorf("flags %q, want exactly %q:\n%s", names, want, errb.String())
		}
	})
}

func TestFetchAcceptsPinnedBytes(t *testing.T) {
	t.Parallel()
	data, p := fixture(t)
	srv, requests := server(t, http.StatusOK, data)
	p.url = srv.URL + "/data/locomo10.json"
	dir := t.TempDir()
	path := filepath.Join(dir, "locomo10.json")
	var out, errb bytes.Buffer
	if code := run([]string{"-fetch", "-dir", dir}, &out, &errb, p, teiURL, noEmbedder(t)); code != 0 {
		t.Fatalf("exit %d, want 0; stderr %q", code, errb.String())
	}
	if got, err := os.ReadFile(path); err != nil || !bytes.Equal(got, data) { // #nosec G304 -- test temp path
		t.Errorf("kept %d bytes (%v), want the %d served", len(got), err, len(data))
	}
	noTemp(t, dir)
	if !strings.Contains(errb.String(), path) {
		t.Errorf("stderr %q does not name %s", errb.String(), path)
	}

	errb.Reset()
	if code := run([]string{"-fetch", "-dir", dir}, &out, &errb, p, teiURL, noEmbedder(t)); code != 0 {
		t.Fatalf("second -fetch: exit %d, want 0; stderr %q", code, errb.String())
	}
	if n := requests.Load(); n != 1 {
		t.Errorf("%d requests after the second -fetch, want 1", n)
	}
	if !strings.Contains(errb.String(), path) {
		t.Errorf("second -fetch: stderr %q does not name %s", errb.String(), path)
	}
}

func TestFetchRefusesWrongBytes(t *testing.T) {
	t.Parallel()
	data, _ := fixture(t)
	changed := slices.Clone(data)
	changed[len(changed)/2] ^= 1
	for _, tc := range []struct {
		name   string
		status int
		body   []byte
		parts  []string // beyond the URL
	}{
		{"wrong bytes", http.StatusOK, changed, []string{"sha256"}},
		{"one byte too many", http.StatusOK, append(slices.Clone(data), '\n'), []string{"sha256"}},
		{"status 404", http.StatusNotFound, nil, []string{"404"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv, _ := server(t, tc.status, tc.body)
			_, p := fixture(t)
			p.url = srv.URL + "/data/locomo10.json"
			dir := t.TempDir()
			var out, errb bytes.Buffer
			if code := run([]string{"-fetch", "-dir", dir}, &out, &errb, p, teiURL, noEmbedder(t)); code != 1 {
				t.Errorf("exit %d, want 1", code)
			}
			parts := append([]string{p.url}, tc.parts...)
			if tc.status == http.StatusOK {
				parts = append(parts, p.sha256)
			}
			for _, part := range parts {
				if !strings.Contains(errb.String(), part) {
					t.Errorf("stderr %q does not name %q", errb.String(), part)
				}
			}
			if entries, _ := os.ReadDir(dir); len(entries) > 0 {
				t.Errorf("%d files left in the data directory, want none", len(entries))
			}
		})
	}
}

// Not parallel: it sets the environment variable os.UserCacheDir reads.
func TestFetchDefaultDir(t *testing.T) {
	cache := t.TempDir()
	switch runtime.GOOS {
	case "windows":
		t.Setenv("LocalAppData", cache)
	case "darwin", "ios":
		t.Setenv("HOME", cache)
	default:
		t.Setenv("XDG_CACHE_HOME", cache)
	}
	base, err := os.UserCacheDir()
	if err != nil || !strings.HasPrefix(base, cache) {
		t.Fatalf("os.UserCacheDir() = %q, %v; want it under %s", base, err, cache)
	}
	data, p := fixture(t)
	srv, _ := server(t, http.StatusOK, data)
	p.url = srv.URL + "/data/locomo10.json"
	var out, errb bytes.Buffer
	if code := run([]string{"-fetch"}, &out, &errb, p, teiURL, noEmbedder(t)); code != 0 {
		t.Fatalf("exit %d, want 0; stderr %q", code, errb.String())
	}
	path := filepath.Join(base, "engram", "locomo", "locomo10.json")
	if _, err := os.Stat(path); err != nil {
		t.Errorf("no file at %s: %v", path, err)
	}
	if !strings.Contains(errb.String(), path) {
		t.Errorf("stderr %q does not name %s", errb.String(), path)
	}
}

func TestSelfCheckRefusesMismatch(t *testing.T) {
	t.Parallel()
	data, p := fixture(t)
	got := p.want
	p.want.Dropped++
	var out, errb bytes.Buffer
	if code := run([]string{"-embed", "-dir", dataDir(t, data)}, &out, &errb, p, teiURL, noEmbedder(t)); code != 1 {
		t.Errorf("exit %d, want 1", code)
	}
	for _, part := range []string{"loader defect", "nothing was scored", "nothing should be published",
		fmt.Sprintf("%+v", p.want), fmt.Sprintf("%+v", got)} {
		if !strings.Contains(errb.String(), part) {
			t.Errorf("stderr %q does not say %q", errb.String(), part)
		}
	}
}

func TestRunRefusesBadData(t *testing.T) {
	t.Parallel()
	data, p := fixture(t)
	changed := slices.Clone(data)
	changed[len(changed)/2] ^= 1
	edited := dataDir(t, changed)
	for _, tc := range []struct {
		name, dir string
		parts     []string
	}{
		{"no data file", t.TempDir(), []string{"go run ./cmd/eval-locomo -fetch"}},
		{"edited data file", edited, []string{filepath.Join(edited, "locomo10.json"), p.sha256, "go run ./cmd/eval-locomo -fetch"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out, errb bytes.Buffer
			if code := run([]string{"-dir", tc.dir}, &out, &errb, p, teiURL, noEmbedder(t)); code != 1 {
				t.Errorf("exit %d, want 1", code)
			}
			for _, part := range tc.parts {
				if !strings.Contains(errb.String(), part) {
					t.Errorf("stderr %q does not name %q", errb.String(), part)
				}
			}
		})
	}
}

func TestRunWithoutCacheNamesEmbed(t *testing.T) {
	t.Parallel()
	data, p := fixture(t)
	var out, errb bytes.Buffer
	if code := run([]string{"-dir", dataDir(t, data)}, &out, &errb, p, teiURL, noEmbedder(t)); code != 1 {
		t.Errorf("exit %d, want 1", code)
	}
	if !strings.Contains(errb.String(), "go run ./cmd/eval-locomo -embed") || out.Len() > 0 {
		t.Errorf("stdout %q, stderr %q; want no report and go run ./cmd/eval-locomo -embed named", out.String(), errb.String())
	}
}

func TestEmbedThenRun(t *testing.T) {
	t.Parallel()
	data, p := fixture(t)
	dir := dataDir(t, data)
	emb := newSpiralEmbedder(t, p, dir)
	var gotURL string
	newEmbedder := func(url string) engram.Embedder { gotURL = url; return emb }
	var out, errb bytes.Buffer
	if code := run([]string{"-embed", "-dir", dir}, &out, &errb, p, teiURL, newEmbedder); code != 0 {
		t.Fatalf("-embed: exit %d, want 0; stderr %q", code, errb.String())
	}
	stderr := errb.String()
	lines := strings.Split(stderr, "\n")
	if gotURL != teiURL || !strings.Contains(lines[0], "14 texts") || !strings.Contains(lines[0], teiURL) {
		t.Errorf("embedder built for %q; first stderr line %q, want the count of texts (14) and %s", gotURL, lines[0], teiURL)
	}
	if !strings.Contains(stderr, "embedded 14 of 14") || strings.Index(stderr, "embedded ") < len(lines[0]) {
		t.Errorf("stderr %q, want progress after the first line", stderr)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "vectors.json")) // #nosec G304 -- test temp path
	if err != nil {
		t.Fatal(err)
	}
	var c locomo.Cache
	if err := json.Unmarshal(raw, &c); err != nil || c.Header != (locomo.Header{DataSHA256: p.sha256, Model: "BAAI/bge-small-en-v1.5", Dim: 384}) {
		t.Errorf("cache header %+v (%v), want the pin's sha256, BAAI/bge-small-en-v1.5 and 384", c.Header, err)
	}
	noTemp(t, dir)

	errb.Reset()
	if code := run([]string{"-dir", dir}, &out, &errb, p, teiURL, noEmbedder(t)); code != 0 {
		t.Fatalf("run: exit %d, want 0; stderr %q", code, errb.String())
	}
	if !strings.HasPrefix(out.String(), "external check: LoCoMo (not gated, not part of the CI baseline)\n") {
		t.Errorf("stdout does not start with the title:\n%s", out.String())
	}
	for _, s := range fixtureStrings {
		for name, b := range map[string][]byte{"stdout": out.Bytes(), "stderr": []byte(stderr + errb.String()), "vectors.json": raw} {
			if bytes.Contains(b, []byte(s)) {
				t.Errorf("%s holds fixture text %q", name, s)
			}
		}
	}
}

func TestEmbedSidecarDown(t *testing.T) {
	t.Parallel()
	data, p := fixture(t)
	dir := dataDir(t, data)
	emb := newSpiralEmbedder(t, p, dir)
	emb.err = errors.New("connection refused")
	var out, errb bytes.Buffer
	if code := run([]string{"-embed", "-dir", dir}, &out, &errb, p, teiURL, func(string) engram.Embedder { return emb }); code != 1 {
		t.Errorf("exit %d, want 1", code)
	}
	for _, part := range []string{teiURL, "docker compose up -d --wait tei"} {
		if !strings.Contains(errb.String(), part) {
			t.Errorf("stderr %q does not name %q", errb.String(), part)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "vectors.json")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("vectors.json exists after a failed -embed (%v)", err)
	}
	noTemp(t, dir)
}
```

- [ ] **Step 3: Run them and see the assertions fail**

Run: `go vet ./cmd/eval-locomo/ && go test -race -count=1 ./cmd/eval-locomo/`
Expected: FAIL in all nine tests, with at least these lines (`...` stands for a temporary path or an `httptest` port, which vary per run; the final edit of the plan ran this against the stub):

```
--- FAIL: TestFetchDefaultDir         main_test.go:265: no file at ...\engram\locomo\locomo10.json: ...
--- FAIL: TestRunRefusesBadData       main_test.go:305: exit 0, want 1   (both subtests)
--- FAIL: TestFetchAcceptsPinnedBytes main_test.go:182: kept 0 bytes (open ...\locomo10.json: ...), want the 2612 served
--- FAIL: TestRunWithoutCacheNamesEmbed main_test.go:321: exit 0, want 1
--- FAIL: TestSelfCheckRefusesMismatch main_test.go:279: exit 0, want 1
--- FAIL: TestSelfCheckRefusesMismatch main_test.go:284: stderr "" does not say "loader defect"
--- FAIL: TestEmbedSidecarDown        main_test.go:381: exit 0, want 1
--- FAIL: TestEmbedSidecarDown        main_test.go:385: stderr "" does not name "docker compose up -d --wait tei"
--- FAIL: TestEmbedThenRun            main_test.go:342: embedder built for ""; first stderr line "", want the count of texts (14) and http://example.test:8080
--- FAIL: TestFlags                   main_test.go:144: exit 0, want 2; stderr ""   (subtests -fetch_-embed and -k_10)
--- FAIL: TestFlags                   main_test.go:165: flags [], want exactly ["dir" "embed" "fetch"]:   (subtest -h)
--- FAIL: TestFetchRefusesWrongBytes  main_test.go:223: exit 0, want 1   (all three subtests)
```

(The "cannot find the file" wording behind the first `...` is Windows'; elsewhere it reads `no such file or directory`.)

- [ ] **Step 4: Implement the command**

Replace `cmd/eval-locomo/main.go`. `run` parses the flags, finds the data directory (`os.UserCacheDir()` joined with `engram/locomo` unless `-dir`), and dispatches to `doFetch`, `doEmbed` or `doRun`; `load` is `locomo.Load` plus the self-check against `p.want`.

```go
// Command eval-locomo runs the LoCoMo external check: -fetch downloads the pinned data file,
// -embed builds its vector cache through the inference sidecar, and a plain run replays the
// benchmark under the eval's three decay models and prints the report. It is not gated.
package main

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/Fraancuus/engram"
	"github.com/Fraancuus/engram/eval/locomo"
	"github.com/Fraancuus/engram/inference"
)

const (
	dataURL    = "https://raw.githubusercontent.com/snap-research/locomo/3eb6f2c585f5e1699204e3c3bdf7adc5c28cb376/data/locomo10.json"
	dataSHA256 = "79fa87e90f04081343b8c8debecb80a9a6842b76a7aa537dc9fdf651ea698ff4"
	dataSize   = 2_805_274
)

// The files of the data directory.
const (
	dataFile  = "locomo10.json"
	cacheFile = "vectors.json"
)

// pin names the data file a run accepts and what the loader must find in it.
type pin struct {
	url, sha256 string
	size        int64
	want        locomo.Stats
}

// pinned is the real file: the constants above and the counts design.md D4 expects.
var pinned = pin{url: dataURL, sha256: dataSHA256, size: dataSize, want: locomo.Stats{
	Conversations: 10, Sessions: 272, Turns: 5882, Captioned: 1226, Questions: 1986,
	Category5: 446, Category1To4: 1540, NoEvidence: 4, Scored: 1536, Repaired: 2, Dropped: 3,
}}

func main() {
	teiURL := cmp.Or(os.Getenv("TEI_URL"), "http://localhost:8080")
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr, pinned, teiURL, func(url string) engram.Embedder {
		return inference.New(url)
	}))
}

// run is the whole command, with its inputs as parameters so main_test.go can drive it over
// the fixture and an httptest server. teiURL is only printed and passed to newEmbedder.
func run(args []string, stdout, stderr io.Writer, p pin, teiURL string, newEmbedder func(url string) engram.Embedder) int {
	flags := flag.NewFlagSet("eval-locomo", flag.ContinueOnError)
	flags.SetOutput(stderr)
	fetch := flags.Bool("fetch", false, "download and verify the data file, then exit")
	embed := flags.Bool("embed", false, "build the vector cache through the sidecar at TEI_URL, then exit")
	dirFlag := flags.String("dir", "", "data directory (default: engram/locomo in the user cache directory)")
	if err := flags.Parse(args); err != nil {
		return 2
	}
	if *fetch && *embed {
		_, _ = fmt.Fprintln(stderr, "-fetch and -embed are mutually exclusive")
		return 2
	}
	dir := *dirFlag
	if dir == "" {
		base, err := os.UserCacheDir()
		if err != nil {
			_, _ = fmt.Fprintf(stderr, "find the user cache directory: %v; pass -dir\n", err)
			return 1
		}
		dir = filepath.Join(base, "engram", "locomo")
	}
	ctx := context.Background()
	var err error
	switch {
	case *fetch:
		err = doFetch(ctx, stderr, p, dir)
	case *embed:
		err = doEmbed(ctx, stderr, p, dir, teiURL, newEmbedder)
	default:
		err = doRun(ctx, stdout, p, dir)
	}
	if err != nil {
		_, _ = fmt.Fprintln(stderr, err)
		return 1
	}
	return 0
}

// load loads the data file and compares what Load counted with the pin's counts.
func load(p pin, dir string) ([]locomo.Conversation, locomo.Stats, error) {
	convs, st, err := locomo.Load(filepath.Join(dir, dataFile), p.sha256, p.size)
	if err != nil {
		return nil, locomo.Stats{}, err
	}
	if st != p.want {
		return nil, locomo.Stats{}, fmt.Errorf("loader defect: the counts differ from the pinned file's, so nothing was scored and nothing should be published\nwant %+v\ngot  %+v", p.want, st)
	}
	return convs, st, nil
}

// doFetch keeps the pinned data file in dir: an accepted file already there, or a download
// that is exactly the pinned size and sha256.
func doFetch(ctx context.Context, stderr io.Writer, p pin, dir string) error {
	path := filepath.Join(dir, dataFile)
	if _, _, err := locomo.Load(path, p.sha256, p.size); err == nil { // the self-check runs in -embed and the run
		_, _ = fmt.Fprintf(stderr, "%s is already there and verified\n", path)
		return nil
	}
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return fmt.Errorf("create %s: %w", dir, err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.url, nil)
	if err != nil {
		return fmt.Errorf("download %s: %w", p.url, err)
	}
	resp, err := (&http.Client{Timeout: 2 * time.Minute}).Do(req)
	if err != nil {
		return fmt.Errorf("download %s: %w", p.url, err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("download %s: HTTP status %s", p.url, resp.Status)
	}
	tmp, err := os.CreateTemp(dir, "eval-locomo-*.tmp")
	if err != nil {
		return fmt.Errorf("download %s: %w", p.url, err)
	}
	h := sha256.New()
	n, cerr := io.Copy(io.MultiWriter(tmp, h), io.LimitReader(resp.Body, p.size+1))
	if err := errors.Join(cerr, tmp.Close()); err != nil {
		_ = os.Remove(tmp.Name())
		return fmt.Errorf("download %s: %w", p.url, err)
	}
	if got := hex.EncodeToString(h.Sum(nil)); n != p.size || got != p.sha256 {
		_ = os.Remove(tmp.Name())
		return fmt.Errorf("download %s: got %d bytes with sha256 %s, want %d bytes with sha256 %s; nothing kept", p.url, n, got, p.size, p.sha256)
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		_ = os.Remove(tmp.Name())
		return fmt.Errorf("keep %s: %w", path, err)
	}
	_, _ = fmt.Fprintf(stderr, "kept %s\n", path)
	return nil
}

// doEmbed rebuilds the vector cache: one call to the sidecar per distinct text, then one write.
func doEmbed(ctx context.Context, stderr io.Writer, p pin, dir, teiURL string, newEmbedder func(string) engram.Embedder) error {
	convs, _, err := load(p, dir)
	if err != nil {
		return err
	}
	texts := locomo.Texts(convs)
	_, _ = fmt.Fprintf(stderr, "embedding %d texts through TEI_URL=%s, one per call\n", len(texts), teiURL)
	h := locomo.Header{DataSHA256: p.sha256, Model: locomo.Model, Dim: locomo.Dim}
	c, err := locomo.Embed(ctx, newEmbedder(teiURL), h, texts, stderr)
	if err != nil {
		return fmt.Errorf("%w\nis the sidecar up at TEI_URL=%s? start it with docker compose up -d --wait tei; no cache was written", err, teiURL)
	}
	path := filepath.Join(dir, cacheFile)
	if err := locomo.WriteCache(path, c); err != nil {
		return err
	}
	_, _ = fmt.Fprintf(stderr, "wrote %s\n", path)
	return nil
}

// doRun replays the benchmark on the cached vectors and prints the report.
func doRun(ctx context.Context, stdout io.Writer, p pin, dir string) error {
	convs, st, err := load(p, dir)
	if err != nil {
		return err
	}
	c, err := locomo.ReadCache(filepath.Join(dir, cacheFile), locomo.Header{DataSHA256: p.sha256, Model: locomo.Model, Dim: locomo.Dim})
	if err != nil {
		return err
	}
	r, err := locomo.Run(ctx, convs, st, c)
	if err != nil {
		return err
	}
	locomo.WriteTable(stdout, r)
	return nil
}
```

- [ ] **Step 5: Run them and see them pass**

Run: `go test -race -count=1 -v ./cmd/eval-locomo/ && gofmt -l cmd/`
Expected: `--- PASS` for all nine (`TestFlags` with 3 subtests, `TestFetchRefusesWrongBytes` with 3, `TestRunRefusesBadData` with 2); `ok  	github.com/Fraancuus/engram/cmd/eval-locomo` in under 5 s (2.268s in the final edit's run); nothing from `gofmt`.

- [ ] **Step 6: The wiring (tasks.md 6.5)**

Run, one at a time:
`go build ./...`
`go vet ./cmd/eval-locomo/`
`grep -rln '"github.com/Fraancuus/engram/inference"' eval/ cmd/eval-locomo/`
`grep -rnE 'time\.(Now|Since|Until)' eval/locomo/ cmd/eval-locomo/`
`grep -rn 'WriteCache(' --include=*.go eval/ cmd/ | grep -v _test.go`
Expected: build and vet silent; the first grep prints only `cmd/eval-locomo/main.go`; the second prints nothing; the third prints the definition in `eval/locomo/vectors.go` and the one call in `doEmbed` (`cmd/eval-locomo/main.go`), so `-embed` is the only writer of the cache.

- [ ] **Step 7: Lint the new code**

Run: `golangci-lint run ./eval/... ./cmd/eval-locomo/...`
Expected: `0 issues.`

- [ ] **Step 8: Commit**

```bash
graphify update .
git add cmd/eval-locomo/main.go cmd/eval-locomo/main_test.go
git commit -m "feat(cmd/eval-locomo): fetch, embed and run the LoCoMo external check"
```

---

### Task 7: `.gitignore`

**Files:**
- Modify: `.gitignore` (append one block at the end)

**Interfaces:** none.

- [ ] **Step 1: Append the block**

After the last line of `.gitignore` (`/.playwright-mcp/`), add a blank line and:

```
# LoCoMo external check (cmd/eval-locomo): the data file, its vector cache and their
# temporary files, wherever -dir points. The data is CC BY-NC 4.0 and is never committed.
locomo10.json
vectors.json
eval-locomo-*.tmp
```

The patterns are unanchored, so they match in any directory a `-dir` inside the checkout could name. `eval/locomo/testdata/tiny.json` matches none of them.

- [ ] **Step 2: Check it**

Run:
`for p in x/locomo10.json x/vectors.json x/eval-locomo-1.tmp; do git check-ignore -q "$p" || echo "not ignored: $p"; done`
`git ls-files -ci --exclude-standard`
`git check-ignore -q eval/locomo/testdata/tiny.json; echo $?`
Expected: the loop and `ls-files` print nothing; the last command prints `1` (the fixture is not ignored).

- [ ] **Step 3: Commit**

```bash
git add .gitignore
git commit -m "chore: ignore the LoCoMo data file, its vector cache and their temporary files"
git diff --diff-filter=M --name-only origin/main...HEAD
```

Expected: the last command prints only `.gitignore`.

---

### Task 8: Project reviewers, before verification and before the real run

`openspec/config.yaml` asks for the agents before verifying. A defect found here costs no second output, because no number exists yet. Dispatch each with its model explicitly. A fix is a small diff with its own test, committed by name; a scoped re-review of a small fix diff runs on `haiku`.

**Blocking**, in this task: a finding the reviewer files as critical or important and that a refuter does not overturn. The refuter is a second reviewer (`model: opus`) given the finding and the code and asked to show, with evidence, that it is wrong. Every blocking finding is fixed and its fix re-reviewed before Task 9 starts. A finding filed lower, or overturned, is recorded in `verify.md` with the reason and is not fixed in this change.

- [ ] **Step 1: `reviewer` (opus) on the Go diff (tasks.md 8.1)**

Give it `git diff origin/main...HEAD -- eval/export.go eval/locomo/ cmd/eval-locomo/`, design.md D1 to D11, and this plan's "Deviations from the design, disclosed" and "Review Focus". Ask for idiomatic shape, error handling and wrapping, the missing test case, and any map order that can reach the output. Resolve every blocking finding.

- [ ] **Step 2: `security-auditor` (fable, pinned in its frontmatter) (tasks.md 8.2)**

Give it the same diff and name these surfaces: `doFetch` (the pinned HTTPS URL, the two-minute `http.Client` timeout, the `size + 1` cap, the sha256 check, `os.CreateTemp` in the data directory and `os.Rename`, the removal on every failure path); `Load` (the `size + 1` bounded read, hashing and parsing the same bytes, `json.Unmarshal` into typed structs); `ReadCache` (an unbounded `os.ReadFile` of a local file the operator built with `-embed`); directories made with 0750 and files with 0600; and the rule that no error or log line prints benchmark text (`vectors` names a `dia_id` or an index; `Embed` names an index and wraps the embedder's error; the `mcp` embed-error logs cannot fire after `Run`'s coverage check). Resolve every blocking finding.

- [ ] **Step 3: Skeptic pass (opus) on the whole branch (tasks.md 8.3)**

Dispatch a generic reviewer with `model: opus` and design.md in full. Brief: try to refute each wiring claim of D6 to D8 and each prediction's arithmetic and failure path in "Fixed before the first run" against the code. Resolve every blocking finding. **A change to "Fixed before the first run" goes back to Franco before Task 10.**

---

### Task 9: Verify, before the real run

Results go to `openspec/changes/eval-external-benchmark/verify.md`. Run from Git Bash, one command at a time.

- [ ] **Step 1: The CI gates (tasks.md 9.1)**

Run:
`go build ./...`
`go test -race -coverprofile=cover.out ./...` (this includes `./eval`, 5 to 6.5 minutes)
`golangci-lint run ./...`
`graphify update .`
Expected: build silent; every package `ok`, with `eval/locomo` and `cmd/eval-locomo` among them; `0 issues.`

- [ ] **Step 2: Timing (tasks.md 9.2)**

Run: `go test -race -count=1 ./eval/locomo/ ./cmd/eval-locomo/`
Expected: two `ok` lines, each under 5 s (dry run on the fixture: about 2.1 s for `eval/locomo` and about 2.3 s for `cmd/eval-locomo`). Record both times in `verify.md`.

- [ ] **Step 3: The synthetic eval did not change (tasks.md 9.3, design.md D13)**

On the committed branch, run and record in `verify.md`. There are three proofs: the files, the gate output and the time.

```bash
# 1. Files
git diff --stat origin/main...HEAD -- eval cmd/eval
git diff --diff-filter=MDR --name-only origin/main...HEAD -- eval cmd/eval
git diff --quiet origin/main...HEAD -- eval/baseline.json; echo "baseline.json diff exit $?"
git diff --diff-filter=M --name-only origin/main...HEAD
# 2. Gate output
d=$(mktemp -d)
git worktree add "$d/main" origin/main
norm='s/[0-9.]+±[0-9.]+ ms//g; s/p50 +p95/p50 p95/; s/[[:space:]]+$//'
(cd "$d/main" && go run ./cmd/eval --ci) | sed -E "$norm" > "$d/main.txt"; echo "main --ci exit ${PIPESTATUS[0]}"
go run ./cmd/eval --ci | sed -E "$norm" > "$d/branch.txt"; echo "branch --ci exit ${PIPESTATUS[0]}"
diff "$d/main.txt" "$d/branch.txt" && echo "gate output identical"
# 3. Time, recorded and not compared
(cd "$d/main" && time go test -race -count=1 ./eval/)
time go test -race -count=1 ./eval/
git worktree remove "$d/main"
rm -rf "$d"
```

Expected:

1. **Files.** The `--stat` lists only `eval/export.go` and files under `eval/locomo/`, all added, so no test file lands in package `eval`. The `MDR` diff prints nothing. `baseline.json diff exit 0`. The `M` diff prints only `.gitignore`. The pathspec `cmd/eval` does not match `cmd/eval-locomo`. These diffs compare commits, so `cover.out`, which Step 1 wrote, is not part of them; it is gitignored too.
2. **Gate output.** `main --ci exit 0` and `branch --ci exit 0`: `${PIPESTATUS[0]}` is the exit status of `go run ./cmd/eval --ci`, the first command of its pipe, not that of `sed`. Then `gate output identical`.
3. **Time.** Both `./eval` runs `ok`. Their two wall times go into `verify.md` as recorded, not compared: two runs of the same tree differ. What bounds the package's time is that no test is added to it, which proof 1 shows.

**If proof 1 or proof 2 differs from this, stop and report to Franco before Task 10.**

- [ ] **Step 4: Report the A/B/C table (tasks.md 9.4)**

Paste the branch's `go run ./cmd/eval --ci` table (arms none, uniform, type-aware) into `verify.md` and the task report, as a change to the eval requires.

---

### Task 10: The one real run and its record

**This task runs once.** The stop rules below are design.md's ("When the run happens, and what happens after"), verbatim:

> - The run happens once, after the project reviewers and the verification gates, and after Franco has approved this design. It is launched from Git Bash, so that the `±` in the saved output is not re-encoded, on an amd64 machine. Its standard output is saved verbatim to `openspec/changes/eval-external-benchmark/results/locomo-run.txt`, below lines added by hand and marked as such that record `runtime.GOARCH` and the `tei` image: its repo digest, or its image id when it has none. Its standard error goes to `results/locomo-run-stderr.txt`. The README table is copied from that file, and the docs that quote it are written after the run. The predictions' outcomes go into `verify.md` and the README.
> - A run that aborts before the report is saved in `results/` all the same and counts as the first run.
> - If the loader self-check fails, no arm runs and no score exists. The output is recorded, the work stops, and Franco rules before anything else changes.
> - If a defect is found after the run and its fix changes a number, both outputs are kept in `results/` (`locomo-run.txt` and `locomo-run-2.txt`), and the README says what changed and why. No setting is changed to get a different number.

- [ ] **Step 1: Precondition (tasks.md 10.1)**

Franco has approved design.md, and his answers to its Open Questions are written into design.md and this plan; its section "Fixed before the first run" is committed on the branch; Tasks 8 and 9 are done; `go env GOARCH` prints `amd64`. Nothing in that section moves from here on.

- [ ] **Step 2: Fetch (tasks.md 10.2)**

Run: `go run ./cmd/eval-locomo -fetch`
Expected: exit 0, and stderr names `kept <path>` under the user cache directory (`%LocalAppData%\engram\locomo` on Windows). A refusal (wrong hash, size or status) keeps nothing: record it and report; do not fetch the file another way.

- [ ] **Step 3: Embed, with the sidecar up (tasks.md 10.3)**

Run: `docker compose up -d --wait tei`, then `time go run ./cmd/eval-locomo -embed`
Expected: exit 0; the first stderr line is `embedding <n> texts through TEI_URL=http://localhost:8080, one per call` (at most 7,418), then progress lines every 500 texts, then `wrote <dir>/vectors.json`. Record in `verify.md` the wall time and `sha256sum <dir>/vectors.json`.
If `-embed` stops at `Load` or at the self-check ("loader defect ..."), no arm has run and no score exists: record stderr in `results/locomo-run-stderr.txt`, stop, and Franco rules.

- [ ] **Step 4: Run, once (tasks.md 10.4)**

From Git Bash:

```bash
r=openspec/changes/eval-external-benchmark/results
mkdir -p "$r"
docker compose images tei
tei=$(docker image inspect "$(docker compose images -q tei)" --format '{{json .RepoDigests}} {{.Id}}')
{ echo "# added by hand, not program output:"; echo "# GOARCH $(go env GOARCH)"; echo "# tei image $tei"; echo "# the verbatim output of go run ./cmd/eval-locomo follows"; } > "$r/locomo-run.txt"
go run ./cmd/eval-locomo >> "$r/locomo-run.txt" 2> "$r/locomo-run-stderr.txt"; echo "exit $?"
```

`docker compose images tei` names the image the `tei` service runs; copy its output into `verify.md`. The `# tei image` line records whatever `docker image inspect` prints: the repo digests as a JSON list, then the image id. When the list is empty (`[]`), the image id is the record. The last line prints the exit status of `go run ./cmd/eval-locomo`; there is no pipe, so `$?` is that command's.

Stop rule (tasks.md 10.4): **the run happens once.** A run that aborts before the report is saved there all the same and counts as the first run. If the loader self-check fails, the output is recorded, no arm has run, the work stops and Franco rules. If a prediction is contradicted, the output is recorded and reported as it is, and no setting changes.

Check that the saved file holds no benchmark text: it holds only the header lines, counts, hashes, conversation ids (`sample_id`) and figures. Then, with the recommended answer to Open Question 5 (the results may be committed):

```bash
git add openspec/changes/eval-external-benchmark/results/locomo-run.txt openspec/changes/eval-external-benchmark/results/locomo-run-stderr.txt
git commit -m "eval: record the one LoCoMo external-check run"
```

With the alternative answer (keep the recorded output local until the repository's license is set), skip the `git add` and the commit: the two files stay untracked in `results/`, and `git status --short openspec/changes/eval-external-benchmark/results/` lists them as `??`. Every later commit of this change, the archive's included, stages files by name and leaves them out. Nothing else in this step changes.

- [ ] **Step 5: Record the outcome (tasks.md 10.5)**

In `verify.md`, by the verdict rules of design.md, "How the outcome is stated", verbatim:

> - P2 is judged on the age table's printed figures, which carry six decimals, each printed beside its raw pair count. A clause is held when its printed figures satisfy its inequality, equality included.
> - P3 is judged on the printed three-decimal values. Equal printed values are a tie, and a tie is not held.
> - The word "held" is used for a per-conversation prediction (P1, P3) only when it holds in 10 of 10 conversations. Otherwise the text says "N of 10" and nothing more.
> - P2's four clauses and P4's sum are reported as held or not held. There is no significance test.
> - A contradicted prediction is reported as it is, with its numbers. It is not explained away: an explanation, if one is offered, is labelled a hypothesis and changes nothing in this change.

Record: P1 per conversation from the per-conversation table (`present(none) = written(none)`: none's `present` against `turns` minus `merged`; and `present(type-aware) < present(uniform) < present(none)`), as held or "N of 10"; P2 (a) to (d) from the age table's six-decimal figures, each as held or not held with the figures it compares and their pair counts; P3 per conversation from the per-conversation `recall@5` and for the means from the arm table, a tie not held; P4 from the arm table's `merged` of none, held when it is between 287 and 351. Each with its figures. No significance test.

With the alternative answer to Open Question 5, `verify.md` is committed with the change, so it records each outcome as held, not held or "N of 10", without figures, and the figures stay in the untracked `results/` files.

- [ ] **Step 6: A defect after the run (tasks.md 10.6)**

If a defect is found after Step 4 and its fix changes a number: keep `results/locomo-run.txt`, save the new output as `results/locomo-run-2.txt` in the same way as Step 4, and say in the README what changed and why. No setting is changed to get a different number.

---

### Task 11: Docs, after the run

**Files:**
- Modify: `CLAUDE.md` (the repo map, after the `cmd/eval/` and `eval/` entries)
- Modify: `docs/engram-prd-v1.md` (section 10, item 4)
- Modify: `README.md` (section "The eval (the point)", directly after the synthetic A/B/C tables and their notes, before `## Demo`)

**Interfaces:** none. The README quotes `results/locomo-run.txt`; nothing else in the docs is a figure.

- [ ] **Step 1: `CLAUDE.md` repo map (tasks.md 11.1)**

After the two lines of the `cmd/eval/` entry (ending `` `eval/baseline.json`. ``), insert:

```
- `cmd/eval-locomo/` — the LoCoMo external check: `-fetch`, `-embed`, then a run. Not gated.
  Its `main.go` is the only non-test file besides `cmd/engramd`'s that imports `inference`.
```

After the two lines of the `eval/` entry (ending `never the reranker judging itself).`), insert:

```
- `eval/locomo/` — loader, vector cache, replay and report of the LoCoMo external check;
  not gated, no baseline.
```

The `cmd/eval/` entry stays as it is. tasks.md 11.1 calls `main.go` "the only new non-test file that imports `inference`"; the repo map names `cmd/engramd` instead of "new", because the map outlives the change, and says non-test because `e2e_embed_test.go` and `mcp/m1_integration_test.go` import it too.

- [ ] **Step 2: `docs/engram-prd-v1.md` section 10 item 4 (tasks.md 11.2)**

Replace exactly

`4. **Eval dataset** — synthetic (full control of decay ground truth) for v1, public benchmark as v1.1 external validation.`

with

`` 4. **Eval dataset** — synthetic (full control of decay ground truth) for v1, public benchmark as v1.1 external validation; the external check on LoCoMo is `cmd/eval-locomo` (README, External check: LoCoMo); it does not validate type-aware decay. ``

If the old line is not there verbatim, stop and report what is.

- [ ] **Step 3: `README.md` (tasks.md 11.3)**

The subsection sits beside the synthetic A/B/C table, as design.md D12 says: in the section "The eval (the point)", directly after the synthetic tables and the paragraphs that discuss them, which end with the one that starts `**Thresholds.**`, and before `## Demo`. It has its own title, its own table and its own disclaimer, and nothing of it enters `go run ./cmd/eval --ci` or its output. Insert the text below there. Three slots take recorded values and nothing else: `{{RECORDED_OUTPUT}}` is the program output of `results/locomo-run.txt` copied word for word, from its title line to its last line, without the four lines added by hand (it carries the caption, the table and the merged-evidence line); `{{EMBED_WALL_TIME}}` is the wall time recorded in Task 10 Step 3; `{{OUTCOMES}}` is one sentence per prediction from `verify.md` (Task 10 Step 5), worded by the verdict rules, with its figures.

~~~~markdown
### External check: LoCoMo (not gated)

`cmd/eval-locomo` replays the ten conversations of the public LoCoMo benchmark under the same
three arms, with the eval's pipeline (the in-memory store, the reranker off) and its metrics.
Each dialog turn is one episodic memory, written at its session's date as the benchmark's own
retrieval string. The questions of categories 1 to 4 are asked after the last session, the
benchmark's own protocol, and recall@5 is scored against its human-labelled evidence turns. An
evidence turn that was merged at write or pruned by the sweep counts as a miss. The check is not
gated, has no baseline file and does not run in CI.

```bash
go run ./cmd/eval-locomo -fetch      # download the pinned data file and check its sha256
docker compose up -d --wait tei
go run ./cmd/eval-locomo -embed      # build the vector cache through the sidecar, once
go run ./cmd/eval-locomo             # replay and print the report
```

The data file and its vector cache live in the user cache directory under `engram/locomo`. To
keep them elsewhere, pass the same `-dir <path>` to all three commands. `-embed` sends one text
per call to the sidecar and took {{EMBED_WALL_TIME}} on the machine of the recorded run. A run
reads only the cache and needs no sidecar.

The recorded run, copied from the change's `results/locomo-run.txt`:

```text
{{RECORDED_OUTPUT}}
```

**Predictions**, fixed in the design before the run. {{OUTCOMES}}

P1, P2 (a) and (b), and P3 follow from the decay constants and the session dates, and P4's sum
re-counts a planning simulation on nearly the same vectors, so they check that the replay
behaves as the arithmetic says; only P2 (c) and (d), about recent evidence, are open.

**What it does not test.** With every turn episodic, the type-aware arm is the uniform arm with
a shorter rate constant (2 days against 14), so this check does not test type-aware against
uniform decay. It does not test reinforcement, supersession or entity bridges, because the
benchmark has no access events, replacements or entity labels. It does not score answer
accuracy: no LLM runs.

**Not comparable with the paper.** The paper's recall includes category 5, uses another
retriever and is scored on the assembled context. These figures are recall@5 of evidence turns
through one fixed pipeline.

**Dedup.** At the shipped threshold (raw cosine 0.90), `remember` merges some turns of this
dialogue into earlier ones, and a merged turn keeps no memory of its own. The line "evidence
turns with no memory of their own (merged at write)" in the output above is that cost, as this
run measured it.

**Attribution.** LoCoMo is by Maharana, Lee, Tulyakov, Bansal, Barbieri and Fang, "Evaluating
Very Long-Term Conversational Memory of LLM Agents" (arXiv 2402.17753),
https://github.com/snap-research/locomo, licensed under CC BY-NC 4.0,
https://creativecommons.org/licenses/by-nc/4.0/. The data is not included in this repository:
`-fetch` downloads it to your machine, and no turn, question, answer or caption text is quoted
here.
~~~~

With the alternative answer to Open Question 5 (no figures committed until the repository's license is set), the subsection carries no figure of the run: the sentence "The recorded run, copied from the change's `results/locomo-run.txt`:" and its `text` block become "The figures of the recorded run are not published here until this repository's license is set."; "**Predictions**, fixed in the design before the run. {{OUTCOMES}}" becomes "**Predictions** were fixed in the design before the run; their outcomes are published with the figures."; and "in the output above" becomes "in the program's output". Everything else stays, `{{EMBED_WALL_TIME}}` included, since it measures the machine and not the data.

- [ ] **Step 4: Check the docs (tasks.md 11.4)**

After the docs commit (Step 6), run:
`git ls-files | grep -E 'locomo10\.json|vectors\.json'`
`git diff --diff-filter=M --name-only origin/main...HEAD`
`grep -nE 'Maharana|2402\.17753|github\.com/snap-research/locomo|CC BY-NC 4\.0|creativecommons\.org/licenses/by-nc/4\.0|not included' README.md`
Expected: the first prints nothing; the second prints only `.gitignore`, `CLAUDE.md`, `README.md` and `docs/engram-prd-v1.md`; the third shows the authors, the title's arXiv id, the repository, the license with its URL, and that the data is not included. Read the subsection once more: it quotes no turn, question, answer or caption text.

- [ ] **Step 5: `scoping-ux` (opus) on the README subsection (tasks.md 11.5)**

`scoping-ux` has no Bash, so first run `graphify query "README eval section external check LoCoMo"` yourself and put its result in the brief, with the subsection's text and design.md D12. Resolve every blocking finding; a finding that would change a number follows Task 10 Step 6.

- [ ] **Step 6: Commit**

```bash
git add README.md CLAUDE.md docs/engram-prd-v1.md
git commit -m "docs: the LoCoMo external check, its recorded run and its attribution"
```

---

## Spec coverage

Every scenario of `specs/eval-external-check/spec.md` (24 requirements, 63 scenarios) and the test or command that proves it. Rows with the scenario in parentheses are extra proofs, not scenarios of the spec.

| Requirement | Scenario | Proof |
|---|---|---|
| Pinned data file | Right bytes are kept | `TestFetchAcceptsPinnedBytes` (Task 6) |
| | A valid file is already there | `TestFetchAcceptsPinnedBytes`, its second `-fetch` |
| | Wrong bytes are refused | `TestFetchRefusesWrongBytes/wrong_bytes` |
| | Oversized response | `TestFetchRefusesWrongBytes/one_byte_too_many` |
| | Download failure | `TestFetchRefusesWrongBytes/status_404` |
| Data directory outside the checkout | Default directory | `TestFetchDefaultDir` |
| | A data directory inside the checkout | Task 7 Step 2 (`git check-ignore`, `git ls-files -ci --exclude-standard`) |
| No benchmark text in the repository | Nothing of the benchmark in the repository | Task 11 Step 4, `git ls-files \| grep -E 'locomo10\.json\|vectors\.json'` |
| No benchmark text in the cache, errors or report | The cache holds no text | `TestCacheRoundTrip` (Task 3) |
| | The command prints no text | `TestEmbedThenRun` |
| Every run verifies the data file | Edited file | `TestLoadRefusesWrongSHA/one_byte_changed` (Task 2); `TestRunRefusesBadData/edited_data_file` |
| | One byte over the size | `TestLoadRefusesWrongSHA/one_byte_over_the_size` |
| | Missing file | `TestRunRefusesBadData/no_data_file` |
| Memories and questions from the file | Content without a caption | `TestLoadContent` |
| | Content with a caption | `TestLoadContent` |
| | Dates at fixed times | `TestLoadSessionsAndDates` |
| | Unparseable date | `TestLoadSessionsAndDates/unparseable_date` |
| | Category 5 skipped | `TestLoadSkipsAndCounts` |
| Evidence normalisation | Split | `TestNormaliseEvidence/split_on_;_and_on_spaces` |
| | Repairs | `TestNormaliseEvidence/both_repairs_kept_once` |
| | Drops | `TestNormaliseEvidence/bare_D_and_an_unknown_id_dropped` |
| | No evidence left | `TestLoadSkipsAndCounts` (`NoEvidence` 1) |
| Loader self-check | Mismatch stops the command | `TestSelfCheckRefusesMismatch` |
| | Match continues | `TestEmbedThenRun` |
| Building the vector cache | One call per text | `TestEmbedOnePerCall/one_call_per_text,_in_order` |
| | Wrong width | `TestEmbedOnePerCall/wrong_width_refused_by_index` |
| | Round trip | `TestCacheRoundTrip` |
| | (only `-embed` writes the cache) | Task 6 Step 6, the `WriteCache(` grep |
| Embed messages | Count and target first | `TestEmbedThenRun` |
| | Sidecar down | `TestEmbedSidecarDown` |
| A run reads only the cache | No cache | `TestRunWithoutCacheNamesEmbed` |
| | Stale header field | `TestReadCacheRefusesStale` |
| | Missing vector | `TestRunRefusesMissingVector`, subtests `question` and `turn` (Task 4); that the check comes before any replay is the code's order, checked by review (Review Focus 11) |
| Replay on virtual time | Writes at the session's time | `TestRunWriteBranches` |
| | Arms differ only by decay model | `TestRunQuestionsAfterLastSession`, which first asserts that the ids it compares are non-empty |
| | (two sessions at one instant, written in order of their number) | `TestRunSameInstantByNumber` |
| | (uniform's model: 40 days returned, 70 days hidden) | `TestRunUniformHorizon` |
| Shipped write defaults | Type and namespace | `TestRunWriteBranches` |
| One sweep per virtual day | Grace boundary at fixed virtual time | `TestSweepGraceBoundary` |
| | (one sweep deletes every candidate, so the batch is not 1) | `TestSweepGraceBoundary`, two turns on one day |
| | Sweeps on days without a session | `TestRunSweepsOnGapDays/day_40` |
| Questions after the last session | Evidence in the latest session | `TestRunQuestionsAfterLastSession` |
| | Soft-threshold boundary at fixed virtual time | `TestRunSoftThresholdBoundary` |
| | File order | `TestRunQuestionsAfterLastSession` |
| | (before the last day's sweep) | `TestRunQuestionsBeforeLastSweep` |
| | (k 5: five returned and scored) | `TestRunTopFiveScored` |
| | (no rerank: the blend's order) | `TestRunBlendOrderNoRerank` |
| Merged writes | Own memory is retrievable | `TestRunWriteBranches` |
| | A merged turn's text is not retrievable | `TestRunWriteBranches` |
| | Just below the dedup threshold | `TestRunWriteBranches` |
| | A pruned target cannot absorb a write | `TestRunSweepsOnGapDays/day_40` (type-aware) |
| Scoring | Known values through the exported wrappers | `TestExportedMetricsKnownValues` (Task 1) |
| | Merged evidence is a miss | `TestRunMergedEvidence` |
| | Pruned evidence at fixed virtual time | `TestRunPrunedEvidence` |
| Aggregates and the age table | Age bucket edges at fixed virtual time | `TestRunAgeBuckets` |
| | Weighting by evidence turns | `TestRunAgeWeighting`; the pooled figure as printed, with its pair count: `TestWriteTable` |
| Store columns | None keeps what it wrote | `TestRunStoreColumns` |
| | Type-aware after a long gap | `TestRunStoreColumns`; the printed written, merged, pruned and present cells: `TestWriteTable` |
| Report | Header lines | `TestWriteTable` (Task 5) |
| | Arm table columns | `TestWriteTable` (the columns, each row's store cells, and one mean±std over a conversation with three questions) |
| | The third arm's label | `TestWriteTable` (the arm and age tables' rows in the order none, uniform, `type-aware (episodic only)`, and the per-conversation rows) |
| | Number formats | `TestWriteTable` (three-decimal mean±std cells, a six-decimal age cell with its pair count, `n/a (0 pairs)`) |
| | (the sections in order, and the merged-evidence line word for word) | `TestWriteTable` |
| Caption | Caption verbatim | `TestWriteTable` |
| Deterministic output | Two runs | `TestRunTwiceSameBytes` |
| | Wall clock does not matter | Task 5 Step 6 and Task 6 Step 6, the `time\.(Now\|Since\|Until)` grep; `TestRunSweepsOnGapDays` (the clock after the replay is the end of the last day) |
| Command surface | Conflicting flags | `TestFlags/-fetch_-embed` |
| | No k flag | `TestFlags/-k_10` (and `TestFlags/-h` lists exactly the three flags) |
| Not gated, and the synthetic eval unchanged | Only added files in the eval tree | Task 1 Step 7; Task 9 Step 3 |
| | Gate output identical | Task 9 Step 3, the `diff` of the two `--ci` outputs |
| | The slow package does not grow | Task 9 Step 3, proof 1: the `--stat` lists only added files, `eval/export.go` and files under `eval/locomo/`, so no test lands in package `eval`. Each new package under 5 s: Task 5 Step 6, Task 6 Step 5, Task 9 Step 2 |
