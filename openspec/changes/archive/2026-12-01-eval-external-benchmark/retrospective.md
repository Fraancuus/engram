# Retrospective: eval-external-benchmark

Dates are 2026-11-22 and 2026-12-01. Scale: 44 tasks, 24 requirements, 64 scenarios. The one run gave recall@5 0.523 with no decay, 0.262 with uniform decay and 0.094 with type-aware decay.

## What went well

- **Predictions and verdict rules came before any score.** One prediction was contradicted: P2 (b), type-aware 0.066413 in the 9 to 63 day bucket, above 0.05. It is reported as it is. No setting was changed.
- **The loader self-check and the stop rule caught a data surprise before any arm ran.** The first `-embed` stopped in `Load`, and nothing was scored on bad input.
- **The vector cache kept the run short.** The run itself took 11 s.

## What went wrong

- **The data profile checked one direction only.** Planning counted sessions and their dates but never date keys with no session. The first `-embed` stopped in `Load` on 2026-11-22. The loader rule had been called "fixed before the first run" and had to be amended, with a ruling and a record.
- **The amendment was not carried everywhere.** Four older places in design.md and tasks.md still stated the old rule. The verifier caught them.
- **The embed wall time was not timed.** It was read from file timestamps.
- **TDD order was not strict in `b4ae4b8`.** The rule and its test landed in one commit.
- **A file name collided.** The run's stderr file had the same name as the record of the stopped step, and the record had to be renamed.

## Lessons to promote

Proposals, not yet applied.

1. A data profile checks every key relation in both directions before a loader rule is called fixed.
2. When a rule changes after review, grep the artifacts for every statement of the old rule in the same commit.
3. Time long steps with the command that runs them.
4. Give a stop record its own file name from the start.

## Left open

- The `session_01` / `session_1` collision in the loader.
- The repository's license.
- The result says nothing about type-aware against uniform decay. That needs a benchmark with mixed memory types (v2, not started).
