## Context

Two issues filed after #39, with the direction ruled by Franco in the brief.

**#40.** `insertMemory` (`mcp/remember.go:236-285`) calls `Put`, then `LinkEntities`, then `Link`,
then `applySupersedes`. Any error from the first three becomes `remember: store unavailable`.
`(*Store).Link` (`neo4j/store.go:247-287`) is one statement:

```cypher
MATCH (a:Memory {id: $from})
CALL {
  WITH a
  UNWIND $links AS lk
  MATCH (b:Memory {id: lk.to})
  WHERE b.id <> a.id
  MERGE (a)-[r:LINKS]->(b)
  SET r.weight = lk.weight
}
RETURN count(a) AS c
```

A target absent at `MATCH (b)` is skipped. A target that `MATCH (b)` found and another transaction
deletes before the `MERGE` fails the statement with `Neo.ClientError.Statement.EntityNotFound`.
The issue measured this on Neo4j 5.26 over 100 overlapping rounds, twice per delete: 65 and 66
against the unconditional `Delete`, and 62 and 58 against the lock-first `DeleteIfStale`. No
dangling edge was ever left. Because `Put` has committed, the handler reports an outage for a
memory that exists, and `supersedes` is not applied.

Only a statement that creates a relationship fails this way. A `SET` on a row deleted under it is
a silent no-op; #39 measured that as 85 of 200 rounds for the old `Reinforce`. So `Supersede`,
`PropagateReinforce`, `Pin` and `SetForgotten` never raise `EntityNotFound`.

**#41.** `validateRememberScalars` (`mcp/remember.go:152-171`) checks `type` first and quotes it
with `%q` before any length bound. `doForget` (`mcp/forget.go:49-60`) quotes `mode` the same way.
`type` and `mode` are bounded only by the MCP message size.

**Ports.** The domain package does not change. The handlers consume `Link` through `mcp.Store`
(`mcp/remember.go:18-27`) and `SetForgotten`/`Pin`/`Delete`/`Supersede` through `forgetStore`
(`mcp/forget.go:14-19`). Both are consumer-side interfaces over the domain types `engram.Link`,
`engram.MemoryID` and `engram.ErrNotFound`. `*neo4j.Store`, `*mock.MemStore` and
`*mock.FakeStore` implement them. No package or interface is added.

**Eval.** No eval parameter, constant, mix or prediction is introduced or moved, so nothing is
preregistered. The eval drives `mock.MemStore` through `mcp.Tools`. It never imports `neo4j`,
never calls `forget`, and never sends an invalid `type` (checked with a grep of `eval/`,
`cmd/eval/`, `cmd/eval-locomo/`).

## Goals / Non-Goals

**Goals:**
- `(*neo4j.Store).Link` skips a target deleted while its statement runs, as it skips one that was
  already gone, so `remember` answers with the stored id.
- No error that crosses the MCP boundary quotes more than 32 runes of caller input it has not
  bounded.
- `forget`'s not-found reply does not depend on how the store words its error.

**Non-Goals:**
- Removing the race with locks (alternative B).
- Changing what `remember` answers when `Link` genuinely fails (alternative C).
- `LinkEntities`, the MCP SDK's own schema-validation errors, and any eval, dataset, scoring or
  baseline change.

## Decisions

### D1. `Link` reruns its statement on `EntityNotFound`, at most targets plus two attempts

`(*Store).Link` runs the unchanged statement in a loop of at most `len(links) + 2` attempts. It stops at
the first attempt whose error is not `EntityNotFound`. Then it handles that result exactly as
today: a driver error wrapped as `link %q: %w`, no row or `count(a) = 0` as `engram.ErrNotFound`,
otherwise nil.

Why it works:
- The driver does not already do it. `ExecuteQuery` runs a managed write transaction and retries
  only when `Neo4jError.IsRetriable` is true: a `TransientError` classification, the two cluster
  codes `NotALeader` and `ForbiddenOnReadOnlyDatabase`, or `AuthorizationExpired`
  (`github.com/neo4j/neo4j-go-driver/v5@v5.28.5/neo4j/db/errors.go:149-166`;
  `neo4j/internal/retry/state.go:86` and `134-148`). `EntityNotFound` is a `ClientError`, so
  it comes straight back.
- The failed attempt changed nothing. The managed transaction rolls back, so no edge from it
  survives.
- The rerun skips the target. The `MERGE` waits for the target's lock, which the delete holds
  until it commits. So `EntityNotFound` arrives only after the delete has committed, and the
  rerun's `MATCH (b)` no longer finds the target. That is the skip the issue already observed for
  a target deleted before the statement. This follows from Neo4j's locking; the race test proves
  it (D9).
