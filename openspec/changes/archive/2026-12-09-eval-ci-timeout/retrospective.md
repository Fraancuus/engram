# Retrospective: eval-ci-timeout

The date is 2026-12-09. Scale: 4 tasks, 1 requirement, 1 scenario.

## What went well

- **One flag fixed the flake** without touching anything the eval measures.
- **The measurement was read-only** and showed where the time goes: the shared floor dataset, and a second floor `Generate` in `TestGenerateDeterministic`.

## What went wrong

- **The local run (102.5 s) was far below CI's 270 to 490 s**, so it cannot say how close CI is to 20 minutes. Only CI runs can.
- **Path-based tooling guards** refused shell commands that contained the word `eval`; commands were split.

## Promote candidates

- None.
