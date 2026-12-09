# Engram

> A local-first, long-term memory service for AI agents — a clean concurrent **Go**
> service over a graph + vector store, with **type-aware forgetting**, namespaced
> "universes", and an eval that measures what forgetting buys and what it costs.

**Status:** v1 in progress — **M4 type-aware decay landed** (per-type retrievability, reinforce-on-access, the decay sweep, supersession, and the `forget` tool). M5 eval landed; M6 eval correction landed (the numbers below), and so did `memory_stats` with the agent acceptance run. One thing is open: the demo recording.
**Module:** `github.com/Fraancuus/engram` · **Go:** 1.26

Most "agent memory" projects are a vector store with `save()` and `search()`. They
never forget, never distinguish *kinds* of memory, and never measure whether the
memory layer makes retrieval better. Engram's thesis: **forgetting is a feature** —
but *what* and *how fast* you forget depends on the *type* of memory. An event fades;
a code standard shouldn't. That is a thesis, and v1 puts it under test: it builds the
distinction and **measures its effect with an eval.** The measurement is the
differentiator, not the storage.

## Architecture

```
  MCP client  →  Engram — Go service (single binary)
  (any agent)    MCP: remember · recall · forget · stats
                       │                         │ HTTP
       ┌───────────────┼───────────────┐         ▼
       ▼               ▼               ▼    Inference sidecar
  Write path       Read path     Decay scheduler   (TEI / llama.cpp:
 (embed·dedup·  (vector→graph→   (goroutine +        embeddings +
  link·entity)   rerank→assemble) time.Ticker)       reranker, CPU)
                       ▼
             MemoryStore interface  →  Neo4j (vector index + graph)
```

Everything talks to storage through a **`MemoryStore`** port; inference sits behind
**`Embedder` / `Reranker`** ports. The domain core (`engram` package) imports no
infrastructure — `neo4j/`, `inference/`, and `mcp/` implement the ports. The
dependency rule is enforced as a build failure by depguard.

## Stack

| Layer | Choice |
|---|---|
| Language | Go (goroutines + `context` + `time.Ticker`) |
| Store | Neo4j (native vector index + graph) |
| Inference | Local sidecar (HF Text Embeddings Inference or llama.cpp), CPU |
| MCP | stdio transport (v1) |
| Eval | Go `testing` + a harness binary (the CI gate is live) |

## The memory model

Every memory carries a **type** (governs decay) and a **namespace** (a soft "universe"):

- **episodic** — fast decay with disuse, reinforced on access.
- **semantic** — slow decay; distilled, stable state.
- **procedural / reference** — near-permanent; "forgets" only on *supersession*.

Namespaces are soft scopes; **entities** are first-class nodes that bridge memories
across universes for associative recall.

## The eval (the point)

Three arms over a labelled dataset with virtualized time, differing only in decay:
**none**, **uniform** and **type-aware**. Supersession runs in all three. Metrics:
precision@k, recall@k, nDCG/MRR, latency, store size, type-stratified recall, and nDCG per
query class. Relevance is judged against held-out ground-truth labels owned by the dataset
generator, never the reranker scoring itself. The dataset is synthetic; see
[M5](openspec/changes/archive/2026-11-03-m5-eval/design.md) and
[M6](openspec/changes/archive/2026-11-04-m6-polish/design.md) for the design.

The gate is live: `go run ./cmd/eval --ci` fails when arm `type-aware` precision@5
regresses more than 0.02 against `eval/baseline.json`. The tables below reproduce with
`go run ./cmd/eval -seeds 1` and `go run ./cmd/eval -seeds 1 -mix stress`; plain
`go run ./cmd/eval` averages seeds 42 to 44. Flags: `-seed`, `-seeds`, `-k`, `-scale`,
`-mix agent|stress`, `-lambda`, `-rerank none|cosine`, `-json`, `--update-baseline`.

