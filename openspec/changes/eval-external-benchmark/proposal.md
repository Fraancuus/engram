## Why

The eval's verdict on forgetting rests on a dataset this project generated. PRD section 10 item 4 plans a public benchmark as v1.1 external validation. LoCoMo has dated sessions spanning 167 to 294 days per conversation and turn-level evidence labels, so it can show what each forgetting policy changes on text and timelines this project did not generate, written by LLM agents and edited by annotators according to the benchmark's authors. It cannot test type-aware against uniform decay, because it labels no memory types, and the report says so in its first lines.

## What Changes

**Milestone.** No new milestone. This is PRD section 10 item 4, "public benchmark as v1.1 external validation", after M5 and M6. This is section 10 work and does not replace the M6 demo recording that section 9 still lists as open.

**An external check on LoCoMo**
- From: the three forgetting policies (none, uniform, type-aware) are measured only on the generated dataset, by `cmd/eval`.
- To: a second binary, `cmd/eval-locomo`, replays LoCoMo's ten conversations under the same three policies on `mock.MemStore` with virtual time, and prints a report whose first two lines say that it is not gated and what it does not test. Each dialog turn is one episodic memory; the questions of categories 1 to 4 are asked after the last session; retrieval is scored against the benchmark's evidence labels at k 5 with the eval's own metric functions, overall and by the age of the evidence.
- Reason: to show what forgetting changes on data this project did not generate, with the eval's pipeline (the in-memory store, the reranker off) and the eval's metrics.
- Impact: additive. No existing command, flag or output changes. `.gitignore` gains three entries.

**The benchmark file stays out of the repository**
- From: no third-party data is used.
- To: `go run ./cmd/eval-locomo -fetch` downloads `data/locomo10.json` from `snap-research/locomo` at commit `3eb6f2c585f5e1699204e3c3bdf7adc5c28cb376` into the user cache directory, and every run checks its sha256 (`79fa87e9…98ff4`, 2,805,274 bytes). `-embed` computes its vectors once through the local sidecar into a cache file next to it, keyed by the sha256 of each text, so the cache holds no benchmark text. A run reads only that cache and needs no sidecar.
- Reason: CC BY-NC 4.0 allows copying only for non-commercial use with attribution, this repository has no license of its own yet, and the license text does not settle whether vectors are adapted material. So neither the file nor its vectors are committed.
- Impact: the data, its vectors and any turn, question, answer or caption text are never committed, and no error or log line prints such text. Test fixtures are hand-written in the benchmark's shape. `.gitignore` gains `locomo10.json`, `vectors.json` and `eval-locomo-*.tmp`, so a `-dir` inside the checkout cannot be staged. The README carries the attribution.

**Dedup keeps its shipped behaviour in this run**
- From: the synthetic harness aborts an arm on any merged write (spec `eval-harness`, "Error on dedup").
- To: the external run has its own write loop over the same `Tools.Remember`. A merged turn gets no memory of its own and counts as a miss when it is evidence. The report counts the evidence turns with no memory of their own; that line is the dedup finding.
- Reason: this benchmark's dialogue turns merge at the shipped threshold (raw cosine 0.90). The planning probe, a store simulation, found 319 of 5,882 turns (5.42%) merged for this content format, among them 86 of the 1,428 distinct evidence turns.
- Impact: the synthetic harness and its spec are unchanged. The run reports what dedup does to this text; acting on it is a later change.

**Package `eval` gains one file**
- From: the four metric functions, the mean and standard deviation helper, and the sweep's grace and floor are unexported.
- To: `eval/export.go` adds one-line exported wrappers for them. No existing file of package `eval` is edited.
- Reason: both tables must use one definition of each metric, and copying the maths would let them drift apart.
- Impact: package `eval`'s API grows by seven names. Nothing else changes.

