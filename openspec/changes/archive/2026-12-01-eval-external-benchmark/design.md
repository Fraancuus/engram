## Context

The eval runs three forgetting policies over the eval's pipeline, the shipped `mcp.Tools` on the
in-memory `mock.MemStore` with the reranker off: `none` (`engram.NullDecay`), `uniform`
(`engram.UniformDecay`) and `type-aware` (`engram.TypeAwareDecay`). Its dataset is generated. PRD section 10 item 4 plans a public
benchmark as v1.1 external validation. This change adds one: LoCoMo, run by a second binary.

The synthetic dataset carries decay ground truth: its generator labels what should be forgotten.
LoCoMo has no decay ground truth. Nothing in the benchmark labels what should be forgotten, so
the run can show what forgetting costs and cannot show what it buys, apart from the size of the
store and the two open clauses of P2, (c) and (d).

Facts the design rests on. Each was read in the code or measured during planning (sources in
`brainstorm.md` and the research notes it summarises).

**The harness and the pipeline**

- The synthetic eval never embeds text. `buildArm` (`eval/arm.go:142-162`) registers generated
  128-dim vectors in a `mock.LookupEmbedder` and runs on `mock.MemStore` with an `eval.Clock`.
  A benchmark is text, so it needs real vectors, computed once and cached.
- The synthetic harness aborts an arm on any merged write (`eval/arm.go:245-251`, spec
  `eval-harness`, "Error on dedup").
- `Remember` merges a new memory into the first live candidate of its namespace at index score
  0.95 or more, raw cosine 0.90 (`mcp/remember.go:65`, `:169-183`, `:241-252`). A merge stores
  nothing new: it reinforces the target and keeps the target's content. `dedupTarget` does not
  look at retrievability, so a decayed memory that is still in the store can absorb a write; a
  deleted one cannot.
- `Remember` auto-links a new memory to candidates at index score 0.925 or more, raw cosine 0.85
  (`mcp/remember.go:71-72`, `:215-230`). An omitted importance is 0.5 (`mcp/remember.go:60`).
- Recall drops every candidate whose retrievability is below 0.05 before it cuts the pool
  (`mcp/recall.go:40`, `:259`), and reinforces what it returns: access count plus one and last
  access set to now (`mcp/recall.go:165`, `:274-284`, `mock/memstore.go:96-106`). A returned
  memory also refreshes the last access of up to 20 neighbours linked at weight 0.925 or more,
  without raising their access count (`mock/memstore.go:247-262`).
- Stability is `s0 × (1 + accessCount) × (1 + importance)` and R is `exp(-dt/S)`, with `s0` 2
  days for episodic under type-aware and 14 days under uniform (`decay.go:12-24`, `:66-72`,
  `:93-95`).
- The sweep deletes a candidate whose R is below the hard floor; a candidate is an unpinned row
  last accessed strictly before `now - grace` (`sweep/sweep.go:69-90`,
  `mock/memstore.go:321-336`). The eval uses grace 30 days and floor 0.02
  (`eval/arm.go:17-22`). `engramd` uses the same two values (`cmd/engramd/main.go:38-39`).
- `inference.Client.Embed` sends one text per call and rejects a vector that is not 384-dim
  (`inference/client.go:17`, `:57-91`). `engramd` reads `TEI_URL`, default
  `http://localhost:8080` (`cmd/engramd/main.go:71`).
- `./eval` takes 5 to 6.5 minutes under `-race` on CI (CLAUDE.md, Verification).

**The benchmark**

- `data/locomo10.json` at commit `3eb6f2c585f5e1699204e3c3bdf7adc5c28cb376` of
  `snap-research/locomo`: 2,805,274 bytes, sha256
  `79fa87e90f04081343b8c8debecb80a9a6842b76a7aa537dc9fdf651ea698ff4`. A git checkout with
  `core.autocrlf=true` converts its line endings and changes the hash (2,872,024 bytes), so the
  file is fetched as raw bytes over HTTPS.
- License: CC BY-NC 4.0, the unmodified legal code, one `LICENSE.txt` for the whole repository.
  Sharing is allowed for non-commercial use only, with attribution. Whether vectors or a table
  of numbers are adapted material is not settled by the text. This repository's license is TBD.
- 10 conversations, 272 sessions (19 to 32 per conversation), 5,882 turns, 1,986 questions.
  1,226 turns carry a `blip_caption` key. Turns have no dates; every session has a
  `session_<n>_date_time` such as `1:56 pm on 8 May, 2023`, and all 272 parse. 16 more date
  keys, in `conv-26` (`session_20_date_time` to `session_35_date_time`), have no session (D4). Questions have
  no date. A conversation's sessions span 167 to 294 days.
- Questions: 282 in category 1, 321 in category 2, 96 in category 3, 841 in category 4, 446 in
  category 5. Category 5 questions are altered so that their evidence turn does not answer
  them, and the paper expects the answer "unanswerable". 4 questions, all category 3, have no
  evidence. The paper names five categories but maps none of them to the numbers; from the
  benchmark's code and the paper's counts, 1 to 4 appear to be multi-hop, temporal,
  open-domain and single-hop, and this change uses the numbers only to skip category 5.
- Evidence is a list of dialog ids `D<session>:<turn>`. Some entries pack several ids into one
  string, split by `;` or by spaces (`D8:6; D9:17`, `D9:1 D4:4 D4:6`). Over categories 1 to 4,
  two ids are malformed but repairable (`D:11:26`, `D30:05`) and three match no turn (`D10:19`,
  a bare `D`, `D4:36`).
- The string the benchmark's own code embeds for a dialog turn is
  `speaker + ' said, "' + text + '"'`, plus `' and shared ' + blip_caption` when the turn has
  that key (`task_eval/gpt_utils.py` lines 92 to 95 at the pinned commit).