**Recommendation score.** nDCG minus lambda times the store size over the store size of
`none`. Lambda 0.10 is a value judgement, fixed before the first run. `-lambda 0` gives
the retrieval-only answer. The eval also prints the break-even lambda against `none`;
it ignores the 0.005 tie margin the recommendation uses.

**Query mix.** The primary `agent` mix is an assumption, not a measurement, because no
real agent traces exist. It is 35% topic-current, 20% fact, 30% episode-recent, 5%
episode-old and 10% bridge (half link, half entity). The `stress` mix is the M5 mix.

Seed 42, k=5, rerank none, lambda 0.10. Agent mix (primary):

| arm | nDCG@5 | store | score | topic-current | fact | episode-recent | episode-old | bridge-link | bridge-entity |
|---|---|---|---|---|---|---|---|---|---|
| none | 0.949 | 5000 | 0.849 | 1.000 | 0.852 | 0.998 | 0.970 | 1.000 | 0.613 |
| uniform | 0.937 | 3897 | 0.859 | 0.989 | 0.900 | 0.998 | 0.800 | 0.865 | 0.564 |
| type-aware | 0.875 | 1146 | 0.852 | 1.000 | 1.000 | 1.000 | 0.000 | 0.347 | 0.147 |

Stress mix (second):

| arm | nDCG@5 | store | score | topic-current | fact | episode-recent | episode-old | bridge-link | bridge-entity |
|---|---|---|---|---|---|---|---|---|---|
| none | 0.919 | 5000 | 0.819 | 1.000 | 0.813 | 0.989 | 0.990 | 1.000 | 0.606 |
| uniform | 0.851 | 3876 | 0.773 | 0.984 | 0.862 | 0.989 | 0.737 | 0.822 | 0.518 |
| type-aware | 0.671 | 1180 | 0.647 | 1.000 | 1.000 | 0.993 | 0.067 | 0.294 | 0.204 |

Break-even lambda against `none`, seed 42: agent mix uniform 0.055, type-aware 0.096;
stress mix uniform 0.301, type-aware 0.325. Entity bridges surfaced no result in any arm,
mix or rerank mode, so `bridge-entity` measures only the half reachable by vector, and
0.613 is its ceiling.

**What the numbers support.** Type-aware forgetting does not retrieve better than never
forgetting. On the agent mix it gives up about 0.07 nDCG for a store at 23% of the size,
and on the stress mix about 0.25. The cost falls on old episodes and bridges: at seed 42 on
the agent mix, type-aware scores 0.147 on bridge-entity against 0.613 for `none`. The gain
is store size, with live procedural memory protected.

It does not beat uniform on retrieval either: uniform's nDCG is higher on both mixes and
on all ten agent-mix seeds. What type-aware holds over uniform is a store under a third of
the size, and standards at 1.000 where uniform gives 0.989 on the agent mix at seed 42.

On the agent mix at lambda 0.10 with rerank none, the three arms score within about 0.02.
Type-aware is recommended on 9 of 10 seeds and uniform on seed 42; with a cosine reranker
stage, `none` is recommended on seeds 42 to 44. On the stress mix the arms spread wider
and `none` is recommended. So the agent table recommends no arm with confidence.
`ENGRAM_DECAY` stays `type-aware`, and that default is an open decision.

**Caveat.** Type-aware's 1.000 on facts, against 0.852 for `none` on the agent mix at
seed 42, is not a retrieval benefit. It comes from a discontinuity in the score blend at
the 50-seed cap: a linked memory just outside the seeds inherits its source's similarity
and outranks the target. Uniform's fact gap over `none` has the same cause. Without it
the agent-mix cost of type-aware is about 0.10 nDCG, not 0.07, and the arms no longer sit
within 0.02. This is open for a follow-up change. The real cross-encoder could not be run
on this dataset, because its content is generator ids, not text.

**Thresholds.** On the normalised index scale, dedup is 0.95 (raw cosine 0.90) and
auto-link and propagation are 0.925 (raw cosine 0.85).

### External check: LoCoMo (not gated)

