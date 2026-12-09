# eval-external-check Specification

## Purpose
One reported, ungated run of the memory pipeline on the pinned LoCoMo file: loading and evidence rules, vector cache, replay on virtual days, scoring by age bucket, and the report. It is an external check on decay, not a CI gate.

## Requirements

### Requirement: Pinned data file
`cmd/eval-locomo -fetch` MUST download `data/locomo10.json` of `snap-research/locomo` at commit
`3eb6f2c585f5e1699204e3c3bdf7adc5c28cb376` through a temporary file in the data directory, and
MUST keep it as `locomo10.json` only when it is 2,805,274 bytes with sha256
`79fa87e90f04081343b8c8debecb80a9a6842b76a7aa537dc9fdf651ea698ff4`. Otherwise it MUST remove the
temporary file and exit 1. When a file the pin accepts is already there, it MUST make no request
and exit 0.

#### Scenario: Right bytes are kept
- **WHEN** `-fetch` runs against an `httptest` server that serves the bytes whose size and sha256 the pin names
- **THEN** `<dir>/locomo10.json` holds those bytes, no temporary file is left in `<dir>`, and the exit code is 0

#### Scenario: A valid file is already there
- **WHEN** `-fetch` runs a second time on the same `<dir>`
- **THEN** the server receives no request, stderr names the file's path, and the exit code is 0

#### Scenario: Wrong bytes are refused
- **WHEN** the server serves bytes whose sha256 differs from the pin
- **THEN** the exit code is 1, stderr names the expected sha256, and `<dir>` holds neither `locomo10.json` nor a temporary file

#### Scenario: Oversized response
- **WHEN** the server serves one byte more than the pinned size
- **THEN** the exit code is 1 and nothing is kept

#### Scenario: Download failure
- **WHEN** the server answers with status 404
- **THEN** the exit code is 1, stderr names the URL and the status 404, and nothing is kept

### Requirement: Data directory outside the checkout
The data directory MUST default to `os.UserCacheDir()` joined with `engram/locomo`, and `-dir` MUST
override it. Tests MUST NOT read or write the default directory: each test MUST pass its own
temporary directory. `.gitignore` MUST ignore `locomo10.json`, `vectors.json` and
`eval-locomo-*.tmp` anywhere in the checkout, so that a `-dir` inside it cannot be staged.

#### Scenario: Default directory
- **WHEN** `-fetch` runs without `-dir`, with the variable `os.UserCacheDir` reads on the test's platform (`LocalAppData`, `HOME` on macOS, `XDG_CACHE_HOME`) set to a temporary directory
- **THEN** it writes under that directory's `engram/locomo` and prints that path on stderr

#### Scenario: A data directory inside the checkout
- **WHEN** `git check-ignore` is asked about `x/locomo10.json`, `x/vectors.json` and `x/eval-locomo-1.tmp`, one path at a time
- **THEN** each is ignored, and `git ls-files -ci --exclude-standard` prints nothing

### Requirement: No benchmark text in the repository
The data file and the vector cache MUST NOT be committed. Turn, question, answer and caption text of
the benchmark MUST NOT be committed, in a fixture, a test, a doc or a recorded output. Dates, dialog
ids, counts and hashes MAY be quoted. Test fixtures MUST be hand-written in the benchmark's shape.

#### Scenario: Nothing of the benchmark in the repository
- **WHEN** verify runs `git ls-files`
- **THEN** no path ends in `locomo10.json` or `vectors.json`

### Requirement: No benchmark text in the cache, errors or report
The vector cache MUST be keyed by the lowercase hex sha256 of each embedded text and MUST hold no
text. Errors, log lines and report lines of `eval/locomo` and `cmd/eval-locomo` MUST NOT print turn,
question, answer or caption text; an error about one MUST name the conversation and the `dia_id` or
the question's index instead.

#### Scenario: The cache holds no text
- **WHEN** a cache is built with `Embed` and written with `WriteCache`
- **THEN** its keys are the lowercase hex sha256 of the texts and the file contains none of the texts