**Docs**, written after the one real run so that they quote its recorded table
- README, section "The eval (the point)": a subsection "External check: LoCoMo (not gated)" beside the synthetic A/B/C table, directly after the synthetic tables and their notes, as its own table with its own title and disclaimer; it never appears in the `--ci` output. It has the commands (`-dir` on all three), how long `-embed` takes, that a run needs no sidecar, the recorded table and its caption, the outcome of the predictions, which of them follow from the constants and which are open, what it does not test, that its figures cannot be compared with the paper's, the attribution and the dedup finding.
- `CLAUDE.md` repo map: one line each for `eval/locomo` and `cmd/eval-locomo`.
- `docs/engram-prd-v1.md` section 10 item 4: one clause saying the check exists and where, and that it does not validate type-aware decay.

**Consequence to accept.** The outcome is largely predictable from the decay constants and the dates, and it is negative for decay. 76.8% of the evidence (all five categories, before this loader's normalisation, text-only format) is more than 30 days old when the questions are asked, and type-aware decay deletes an episodic turn once it is idle for more than 30 days. The run puts numbers on that cost. Nothing in the benchmark labels what should be forgotten, so the run cannot show what forgetting buys, apart from the size of the store and two clauses of P2, (c) and (d), about recent evidence, which are the only open predictions. The predictions are fixed in `design.md` before the first run, the run happens once, after the project reviewers and after Franco has approved the design, and its output is recorded as it comes.

**Out of scope**
- An LLM judge or any score of answer accuracy.
- A type labeller of any kind, by LLM or by heuristic.
- LoCoMo's observations, session summaries and event summaries. Observations are not loaded as semantic memories: they come from LLM extraction and would break the condition of one mapping fixed in advance.
- LongMemEval or any second benchmark, by the condition of one benchmark.
- A second score in which the label follows a merge, and a breakdown by category.
- A Neo4j-backed run, the real reranker, a GPU.
- Batching in `inference.Client`.
- A CI job, a gate or a baseline file for the external run.
- Any change to the dedup threshold.
- A `Benchmark` interface or registry.
- Any change to `cmd/eval`, to an existing file of package `eval`, to `eval/baseline.json`, or to `mcp`, `mock`, `sweep`, `neo4j`, `inference`, the schema, the CI workflows or `go.mod`.
- v2 items: consolidation, per-namespace behaviour, LLM extraction.

## Capabilities

### New Capabilities
- `eval-external-check`: the LoCoMo external check: the pinned data file and its refusal, the data directory and `.gitignore`, the rule that no benchmark text is committed or printed, the loader and its counts, the vector cache and its messages, the replay on virtual time, merged writes, scoring against the evidence labels, the weighted age table, the report and its caption, determinism, and the rule that the run is not gated and leaves the synthetic eval unchanged.

### Modified Capabilities
None. `eval-harness` and `eval-ci-gate` keep every requirement as it is.

## Impact

- New: `eval/export.go`; `eval/locomo/` (`locomo.go`, `vectors.go`, `run.go`, `report.go`, `locomo_test.go`, `run_test.go`, `testdata/tiny.json`); `cmd/eval-locomo/` (`main.go`, `main_test.go`).
- Edited: `.gitignore` (three entries, the only edit to an existing non-doc file), `README.md`, `CLAUDE.md`, `docs/engram-prd-v1.md`.
- New after the one real run: `openspec/changes/eval-external-benchmark/results/locomo-run.txt`, the run's output verbatim below lines added by hand and marked as such (`GOARCH` and the `tei` image's digest, or its id when it has none), and `results/locomo-run-stderr.txt`. Both are committed with the recommended answer to Open Question 5 in `design.md`; with its alternative they stay local and uncommitted, and the README section carries no figures, until the repository's license is set.
- No change to the domain package, `mcp`, `mock`, `sweep`, `neo4j`, `inference`, the schema, the CI workflows or dependencies. The new code uses the standard library only.
- Eval: no figure can move. No gated file changes: `cmd/eval`, the existing files of package `eval` and `eval/baseline.json` are untouched, and verify shows that `go run ./cmd/eval --ci` prints the same table on main and on the branch once the latency columns are removed. The new tests live outside `./eval`, so its run time under `-race` does not grow.
- CI: no new job. The fixture tests run under the existing `go test -race ./...`.