- With questions asked after the last session (the benchmark's own protocol), 76.8% of the
  evidence is more than 30 days old and 51.7% more than 90 days old. These two shares were
  measured in the planning profile over the evidence of all five categories, before the
  normalisation fixed here, in the profile's text-only format.
- At the shipped dedup threshold, a store simulation with the benchmark's own string, the
  run's format, merged 319 of 5,882 turns (5.42%; 2.94% to 10.92% per conversation), 86 of the
  1,428 distinct evidence turns of categories 1 to 4, and every evidence turn of 71 questions.
  With the text-only format it merged 494 turns (8.40%) and 109 of the 1,428. Some merges cross
  speakers; the probe did not isolate whether the `<speaker> said,` prefix drives them.
- Embedding the 5,882 turns through the sidecar's batch route took about 40 s on this machine's
  CPU, and the 1,540 questions of categories 1 to 4 took 3.8 s.

**Ports.** The external run consumes four domain ports from `engram.go`: `engram.Embedder`
(implemented by `inference.Client` for `-embed`, and by `mock.LookupEmbedder` for the replay),
`engram.Reranker` (`mock.CosineReranker`, switched off by `mcp.WithoutRerank`),
`engram.DecayModel` (the three models in `decay.go`) and `engram.Clock` (`eval.Clock`). It
consumes two consumer-side interfaces, `mcp.ServerStore` and `sweep.Pruner`, both implemented by
`mock.MemStore`. It adds no interface and no method to a port.

**Why a new package.** `eval/locomo` holds a loader, a cache, a replay and a report that are
shaped by one benchmark file. Putting them in package `eval` would bend `Dataset`,
`Params.Validate`, the stale-baseline guard and `WriteTable`, all of them shaped by the
synthetic generator and read by the gate, and would add tests to a package that already takes
5 to 6.5 minutes under `-race`. A package of its own leaves every gated file as it is, gets its
own test binary, and is deleted whole if the check is dropped. The architect ruled for this
structure on 2026-11-22.

## Goals / Non-Goals

**Goals:**

- Measure what each forgetting policy changes on text and timelines this project did not
  generate, written by LLM agents and edited by annotators according to the benchmark's
  authors: retrieval of human-labelled evidence, the store each policy leaves, and how both
  depend on the age of the evidence.
- Show what `remember`'s dedup does to this benchmark's dialogue.
- Fix every choice that could change a number, and the predictions, before the first run.
- Leave the synthetic eval, its gate and its output unchanged, and show it.
- Keep the benchmark's data and vectors out of the repository.
- Keep time virtual: no wall-clock read in the replay.

**Non-Goals:**

- Testing whether type-aware decay beats uniform decay (PRD section 7, question 2). The
  benchmark labels no memory types.
- Measuring reinforcement, supersession or entity bridges. The benchmark has no access events,
  no replacements and no entity labels.
- Scoring answers. No LLM runs anywhere in this change.
- Everything listed in D14.

## Decisions

### D1. Where the code lives

| File | What it holds |
|---|---|
| `eval/export.go` | One-line exported wrappers for four metric functions, the aggregate helper and the two sweep constants (D2). The only addition to package `eval`. |
| `eval/locomo/locomo.go` | Types, `Load` with the sha256 check, parsing, evidence normalisation (D4). |
| `eval/locomo/vectors.go` | Cache header, `Texts`, `Embed`, `WriteCache`, `ReadCache` (D5). |
| `eval/locomo/run.go` | The replay of one conversation under one decay model, and scoring (D6 to D8). |
| `eval/locomo/report.go` | `WriteTable` (D9). |
| `eval/locomo/locomo_test.go`, `run_test.go`, `testdata/tiny.json` | Loader, cache, replay and report tests on a hand-written fixture (D11). |
| `cmd/eval-locomo/main.go`, `main_test.go` | The binary: flags, `-fetch`, `-embed`, the run (D10). |
| `.gitignore` (edited) | Three entries, `locomo10.json`, `vectors.json` and `eval-locomo-*.tmp`, so that a `-dir` inside the checkout cannot be staged (D3). |

`eval/locomo` imports `engram`, `eval`, `mcp`, `mock` and `sweep`, all through their public
APIs. Only `cmd/eval-locomo/main.go` imports `inference`. Besides the docs of D12, the
`.gitignore` entries are the only edit to an existing file.

Alternatives considered (`brainstorm.md`): LongMemEval (its dates are assigned at random and
87% of its evidence is under 30 days old when asked, so the arms would hold nearly the same
evidence by construction; about 4 hours of CPU embedding); a `-dataset` flag on `cmd/eval`
(rejected by the architect: it edits the gated `main.go`, needs conflict rules against eight
flags, and slows `./eval`); both benchmarks (the scope ruling asks for one).

### D2. `eval/export.go`

The signatures were read in `eval/metrics.go:24`, `:34`, `:43`, `:62`, `:77` and
`eval/arm.go:18-19`:

```go
func precisionAt(ret []string, rel map[string]bool, k int) float64
func recallAt(ret []string, rel map[string]bool, k int) float64
func ndcgAt(ret []string, rel map[string]bool, k int) float64
func reciprocalRank(ret []string, rel map[string]bool, k int) float64
func aggregate(xs []float64) Stats // Stats{Mean, Std}, sample (n-1) standard deviation
sweepGrace     = 30 * 24 * time.Hour // typed time.Duration
sweepHardFloor = 0.02                // untyped float constant
```

The new file, whole:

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

`ReciprocalRank` is on three lines because that is how `gofmt` prints it. On one line it would
be 108 characters, and `gofmt` keeps a function body on the header's line only while the header
and the body's statements add up to at most 100 characters (`go/printer`, `funcBody`,
`maxSize = 100`). The other wrappers stay within it.

Functions, not `var PrecisionAt = precisionAt`: a function variable is mutable package state.
`NDCGAt` follows Go's initialism rule; the existing field is `ArmResult.NDCG`. Renaming the
functions in place was rejected: it edits `metrics.go`, `arm.go` and `metrics_test.go`.

### D3. The pin and `-fetch`

In `cmd/eval-locomo/main.go`:

```go
const (
	dataURL    = "https://raw.githubusercontent.com/snap-research/locomo/3eb6f2c585f5e1699204e3c3bdf7adc5c28cb376/data/locomo10.json"
	dataSHA256 = "79fa87e90f04081343b8c8debecb80a9a6842b76a7aa537dc9fdf651ea698ff4"
	dataSize   = 2_805_274
)
```

- When `<dir>/locomo10.json` is already there and `Verify` accepts it, `-fetch` prints its path on
  stderr, makes no request and exits 0. `-fetch` checks the file with `Verify` only, its size and
  its sha256, without parsing it. The loader self-check of D4 runs in `-embed` and in the run, which use the data,
  so a loader defect cannot make `-fetch` download a correct file again.
- Otherwise `-fetch` requests `dataURL` with a context and an `http.Client` with a two-minute
  timeout. A failed request is an error naming `dataURL` and the cause; any status but 200 is
  an error naming `dataURL` and the HTTP status. It copies at most `dataSize + 1` bytes into
  `os.CreateTemp(dir, "eval-locomo-*.tmp")`. It keeps the file, renamed to
  `<dir>/locomo10.json`, only when it is exactly `dataSize` bytes and its sha256 is
  `dataSHA256`. Otherwise it removes the temporary file and exits 1 with a message naming the
  expected and the received hash.
- `Load(path, wantSHA, size)` checks the sha256 again on every run, before parsing, so a file
  that was downloaded by hand or edited is refused too. It reads at most `size + 1` bytes, and
  it hashes and parses the same byte slice, so the bytes checked are the bytes parsed. A file
  over `size` bytes or with another hash is refused with an error naming the path it read, the
  expected hash and the command `go run ./cmd/eval-locomo -fetch`.
- `Load` and `ReadCache` open a path built from `-dir`, which gosec flags as G304. Each open
  carries `// #nosec G304 -- operator-supplied path`, as `eval/baseline.go:66` does.
- `<dir>` is `filepath.Join(os.UserCacheDir(), "engram", "locomo")`; `-dir` overrides it. It is
  outside the checkout, so non-commercial data cannot be staged by accident and graphify never
  ingests it. When `os.UserCacheDir` fails, the error names `-dir`. Directories are created
  with mode 0750; files are written through `os.CreateTemp(dir, "eval-locomo-*.tmp")` (mode
  0600) and `os.Rename`. `-dir` can still point inside the checkout, so `.gitignore` gains
  `locomo10.json`, `vectors.json` and `eval-locomo-*.tmp`, the one temporary-file pattern
  that `-fetch` and `-embed` both use.

Why a Go flag and not a shell script: the loader checks the pin on every run anyway, so a
script would carry a second copy of it, and the data directory differs per operating system,
which the Go code takes from `os.UserCacheDir`. This is Open Question 2.

### D4. The loader

```go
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
	DanglingDates                  int // date keys with no session, skipped and counted (D4)
}

// Load reads the LoCoMo file at path, at most size+1 bytes. It refuses the file unless it is
// at most size bytes and its sha256 is wantSHA, then parses the same bytes and returns its
// conversations and the counts of what it read.
func Load(path, wantSHA string, size int64) ([]Conversation, Stats, error)
```

Parsing:

- The file is a JSON array of objects with keys `qa`, `conversation`, `event_summary`,
  `observation`, `session_summary` and `sample_id`. Only `conversation`, `qa` and `sample_id`
  are read; `encoding/json` ignores the rest.
- `conversation` is decoded as `map[string]json.RawMessage`. Keys matching
  `^session_(\d+)$` hold a list of turns `{speaker, dia_id, text}`, which may also carry
  `blip_caption`, `img_url`, `query` and `re-download`. Keys matching
  `^session_(\d+)_date_time$` hold the session's date. `speaker_a` and `speaker_b` are not
  needed. A `session_<n>_date_time` key with no `session_<n>` describes no turns: it is skipped
  and counted in `Stats.DanglingDates`, and its value is never read. A session without a date,
  a date of a real session that does not parse, or
  a `dia_id` seen twice in one conversation is an error naming the conversation and the key. A
  conversation with no session at all is an error naming the conversation: a replay could not
  start its first day.
- Dates are parsed with `time.Parse("3:04 pm on 2 January, 2006", s)`, which reads a string
  without a zone as UTC.
- Content is `speaker + " said, \"" + text + "\""`, plus `" and shared " + caption` when the
  turn has a `blip_caption` key (decoded as a `*string` that is not nil). It is the benchmark's
  own string, so it is not this project's invention, and it carries no date.
- `qa` items are `{question, answer, evidence, category}`, and category 5 items carry
  `adversarial_answer` instead of `answer`. `answer` can be a number; it is not declared in the
  Go struct and is never read.

Questions:

1. A question of category 5 is skipped and counted, before its evidence is read. So `Repaired`
   and `Dropped` count over categories 1 to 4 only. A category outside 1 to 5 is an error naming
   the conversation and the qa item's index, so that it cannot be scored silently.
2. Each `evidence` entry is split with
   `strings.FieldsFunc(e, func(r rune) bool { return r == ';' || unicode.IsSpace(r) })`. Empty
   pieces do not occur and are not counted.