#### Scenario: The command prints no text
- **WHEN** `-embed` and then a run are executed over the fixture
- **THEN** stdout and stderr contain none of the fixture's turn, question, answer or caption strings

### Requirement: Every run verifies the data file
`locomo.Load(path, wantSHA, size)` MUST read at most `size + 1` bytes, MUST hash and parse the same
bytes, and MUST refuse a file over `size` bytes or with another sha256 before parsing, with an error
naming the path, the expected sha256 and `go run ./cmd/eval-locomo -fetch`. `-embed` and a run MUST call it with the pinned sha256 and size. `-fetch` MUST check a file with `locomo.Verify`: size and sha256 only, no parse. The self-check runs in `-embed` and a run.

#### Scenario: Edited file
- **WHEN** one byte of the fixture is changed and `Load` is called with the fixture's original sha256 and size
- **THEN** it returns an error naming the path, that sha256 and `-fetch`, and no conversation

#### Scenario: One byte over the size
- **WHEN** `Load` is called on the fixture with one byte appended
- **THEN** it returns an error naming the path and `-fetch`, and no conversation

#### Scenario: Missing file
- **WHEN** a run starts and `<dir>/locomo10.json` does not exist
- **THEN** the exit code is 1 and stderr names `-fetch`

### Requirement: Memories and questions from the file
`Load` MUST make one memory per dialog turn with content `<speaker> said, "<text>"`, followed by
` and shared <blip_caption>` when the turn has a `blip_caption` key. It MUST read each
`session_<n>_date_time` with layout `3:04 pm on 2 January, 2006` as UTC, MUST sort sessions by time
then number, and MUST keep questions of categories 1 to 4 in file order, skipping category 5. A date key with no session MUST be skipped and counted, not an error. Two `session_<n>` keys, or two `session_<n>_date_time` keys, with the same number MUST be an error naming the conversation and both keys.

#### Scenario: Content without a caption
- **WHEN** a turn is `{"speaker": "Ana", "dia_id": "D1:1", "text": "Hi Ben!"}`
- **THEN** its content is `Ana said, "Hi Ben!"`

#### Scenario: Content with a caption
- **WHEN** the same turn also has `"blip_caption": "a photo of a red kite"` and an `img_url`
- **THEN** its content is `Ana said, "Hi Ben!" and shared a photo of a red kite`

#### Scenario: Dates at fixed times
- **WHEN** session 1 is dated `8:00 pm on 3 March, 2023` and session 2 `8:00 am on 3 March, 2023`
- **THEN** session 2 comes first, at 2023-03-03T08:00:00Z, then session 1 at 2023-03-03T20:00:00Z

#### Scenario: Date key with no session
- **WHEN** a conversation has `session_2_date_time` with an unparseable value and no `session_2`
- **THEN** `Load` returns no error, `Stats.DanglingDates` is 1 and the session count is unchanged

#### Scenario: Unparseable date
- **WHEN** a session's date is `noon, 3 March 2023`
- **THEN** `Load` returns an error naming the conversation and the key

#### Scenario: Category 5 skipped
- **WHEN** a question has category 5 and `adversarial_answer`
- **THEN** it is not among the conversation's questions and `Stats.Category5` counts it

#### Scenario: Duplicate session number
- **WHEN** a conversation has both `session_01` and `session_1`
- **THEN** `Load` returns an error naming the conversation, `session_01` and `session_1`

### Requirement: Evidence normalisation
`Load` MUST split each evidence entry on `;` and whitespace, remove a colon directly after the
leading `D`, and remove leading zeros of the turn number. It MUST drop and count an id that then
matches no turn of the conversation, a bare `D` included. A question left with no evidence id MUST
be skipped and counted. Repairs and drops MUST be counted over categories 1 to 4 only.

#### Scenario: Split
- **WHEN** an evidence entry is `D1:1; D2:2` and another is `D1:2 D2:1`
- **THEN** the question's evidence is `D1:1`, `D2:2`, `D1:2`, `D2:1`, and nothing counts as repaired