- The rerun is idempotent. `MERGE` plus `SET r.weight` gives the same edges however many times it
  runs.
- A deleted source still reads as gone. If the source is what was deleted, the rerun's
  `MATCH (a)` finds nothing, `count(a)` is 0, and `Link` returns `engram.ErrNotFound`, as
  `TestStoreLinkNotFound` requires today.

No backoff. The delete has committed by the time the error arrives, so waiting buys nothing.

The bound is the number of link targets plus two. Each `EntityNotFound` means one matched node, the
source or a target, was deleted and committed, and a deleted node cannot match again. So the loop
ends within the source, every target, and one final clean attempt. The sweep deletes several targets
back to back, and a fixed bound of three did not cover that (see Open Question 2).
If the loop still ends on `EntityNotFound`, the error is returned, wrapped with the attempt count, and the handler reports `remember: store unavailable`, as for
any store failure. A cancelled context stops the loop, because its error is not `EntityNotFound`.

### D2. The error is classified once, by type and code

```go
func entityNotFound(err error) bool {
	var ne *neo4jdriver.Neo4jError
	return errors.As(err, &ne) && ne.Code == "Neo.ClientError.Statement.EntityNotFound"
}
```

`neo4jdriver.Neo4jError` is the driver's exported alias of `db.Neo4jError`
(`neo4j/error.go:44`). `errorutil.WrapError` returns a `*db.Neo4jError` unchanged except for
`TokenExpired` (`neo4j/internal/errorutil/errors.go:82-90`). `CombineErrors`, which `ExecuteQuery`
applies with the session's close error, wraps with `%w` (`errors.go:44-52`). So `errors.As` finds
it. This is the first driver error `neo4j/store.go` classifies; until now every driver error was
only wrapped. No string matching.

The helper sits next to `recordValue` and `boolProp` in `neo4j/store.go`. A table test in
`neo4j/store_test.go` (package `neo4j`, no build tag, as `TestBoolProp` is) pins it, so CI covers
the classifier even though it does not run integration tests.

### D3. `LinkEntities` is left alone

`LinkEntities` also creates a relationship, so it could raise `EntityNotFound`. That needs either
end to be deleted mid-statement:
- **Targets.** `:Entity` nodes, which no code deletes. The only `DETACH DELETE`s are
  `neo4j/store.go:444` (`Delete`) and `:478` (`DeleteIfStale`), both on `:Memory`.
- **Source, insert path.** The row `Put` wrote a moment ago, with `last_accessed` at now.
  `DeleteIfStale` cannot select it inside the 30-day grace, and no other session has its id
  before `remember` returns.
- **Source, dedup path.** The row `Reinforce` just refreshed. Only a hard `forget` can delete it,
  and then the content really is stored nowhere. `remember: store unavailable` leads the agent to
  retry, and the retry inserts it.

No change.

### D4. Invalid `type` and `mode` are quoted with `%.32q`

`mcp/remember.go:155` becomes `invalid type %.32q: want episodic, semantic, or procedural`.
`mcp/forget.go:59` becomes `invalid mode %.32q: want soft, hard, pin, or supersede`. For strings,
`fmt` applies the precision to the input in runes, before quoting. A probe with Go 1.26 gave:

| Input | Output |
|---|---|
| 100 000 × `a` | 34 bytes, `"` + 32 × `a` + `"` |
| 40 × `語` | 32 runes, 98 bytes, valid UTF-8, not escaped |
| 40 × `\xff` | 32 escapes, 130 bytes |
| `reference` | `"reference"`, unchanged |

The worst case is 32 runes that each need a `\U` escape: 322 bytes. The cut is silent, with no
ellipsis. Every valid value is at most 10 bytes, so a cut value is invalid either way, and 32 runes
are enough to recognise it. Rejecting long values with a fixed message before quoting was the
other option in #41. It needs a new bound constant and a second message for one field, so it was
not taken.

### D5. `forget`'s not-found reply wraps the sentinel itself

`mcp/forget.go:63` becomes `fmt.Errorf("forget %q: %w", id, engram.ErrNotFound)`. The caller now
sees `forget "x": memory not found` instead of `forget "x": pin "x": memory not found`. The id
stays quoted in full: it is bounded to 1..256 bytes at line 44, at most 1 026 bytes quoted, and
the caller needs it whole to see which id was missing. `errors.Is(err, engram.ErrNotFound)` still
matches, so `TestDoForgetNotFoundIsLegible` and `TestDoForgetSoftNotFound` hold.

The reason is the boundary rule, not the wording. Today no driver text can leak on this branch,
because both stores build the error from the sentinel (`neo4j/store.go:426`, `:433`, `:452`;
`mock/memstore.go:291`, `:303`). But that holds only while every adapter keeps doing so. After the
change, the reply is safe whatever the adapter wraps.

