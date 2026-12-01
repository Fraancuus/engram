## Design Summary

Run the eval's three forgetting policies (none, uniform decay, type-aware decay) on one public
benchmark, LoCoMo, and report the result beside the synthetic A/B/C table. This is PRD section 10
item 4, "public benchmark as v1.1 external validation". It is an eval-only change: nothing in
`engramd`, `mcp`, `neo4j` or `sweep` changes, and neither does the synthetic dataset, the scoring,
the arms, `eval/baseline.json` or the CI gate.

`scoping-ux` ruled it in scope with conditions (2026-11-22). Two choices would pull in v2 and are
excluded: mapping benchmark items to memory types with an LLM, and scoring answers with an LLM
judge. Neither is needed.

The session ran without Franco present. What is his to decide is under Open Questions, each with a
recommendation, and goes into the visual plan's question form.

### What the research found

Every figure below was read from the benchmark's own repository or measured on its data with the
local CPU sidecar (`BAAI/bge-small-en-v1.5`). No retrieval score for any benchmark question was
computed during planning: those numbers are the experiment's outcome and must not exist before the
design is fixed.

| | LoCoMo | LongMemEval |
|---|---|---|
| License of the data | CC BY-NC 4.0, the unmodified legal code, one `LICENSE.txt` for the whole repository | MIT, declared on the dataset card |
| May it be copied into this repository | Only for non-commercial use, with attribution. This repository's own license is still "TBD" | Yes |
| Size | One file, 2,805,274 bytes: 10 conversations, 272 sessions, 5,882 turns, 1,986 questions | Oracle 15 MB, S 277 MB, M 2.7 GB; 500 questions each; S has 246,750 turns |
| Dates | Every session is dated. Turns and questions are not. Sessions of one conversation span 167 to 294 days | Every session and question is dated, but the paper assigns the dates at random. Median span of a history in S: 10.6 days |
| Evidence older than 30 days when the question is asked | 76.8% (questions asked after the last session, the benchmark's own protocol; all five categories, before this loader's normalisation, text-only format) | 12.7% |
| Relevance labels | Turn level (`evidence`: dialog ids), on 1,982 of 1,986 questions | Session level is complete; turn level is missing for 94 evidence sessions |
| Time to embed once on this machine's CPU sidecar | About 40 s | Oracle 15 min; S about 4 h |
| Turns merged into an earlier turn at the dedup threshold (index score 0.95, raw cosine 0.90) | A store simulation: 319 of 5,882 (5.42%) with the benchmark's own string, 494 (8.40%) with the text-only format | 31% of the oracle file's turns are at or above raw cosine 0.90 to an earlier turn of their history: an upper bound on the merge rate, not a store simulation |

Other candidates were surveyed (PerLTQA, ES-MemEval, MemoryBank, MSC/DMR, MemoryAgentBench). None
beats the two on license, size, dates and labels together.

Two facts about the harness decide the shape of the change:

- The synthetic eval never embeds text. It runs on `mock.MemStore` with generated 128-dim vectors
  and virtual time, so it needs no Neo4j and no sidecar. A benchmark is text, so it needs real
  vectors, computed once and cached.