#### Scenario: Repairs
- **WHEN** the entries are `D:2:1` and `D2:01`, and turn `D2:1` exists
- **THEN** the evidence is `D2:1` once and `Stats.Repaired` is 2

#### Scenario: Drops
- **WHEN** the entries are `D`, `D9:9` and `D3:2`, and the conversation has no session 9
- **THEN** the evidence is `D3:2` and `Stats.Dropped` is 2

#### Scenario: No evidence left
- **WHEN** a category 3 question has an empty evidence list
- **THEN** it is skipped and `Stats.NoEvidence` counts it

### Requirement: Loader self-check
On the pinned file, `-embed` and a run MUST compare the `Stats` from `Load` with constants: 10
conversations, 272 sessions, 5,882 turns, 1,226 captioned, 1,986 questions, 446 in category 5, 1,540
in categories 1 to 4, 4 without evidence, 1,536 scored, 2 repaired, 3 dropped, 16 date keys with no
session. On any difference it MUST say loader defect, nothing scored, nothing to publish, print both
sets of counts, and exit 1 before embedding or replaying.

#### Scenario: Mismatch stops the command
- **WHEN** `-embed` runs and the expected `Stats` differ from the loaded ones in `Dropped` only
- **THEN** the exit code is 1, stderr says loader defect, nothing scored and nothing to publish, prints both sets of counts, and no embedder is constructed

#### Scenario: Match continues
- **WHEN** the expected `Stats` equal the loaded ones
- **THEN** the command goes on to the cache

### Requirement: Building the vector cache
`-embed` MUST embed each distinct turn content and scored question text once, one text per
`engram.Embedder` call, in sorted order, and MUST write `<dir>/vectors.json` through a temporary
file with the header `data_sha256`, `model` `BAAI/bge-small-en-v1.5` and `dim` 384. A vector of
another width MUST be an error. `-embed` MUST be the only thing that writes the cache.

#### Scenario: One call per text
- **WHEN** `Embed` runs over five distinct texts with a counting embedder
- **THEN** the embedder is called five times, once per text, in sorted order, and the cache holds five vectors

#### Scenario: Wrong width
- **WHEN** the embedder returns a 2-dimensional vector under a header with `dim` 3
- **THEN** `Embed` returns an error naming both widths and the text's index, not the text

#### Scenario: Round trip
- **WHEN** a cache is written with `WriteCache` and read back with `ReadCache` under the same header
- **THEN** every vector reads back equal, and no temporary file is left

### Requirement: Embed messages
Before its first call, `-embed` MUST print on stderr the number of texts and the `TEI_URL` value it
sends them to, then progress lines on stderr. A failed call MUST stop it with exit 1 and an error
naming the `TEI_URL` value and `docker compose up -d --wait tei`. The cache MUST be written only
after the last text, so an interrupted `-embed` leaves no cache and starts again from the first text.

#### Scenario: Count and target first
- **WHEN** `-embed` runs over the fixture with a fake embedder and `TEI_URL` `http://example.test:8080`
- **THEN** stderr names the number of texts and `http://example.test:8080` before any progress line, and a progress line follows the last text

#### Scenario: Sidecar down
- **WHEN** the embedder fails on its first call
- **THEN** the exit code is 1, stderr names the `TEI_URL` value and `docker compose up -d --wait tei`, and `<dir>` holds no `vectors.json`

### Requirement: A run reads only the cache
A run without `-fetch` or `-embed` MUST NOT construct an embedder. A missing cache MUST be an error
naming `-embed`. A header field that differs from the pinned sha256, the model or the dimension
MUST be an error naming that field. A memory content or scored question with no vector in the cache
MUST stop the run before any replay, with an error naming the conversation and the `dia_id` or the
question's index.

#### Scenario: No cache
- **WHEN** a run starts and `<dir>/vectors.json` does not exist
- **THEN** the exit code is 1 and stderr names `go run ./cmd/eval-locomo -embed`

#### Scenario: Stale header field
- **WHEN** `ReadCache` reads a cache whose `data_sha256`, `model` or `dim` differs from the expected header
- **THEN** it returns an error naming that field and both values