3. A colon directly after the leading `D` is removed: `D:11:26` becomes `D11:26`.
4. Leading zeros of the turn number are removed: `D30:05` becomes `D30:5`.
5. An id that now matches a turn of the same conversation is kept, once per question. If rule 3
   or 4 changed it, it counts as repaired.
6. An id that matches no turn, a bare `D` included, is dropped and counted.
7. A question left with no evidence id is skipped and counted.

Expected on the pinned file: 10 conversations, 272 sessions, 5,882 turns, 1,226 with a caption,
1,986 questions, 446 in category 5, 1,540 in categories 1 to 4, 4 without evidence, 1,536
scored, 2 ids repaired, 3 dropped, 16 date keys with no session skipped. These are the expected `Stats` in `cmd/eval-locomo`. `-embed`
and the run compare them with what `Load` returned and stop with exit 1 on any difference;
`-fetch` checks the file with `locomo.Verify` only, its size and its sha256, without parsing it (D3). The message says that
this is a loader defect, that nothing was scored and that nothing should be published, and
prints both sets of counts. This is a self-check of the loader, not of the result. Per category, the scored questions are 282, 321, 92 and 841; the
report prints no breakdown by category.

Added 2026-12-01, after the embed step of 2026-11-22 stopped at `Load` on `conv-26` (keys
`session_20_date_time` to `session_35_date_time` have no session; see
`results/locomo-embed-stop-stderr.txt`). No arm had run and no score existed. Only key names were
counted to find this: 272 sessions, 288 date keys. The options (skip and count, skip silently,
stop the change) were put to Franco with skip-and-count recommended; he answered 'continue'. The
rule changes no turn, no date of a real session and no question.

### D5. The vector cache

```go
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
func Texts(convs []Conversation) []string

// Embed embeds texts in order, one per call to e, and returns them as a cache under h, keyed by
// the sha256 of each text. It writes a progress line to progress every 500 texts and after the
// last. A vector whose length is not h.Dim is an error. An error names the text's index, never
// the text.
func Embed(ctx context.Context, e engram.Embedder, h Header, texts []string, progress io.Writer) (*Cache, error)

// WriteCache writes c to path through a temporary file in the same directory.
func WriteCache(path string, c *Cache) error

// ReadCache reads the cache at path and refuses it unless its header equals want.
func ReadCache(path string, want Header) (*Cache, error)
```

- `-embed` loads and self-checks the data, then calls `Texts`, `Embed` through
  `inference.New(TEI_URL)` and `WriteCache` to `<dir>/vectors.json`. Calls are sequential, one
  text each; no batching is added. There are at most 7,418 distinct texts (5,882 turns and
  1,536 questions). The batch route took about 40 s; the one-text-per-call client will be
  slower. `-embed` always rebuilds the cache, and it is the only thing that does.
- Before its first call, `-embed` prints on stderr the number of texts and the `TEI_URL` value
  it sends them to, then `Embed`'s progress lines. When a call fails, as it does when the
  sidecar is down, the error names the `TEI_URL` value and `docker compose up -d --wait tei`.
  The cache is written only after the last text, so an interrupted `-embed` leaves no cache:
  it cannot resume and starts again from the first text.
- `encoding/json` writes map keys sorted, so the same vectors give the same file.
  `encoding/json` writes a `float32` in the shortest form that reads back as the same
  `float32`, so a cache read back holds the vectors it was written with.
- A run calls `ReadCache` with `Header{DataSHA256: dataSHA256, Model: Model, Dim: Dim}`. A
  missing file is an error that names `go run ./cmd/eval-locomo -embed`. A header field that
  differs is an error that names the field, both values and `-embed`. A vector whose length is
  not the header's `Dim` is an error.
- Before any replay starts, `Run` looks up, by its sha256, every memory content and every
  scored question of every conversation, and builds each conversation's map from text to
  vector. A missing vector is an error that names the conversation and the `dia_id`, or the
  conversation and the question's index among its scored questions, and names `-embed`. It
  never quotes the text, and `Run` returns no results with it. Extra vectors in the cache are
  ignored. A run never calls an embedder. That the lookup comes before any replay is a statement
  about the code's order (`Run` builds every conversation's map before its first `replay`),
  checked by review; a test sees only the error and the missing results.
- No error or log line of this change prints turn, question, answer or caption text. Because
  every text is registered in the lookup embedder before the replay, the pipeline's own
  embed-error logs (`mcp/remember.go:159`, `mcp/recall.go:114`), whose error quotes the text
  (`mock/embedder.go:50`), cannot fire.
- Keying by the hash of the exact text means a change to the content format shows up as
  missing vectors and a hard error. No format-version constant is needed.

### D6. The replay

One replay is one conversation under one decay model, on its own pipeline. The wiring mirrors
`buildArm` (`eval/arm.go:142-162`) and is duplicated on purpose: about 60 lines of public
constructor calls, with no seam into the gated code.

```go
// K is the result count per question: the synthetic run's default, fixed so it is not a knob.
const K = 5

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

// replay runs one conversation under one decay model. It returns the arm after the last sweep
// and, for each scored question in file order, the ids recall returned in rank order. Run
// scores from it; the tests use it to inspect an arm's store and the returned ids.
func replay(ctx context.Context, conv Conversation, decay engram.DecayModel, byText map[string]engram.Vector) (*arm, [][]string, error)

// Run replays every conversation under each arm on the cache's vectors and scores the questions.
func Run(ctx context.Context, convs []Conversation, st Stats, c *Cache) (*Results, error)
```

`sequentialIDs` is a six-line copy of the eval's unexported one: `m000001`, `m000002`, and so
on, fresh per arm and per conversation.

- **Arms.** `none` (`engram.NullDecay{}`), `uniform` (`engram.UniformDecay{}`), `type-aware`
  (`engram.TypeAwareDecay{}`), in that order, named by `engram.DecayNone`, `DecayUniform` and
  `DecayTypeAware`. The arms differ only in the decay model.
- **Namespace** is the conversation's `sample_id`. Each replay has its own store, so the
  namespace only has to be valid.
- **Writes.** Every turn is written through `Tools.Remember` with
  `mcp.RememberInput{Content: t.Content, Type: "episodic", Namespace: conv.ID}`. Importance,
  source, entities, links and supersedes are not passed, so the shipped defaults apply:
  importance 0.5, dedup at index score 0.95, auto-link at 0.925.
- **Days** are UTC calendar days counted from the day of the earliest session: day `d` starts
  at `first + d×24h`, where `first` is that session's UTC midnight. The last day is the day of
  the latest session.
- **Each day, from day 0 to the last day, in order:**
  1. For each session of that day, in order of its time then its number: set the clock to the
     session's time and write its turns in file order.
  2. On the last day only, after its sessions: ask every scored question of the conversation in
     file order through `Tools.Recall` with
     `mcp.RecallInput{Query: q.Text, Namespaces: []string{conv.ID}, K: &k}`, `k` = 5. The clock
     still reads the latest session's time.
  3. Run one sweep pass with `sweepAt(ctx, first + (d+1)×24h)`, the end of the day.

  A day without a session runs step 3 only. The clock never goes backwards: the end of day `d`
  is the start of day `d+1`.
- **Recall as the eval runs it: the in-memory store and no rerank.** The blend
  `1.0×sim + 0.3×importance + 0.01×R` (sim on the index scale) decides the order, with the soft
  threshold 0.05, and recall reinforces what it returns and its strong-edge neighbours. Because
  a question's recall reinforces memories that later questions may find, the question order is
  fixed to file order. `packBudget` (2,048 approximate tokens, `len/4 + 1` per result) would cut
  a five-result answer only if the results averaged more than about 1,630 characters; the
  longest turn text is 454 characters.
- **Determinism.** No goroutine, no wall-clock read, no latency column. Every map is iterated
  in sorted key order wherever order can reach the output. Two runs over the same cache print
  the same bytes.

### D7. What a write does in this run

The external run adds no write path. It calls the shipped `Remember` with type episodic and no
optional fields, so these are the branches it can reach (`mcp/remember.go:97-233`):

