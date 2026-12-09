# Retrospective: sweep-candidate-paging

The date is 2026-12-09. Scale: 5 tasks, 2 modified capabilities, 12 scenarios.

## What went well

- **The issue's numbers reproduced exactly** on `main`'s `tick` with a fake that honours a limit (1 read, 0 pruned, 110 left; 24, 24, 85), so the red state was the reported bug and not a stand-in.
- **The id keyset needed no schema change and no decay change.** `memory_id` is already unique, so the order is total.
- **The eval comparison was cheap**: the eval batch is `store.Len()`, so the single page held everything and the output matched `main`'s.

## What went wrong

- **A tool guard refused compound shell lines** (git plus other commands, heredocs) in a worktree-isolated session; files went through the editor tools and git calls ran one at a time.
- **The reach limit is argued, not measured.** No real store with many past-grace survivors was available.

## Lessons to promote

Proposals, not yet applied.

1. A change that moves a port signature lists every implementer (`neo4j`, `mock`, test fakes) in its proposal Impact; `go vet ./...` with and without `-tags integration` finds them.
2. A pager over a store the loop deletes from uses a keyset on a unique key, never an offset.

## Left open

- A cursor persisted in Neo4j, if processes restart often enough that the in-process cursor rarely reaches past the front (design D4).