#### Scenario: Missing vector
- **WHEN** the cache lacks the vector of one question, or of one turn
- **THEN** `Run` returns no results and an error that names the conversation, the question's index or the turn's `dia_id`, and `-embed`, and the error does not contain the text

### Requirement: Replay on virtual time
Each conversation and arm MUST get a fresh `mock.MemStore`, `mock.LookupEmbedder`, `eval.Clock` and
`mcp.NewTools` with sequential ids and `mcp.WithoutRerank()`; the arms MUST differ only in the
decay model. The replay MUST walk UTC calendar days from the earliest session's day to the latest's,
set the clock to each session's time, and write its turns in file order through `Tools.Remember`.

#### Scenario: Writes at the session's time
- **WHEN** a session is dated 2023-01-01T00:29:00Z
- **THEN** each of its own memories has `CreatedAt` and `LastAccessed` equal to that instant

#### Scenario: Arms differ only by decay model
- **WHEN** a conversation whose sessions span less than 8 days is replayed under none, uniform and type-aware
- **THEN** every question returns the same ids in the same order in all three arms

### Requirement: Shipped write defaults
Every turn MUST be written with type `episodic`, the conversation's `sample_id` as namespace, and
no importance, source, entities, links or supersedes, so the shipped defaults apply: importance
0.5, dedup at index score 0.95, auto-link at 0.925.

#### Scenario: Type and namespace
- **WHEN** conversation `conv-a` is replayed
- **THEN** each of its own memories has type episodic and namespace `conv-a`

### Requirement: One sweep per virtual day
After each day's writes, and on the last day after its questions, the replay MUST set the clock to
that day's midnight plus 24 hours and run one `SweepOnce` built with `eval.SweepGrace` (30 days),
`eval.SweepHardFloor` (0.02) and batch `max(store.Len(), 1)`. A day without a session MUST run the
sweep only.

#### Scenario: Grace boundary at fixed virtual time
- **WHEN** a turn last accessed at T is swept at T plus 30 days, and again at T plus 30 days and one second
- **THEN** the first pass keeps it in every arm, and the second deletes it under type-aware and keeps it under none

#### Scenario: Sweeps on days without a session
- **WHEN** turn A is written on day 0, no session falls on days 1 to 39, and on day 40 turn B is written with raw cosine 0.95 to A
- **THEN** under none B merges into A, and under type-aware B gets its own memory because the sweep at the end of day 30 deleted A

### Requirement: Questions after the last session
On the last day only, after its sessions are written and before its sweep, the replay MUST ask every
scored question in file order through `Tools.Recall` with the question's text, the conversation's
namespace and k 5, with the clock at the latest session's time. Recall's soft threshold and
reinforcement MUST apply unchanged, and recall MUST NOT run a rerank stage: the blend decides the order.

#### Scenario: Evidence in the latest session
- **WHEN** a question's only evidence turn is in the latest session and its vector equals that turn's
- **THEN** the turn ranks first in every arm

#### Scenario: Soft-threshold boundary at fixed virtual time
- **WHEN** the latest session is at 2023-01-10T00:00:00Z, evidence turn A is from 2023-01-01T00:00:00Z (9 days) and evidence turn B from 2023-01-01T00:29:00Z (8 days 23 hours 31 minutes)
- **THEN** under type-aware B is returned for its question and A is not, though A is still in the store; under none both are returned

#### Scenario: File order
- **WHEN** a conversation's scored questions are q1, q2 and q3 in the file
- **THEN** the replay returns one id list per question, in the order q1, q2, q3

### Requirement: Merged writes
A `Remember` that returns `Deduped` MUST NOT stop the run. The turn MUST get no memory of its own,
and the pair (turn id, `MemoryID`) MUST be recorded as a merge for that arm and conversation. A turn
not merged MUST get its own memory. Any `Remember` error MUST stop the run with an error naming the
conversation, the arm and the turn's `dia_id`.

#### Scenario: Own memory is retrievable
- **WHEN** a turn is written as its own memory at virtual time T and recall at T queries its content
- **THEN** that memory ranks first