| Branch | The incoming turn | Existing memories |
|---|---|---|
| Validation fails (blank content, over 100,000 bytes, bad namespace) | Not stored. The run stops with an error naming the conversation, the arm and the turn's `dia_id`. Cannot happen on this data: content always starts with `<speaker> said, "`, and the namespace is the `sample_id`. | Left alone. |
| Embed fails (text not in the lookup embedder) | Not stored. The run stops. Cannot happen after `Run`'s coverage check, so the embed-error log, whose error quotes the text, cannot fire. | Left alone. |
| Merge: a live memory of the namespace at index score 0.95 or more is among the 5 nearest | Not stored. Its text is not retrievable afterwards: dedup keeps the target's content and only reinforces it. The pair (turn id, target id) is recorded in `merged`. | The target's access count goes up by one and its last access becomes the session time. Its content does not change. A target that is decayed but still in the store absorbs the write; a pruned one is gone and cannot. |
| New memory | Stored under the next sequential id with the session time as creation and last access, and recorded in `own`. Retrievable afterwards: recall of its own content at that time returns it first. | Each of the 5 nearest at index score 0.925 or more gets a link edge to it. Nothing else changes. |

No row in this run is soft-forgotten, superseded or pinned: nothing calls `forget` or passes
`supersedes`. A memory in another namespace is in another store. Every turn ends in exactly one
of `own` and `merged`, so `written + merged` equals the number of turns, per arm and per
conversation.

### D8. Scoring

- **Metrics.** For each question, the returned ids `ret` (in rank order) are scored with
  `eval.PrecisionAt`, `eval.RecallAt`, `eval.NDCGAt` and `eval.ReciprocalRank` at k 5.
- **The relevant set** has one entry per distinct evidence turn: the store id in `own`, or,
  when the turn is in `merged`, the placeholder `merged:<dia_id>`, which can never be returned
  because store ids are `m000001` and so on. A memory that was pruned keeps its id in the set
  and is simply never returned. Merged and pruned evidence counts as a miss and stays in the
  denominator: a merged turn's text is not in the store, so no recall can return it. That is the
  cost of forgetting and of dedup. No second score lets the label follow the merge: the
  merged-evidence line below bounds what dedup costs. Open Question 4 asks Franco to confirm
  this scoring of merged evidence before the run.
- **Per conversation**, each metric is the mean over its scored questions. The table gives the
  mean and the sample standard deviation over the ten conversations, with `eval.Aggregate`.
  There are no seeds: the data is fixed, and the ± is the spread between conversations, not
  seed noise.
- **By age of the evidence**, pooled over all conversations. A pair is one (question, evidence
  turn). The age is `(latest session time - the turn's session time) / 24h`, a real number of
  days. Buckets: age ≤ 9; 9 < age ≤ 63; age > 63 (the edges are argued in "Fixed before the
  first run"). Each pair weighs 1/n, where n is the number of distinct evidence turns of its
  question, so that a question with many evidence turns does not dominate and the cap of 5
  results does not bias the old buckets. A bucket's figure is the sum of the weights of its
  pairs whose id is in the top 5 of their question, over the sum of the weights of its pairs.
  The table prints the figure with six decimals and, beside it, the raw number of pairs in the
  bucket. A bucket with no pair prints `n/a (0 pairs)`, where the division would give `NaN`.
- **No breakdown by category.** No prediction uses one, and a breakdown nobody predicted
  invites stories after the fact.
- **Store columns** per arm, summed over conversations: written (own memory created), merged,
  pruned (written minus present after the last sweep), present (`store.Len()` after the last
  sweep).
- **Merged evidence**: per arm, the distinct (conversation, evidence turn) pairs that are in
  `merged`, over all distinct evidence turns. This is the dedup finding the README reports.
- **Per conversation, for the predictions**: turns, the turns whose session is at most 30 days
  and at most 21 × ln 50 days before the conversation's last sweep (the two reference counts of
  P1; 21 × ln 50 is 82.152 days, computed exactly in the code and written 82.15 here),
  and per arm present, merged and recall@5. The two reference counts describe deletion (P1),
  not visibility, so they keep their 30 and 82.15 days.

```go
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
	Written, Merged, Present      int
	EvidenceTurns, EvidenceMerged int        // distinct evidence turns, and those merged
	AgeHit, AgeWeight             [3]float64 // by age bucket: summed 1/n weights of the pairs in the top 5, and of all pairs
	AgePairs                      [3]int     // by age bucket: the raw number of pairs
}
```

The pooled figure of a bucket is the sum of `AgeHit` over the conversations divided by the sum
of `AgeWeight`, computed in `float64` and printed with six decimals; P2 is judged on that
printed figure ("How the outcome is stated"). `AgePairs` is summed for the count printed
beside it.

### D9. The report

`func WriteTable(w io.Writer, r *Results) error`, text only. It returns the first error the
writer gave, so a cut-off report is never taken for a whole one (a task review asked for this;
`eval.WriteTable` returns none).
No JSON output. Numbers are `%.3f`, mean and deviation `%.3f±%.3f`, counts `%d`, except the
age table: each of its figures is `%.6f`, followed by its raw pair count, as in
`1.000000 (4 pairs)`, and an empty bucket prints `n/a (0 pairs)`. Six decimals let P2 be judged
on the printed figure. Tables use `text/tabwriter` with the settings `eval.WriteTable` uses. In
order:

```
external check: LoCoMo (not gated, not part of the CI baseline)
With every turn typed episodic, the type-aware arm differs from the uniform arm only by its rate constant (2 days against 14). This table shows what forgetting changes on text this project did not generate. It does not test whether type-aware decay beats uniform decay.
data: locomo10.json sha256 <64 hex>
vectors: model BAAI/bge-small-en-v1.5, dim 384, cache sha256 <64 hex>
k 5, rerank none; every turn typed episodic; questions asked after the last session; GOARCH <runtime.GOARCH>, GOAMD64 <level>, <runtime.Version()>
conversations 10, sessions 272, turns 5882 (1226 with a caption); date keys with no session skipped 16
questions 1986: category 5 skipped 446, categories 1 to 4 1540, no evidence 4, scored 1536; evidence ids repaired 2, dropped 3

arm  precision@5  recall@5  ndcg@5  mrr  written  merged  pruned  present
none  ...
uniform  ...
type-aware (episodic only)  ...

evidence turns with no memory of their own (merged at write): none <n>, uniform <n>, type-aware (episodic only) <n>, of <N>

recall@5 of evidence by age when asked (pooled; each pair weighs 1/n, n the evidence turns of its question)
arm  age<=9d  9d<age<=63d  age>63d
none  0.xxxxxx (<pairs> pairs)  ...
uniform  ...
type-aware (episodic only)  ...

per conversation
conversation  arm  turns  turns<=30d  turns<=82d  present  merged  recall@5
conv-26  none  ...
conv-26  uniform  ...
conv-26  type-aware (episodic only)  ...
```

The title comes first and the caption second, so a pasted header keeps the disclaimer, and in
every table the third arm's row reads `type-aware (episodic only)`, so a pasted table keeps
it too. The caption is printed verbatim as one line and is not repeated at the end. The
per-conversation table has one row per conversation and arm, with the conversation's own
counts repeated on each of its rows, so that every table names its arms in rows. The count
lines print the run's own `Stats`, not constants. The settings line ends with the Go
architecture, `runtime.GOARCH`, because a cosine near a threshold can differ between
architectures (Risks).

### D10. The binary

```go
// pin names the data file a run accepts and what the loader must find in it.
type pin struct {
	url, sha256 string
	size        int64
	want        locomo.Stats
}

// pinned is the real file: the constants of D3 and the expected counts of D4.
var pinned = pin{url: dataURL, sha256: dataSHA256, size: dataSize, want: locomo.Stats{
	Conversations: 10, Sessions: 272, Turns: 5882, Captioned: 1226, Questions: 1986,
	Category5: 446, Category1To4: 1540, NoEvidence: 4, Scored: 1536, Repaired: 2, Dropped: 3,
	DanglingDates: 16,
}}

func main() {
	teiURL := cmp.Or(os.Getenv("TEI_URL"), "http://localhost:8080")
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr, pinned, teiURL, func(url string) engram.Embedder {
		return inference.New(url)
	}))
}

// run is the whole command, with its inputs as parameters so main_test.go can drive it over
// the fixture and an httptest server. teiURL is only printed and passed to newEmbedder.
func run(args []string, stdout, stderr io.Writer, p pin, teiURL string, newEmbedder func(url string) engram.Embedder) int
```

- Flags: `-fetch` (download and verify the data file, then exit), `-embed` (build the vector
  cache through the sidecar, then exit), `-dir` (the data directory). No `-k` flag: k is the
  constant `locomo.K`, so it is not a knob. With neither `-fetch` nor `-embed`, the command
  runs the check and prints the report to stdout.
- Exit codes as `cmd/eval`: 0 on success, 2 for a flag error or `-fetch` with `-embed`, 1 for
  any other error. Diagnostics go to stderr; stdout carries only the report.