- `remember` merges a new memory into an existing one at index score 0.95, which is raw cosine
  0.90. The synthetic harness aborts an arm on any merged write (spec `eval-harness`, "Error on
  dedup"). This benchmark's dialogue turns merge, so the external run needs its own write loop.

### What the benchmark can and cannot measure

It can measure what forgetting changes on text and timelines this project did not generate,
written by LLM agents and edited by annotators according to the benchmark's authors: retrieval of
human-labelled evidence under each policy, the size of the store each policy leaves, and how both
depend on the age of the evidence. It also shows, as a side effect, what `remember`'s dedup does
to this dialogue.

It cannot measure the v1 claim "type-aware decay beats uniform decay" (PRD section 7, question 2).
The benchmark labels no memory types. With every turn typed episodic, the type-aware arm differs
from the uniform arm only by its rate constant (`s0` 2 days against 14). It also cannot measure
reinforcement (the benchmark has no access events), supersession or entity bridges.

The outcome is largely predictable from the constants and the dates, and it is a negative one for
decay, with these constants and with no access between the evidence and the question: with a
30-day grace period and the episodic curve, a turn idle for more than 30 days is deleted, and
76.8% of LoCoMo's evidence is older than that when the questions are asked. The run checks that
the eval's pipeline (the in-memory store, the reranker off) behaves on this text as the
arithmetic says, and puts numbers on the cost. A null or negative result is a valid outcome and
is reported as it comes.

## Alternatives Considered

### Alternative A: LoCoMo, one binary of its own (chosen)
- **Approach**: a new package `eval/locomo` and a second binary `cmd/eval-locomo`. Fetch the one
  data file at a pinned commit and verify its sha256, embed every turn and question once through
  the sidecar into a local cache, then replay each conversation on `mock.MemStore` with virtual
  time under the three decay models and score against the evidence labels.
- **Pros**: zero diff in `cmd/eval` and no edit to any existing file of package `eval`, so the
  gated path cannot change. Small data, seconds to run, deterministic once the cache exists.
  Multi-month timelines this project did not generate, and turn-level labels.
- **Cons**: the data is CC BY-NC 4.0, so it and its vectors stay out of the repository. Ten
  conversations is a small sample. Questions carry no date, so they are asked after the last
  session, the benchmark's own protocol and the hardest case for decay.
- **Why chosen**: it is the only candidate whose dates give a decay policy something to act on,
  and it is the smallest change that shows what forgetting changes on data this project did not
  generate.

### Alternative B: LongMemEval (S)
- **Approach**: the same, on LongMemEval's S variant: 500 independent histories, one question
  each, with dated questions.
- **Pros**: MIT license. Questions have their own dates. More questions and a known retrieval
  metric in the paper (recall@k, nDCG@k).
- **Cons**: the dates are assigned at random and 87% of the evidence is under 30 days old at
  question time, inside the sweep's grace period, so the three arms would hold nearly the same
  evidence by construction. About 4 hours of CPU embedding for S, which is where the pull towards a
  GPU starts. 31% of the oracle file's turns sit at or above raw cosine 0.90 to an earlier turn
  of their history, an upper bound on what the product's dedup would merge. Turn-level labels
  are incomplete.
- **Why not chosen**: it would mostly measure retrieval quality, which D1 of the M5 design already
  argued cannot reorder the arms, at a few hundred times the embedding time (about 40 seconds
  against about 4 hours).

### Alternative C: a `-dataset` flag on `cmd/eval`, code inside package `eval`
- **Approach**: generalise `eval.Dataset`, `Run` and `WriteTable` so that one binary runs either
  source.
- **Pros**: one command; the report code is shared.
- **Cons**: `Dataset`, `Params.Validate`, the stale-baseline guard and the report tables are shaped
  by the synthetic generator. Bending them edits the gated code path, needs conflict rules against
  eight existing flags, and adds tests to a package that already takes 5 to 6.5 minutes under
  `-race`.
- **Why not chosen**: the architect rejected it. A second binary keeps the `--ci` output identical
  by construction.

### Alternative D: both benchmarks
- **Why not chosen**: the scope ruling asks for the smallest version, one benchmark and one mapping
  fixed in advance. If a second one is ever run, both are reported.

## Agreed Approach

Alternative A, with the structure the architect ruled (AGREE WITH CHANGES, 2026-11-22):

- `eval/locomo`: loader, vector cache, runner and report. It reuses only public APIs: `mcp.Tools`,
  `mock.MemStore`, `mock.LookupEmbedder`, `sweep`, the root package's decay models, `eval.Clock`.
  The arm wiring, about 60 lines of constructor calls, is duplicated, not shared through a seam.
- `eval/export.go`: one new file in package `eval` that exports seven names as one-line
  wrappers: the four metric functions, the aggregate helper and the two sweep constants. No
  existing `eval` file is edited, and the metric maths is not copied, so the two tables cannot
  drift apart.
- `cmd/eval-locomo`: flags `-fetch`, `-embed` and `-dir`. There is no `-k` flag: k is the
  constant 5. Its `main.go` is the only new file that imports `inference`.
- Data and vectors live under `os.UserCacheDir()/engram/locomo/`, outside the checkout.
  `.gitignore` covers them if `-dir` points inside it.
- No CI job, no gate, no baseline file. Fixture tests run under the existing `go test -race ./...`.

Everything that could change the numbers is fixed in `design.md` before the first run on real data,
and that run happens once, during apply, after Franco has approved the design.

## Key Decisions

1. **Benchmark: LoCoMo**, `data/locomo10.json` at commit `3eb6f2c585f5e1699204e3c3bdf7adc5c28cb376`
   of `snap-research/locomo`, sha256 `79fa87e90f04081343b8c8debecb80a9a6842b76a7aa537dc9fdf651ea698ff4`,
   2,805,274 bytes.
2. **The data and its vectors stay out of the repository.** CC BY-NC 4.0 allows copying only for
   non-commercial use with attribution, the license text does not settle whether vectors are
   adapted material, and this repository has no license yet. Test fixtures are hand-written in the
   benchmark's JSON shape, not excerpts. The vector cache is keyed by the sha256 of each text and
   holds no text.
3. **Memory unit: one dialog turn.** Sessions are too long for the model's 512-token input: 85% of
   them would be truncated.
4. **Content: the benchmark's own retrieval string**, `<speaker> said, "<text>"`, plus
   ` and shared <caption>` when the turn has a `blip_caption`. It is what the benchmark's code
   embeds for a dialog turn, so it is not this project's invention.
5. **Type: every turn is episodic.** No LLM, no heuristic labeller. The table's caption says what
   that means for the type-aware arm.
6. **Time: each session's own date drives the virtual clock**, read as UTC. The sweep runs once per
   virtual day, gap days included. All questions of a conversation are asked after its last
   session, in file order. That is the benchmark's protocol.
7. **One conversation is one independent run** with a fresh store per arm. The ± over the ten
   conversations is the spread between conversations, not seed noise.
8. **Questions: categories 1 to 4.** Category 5 is left out: those questions are altered so that
   their evidence turn does not answer them, and the paper expects "unanswerable". The four
   questions with no evidence are left out and counted.
9. **Dedup keeps the shipped behaviour.** A merged write is not an error in this run. An evidence
   turn that was merged, or pruned, has no memory of its own and counts as a miss; it stays in the
   denominator. The line "evidence turns with no memory of their own (merged at write)" is the
   dedup finding. No second score lets the label follow the merge. Open Question 4 asks Franco
   to confirm this scoring before the run.
10. **Scoring: the eval's own four metric functions, `k` 5, rerank none**, the synthetic run's
    defaults.
11. **One fixed breakdown:** by age of the evidence when asked, in buckets that follow recall's
    two horizons (8.99 days under type-aware, 62.9 under uniform): age ≤ 9 days, 9 < age ≤ 63,
    age > 63. Each (question, evidence turn) pair weighs 1/n, n the distinct evidence turns of its
    question. No breakdown by category: no prediction uses it.
12. **The external number does not enter the CI gate.** CI has no data and no sidecar, floats from
    the embedding model are not guaranteed bit-stable across CPUs, and with every turn episodic the
    run does not test the gated claim.
13. **Planning runs no arm on the real data.** The plan's dry run uses the hand-written fixture
    only.

## Open Questions

In the order the visual plan's form asks them.

1. **Is the build worth it?** The design itself says most of the result follows from the
   constants. What the build adds: a checkable number on data this project did not generate,
   two clauses of P2, (c) and (d) in `design.md`, that are open, the dedup finding measured by
   the pipeline itself, and a harness that a typed benchmark could reuse. Recommended: build
   this cut version. The alternative is not to build, and to write the measured facts (the date
   gaps, the horizons, the merge counts of the planning probe) into the README as an analysis.
2. **Fetch: the Go flag or a shell script?** Franco asked for "a fetch script with a pinned
   checksum". Recommended: the Go flag `go run ./cmd/eval-locomo -fetch`. There is one copy of
   the pin, which the loader checks on every run anyway, and the data directory differs per
   operating system, which the Go code takes from `os.UserCacheDir`. The alternative is a shell
   script. It matches the request word for word. The script takes a target path; the loader
   still checks the pin in Go on every run, so the pin exists in two places.
3. **The thresholds that make the predictions checkable:** 0.05 for "near zero", and 319 plus or
   minus 10% for the merge count. Recommended: keep them. The alternative is to print the figures
   with no "held" verdict at all. They may change at the plan review and not after the run. To
   change only one of the two, say so in a comment.
4. **How is a merged evidence turn scored?** Recommended: as a miss, kept in the denominator.
   The turn's text is not in the store, so no recall can return it. The alternative: the label
   follows the merge to its target. That credits a memory whose text is not the evidence, and
   it brings back a second score. Either is fixed before the run.
5. **May the results be committed before this repository's license is set?** The plan commits
   both the README table and the recorded output in the change's `results/` directory, and this
   repository's own license is still "TBD". Recommended: yes, with the attribution the license
   asks for and no data text; the basis is that they are aggregate numbers, counts and hashes.
   The alternative is to keep the recorded output local and uncommitted, and let the PR carry
   the code, the tests and a README section without figures, until the license is set.

Decided, no longer open: LoCoMo's observations are not loaded as semantic memories (they rely on
LLM extraction and break the condition of one mapping); a second benchmark is out of scope (the
condition of one benchmark); the project reviewers run before the one real run
(`openspec/config.yaml`).

## After review (2026-11-22)

A skeptic review and a scope check read the plan before any run. What they changed:

- The age buckets moved from 30 and 90 days to the recall horizons, 9 and 63 days, and each
  pair now weighs 1/n, so that a question with many evidence turns does not dominate.
- P2 was split into its cost, which follows from the arithmetic, and its benefit, two open
  clauses, P2 (c) and (d). P4 keeps only none's sum. The design names the ways each prediction
  can fail, says which predictions are true by construction, and fixes the verdict rules.
- The second score for merged evidence, the breakdown by category and the tests that re-check
  shipped `mcp` and decay behaviour were cut.
- The cache is keyed by hashes and holds no text; no error prints benchmark text; tests use
  temporary directories; `.gitignore` covers a `-dir` inside the checkout.
- The reviewers run before the one real run, and the docs that quote its table after it. The
  report carries its caption on line 2 and labels the third arm `type-aware (episodic only)`.
- Wording: text this project did not generate, not text presented as genuine use; the eval's
  pipeline, not the shipped one.
