# Retrospective: sweep-daily-claim

The date is 2026-12-01. Scale: 16 tasks, 8 requirements, 27 scenarios.

## What went well

- **The planner probed before designing.** It measured claim exclusivity, the red state without the lock write, the missing constraint and the clock zone. The probes caught the `.UTC()` requirement and a throughput loss that the 2026-11-15 proposal had missed.
- **Every question put to Franco said which premises were measured.**
- **Two real processes confirmed the claim end to end.**
- **The verifier caught that "quiet cancellation" was only half true.** A delete or claim in flight when the cancel landed still logged an Error. Two tests that cancel inside the call now guard it.

## What went wrong

- **The brainstorm and proposal were 16 days old and three merges behind** when this change started.
- **Cancellation inside the drain was missed by the plan.** Review caught it, then the verifier caught it again for calls in flight.
- **A reviewer's `/tmp` resolved to `C:\tmp` on Windows** and left files beside the user's own.
- **A stray background `golangci-lint` blocked lint runs for minutes.**

## Lessons to promote

Proposals, not yet applied.

1. A plan more than a merge old is re-checked against the code before design.
2. Every new loop that does I/O states how it stops on cancellation, including a call already in flight, and has a test that cancels inside the call.
3. Scratch paths in briefs name the session scratchpad, never `/tmp`.

## Left open

- #44: integration tests leave rows behind (153 to 229 `:Memory` rows during this change).
- #48: `PruneCandidates` returns unordered candidates.