- `pin` groups the fetch URL and the expected sha256 with the size and the expected counts, so
  `main_test.go` can pass the fixture's values. `main` is the only
  place that names the real file, and the only new file that imports `inference`. It hand-wires
  `inference.New` with `TEI_URL` as `cmd/engramd` does.
- A run: `Load(<dir>/locomo10.json, p.sha256, p.size)`, the self-check against `p.want`,
  `ReadCache(<dir>/vectors.json, Header{p.sha256, locomo.Model, locomo.Dim})`, `Run`,
  `WriteTable(stdout, ...)`.
- Messages, each on stderr: `-fetch` names the path it kept, or the file already present; a
  failed download names `dataURL` and the HTTP status (D3); `Load`'s error names the path, the
  expected hash and `-fetch` (D3); `-embed` names the count and `TEI_URL` first, then progress,
  and on failure `TEI_URL` and `docker compose up -d --wait tei` (D5); a self-check mismatch
  says it is a loader defect, that nothing was scored and nothing should be published, and
  prints both sets of counts (D4). No message prints benchmark text (D5).

### D11. Tests on the fixture

`eval/locomo/testdata/tiny.json` is written by hand in the benchmark's JSON shape. It is never
an excerpt of the benchmark. It has two conversations and holds every case the loader must
handle: a turn with `blip_caption`, `img_url`, `query` and `re-download`; two sessions on one
day whose numbers and times are in opposite order; a gap of more than 30 days; a category 5
question; a question with empty evidence; and the evidence entries `D1:1; D2:2`,
`D1:2 D2:1`, `D:2:1`, `D2:01`, `D` and `D9:9`. Its expected `Stats` are counted by hand in the
test. The tests compute the fixture's sha256 from its bytes at run time, so a checkout that
converts line endings does not break them.

Vectors are hand-made and 3-dimensional, set in test code. Replay tests that need exact times
build their `[]Conversation` in test code; the loader tests and the binary's tests read
`tiny.json`; `TestLoadSessionsAndDates` and `TestRunSameInstantByNumber` also load small JSON
bodies of their own, written to a temporary directory. `main_test.go` pads each 3-dimensional vector with zeros to 384 so the binary's
real header applies; padding with zeros changes no cosine.

Feasibility of the hand-made vectors: every pair of distinct turn vectors in a test stays below
raw cosine 0.85, so no auto-link forms by accident, except the pairs a test sets on purpose (a
merge a hair above 0.90, a pair a hair below). A test helper asserts this for each test's
vectors. Points on the unit sphere at least 31.8° apart (cosine 0.85) leave room for the 20 or
so turns a test needs. A test that compares arms keeps each query's similarities to the turns
more than 0.01 apart, so the blend's `0.01 × R` cannot reorder them. The one exception is
`TestRunBlendOrderNoRerank`, which sets two similarities closer than their `0.01 × R` terms on
purpose, so that the blend's order and a cosine rerank's order differ.

The tests prove the replay's own wiring and the new code. They do not re-check shipped
behaviour of `mcp` or of the decay models: no test asserts a link edge, a stability or a
retrievability value. Every test passes its own `t.TempDir()` as `-dir` or as the path it
reads and writes; no test touches the default data directory. `TestFetchDefaultDir` reaches
the default through `t.Setenv` of the variable `os.UserCacheDir` reads on the test's platform:
`LocalAppData` on Windows, `HOME` on macOS, `XDG_CACHE_HOME` elsewhere.

| Test | File | Proves |
|---|---|---|
| `TestLoadRefusesWrongSHA` | `locomo_test.go` | An all-zero hash, one changed byte and one byte over the size are refused before parsing; the error names the path, the expected hash and `-fetch`; no conversation is returned. |
| `TestLoadContent` | `locomo_test.go` | The content string with and without a caption. |
| `TestLoadSessionsAndDates` | `locomo_test.go` | UTC dates; sessions sorted by time; a session without a date, a bad date and a repeated `dia_id` are each an error naming the conversation and the key; a date key with no session is skipped and counted in `Stats.DanglingDates`. |
| `TestNormaliseEvidence` | `locomo_test.go` | Each split, repair and drop, and their counts. |
| `TestLoadSkipsAndCounts` | `locomo_test.go` | Category 5 and no-evidence questions skipped; `Stats` equal the hand count. |
| `TestTexts`, `TestEmbedOnePerCall`, `TestCacheRoundTrip` | `locomo_test.go` | Distinct sorted texts; one call per text, in order, with a progress line after the last; a wrong width refused by index; write then read gives the same cache, keyed by sha256, and the file holds none of the texts. |
| `TestReadCacheRefusesStale` | `locomo_test.go` | Each stale header field is refused by name; a missing file names `-embed`. |
| `TestExportedMetricsKnownValues` | `run_test.go` | The `eval-harness` known values through the exported wrappers. |
| `TestRunRefusesMissingVector` | `run_test.go` | A missing vector, of a question or of a turn: `Run` returns no results and an error naming the conversation and the question's index or the `dia_id`, and `-embed`, with no text. |
| `TestRunWriteBranches` | `run_test.go` | Own memory first for its content at T, with `CreatedAt` and `LastAccessed` T, type episodic and the conversation's namespace; a merge a hair above 0.90 is recorded and no memory holds its content; a hair below stores its own memory. |
| `TestRunMergedEvidence` | `run_test.go` | Merged evidence is a miss and stays in the denominator. |
| `TestSweepGraceBoundary` | `run_test.go` | `sweepAt` with the eval's grace on two turns of one day: idle exactly 30 days, both kept; 30 days and one second, both deleted by one sweep under type-aware, kept under none and uniform. A sweep batch of 1 fails it. |
| `TestRunPrunedEvidence` | `run_test.go` | Evidence written 40 days before the latest session is pruned under type-aware and a miss with one relevant entry; none returns it. |
| `TestRunSweepsOnGapDays` | `run_test.go` | A near-duplicate written after a gap merges under none but not under type-aware, whose target the gap-day sweep deleted. |
| `TestRunSoftThresholdBoundary` | `run_test.go` | At fixed virtual time, type-aware returns evidence aged 8 d 23 h 31 min and not evidence aged 9 d, which is still in the store; none returns both. |
| `TestRunQuestionsAfterLastSession` | `run_test.go` | Evidence in the latest session ranks first in every arm; one id list per question, in file order; a conversation that spans under 8 days returns the same ids in every arm. It first asserts that the ids it compares are non-empty. |
| `TestRunQuestionsBeforeLastSweep` | `run_test.go` | The questions come before the last day's sweep: a recall that refreshes a strongly linked neighbour keeps it through that sweep under type-aware; without the question the sweep deletes it. |
| `TestRunUniformHorizon` | `run_test.go` | Uniform's model, at fixed virtual time: evidence aged 40 days is returned by none and uniform and is a miss under type-aware; evidence aged 70 days is returned by none and a miss under uniform. Uniform swapped for another model fails it. |
| `TestRunSameInstantByNumber` | `run_test.go` | Two sessions at the same instant, loaded from JSON, are written in order of their number. |
| `TestRunTopFiveScored` | `run_test.go` | Six retrievable memories for one question: five are returned, and precision@5 is 1 and recall@5 5/6. |
| `TestRunBlendOrderNoRerank` | `run_test.go` | No rerank: under type-aware, two memories whose similarities differ by less than their `0.01 × R` terms come back in the blend's order, where a cosine rerank would swap them. |
| `TestRunAgeBuckets` | `run_test.go` | Ages of exactly 9 and exactly 63 days fall in the lower bucket; 9 days and one second, and 63 days and one second, in the next. |
| `TestRunAgeWeighting` | `run_test.go` | One question with its one evidence turn returned and one with four evidence turns, one returned, give (1 + 1/4) / (1 + 1) = 0.625 and 5 pairs. |
| `TestRunStoreColumns` | `run_test.go` | `written + merged` equals turns; none keeps all it wrote; type-aware prunes a session 40 days before the latest; `Within30` and `Within82`. |
| `TestWriteTable` | `run_test.go` | On the fixture's known values: title on line 1, the caption verbatim on line 2 and nowhere else, the settings line with `GOARCH`; the sections in order (header lines, arm table, merged-evidence line, age table, per-conversation table); each arm row's written, merged, pruned and present cells, and type-aware's recall@5 `0.667±0.471`, a mean over a conversation of three questions; the merged-evidence line word for word, with its three counts and its total; the rows none, uniform, `type-aware (episodic only)` in that order in the arm and age tables; the age cell `1.000000 (4 pairs)`, six decimals, and `n/a (0 pairs)` for an empty bucket; no row labelled `type-aware` alone, no latency, no fixture text. |
| `TestRunTwiceSameBytes` | `run_test.go` | Two runs print identical bytes. |
| `TestFetchAcceptsPinnedBytes`, `TestFetchRefusesWrongBytes` | `main_test.go` | `-fetch` against an `httptest` server: right bytes kept, and a second `-fetch` makes no request and exits 0; wrong bytes, one byte too many and a 404 refused, the 404 naming the URL and the status; no temporary file left. |
| `TestFetchDefaultDir` | `main_test.go` | With no `-dir`, `-fetch` writes under the temporary cache directory set through the environment, in `engram/locomo`, and prints that path. |
| `TestSelfCheckRefusesMismatch` | `main_test.go` | A `Stats` difference, run with `-embed`, exits 1; the message says loader defect, nothing scored, nothing to publish, and prints both sets of counts; the embedder constructor is never called. |
| `TestRunRefusesBadData` | `main_test.go` | No data file: exit 1, stderr names `-fetch`; an edited one: exit 1, stderr names the path, the expected hash and `-fetch`. |
| `TestRunWithoutCacheNamesEmbed` | `main_test.go` | No cache: exit 1, stderr names `-embed`. |
| `TestEmbedThenRun` | `main_test.go` | `-embed` with a fake embedder prints the count and the `TEI_URL` value first, then progress, and writes the cache; a run then prints the report; stdout, stderr and `vectors.json` hold none of the fixture's texts. |
| `TestEmbedSidecarDown` | `main_test.go` | An embedder that fails: exit 1, stderr names the `TEI_URL` value and `docker compose up -d --wait tei`, and no `vectors.json` is left. |
| `TestFlags` | `main_test.go` | `-fetch -embed` and an unknown flag exit 2; `-k` is not a flag. |

