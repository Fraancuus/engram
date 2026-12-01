## Design Summary

Two bugs filed after #39, closed by one small PR. Franco ruled the direction of both in the brief.
The brainstorm was written from that brief and the code. No interactive session was run, because
the questions were already ruled.

**#40: `remember` reports `store unavailable` although the memory was stored.** `insertMemory`
(`mcp/remember.go:236`) calls `Put`, then `LinkEntities`, then `Link`. `(*Store).Link`
(`neo4j/store.go:250`) is one `MATCH ... CALL { UNWIND ... MATCH (b) ... MERGE (a)-[:LINKS]->(b) }`
statement. A target that is gone when the statement starts does not match and is skipped, as the
doc comment promises. A target deleted while the statement runs is different. The statement has
matched it, the delete commits, and the `MERGE` then fails with
`Neo.ClientError.Statement.EntityNotFound`. The issue measured this in about 60 of 100 overlapping
rounds, against both the hard `Delete` and the sweep's `DeleteIfStale`. The handler returns
`remember: store unavailable`. By then `Put` has committed, so the memory exists, and `supersedes`
was not applied.

What the code shows:

- The driver does not retry this error. `ExecuteQuery` runs a managed write transaction, which
  retries only what `Neo4jError.IsRetriable` accepts: a `TransientError` classification, two
  cluster codes, and `AuthorizationExpired`
  (`neo4j-go-driver/v5@v5.28.5/neo4j/db/errors.go:149-166`,
  `neo4j/internal/retry/state.go:86`, `134-148`). `EntityNotFound` is a `ClientError`.
- The adapter can recognise it. The error comes back as `*neo4j.Neo4jError`, unchanged by
  `errorutil.WrapError` (`neo4j/internal/errorutil/errors.go:54-91`). It survives
  `CombineErrors`, which wraps with `%w` (`errors.go:44-52`). So
  `errors.As(err, &ne) && ne.Code == "Neo.ClientError.Statement.EntityNotFound"` works.
  `neo4j/store.go` classifies no driver error today; this is the first.
- A rerun heals it. The failed transaction rolled back. On the rerun the deleted target no longer
  matches, so it is skipped, and `MERGE` makes the rerun idempotent.
- A source deleted mid-statement still surfaces as `engram.ErrNotFound`: on the rerun
  `MATCH (a)` finds nothing, `count(a)` is 0, and the existing code maps that.
- Only statements that create a relationship fail this way. A `SET` on a row deleted under it is
  a silent no-op; that is the #39 finding. So `Supersede` and `PropagateReinforce` do not raise
  it. Of the relationship writers, `LinkEntities` targets `:Entity` nodes, which nothing deletes
  (the only `DETACH DELETE`s are `neo4j/store.go:444` and `:478`, both on `:Memory`). Its source
  is either the memory `Put` just wrote or the dedup target `Reinforce` just refreshed.

**#41: errors echo caller input with no length cap.** `validateRememberScalars`
(`mcp/remember.go:155`) quotes `in.Type` with `%q` before any length bound. `doForget`
(`mcp/forget.go:59`) does the same with `in.Mode`. The fix is `%.32q`: Go truncates the string to
32 runes before quoting. A probe confirmed this on 100 000 ASCII bytes (34-byte result), 40 × `語`
(32 runes, valid UTF-8) and 40 × `\xff` (32 escapes, 130 bytes).

The audit of every other error that crosses the boundary in `mcp/` (`remember.go`, `forget.go`,
`recall.go`, `stats.go`) found one more problem of the same kind. In `forget %q: %w`
(`forget.go:63`) the id is bounded to 256 bytes at line 44, so that echo is fine. But `%w` passes
the store's own text through to the caller. On Neo4j a missing pin reads
`forget "x": pin "x": memory not found`, which carries the adapter's operation label and the id
twice. No driver detail reaches the caller. The branch runs only on `errors.Is(err,
engram.ErrNotFound)`, and both stores build that error from the sentinel (`neo4j/store.go:426`,
`:433`, `:452`). Still, the reply depends on how each adapter happens to word it. `recall` and
`memory_stats` echo no caller input.

## Alternatives Considered