### D6. Audit of every error that crosses the MCP boundary

| Site | Caller input in the message | Verdict |
|---|---|---|
| `remember.go:155` `invalid type %q` | `type`, unbounded | Fixed (D4) |
| `forget.go:59` `invalid mode %q` | `mode`, unbounded | Fixed (D4) |
| `forget.go:63` `forget %q: %w` | `id`, bounded to 256 bytes at `:44`; `%w` carries the store's wording | Fixed (D5) |
| `remember.go:158`, `161`, `168`, `181`, `191`, `195` | none; bounds only | Fine |
| `remember.go:103`, `131`, `138`, `217`, `228`, `240`, `258`, `263`, `280` | none; constant text | Fine |
| `forget.go:40`, `45`, `66` | none | Fine |
| `recall.go:83`, `88`, `91`, `96`, `115`, `120`, `129` | none | Fine |
| `stats.go:91`, `96`, `103`, `108` | none | Fine |

Not audited: errors the MCP SDK returns when the input does not match the schema it inferred from
the Go struct. They come before any handler runs and are the SDK's code. They are out of scope.

### D7. Write-path branches of `Link` after the change

Every branch below runs after `Put` has committed the incoming memory N, and after
`LinkEntities`. "Targets" are the auto-link candidates at or above 0.925 that are not soft-forgotten
(`remember.go:269-273`), plus the explicit `links`. Explicit links may name a memory in any
namespace, or one that is superseded or pinned. The branches treat all of them alike.

| Branch | `Link` returns | Incoming content | Each target |
|---|---|---|---|
| No targets | nil, no statement run | stored, retrievable | untouched |
| All targets exist throughout | nil | stored, linked to all | gains one `LINKS` edge from N |
| A target absent when the statement starts | nil | stored, linked to the rest | absent one: nothing; others: edge |
| A target deleted during attempt 1 (sweep or hard `forget`) | nil on attempt 2 | stored, linked to the rest | deleted one: gone, no edge, deleted by the other transaction; others: edge |
| Every attempt, up to targets plus two, ends in `EntityNotFound` (cannot happen: each one removes a matched node) | `link "N": gave up after K attempts: ...EntityNotFound...` | stored, retrievable, no `LINKS` edges; reply `remember: store unavailable`; `supersedes` not applied | none gains an edge. A retry of the same call dedups onto N (score 1.0) and applies `supersedes` |
| Source N deleted mid-statement | `engram.ErrNotFound` on the rerun | gone, deleted by the other transaction; reply `remember: store unavailable` | none gains an edge. Unreachable in practice (D3) |
| Any other error (outage, cancelled context) | the error, no rerun | stored without edges; reply `remember: store unavailable` | none gains an edge |

A soft-forgotten candidate is never a target (`!c.Forgotten`, `remember.go:270`). A superseded
candidate can be auto-linked today, and still can. A pinned target is never deleted by the sweep,
but a hard `forget` can delete it, and then it takes the "deleted during attempt 1" branch.
`LinkEntities`, the dedup path, `mergeDuplicate` and `applySupersedes` are unchanged.

### D8. The fakes and the handler do not change

`mock.MemStore.Link` (`mock/memstore.go:136`) holds the store mutex for the whole call and cannot
race a delete. `mock.FakeStore.LinkEdgesErr` already scripts a `Link` failure, and
`TestDoRememberLinkErrorIsSanitized` uses it. `insertMemory` keeps mapping a `Link` error to
`remember: store unavailable`. The fix shows up there only because `Link` now returns nil in the
race.

### D9. Tests

- `TestEntityNotFound` (`neo4j/store_test.go`, unit): an `EntityNotFound` wrapped twice is true.
  A `ClientError.Statement.SyntaxError`, a `TransientError.Transaction.DeadlockDetected`, a plain
  error whose text is the code, and nil are all false.
- `TestStoreLinkSkipsATargetDeletedMidStatement` (`neo4j/graph_integration_test.go`, integration):
  100 rounds against `Delete` and 100 against `DeleteIfStale`. Each round has a source S, a
  target G that is deleted, and a target K that stays. `Link(S, [G, K])` is released together with
  the delete of G, with a 0 to 2 ms head start that alternates sides. Every round: `Link` returns
  nil and the delete succeeds. After all rounds, each S has exactly one `LINKS` edge, and it
  points to its K. No G exists. The rows come from `staleRows`, two hours old with a one-hour
  cutoff, so a running `engramd` never sweeps them. They are removed by exact id. On today's
  `Link` it fails in about 60 of 100 rounds per the issue's measurement. Step 1 of the plan runs
  it red first, which also shows the calls overlapped (measured: 76 and 44 of 100). It deletes one
  target per round, so it cannot tell a bound of three from targets plus two.