Each new package's tests finish in under 5 seconds under `-race`.

### D12. Docs

- `README.md`, a subsection "External check: LoCoMo (not gated)", beside the synthetic A/B/C
  table: in the section "The eval (the point)", directly after the synthetic tables and the
  paragraphs that discuss them (the last starts `**Thresholds.**`), before `## Demo`. It is its
  own table, with its own title and its own disclaimer, and it never appears in the output of
  `go run ./cmd/eval --ci`. It is written after the one real run, so it quotes the recorded
  table. It holds:
  the three commands (`go run ./cmd/eval-locomo -fetch`; `docker compose up -d --wait tei` then
  `go run ./cmd/eval-locomo -embed`; `go run ./cmd/eval-locomo`), with a note that `-dir` goes
  on all three when it is used; how long `-embed` took, as recorded; that a run needs no
  sidecar; the recorded table copied from `results/locomo-run.txt`, with its caption; the
  outcome of each prediction; one sentence, "P1, P2 (a) and (b), and P3 follow from the decay
  constants and the session dates, and P4's sum re-counts a planning simulation on nearly the
  same vectors, so they check that the replay behaves as the arithmetic says; only P2 (c) and
  (d), about recent evidence, are open."; what it does not test (type-aware against uniform, reinforcement,
  supersession, bridges, answer accuracy); that its figures cannot be compared with the
  paper's recall, which includes category 5, uses another retriever and is scored on the
  assembled context; the dedup finding as the run measured it (evidence turns with no memory
  of their own); and the attribution CC BY-NC 4.0 asks for:
  the authors (Maharana, Lee, Tulyakov, Bansal, Barbieri, Fang), the title "Evaluating Very
  Long-Term Conversational Memory of LLM Agents" (arXiv 2402.17753), the repository
  `https://github.com/snap-research/locomo`, the license name and
  `https://creativecommons.org/licenses/by-nc/4.0/`, and that the data is not included here.
  If Franco takes the alternative of Open Question 5, the subsection carries no recorded output
  and no outcome until the repository's license is set; the rest stays.
- `CLAUDE.md` repo map: one line for `eval/locomo/` and one for `cmd/eval-locomo/`. The line for
  `cmd/eval/` stays as it is.
- `docs/engram-prd-v1.md` section 10 item 4: one clause, "the external check on LoCoMo is
  `cmd/eval-locomo` (README, External check: LoCoMo); it does not validate type-aware decay".

### D13. The synthetic path does not change, and that is shown

By construction: no existing file of package `eval`, `cmd/eval` or `eval/baseline.json` is
edited, `eval/export.go` only adds wrappers, and the new tests live in other packages. Shown in
verify by three proofs, files, gate output and time; the work stops before the run if either of
the first two fails:

- Files. On the committed branch, `git diff --stat origin/main...HEAD -- eval cmd/eval` lists only
  added files (`eval/export.go` and `eval/locomo/...`),
  `git diff --diff-filter=MDR --name-only origin/main...HEAD -- eval cmd/eval` prints nothing,
  and `git diff --quiet origin/main...HEAD -- eval/baseline.json` exits 0. The three-dot form
  compares with the merge base, so a `main` that moved meanwhile does not show up. The pathspec
  `cmd/eval` does not match `cmd/eval-locomo`. Because the stat lists only added files, no test
  file lands in package `eval`.
  `git diff --diff-filter=M --name-only origin/main...HEAD` lists only `.gitignore` before the
  docs task group, and `.gitignore` with the three docs of D12 after it.
- Gate output. `go run ./cmd/eval --ci` on main (in a worktree under its own `mktemp -d`) and on the
  branch, on the same machine, each piped through
  `sed -E 's/[0-9.]+±[0-9.]+ ms//g; s/p50 +p95/p50 p95/; s/[[:space:]]+$//'`, gives an empty
  `diff`. The sed removes the two latency columns, the only wall-clock values in the output.
- Time. The wall time of `go test -race -count=1 ./eval/` on main and on the branch goes into
  the verification report, recorded and not compared: two runs of the same tree differ. What
  bounds the package's time is that no test is added to it, which the first proof shows.

### D14. Out of scope

Each of these is left out, and none is needed for the result:

- An LLM judge or any score of answer accuracy.
- A type labeller of any kind.
- LoCoMo's observations, session summaries and event summaries. Observations are not loaded
  as semantic memories: they come from LLM extraction by the benchmark's authors, and a second
  memory type would break the condition of one mapping fixed in advance.
- LongMemEval or any second benchmark. The scope ruling's condition of one benchmark decides
  it.
- A second score in which the label follows a merge, and a breakdown by category. No
  prediction uses either.
- A Neo4j-backed run.
- The real reranker.
- A GPU.
- Batching in `inference.Client`.
- A CI job, a gate or a baseline file for the external run.
- Any change to the dedup threshold. The run reports what dedup does on this benchmark's text;
  acting on it is a later change.
- A `Benchmark` interface or registry.

## Fixed before the first run

This is the pre-registration. Everything in this section is committed before any arm runs on
the benchmark file and does not move after it. Planning and the plan's dry run never run an arm
on the benchmark file; they use the fixture only.

**What planning already computed on the data**, so that the reader can judge this
pre-registration: the counts of conversations, sessions, turns and questions; the session
dates, and from them the age of the evidence when the questions are asked; the malformed
evidence ids; the embedding time; and, for each turn, its highest cosine to the earlier turns
of its conversation, and from that the merge counts at raw cosine 0.90 and the link density at
0.85, for two content formats. The question texts were embedded once, to time it, and the
vectors were discarded. Not computed: any ranking of turns for a question, any retrieval
metric, and any decay or forgetting simulation.

### Choices

- The data: the pinned file of D3, refused on any other hash (D3, D4).
- The unit: one dialog turn is one memory. The content: the benchmark's own retrieval string
  (D4). The type: episodic for every turn. Importance, entities, links and supersedes: not
  passed, so the shipped defaults apply (D6).
- The questions: categories 1 to 4, evidence normalised by the seven rules of D4; category 5
  and no-evidence questions skipped and counted. The self-check counts of D4.
- Time: UTC calendar days from the earliest session's day; the clock at each session's time;
  one sweep at the end of every day, gap days included; questions in file order on the last day
  after its sessions and before its sweep (D6).
- The pipeline: a fresh `mock.MemStore`, lookup embedder, clock and `mcp.Tools` per arm and per
  conversation; no rerank; grace 30 days, floor 0.02, batch `max(store.Len(), 1)`; dedup as
  shipped (D6, D7).
- Scoring: the eval's four metrics at k 5, with merged and pruned evidence counted as misses;
  per-conversation means, then mean and sample standard deviation over the ten
  conversations; the age buckets age ≤ 9, 9 < age ≤ 63 and age > 63 days, with each
  (question, evidence turn) pair weighted 1/n; the store columns and the merged-evidence line
  (D8).