An external check on text this project did not generate: the LoCoMo conversations, replayed
through the same decay arms. It is not part of `go run ./cmd/eval --ci`, has no baseline and
gates nothing. Every turn is typed episodic, so the type-aware arm differs from the uniform
arm only by its rate constant (2 days against 14). It does not test whether type-aware decay
beats uniform decay.

```
go run ./cmd/eval-locomo -fetch
docker compose up -d --wait tei
go run ./cmd/eval-locomo -embed
go run ./cmd/eval-locomo
```

Put the same `-dir <dir>` on all three program commands if you use it; `-dir` defaults to
`engram/locomo` under the user cache directory. `-embed` sent 7,405 texts, one per call, to the
sidecar at `TEI_URL`, which defaults to `http://localhost:8080`, and took about 2 min 15 s,
compile included. `TEI_URL` decides where the texts are sent, so point it only at a sidecar you
trust. A run needs no sidecar; the run itself took 11 s.

The one recorded run, 2026-12-01, amd64: an excerpt of
`openspec/changes/archive/2026-12-01-eval-external-benchmark/results/locomo-run.txt`, the program's two caption
lines and then its tables. The per-conversation table behind the "10 of 10" outcomes is in that
file. 16 date keys with no session are skipped and counted.

```
external check: LoCoMo (not gated, not part of the CI baseline)
With every turn typed episodic, the type-aware arm differs from the uniform arm only by its rate constant (2 days against 14). This table shows what forgetting changes on text this project did not generate. It does not test whether type-aware decay beats uniform decay.
data: locomo10.json sha256 79fa87e90f04081343b8c8debecb80a9a6842b76a7aa537dc9fdf651ea698ff4
vectors: model BAAI/bge-small-en-v1.5, dim 384, cache sha256 8f6fd8f4093684471d2c83ea2dcfe115a65497a537c2f1138a9b72066ffe6b5c
k 5, rerank none; every turn typed episodic; questions asked after the last session; GOARCH amd64, GOAMD64 v1, go1.26.4
conversations 10, sessions 272, turns 5882 (1226 with a caption); date keys with no session skipped 16
questions 1986: category 5 skipped 446, categories 1 to 4 1540, no evidence 4, scored 1536; evidence ids repaired 2, dropped 3

arm                         precision@5  recall@5     ndcg@5       mrr          written  merged  pruned  present
none                        0.131±0.012  0.523±0.064  0.431±0.050  0.428±0.047  5563     319     0       5563
uniform                     0.068±0.013  0.262±0.045  0.222±0.035  0.232±0.036  5617     265     2947    2670
type-aware (episodic only)  0.024±0.010  0.094±0.041  0.079±0.033  0.082±0.033  5712     170     4419    1293

evidence turns with no memory of their own (merged at write): none 86, uniform 71, type-aware (episodic only) 45, of 1428

recall@5 of evidence by age when asked (pooled; each pair weighs 1/n, n the evidence turns of its question)
arm                         age<=9d               9d<age<=63d           age>63d
none                        0.431044 (238 pairs)  0.554963 (619 pairs)  0.525235 (1503 pairs)
uniform                     0.569428 (238 pairs)  0.614043 (619 pairs)  0.049918 (1503 pairs)
type-aware (episodic only)  0.703304 (238 pairs)  0.066413 (619 pairs)  0.000000 (1503 pairs)
```

Questions are asked after the last session, so the age is the time since the evidence turn.

**Predictions, as fixed before the run.** P1 held, in 10 of 10 conversations (`present(none)`
equals `written(none)`, and `present(type-aware) < present(uniform) < present(none)`). P2 (a)
held: at age over 63 days, uniform 0.049918 and type-aware 0.000000, both at most 0.05. P2 (b)
not held: for 9 to 63 days, type-aware is 0.066413, above 0.05. P2 (c) held: at age up to 9
days, type-aware 0.703304 is at least none 0.431044. P2 (d) held: for 9 to 63 days, uniform
0.614043 is at least none 0.554963. P3 held, in 10 of 10 conversations: recall@5 means 0.523
(none), 0.262 (uniform), 0.094 (type-aware). P4 held: `merged(none)` is 319, within 287 to 351.
P2 (b) was contradicted and is reported as it is; no setting was changed.

