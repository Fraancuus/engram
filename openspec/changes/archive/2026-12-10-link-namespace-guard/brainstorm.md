## Design Summary

Issue #43: `(*Store).Link` matched its source and targets by id only, so `remember` with explicit `links` could create a `LINKS` edge into another namespace, and an unscoped recall then followed it. Found by the security review of #40 and #41.

Backfilled on 2026-12-10, after the merge of PR #57; the options below are the ones weighed before the change was built.

Chosen: skip a target whose namespace differs from the source's, as `Link` already skips a missing one. The owner (Franco) chose this option.

## Alternatives Considered

### Alternative 1: Skip silently with `AND b.namespace = a.namespace` (chosen)
- **Approach**: the filter in the `Link` query; a cross-namespace target falls out of the `MATCH` like a missing one.
- **Pros**: no API change, no new error path, same behaviour as a missing target.
- **Why chosen**: smallest change that makes the namespace a boundary for writes.

### Alternative 2: Reject with an error
- **Cons**: needs a way to tell "missing" from "in another namespace", and the reply then leaks that the id exists elsewhere; changes the `Link` contract and `remember` replies.
- **Why not chosen**: more surface and an information leak.

### Alternative 3: Leave as is and close the issue
- **Cons**: namespaces stop being a boundary for graph expansion.
- **Why not chosen**: defeats the purpose of namespaces.

## Agreed Approach

Alternative 1, in `neo4j/store.go` and in `mock/memstore.go` for parity.

## Key Decisions

- Out of scope: migrating cross-namespace edges that exist already (`Neighbors` keeps its scope filter), and an error variant.

## Open Questions

None.