- The report: the layout, title and caption of D9, with the age figures printed to six
  decimals.
- The verdict rules of "How the outcome is stated" below.

### Predictions, with the arithmetic

Stability is `S = s0 × (1 + accessCount) × (1 + importance)` (`reinforceGain` is 1.0). With the
default importance 0.5, an episodic turn that was never accessed has:

- type-aware: `S = 2 × 1 × 1.5 = 3` days;
- uniform: `S = 14 × 1 × 1.5 = 21` days;
- none: R is always 1.

Two thresholds act on `R = exp(-dt/S)`, where `dt` is the time since the last access:

- Recall drops a candidate with `R < 0.05`, that is when `dt > S × ln 20 = S × 2.996`:
  after 8.99 days under type-aware and 62.9 days under uniform. A dropped memory is still in
  the store, but no question can return it.
- The sweep deletes a row idle for strictly more than 30 days whose `R < 0.02`. `R < 0.02` when
  `dt > S × ln 50 = S × 3.912`: after 11.7 days under type-aware and 82.2 days under uniform.
  So type-aware deletes a turn once it is idle for more than 30 days (the grace binds:
  `R(30 days) = e^-10 = 0.000045`), uniform once it is idle for more than 82.2 days
  (`R(30 days) = e^-1.43 = 0.24`, kept), and none never.

Reinforcement moves both: a merge into a memory, or a recall that returns it, adds one access
and sets its last access to that time, so `S` doubles (6 and 42 days); a recall also refreshes
the last access of a returned memory's strongly linked neighbours. Before the questions, only
merges reinforce.

From the data: 76.8% of the evidence is more than 30 days old when the questions are asked and
51.7% is more than 90 days old (planning profile, all five categories, before this loader's
normalisation). So at most 23.2% of the evidence is 30 days old or less.

**The age buckets follow the mechanism.** Recall hides a memory whose retrievability is under
0.05: an unaccessed episodic turn after 3 × ln 20 = 8.99 days under type-aware and after
21 × ln 20 = 62.9 days under uniform. The three buckets are age ≤ 9 days, 9 days < age ≤ 63
days, and age > 63 days. Their edges are the whole days just above the two horizons. Evidence
aged between 8.99 and 9 days, or between 62.9 and 63 days, sits in the lower bucket while it is
already hidden; that is accepted. The edges come from the constants, not from any result, and
are fixed before any run. The reference counts of P1, turns within 30 and within 82.15 days,
describe deletion, not visibility, and keep their values.

**P1. Store.** None keeps every memory it wrote. Type-aware keeps roughly the turns of the last
30 days of each conversation, uniform roughly those of the last 82 days.
Held in a conversation when `present(none) = written(none)` and
`present(type-aware) < present(uniform) < present(none)`. The per-conversation table prints the
reference counts `turns<=30d` and `turns<=82d` beside `present` so the reader can see what
"roughly" means; they are described, not judged.

**P2. Recall by age.** Judged once, on the pooled, weighted age table (D8). It has two parts.

The cost, which follows from the arithmetic:

- (a) age > 63 days: uniform ≤ 0.05 and type-aware ≤ 0.05;
- (b) 9 days < age ≤ 63 days: type-aware ≤ 0.05.

The benefit: two clauses of P2, (c) and (d), the only open predictions of this run. A decay arm
searches a smaller pool, so it may return recent evidence at least as well as none. The
direction is predicted; the magnitude is unknown:

- (c) age ≤ 9 days: type-aware ≥ none;
- (d) 9 days < age ≤ 63 days: uniform ≥ none.

Each of the four clauses is reported as held or not held, with the figures it compares
printed. (c) and (d) are the only predictions with real uncertainty. They are the nearest this
benchmark comes to PRD section 7 question 1, "more relevant memories from a leaner store".
They say nothing about type-awareness: with every turn episodic, the type-aware arm is the
uniform arm with a shorter rate constant. A result against them is reported as it is.

"Near zero" means at most 0.05, a judgement call fixed here. Nothing is judged for none: its
figures are the reference.

**P3. Overall order.** Recall@5 is ordered none, then uniform, then type-aware.
Held in a conversation when `recall(none) > recall(uniform) > recall(type-aware)`; reported
also for the means over the ten conversations.

**P4. Dedup.** In arm none, the number of merged turns summed over the ten conversations is
close to 319 of 5,882 (5.4%), the count the planning simulation gave for this content format at
raw cosine 0.90. Held when `merged(none)` is between 287 and 351 (319 ± 32, 10% rounded up).
The decay arms' merge counts are reported and not predicted. For reference, not judged: the
simulation found 86 of 1,428 distinct evidence turns merged.

**Not predicted:** the absolute retrieval quality of arm none, and the merge counts of the
decay arms.

**What is open and what is not.** P1, P2 (a) and (b), and P3 follow from the constants and the
dates, and P4's sum re-counts a planning simulation on nearly the same vectors (the probe
embedded through the batch route, the run embeds one text per call). They check that the
replay behaves as the arithmetic says. Only P2 (c) and (d) are open.

**Correction to the planning notes.** The first draft of P2 predicted that up to 30 days the
three arms are equal or nearly so, and that between 31 and 90 days uniform is mostly intact.
That missed
recall's soft threshold (`mcp/recall.go:40`, `:259`), which hides a type-aware turn after 8.99
days and a uniform turn after 62.9 days, long before the sweep deletes them. P2 above is the
arithmetic with the threshold included. This was found by reading the code, not by running
anything. At the review of 2026-11-22, before any run, the buckets moved from 30 and 90 days to
the two horizons, 9 and 63 days, and P2 and P4 were rewritten as above.

### Ways a prediction can fail, and which way the failure points

- **Propagation.** A recall refreshes the last access of up to 20 strongly linked neighbours of
  each memory it returns (`PropagateReinforce`, `mock/memstore.go:247-262`). A later question
  can then return a turn the arithmetic says is hidden, as long as the sweep has not deleted
  it: up to 30 days old under type-aware and up to 82 days under uniform. A failure of P2 (a)
  or (b) this way points in decay's favour.
- **Merges.** A merge restarts its target's clock and doubles its stability, while the
  target's age is still counted from its session. A target that absorbs a merge at least every
  30 days never dies under type-aware. This can lift P2 (a) or (b) and keep P1's `present`
  counts above the reference counts; it points in decay's favour.
- **Fewer distractors.** A decay arm hides old turns, so recent evidence meets fewer
  competitors, and the blend adds `0.01 × R` (`mcp/recall.go:262`). A decay arm can therefore
  beat none on recent evidence. That is what (c) and (d) predict; where the effect is large it
  can also break P3, in decay's favour.
- **P4.** A turn that merges under none can get its own memory under a decay arm when its
  target was pruned, and can then absorb later writes. So a decay arm can merge more or fewer
  turns than none, which is why only none's sum is predicted.
- **Dedup makes the retrievable evidence differ by arm.** A miss is counted against each arm's
  own memories. Under none, a recent evidence turn that merges into an old memory has no
  memory of its own and is a sure miss. Under a decay arm the old target may already be
  pruned, so the same turn gets its own memory and can be returned. This can make P2 (c) and
  (d), the two open clauses, hold for a dedup reason and not because the pool is smaller, and
  it can break P3 in decay's favour. The merged-evidence line gives the totals per arm; it is
  not split by age.
- **The `0.01 × R` term also points against (c).** Under type-aware, evidence a few days old
  has a lower R than turns of the latest session, by up to about 0.009 in the blend, and a
  memory an earlier question returned has R 1. So fresher distractors can outrank recent
  evidence.

The last two were added at the branch review of 2026-11-22, before any run. Franco ruled:
name the dedup path here and change neither the scoring nor the tables. He also ruled that the
settings line prints `GOAMD64` and the Go version (D9), because at `GOAMD64=v3` the compiler
fuses the multiply-add of the cosine and a similarity near 0.90 or 0.85 can differ on the same
cache.

### How the outcome is stated

- P2 is judged on the age table's printed figures, which carry six decimals, each printed
  beside its raw pair count. A clause is held when its printed figures satisfy its inequality,
  equality included.
- P3 is judged on the printed three-decimal values. Equal printed values are a tie, and a tie
  is not held.
- The word "held" is used for a per-conversation prediction (P1, P3) only when it holds in 10
  of 10 conversations. Otherwise the text says "N of 10" and nothing more.