P1, P2 (a) and (b), and P3 follow from the decay constants and the session dates, and P4's sum
re-counts a planning simulation on nearly the same vectors, so they check that the replay
behaves as the arithmetic says; P2 (b) did not hold. Only P2 (c) and (d), about recent evidence,
are open. Those two say nothing about type-awareness. Hypothesis: this run cannot tell whether
(c) and (d) hold because the decay arms search a smaller pool or because of the dedup path named
in the design (a recent evidence turn that merges into an old memory under none keeps its own
memory under a decay arm once the old one is pruned).

**Result.** On this benchmark, decay costs most of the long-range recall: for evidence older
than 63 days, recall@5 is 0.525235 with no decay, 0.049918 with uniform decay and 0.000000 with
type-aware decay; overall it is 0.523, 0.262 and 0.094. That is a negative result for forgetting on
this kind of question, with these constants and no access between the evidence and the question.
The dedup finding as measured: 86 of 1,428 evidence turns have no memory of their own under
`none`, merged into another at write.

**What it does not test:** type-aware against uniform, reinforcement, supersession, bridges,
answer accuracy. Its figures cannot be compared with the paper's recall, which includes
category 5, uses another retriever and is scored on the assembled context.

**Attribution.** Data: Maharana, Lee, Tulyakov, Bansal, Barbieri and Fang, "Evaluating Very
Long-Term Conversational Memory of LLM Agents" (arXiv 2402.17753),
<https://github.com/snap-research/locomo>, licensed
[CC BY-NC 4.0](https://creativecommons.org/licenses/by-nc/4.0/). The data is not included here.

## Demo

[docs/demo.md](docs/demo.md) gives the commands and the three agent prompts to record a Claude
Code agent using Engram over stdio. The kept transcript of the acceptance run is at
[openspec/changes/archive/2026-11-09-m6-stats-demo/results/e2e-transcript.md](openspec/changes/archive/2026-11-09-m6-stats-demo/results/e2e-transcript.md).
The recording itself is still open.

## Developing

```bash
# Toolchain (one-time): Go 1.26+, plus the gate tools
go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@latest
go install github.com/evilmartians/lefthook@latest
go install github.com/zricethezav/gitleaks/v8@latest   # module path is still the legacy org
lefthook install     # wires the pre-commit gate (format · lint · secrets)

go build ./...
go test -race ./...
golangci-lint run ./...
```

Ensure your Go bin dir (`go env GOPATH`/bin) is on `PATH` so the git hook resolves
the tools. See [CONTRIBUTING.md](CONTRIBUTING.md) for the gates-vs-agents workflow and
[docs/engram-go-rules.md](docs/engram-go-rules.md) for Go conventions.

## Run Engram

Bring up the stack, apply the schema, install the binary, and add it to Claude Code:

```bash
docker compose up -d --wait                                        # Neo4j + TEI embed + TEI rerank (first run pulls images + models)
docker compose exec -T neo4j cypher-shell < schema/001_init.cypher # apply schema (idempotent; run again after an upgrade that changes it)
```

Engram 2026-12 adds the constraint `ops_state_key`. On an existing volume, apply `schema/001_init.cypher` again. If it fails with `ConstraintCreationFailed` naming `OpsState`, run `MATCH (o:OpsState) DETACH DELETE o` in `cypher-shell` and apply it again; this loses only the time and the stored cursor of the last sweep. A `last_run_at` recorded in the future (a host with a fast clock) holds other processes off for up to the window plus the skew; the same `MATCH (o:OpsState) DETACH DELETE o` clears it, losing only the last-run time and the stored cursor.

```bash
go install ./cmd/engramd                                           # puts engramd on PATH
claude mcp add --scope local engram -- engramd                     # per person, tracks nothing in the repo
```

`engramd` speaks the Model Context Protocol over stdio, so point any MCP client at the
`engramd` command. The installed binary goes stale until you rerun `go install ./cmd/engramd`.
With Neo4j down, `engramd` exits at start: a Go SDK client reports `calling "initialize": EOF`
and Claude Code marks the server failed with `Connection closed`. See
[docs/demo.md](docs/demo.md). `engramd` exposes four tools:

- **`remember`** — `{content, type, namespace, importance?, source?, entities?, links?, supersedes?}` → `{memory_id, deduped, superseded?}`. Embeds the content, deduplicates within the namespace (reinforcing a near-identical memory instead of inserting), writes `:Entity` nodes + `[:MENTIONS]` edges, and **auto-links** to sufficiently-similar neighbors (plus any explicit `links`). A procedural or semantic write naming `supersedes` replaces those memories; such a superseding write never dedups into what it replaces, and dedups only into identical content of its own type.
- **`recall`** — `{query, namespaces?, k?, include_forgotten?}` → ranked `[{id, content, score, type, namespace, provenance}]`. Vector kNN seeds are expanded via 1-hop `[:LINKS]` and entity bridges (cross-namespace unless scoped), scored as similarity + 0.3 importance + 0.01 retrievability. Retrievability filters candidates before the pool is cut (**decayed/soft-forgotten memories excluded** unless `include_forgotten`) and adds at most 0.01 to the score, so it only breaks near-ties. Results are then **reranked by a cross-encoder** and packed under a **token budget**; returned memories are **reinforced on access**. `provenance.retrieved_via` reports how each result surfaced (`vector` / `link` / `entity:<name>`).
- **`forget`** — `{id, mode}` → `{ok}`, where `mode` is `soft` (exclude from recall, recoverable), `hard` (delete), `pin` (protect from decay), or `supersede` (mark replaced).
- **`memory_stats`** — `{namespace?}` → `{counts, retrievability, store_size, sweep}`. `counts` holds the total, live, superseded, forgotten and pinned rows, plus all rows by type and by namespace. `retrievability` is the active decay model, a ten-bucket histogram over live rows, the number below the recall threshold, and whether it was sampled. `store_size` counts memories, link edges and entity bridges, and follows `namespace` like the rest. `sweep` gives the last run time and the pruned counts. Without `namespace` it covers every namespace in the database. Sweep figures ignore `namespace`, cover only this process's runs, and processes sharing a store take turns: each tries one minute in and then hourly, and only one run per 24 hours is granted, so the block is usually empty.

A background **decay sweep** periodically hard-prunes memories whose retrievability has fallen below a floor (protected: pinned memories always; under type-aware, also procedural memories that are not superseded). The eval measures the effect of this forgetting.

Service-backed tests are tagged `integration` and excluded from the default unit run:

```bash
go test ./...                      # unit tests — no services needed
go test -tags integration ./...    # store + end-to-end — needs the stack up
```

Config (env vars, with defaults): `NEO4J_URI` (`neo4j://localhost:7687`), `NEO4J_USER`
(`neo4j`), `NEO4J_PASSWORD` (empty → the no-auth dev stack), `TEI_URL`
(`http://localhost:8080`), `TEI_RERANK_URL` (`http://localhost:8081`), `ENGRAM_DECAY`
(`type-aware`, `uniform` or `none`; default `type-aware`). The local stack runs Neo4j with
`NEO4J_AUTH=none` bound to loopback — auth is out of v1 scope.

> A compose-backed CI job to run the `integration` tests is still a TODO.

## Milestones

`M0` skeleton → `M1` core remember/recall → `M2` graph + entity bridges →
`M3` rerank → `M4` type-aware decay → `M5` eval (the credibility milestone) →
`M6` polish (eval correction, write-up, `memory_stats` and the agent acceptance done; the demo recording remains). See [docs/engram-prd-v1.md](docs/engram-prd-v1.md) §9.

## License

TBD.
