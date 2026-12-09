# Brainstorm: locomo-key-collision

Issue #46. `sessionKeys` in `eval/locomo/locomo.go` stores `session_<n>` and `session_<n>_date_time` values by the parsed number. `session_01` and `session_1` both parse to 1 and Go's random map order keeps one, so the loaded conversation is not deterministic for such a file. The pinned `locomo10.json` has no such keys, so nothing published changes.

## Options

1. **Refuse a repeated number with an error** naming the conversation and both keys. Chosen: the issue asks for it, and a dataset that needs both keys is not one this loader may guess about.
2. Keep the lexically first key. Rejected: silent data loss.

## Also

A bad key among several (a number too large for `int`) gave a different error each run, again from map order. Visit keys sorted so one file always gives one error.

## Out of scope

Scoring, arms, `eval/`, `eval/baseline.json`, `results/`, and any new benchmark run. The pinned file must load to exactly the same `Stats`.