- P2's four clauses and P4's sum are reported as held or not held. There is no significance
  test.
- A contradicted prediction is reported as it is, with its numbers. It is not explained away:
  an explanation, if one is offered, is labelled a hypothesis and changes nothing in this
  change.
- The expected outcome, in plain words: decay costs most of the long-range recall on this
  benchmark. That is a negative result for forgetting on this kind of question, with these
  constants and with no access between the evidence and the question, and it is valid.

### When the run happens, and what happens after

- The run happens once, after the project reviewers and the verification gates, and after
  Franco has approved this design. It is launched from Git Bash, so that the `±` in the saved
  output is not re-encoded, on an amd64 machine. Its standard output is saved verbatim to
  `openspec/changes/eval-external-benchmark/results/locomo-run.txt`, below lines added by hand
  and marked as such that record `runtime.GOARCH` and the `tei` image: its repo digest, or its
  image id when it has none. Its standard error goes to `results/locomo-run-stderr.txt`. The README table is copied from that
  file, and the docs that quote it are written after the run. The predictions' outcomes go into
  `verify.md` and the README.
- A run that aborts before the report is saved in `results/` all the same and counts as the
  first run.
- If the loader self-check fails, no arm runs and no score exists. The output is recorded, the
  work stops, and Franco rules before anything else changes.
- If a defect is found after the run and its fix changes a number, both outputs are kept in
  `results/` (`locomo-run.txt` and `locomo-run-2.txt`), and the README says what changed and
  why. No setting is changed to get a different number.

## Risks / Trade-offs

- **[The data is non-commercial, and this repository's license is TBD.]** CC BY-NC 4.0 allows
  sharing for non-commercial use only. → What is published: aggregate numbers, counts, dates,
  dialog ids, the data hash, the URL and the attribution. What is not: the data file, the
  vectors, any per-turn output, and any turn, question, answer or caption text. The fixture is
  hand-written. The cache is keyed by hashes and holds no text. The data and the cache live
  outside the checkout, and `.gitignore` covers them if `-dir` points inside it. Whether a
  table of aggregate numbers is adapted material is not settled by the license text. Open
  Question 5 asks Franco whether the results may be committed before the repository's license
  is set.
- **[The model id is declared, not attested.]** The cache header says
  `BAAI/bge-small-en-v1.5` because this code says so, not because the sidecar reported it. →
  `docker-compose.yml` pins that model for the `tei` service, and the 384-dim check rejects a
  model of another width. A different 384-dim model would go unnoticed; the README names the
  command and the compose service used.
- **[Floats are not bit-stable across CPUs.]** The sidecar's vectors can differ in the last
  bits between machines, and so can a cosine near 0.90. On arm64, Go may also fuse the
  multiply-add in `mock.Cosine`, so a cosine near 0.90 or 0.85 can flip there even on the same
  cache. → A result is reproducible per cache file and per build: the architecture, the `GOAMD64` level
  and the Go version, all three printed in the header. The report prints the
  cache's sha256 and `runtime.GOARCH`, the results file records the `tei` image, and the
  one real run is done on amd64, as the synthetic baseline is. This is also why the run is not
  gated.
- **[The vector cache is trusted beyond its header.]** The loader checks the cache's model, dim and hashes, not each vector. → A hand-edited cache would change results unnoticed, apart from its printed sha256.
- **[Ten conversations.]** The standard deviations are over ten values, and ten is a small
  sample. → A per-conversation prediction is called held only at 10 of 10; otherwise the count
  is given. There is no significance test.
- **[The dates come from the benchmark's generation pipeline.]** The conversations were
  generated by LLM agents and then verified and edited by annotators, and so were their
  timelines. → The report says "text this project did not generate", not "real use".
- **[Asking after the last session is the hardest case for decay.]** Questions carry no date,
  so they are asked after the last session, the benchmark's own protocol. Asking each question
  right after its evidence would give an age of zero. → The age table shows the cost by age, so
  a reader can see what a shorter gap would cost.
- **[The speaker prefix can drive similarity.]** Every content string starts with
  `<speaker> said,`, and the planning probe saw merges across speakers. It did not isolate the
  cause. → The content is the benchmark's own string and is kept. The merged-evidence line
  reports what dedup did. Changing the content format or the threshold is a later change.
- **[`eval/export.go` widens package `eval`'s API by seven names.]** → They are one-line
  wrappers with doc comments, they change no behaviour, and they go if the check is dropped.
- **[The user cache directory differs per OS.]** `os.UserCacheDir` is `%LocalAppData%` on
  Windows, `~/Library/Caches` on macOS and `$XDG_CACHE_HOME` or `~/.cache` on Linux. → `-fetch`
  and `-embed` print the path they wrote, and `-dir` overrides it.
- **[One text per call is slow.]** The client sends one text per request, and there are at most
  7,418 texts. → `-embed` runs once per machine, prints its progress and cannot resume; the
  run itself needs no sidecar. Batching is out of scope.
- **[Most predictions are true by construction.]** P1, P2 (a) and (b), P3 and P4's sum follow
  from the constants, the dates or a planning probe. → The design says so, and so will the
  README. Only P2 (c) and (d) are open, and Open Question 1 asks whether the build is worth it.

## Migration Plan

None. No data migration, no schema change, no change to `engramd`. Merging the PR changes
nothing for a user who never runs `cmd/eval-locomo`. Removing the change is deleting
`eval/export.go`, `eval/locomo/`, `cmd/eval-locomo/` and the doc lines; the data directory on a
machine that ran it can be deleted by hand.

## Open Questions

Closed on 2026-11-22. Franco answered the visual plan's form and chose the recommended option for
each of the five, then "Apply with my answers above":

1. The build is worth it: build this cut version.
2. Fetch is the Go flag, `go run ./cmd/eval-locomo -fetch`. No shell script.
3. The thresholds stay: 0.05 for "near zero", and 319 plus or minus 10% (287 to 351) for the
   merge count.
4. A merged evidence turn is scored as a miss and stays in the denominator. There is no second
   score.
5. The results may be committed before this repository's license is set: the README table and
   the recorded output in `results/`, with the attribution and no data text.

So nothing in "Fixed before the first run" changed at the review, and the alternative paths that
`plan.md` Tasks 10 and 11 describe for question 5 do not apply. The questions as they were asked
are kept below for the record.

The same five as `brainstorm.md`, each with a recommendation, for Franco's plan review, in the
order the visual plan's form asks them. Observations as semantic memories, a second benchmark
and the reviewers' order were decided at the review of 2026-11-22 (D14, tasks.md).

1. **Is the build worth it?** This design says most of the result follows from the constants.
   What the build adds: a checkable number on data this project did not generate, two clauses
   of P2, (c) and (d), that are open, the dedup finding measured by the pipeline itself, and a
   harness that a typed benchmark could reuse. Recommended: build this cut version. The
   alternative is not to build, and to write the measured facts (the date gaps, the horizons,
   the merge counts of the planning probe) into the README as an analysis.
2. **Fetch: the Go flag or a shell script?** Franco asked for "a fetch script with a pinned
   checksum". Recommended: the Go flag `go run ./cmd/eval-locomo -fetch` (D3). There is one copy
   of the pin, which the loader checks on every run anyway, and the data directory comes from
   `os.UserCacheDir`, which differs per operating system. The alternative is a shell script. It
   matches the request word for word. The script takes a target path; the loader still checks
   the pin in Go on every run, so the pin exists in two places.
3. **The thresholds that make the predictions checkable:** 0.05 for "near zero", and 319 plus
   or minus 10% (287 to 351) for the merge count. Recommended: keep them. The alternative is to
   print the figures with no "held" verdict at all. They may change at the plan review and not
   after the run. To change only one of the two, say so in a comment.
4. **How is a merged evidence turn scored?** Recommended: as a miss, kept in the denominator
   (D8). The turn's text is not in the store, so no recall can return it. The alternative: the
   label follows the merge to its target. That credits a memory whose text is not the evidence,
   and it brings back a second score. Either is fixed before the run.
5. **May the results be committed before this repository's license is set?** The plan commits
   both the README table and the recorded output in the change's `results/` directory. Both
   are computed from CC BY-NC 4.0 data, and this repository's own license is still "TBD".
   Recommended: yes, with the attribution the license asks for and no data text. The basis:
   they are aggregate numbers, counts and hashes, not the data. The alternative: keep the
   recorded output local and uncommitted, and let the PR carry the code, the tests and a README
   section without figures, until the license is set. `plan.md` Tasks 10 and 11 say what
   changes under the alternative.
