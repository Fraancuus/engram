# Retrospective: sweep-cursor-store

The date is 2026-12-09. Scale: 5 tasks, 2 modified capabilities, 6 requirements touched.

## What went well

- **The guard reuses the claim's own time.** `last_run_at = $claimedAt` needs no new field, no schema change and no token: the claim already is the proof of who holds the window.
- **Two mutations gave real red states** (cursor ignored; guard removed) for the end-to-end and the guard tests.
- **The eval needed no work**: it never used the cursor, and a nil claim keeps the old front-start.

## What went wrong

- **The race test proves less than it reads.** It passes without the guard, because the newer holder's save lands after the stale one anyway. The deterministic test carries the proof; the race test is a smoke test.
- **A shared Neo4j made the `:Memory` count move** (575, 305, 583) while another agent ran, so "equal before and after" could not be shown; only the test's own rows could be checked by exact id.
- **A tool guard refused compound shell lines**; files went through the editor tools and a script file.

## Lessons to promote

Proposals, not yet applied.

1. When a store is shared by concurrent agents, record counts only for the rows the test owns (by prefix or exact id), and say so.
2. A concurrency test is not a proof until a mutation of the guarded code makes it fail.

## Left open

- Past-grace survivors on a real store are still unmeasured (#54 "When it matters").
