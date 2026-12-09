## Why

`sessionKeys` keeps one of `session_01` and `session_1` at random (issue #46). No effect on the pinned file today; it matters if the pin changes.

## What Changes

- `sessionKeys` visits keys in sorted order and returns an error naming the conversation and both keys when two keys of one kind parse to the same number.
- A bad key among several now gives the same error on every run.

## Capabilities

### New Capabilities
None.

### Modified Capabilities
- `eval-external-check`: requirement "Memories and questions from the file" gains the duplicate-key refusal.

## Impact

`eval/locomo/locomo.go`, `eval/locomo/locomo_test.go`. Out of scope: scoring, arms, eval, baseline, `results/`.