- `TestStoreLinkHealsASweepPass` (`neo4j/graph_integration_test.go`, integration, added in review):
  60 rounds of one source, five stale targets and one kept target. `Link` races `DeleteIfStale`
  called back to back over the five, as the sweep does. Every `Link` returns nil, every delete
  succeeds, and each source keeps exactly one edge, to its kept target. Red 29 of 60 against a
  bound of three, 0 of 60 after. It is the guard of the bound.
- `TestStoreLinkSourceDeletedMidStatement` (`neo4j/graph_integration_test.go`, integration, added
  in review): 60 rounds of `Link` from a source to one target, raced against `Delete` of the
  source. Every result is nil or `engram.ErrNotFound`. It logs, and does not assert, whether any
  round hit the deleted source.
- `TestDoRememberInvalidTypeEchoCapped` and `TestDoForgetInvalidModeEchoCapped` (`mcp/`, unit):
  a 100 000-byte ASCII value gives exactly 32 runes quoted. 40 × `語` gives 32 runes, unescaped.
  `reference` / `nuke` give the message unchanged.
- `TestDoForgetNotFoundHidesStoreText` (`mcp/forget_test.go`, unit): `PinErr` set to
  `pin "missing": memory not found`, wrapped as Neo4j wraps it. The reply is exactly
  `forget "missing": memory not found`, and `errors.Is` matches `engram.ErrNotFound`. A second
  case with a 256-byte id and mode `hard` checks that the id is quoted whole.
- The `remember` requirement in `specs/write-race-safety` needs no new handler test, because the
  handler does not change. It is proved by composition: the race test (`Link` returns nil), the
  existing `TestDoRememberAutoLinkAtThreshold` and `TestDoRememberSupersedesProcedural` (a nil
  `Link` gives the new id and applies `supersedes`), and `TestDoRememberLinkErrorIsSanitized` with
  `TestDoRememberRetriedCorrectionIdempotent` (a failing `Link` and the retry that heals it).

## Risks / Trade-offs

- [`Link` cannot heal a pass that deletes more targets than it has attempts] → The bound is the
  number of targets plus two, so each failed attempt consumes one deleted node and the loop ends
  clean. `TestStoreLinkHealsASweepPass` proves it against `DeleteIfStale` called back to back over
  five targets. If it still ended on `EntityNotFound`, the reply is `remember: store unavailable`
  and a retry heals it.
- [The integration tests are the only proof that the rerun heals the race, and CI does not run them]
  → `TestEntityNotFound` keeps the classifier in CI. `CONTRIBUTING.md` names the race test next to
  `TestStoreWriterNeverAcknowledgesADeletedRow` to rerun whenever the Neo4j image changes.
- [A Neo4j upgrade could reclassify `EntityNotFound`, or report it under another code] → The race
  test turns red and the classifier test does not. A `TransientError` reclassification would be
  retried by the driver anyway.
- [A passing race test does not show that the calls overlapped] → Step 1 runs it against today's
  `Link`, where it must fail. A red run shows overlap.
- [Silent cut at 32 runes] → Only invalid values are cut. The message still names the valid set.
- [The `forget` message changes for agents that parsed the store's wording] → No tool description,
  doc or test outside `mcp/` quotes it (grep of the repo outside `openspec/changes/archive` and the
  M-plans). `errors.Is` callers are unaffected.

## Migration Plan

None. No schema, data or configuration change. Rolling back is reverting the commit.

## Open Questions

Closed by Franco on 2026-12-01.

1. **A, B or C for #40?** Answer: A, the bounded rerun in `(*Store).Link`. B, a lock-first `Link`,
   removes the race but adds a lock order across up to 69 nodes, which can deadlock. C,
   best-effort links in the handler, silently loses explicit links during a real outage.
2. **`linkAttempts = 3`, no backoff?** Answer: three attempts, no backoff (D1).
   Franco answered 'three attempts, no backoff' on 2026-12-01. The branch review of the same day
   refuted the claim that answer rested on: a probe raced `Link` against `DeleteIfStale` called back
   to back over the link targets, as the sweep does, and `Link` still failed in 39 of 60 rounds at 5
   targets. The bound was changed to the number of targets plus two, still with no backoff, which the
   same probe showed at 0 of 60. This departs from the letter of his answer and is reported to him.
3. **Keep D5, the `forget` not-found rewrite, in this PR?** Answer: yes, it stays in this PR
   (task 2.3 and the second requirement of `tool-error-text`).
