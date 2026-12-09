# Contributing to Engram

Thanks for looking. This is an open-source portfolio + passion project; the bar is a
*finished, defensible* v1, not a 60%-done repo. The scope contract lives in
[docs/engram-prd-v1.md](docs/engram-prd-v1.md) §2 — if a change isn't on the in-scope
list, it isn't in v1.

## The governing principle: gates vs. agents

> **Deterministic gates do deterministic rules; agents do judgment. Never duplicate.**

`gofmt` + `golangci-lint` (errcheck, depguard, staticcheck, gosec, …) already catch
formatting, unused vars, unhandled errors, and import-boundary violations — so no
reviewer (human or agent) re-flags those. The four read-only subagents in
`.claude/agents/` exist for what a linter *can't* decide:

| Agent | Use it when | Decides |
|---|---|---|
| **architect** | adding a package/interface, changing dependency direction | is the abstraction justified, is the design sound |
| **reviewer** | after writing/modifying Go, before committing | idiomatic shape, error handling, the missing test case, races |
| **scoping-ux** | proposing a feature; scope feels like it's growing | in-scope vs. defer-to-v2; MCP/API DevEx |
| **security-auditor** | DB queries, MCP inputs, sidecar boundary, deps, releases | Cypher injection, input validation, info leakage |

The agents are scoped read-only — they advise; you implement.

## Dev setup

Requires **Go 1.26+**. Install the gate tools and wire the hook:

```bash
go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@latest
go install github.com/evilmartians/lefthook@latest
go install github.com/zricethezav/gitleaks/v8@latest # module path is still the legacy org
go install golang.org/x/vuln/cmd/govulncheck@latest # CI runs it; the security-auditor agent uses it
lefthook install
```

Make sure `$(go env GOPATH)/bin` is on your `PATH` so the git hook resolves the tools.
The pre-commit hook runs: **format** (`golangci-lint fmt`, auto-fixes + re-stages) →
**lint** (`golangci-lint run ./...`) → **secrets** (`gitleaks`, staged content).

## Layout & invariants

Package-by-dependency, not by layer. The root `engram` package is the domain core
(types + ports) and imports **no** infrastructure; `neo4j/`, `inference/`, and `mcp/`
implement the ports. depguard enforces this as a build failure.

Non-negotiables (full list in [CLAUDE.md](CLAUDE.md) and
[docs/engram-go-rules.md](docs/engram-go-rules.md)):

- Accept interfaces, return structs; define interfaces where consumed.
- **Inject the clock** — never `time.Now()` in decay logic (the eval virtualizes time).
- Decay is pure functions behind `DecayModel`, keyed by memory type.
- `context.Context` is the first parameter on anything doing I/O.
- Wrap errors with `%w`; never swallow one. No `panic` in request/decay paths.
- No DI container, no `Manager`/`Factory`/`*Service` god-types. This is Go, not .NET.

## Tests

Table-driven by default; cover the boundary (decay at `R ≈ threshold`, dedup at the
similarity cutoff, recall during an active sweep), not just the happy path. Everything
must pass under the race detector:

```bash
go test -race ./...
```

Fakes live in `mock/` and implement the same domain ports as the real adapters; the
eval harness reuses them.

Integration fixtures must be pinned, last accessed within 30 days, or procedural and not
superseded (kept only while `engramd` runs the default type-aware decay): a running
`engramd` sweeps the same store and hard-deletes anything older that has decayed.

`TestStoreWriterNeverAcknowledgesADeletedRow` in `neo4j/` is the only guard of the lock-first
`DeleteIfStale` and of the re-match in `Reinforce` and `Pin` (`SetForgotten` has the same
statement shape as `Pin` and is not raced: a soft forget does not keep a row from the sweep). CI
does not run integration tests, so rerun it whenever the Neo4j image in `docker-compose.yml`
changes. A passing run shows that both orders happened, not that the calls overlapped. So on an
image change also check once that the test fails with the `SET m.sweep_check = true` and
`REMOVE m.sweep_check` lines taken out of `DeleteIfStale`, then restore them.

`TestStoreLinkSkipsATargetDeletedMidStatement` in `neo4j/` guards `Link`'s rerun on
`EntityNotFound` itself. `TestStoreLinkHealsASweepPass` guards its bound: it is the one that fails
at a fixed three attempts. Both are integration tests, so rerun them with any change to `Link` and
whenever the Neo4j image changes.

`TestStoreClaimRunExclusive` in `neo4j/` is the only guard of the sweep claim's exclusivity. Rerun it with the others when the Neo4j image changes, and once check that it fails with the `SET o.claim_lock = true` and `REMOVE o.claim_lock` lines taken out of `ClaimRun`, then restore them. `TestStoreSetRunCursorIgnoresSupersededHolder` is the guard of the stored cursor: it fails with the `WHERE o.last_run_at = $claimedAt` line of `SetRunCursor` replaced by `WHERE true`.

## Before you push

```bash
go build ./...
go test -race -coverprofile=cover.out ./...
golangci-lint run ./...
```

CI runs the same, plus `govulncheck`, CodeQL, gitleaks (full history), and the eval
job (`go run ./cmd/eval --ci`). The eval gate is live: it fails when arm `type-aware`
precision@5 drops more than 0.02 below `eval/baseline.json`. These are required status
checks on `main`.

## Commits & PRs

Keep commits focused. Reference the milestone (`M0`…`M6`) where it helps. PRs should
state which in-scope item they advance and note any DR-1 (Neo4j vs. Postgres)
implications if they touch the store.