### Alternative A: Retry `Link` in the store adapter on `EntityNotFound` (chosen)
- **Approach**: `(*Store).Link` reruns its statement when the error is `EntityNotFound`, at most 3
  attempts in total. The handler and the MCP contract do not change.
- **Pros**: it delivers what `Link`'s doc comment already promises. It is a few lines in one
  function. It needs no new lock, so it adds no lock order. A real outage still answers
  `remember: store unavailable`.
- **Cons**: it retries the race instead of removing it. Three targets, each deleted during a
  different attempt, still fail. That needs three independent deletes landing inside three
  consecutive statements. (Refuted in review: the sweep deletes targets back to back, and three
  attempts failed 39 of 60 rounds at five targets. The bound became targets plus two; design D1,
  Open Question 2.)
- **Why chosen**: smallest change, no deadlock surface, and no new behaviour beyond the documented
  one.

### Alternative B: Lock-first `Link`
- **Approach**: take each target's write lock with a dummy `SET`/`REMOVE`, as `DeleteIfStale`
  does, then match the targets again and `MERGE` only the ones still there.
- **Pros**: it removes the race rather than retrying it.
- **Cons**: one statement would lock the source and up to 69 targets (5 auto-links + 64 explicit)
  in list order. Two concurrent `remember`s that share targets in a different order deadlock.
  The driver retries a deadlock, at about 2 s each. The first draft of `Reinforce` in #39
  deadlocked against the lock-first delete in exactly this way
  (`openspec/changes/archive/2026-11-22-sweep-delete-recheck/design.md`, D3). It would also need
  its own race test for the lock order.
- **Why not chosen**: more Cypher and a new deadlock surface to fix a race that a rerun already
  heals.

### Alternative C: Best-effort links in the handler
- **Approach**: `insertMemory` logs a failed `Link`, returns the stored id, and still applies
  `supersedes`, as `applySupersedes` already does.
- **Pros**: no store change, and the reply is never false about the content.
- **Cons**: during a real outage the explicit `links` the caller named are silently lost, and the
  caller cannot tell. The `remember` description promises no such thing.
- **Why not chosen**: it trades a false error for a silent loss of data the caller asked for.

## Agreed Approach

Alternative A for #40, `%.32q` for #41, and the `forget` not-found reply built from the sentinel.
Franco recommended A in the brief. The code supports it: the error is recognisable, the driver
does not already retry it, and a rerun skips the deleted target. Franco still has to confirm A
over B and C (Open Question 1).

The eval does not move. It drives `mock.MemStore`, which never races, and never imports `neo4j`.
It never calls `forget` and never sends an invalid type.

## Key Decisions

1. The retry lives in `(*Store).Link`, not in the handler. "A target that does not exist is
   silently skipped" is the store's contract, so the store keeps it.
2. Three attempts in total, with no backoff. By the time `EntityNotFound` arrives, the delete has
   committed, so an immediate rerun no longer sees the target.
3. The error is classified by `errors.As` to `*neo4j.Neo4jError` and an exact `Code` match. No
   string matching.
4. `LinkEntities` stays as it is. Its targets are never deleted. On the insert path its source is
   a row that `Put` wrote a moment ago, with `last_accessed` at now: the sweep cannot select it,
   and nobody else holds its id yet. On the dedup path the source is a row `Reinforce` just
   refreshed. Only a hard `forget` can delete that row, and then the content really is not
   stored, so the error reply is accurate.
5. The fakes need nothing. `mock.MemStore.Link` runs under the store mutex and cannot race.
   `mock.FakeStore.LinkEdgesErr` already scripts a `Link` failure.
6. `invalid type` and `invalid mode` quote at most 32 runes with `%.32q`. A short wrong value reads
   exactly as before.
7. `forget`'s not-found reply wraps `engram.ErrNotFound` itself:
   `forget "<id>": memory not found`. `errors.Is` still matches.

## Open Questions

1. **A, B or C for #40?** Recommended: A.
2. **Three attempts?** Recommended: 3, no backoff. Two is enough for one delete; the third covers a
   second delete landing during the rerun.
3. **Include the `forget` not-found rewrite?** It is outside the two issues' titles but is the same
   kind of leak the #41 audit was asked to find. Recommended: include it. It is one line, and the
   reply no longer depends on the adapter's wording.