#### Scenario: A merged turn's text is not retrievable
- **WHEN** turn B is written with raw cosine a hair above 0.90 to stored turn A
- **THEN** the merge is recorded and no memory holds B's content, because dedup keeps the target's content; A's content is unchanged

#### Scenario: Just below the dedup threshold
- **WHEN** turn B is written with raw cosine a hair below 0.90 to stored turn A
- **THEN** B gets its own memory, retrievable by its content

#### Scenario: A pruned target cannot absorb a write
- **WHEN** under type-aware turn A was deleted by a sweep and turn B, with raw cosine 0.95 to A, is written later
- **THEN** B gets its own memory, retrievable by its content

### Requirement: Scoring
Each question MUST be scored with `eval.PrecisionAt`, `eval.RecallAt`, `eval.NDCGAt` and
`eval.ReciprocalRank` at k 5 against a relevant set with one entry per distinct evidence turn: the
turn's own store id, or a placeholder no recall can return when the turn was merged. A pruned memory
MUST keep its id in the set. Merged and pruned evidence MUST count as misses and stay in the
denominator.

#### Scenario: Known values through the exported wrappers
- **WHEN** R = [a, x, b, y, z], G = {a, b, c}, k = 5
- **THEN** precision 0.4, recall 0.6667 (4 d.p.), reciprocal rank 1, nDCG (1 + 1/log2(4)) / (1 + 1/log2(3) + 1/log2(4))

#### Scenario: Merged evidence is a miss
- **WHEN** a question's only evidence turn B was merged into A, and A ranks first
- **THEN** its recall@5 is 0 with one relevant entry

#### Scenario: Pruned evidence at fixed virtual time
- **WHEN** a question's only evidence turn was written 40 days before the latest session
- **THEN** under type-aware it was pruned and recall@5 is 0 with one relevant entry; under none it is returned

### Requirement: Aggregates and the age table
Each metric MUST be the mean over a conversation's scored questions, reported as mean and sample
standard deviation over the conversations. The age table MUST pool (question, evidence turn) pairs,
aged in days from its session to the latest, in buckets age ≤ 9, 9 < age ≤ 63 and age > 63, each pair
weighing 1/n, n its question's distinct evidence turns. A bucket's figure MUST be the weight of
its pairs in the top 5 over its total weight, to six decimals, beside its raw pair count.

#### Scenario: Age bucket edges at fixed virtual time
- **WHEN** evidence turns are exactly 9 days, 9 days and one second, exactly 63 days, and 63 days and one second older than the latest session
- **THEN** they fall in `age<=9d`, `9d<age<=63d`, `9d<age<=63d` and `age>63d`

#### Scenario: Weighting by evidence turns
- **WHEN** in one bucket question Q1 has one evidence turn, returned, and question Q2 has four evidence turns, one of them returned
- **THEN** the bucket's figure is (1 + 1/4) / (1 + 1) = 0.625 and its raw pair count is 5

### Requirement: Store columns
Per arm, summed over the conversations, the report MUST print turns written (own memory created),
merged, pruned (written minus present after the last sweep) and present. Written plus merged MUST
equal the number of turns. It MUST also print, per arm, the distinct evidence turns that were merged.

#### Scenario: None keeps what it wrote
- **WHEN** the replay finishes under none
- **THEN** present equals written, pruned is 0, and written plus merged equals the number of turns

#### Scenario: Type-aware after a long gap
- **WHEN** a conversation's only other session is 40 days before the latest one
- **THEN** under type-aware that session's own memories are counted as pruned

### Requirement: Report
`WriteTable` MUST print, in order: the title `external check: LoCoMo (not gated, not part of the CI
baseline)`; the caption; the data sha256; the cache's model, dimension and sha256; the settings line
(k, rerank, typing, ask time, then `GOARCH`, `GOAMD64` and the Go version); the `Stats` counts; the arm table; the merged-evidence line; the age table;
the per-conversation table. Every table MUST label the third arm `type-aware (episodic only)`.

