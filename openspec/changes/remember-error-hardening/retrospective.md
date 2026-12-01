# Retrospective: remember-error-hardening

The date is 2026-12-01. Scale: 13 tasks, 4 requirements, 13 scenarios.

## What went well

- **The race tests were red first, with counts.** Against the old code, `TestStoreLinkSkipsATargetDeletedMidStatement` failed in 76 of 100 rounds (`Delete`) and 44 of 100 (`DeleteIfStale`). After the fix it failed in 0 of 100.
- **The skeptic's probe caught a false claim before merge.** It raced `Link` against deletes called back to back, as the sweep does, and three attempts failed in 39 of 60 rounds.
- **The verifier caught a test row that did not test what its name said.** The row `invalid bytes` held a valid character.

## What went wrong

- **The design called three attempts enough from reasoning alone.** It never probed the sweep's back-to-back deletes. Franco was asked to rule on that premise, and the ruling had to be reversed after the branch review.
- **The first race test could not guard the bound.** It deleted one target per round, so it passed at three attempts. A second test, `TestStoreLinkHealsASweepPass`, was needed.
- **A polluted local store failed an unrelated test during verification.** 641 leftover test rows made `TestStoreSearch` fail. The cleanup deleted them by id pattern, not by exact id as task 5.2 said.
- **A test row named "invalid bytes" held a valid character.** `"ÿ"` is U+00FF, valid UTF-8, so the case design D4 measured had no test.

## Lessons to promote

Proposals, not yet applied.

1. Derive a retry bound from what can change between attempts, and prove it with a test that needs the last attempt.
2. A question put to Franco says which of its premises are measured and which are argued.
3. Integration tests delete the rows they write.
4. Check a test row's name against its bytes.

## Left open

- #43: an explicit link can cross namespaces.
- #44: integration tests leave rows behind until `TestStoreSearch` fails.
- #45: `./eval` can hit the 10-minute timeout on CI.
- #46: the LoCoMo loader key collision.