#### Scenario: Header lines
- **WHEN** the report is printed for the fixture
- **THEN** line 1 is the title, line 5 is the settings line ending in `GOARCH` and its value, `GOAMD64` and its level, and the Go version, and it prints no latency, and line 6 ends `date keys with no session skipped <n>`

#### Scenario: Arm table columns
- **WHEN** the report is printed
- **THEN** the arm table has precision@5, recall@5, ndcg@5 and mrr as mean±std, then written, merged, pruned and present, for none, uniform and `type-aware (episodic only)` in that order

#### Scenario: The third arm's label
- **WHEN** the report is printed
- **THEN** the arm table, the age table and the per-conversation table each label the third arm's rows `type-aware (episodic only)`, and no row is labelled `type-aware` alone

#### Scenario: Number formats
- **WHEN** the report is printed for the fixture
- **THEN** each mean±std cell has three decimals on both sides, each age cell is a figure with six decimals followed by its raw pair count, as in `1.000000 (4 pairs)`, and an empty age bucket prints `n/a (0 pairs)`

### Requirement: Caption
Line 2 of the report MUST be this caption, verbatim, and it MUST NOT be repeated at the end: "With
every turn typed episodic, the type-aware arm differs from the uniform arm only by its rate constant
(2 days against 14). This table shows what forgetting changes on text this project did not
generate. It does not test whether type-aware decay beats uniform decay."

#### Scenario: Caption verbatim
- **WHEN** the report is printed
- **THEN** its second line is the caption, character for character, and the caption appears on no other line

### Requirement: Deterministic output
Two runs over the same data file and cache MUST print byte-identical output. The replay MUST start
no goroutine, MUST read no wall-clock time, MUST print no latency, and MUST iterate maps in sorted
order wherever the order reaches the output.

#### Scenario: Two runs
- **WHEN** the fixture is run twice with the same cache
- **THEN** the two outputs are byte-identical

#### Scenario: Wall clock does not matter
- **WHEN** a run happens on a different day of wall-clock time
- **THEN** every virtual instant is derived from the session dates, and the output does not change

### Requirement: Command surface
`cmd/eval-locomo` MUST accept exactly `-fetch`, `-embed` and `-dir`; k MUST be the constant 5. With
neither `-fetch` nor `-embed` it MUST run the check and print the report on stdout. It MUST exit 2 on
a flag error or on `-fetch` with `-embed`, and 1 on any other error. Only its `main.go` MUST import
`inference`, built with `TEI_URL`, default `http://localhost:8080`.

#### Scenario: Conflicting flags
- **WHEN** the command runs with `-fetch -embed`
- **THEN** the exit code is 2 and nothing is fetched or embedded

#### Scenario: No k flag
- **WHEN** the command runs with `-k 10`
- **THEN** the exit code is 2

### Requirement: Not gated, and the synthetic eval unchanged
No CI workflow MUST run the external check and no baseline file MUST be added for it. The change
MUST NOT modify any existing file under `eval/` or `cmd/eval/`, nor `eval/baseline.json`, `mcp`,
`mock`, `sweep`, `neo4j`, `inference`, the schema, the CI workflows or `go.mod`. `go run ./cmd/eval
--ci` MUST print the same output on main and on the branch, latency columns removed.

#### Scenario: Only added files in the eval tree
- **WHEN** verify runs `git diff --diff-filter=MDR --name-only origin/main...HEAD -- eval cmd/eval` on the committed branch
- **THEN** it prints nothing, and `git diff --quiet origin/main...HEAD -- eval/baseline.json` exits 0

#### Scenario: Gate output identical
- **WHEN** `go run ./cmd/eval --ci` runs on main and on the branch on the same machine, each piped through `sed -E 's/[0-9.]+±[0-9.]+ ms//g; s/p50 +p95/p50 p95/; s/[[:space:]]+$//'`
- **THEN** `diff` of the two outputs is empty and both exit 0

#### Scenario: The slow package does not grow
- **WHEN** `go test -race -count=1 ./eval/locomo/ ./cmd/eval-locomo/` runs
- **THEN** each package finishes in under 5 seconds, and no new test is in package `eval`
