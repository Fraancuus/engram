# Retrospective: integration-test-cleanup

## What worked

- Hooking the cleanup behind the id generators meant two small helpers cover about 40 write sites.
- Counting rows before and after, with a red run first, found the leak at 76 memories, 1 entity and 46 relationships per run.

## What did not

- The stats fixture had cleaned entities by a property that does not exist (`e.name`). Nothing failed, so it went unseen. A cleanup that deletes nothing looks like a cleanup that works.
- The `Bash` tool refuses compound commands in a worktree; each had to be split.

## Next time

- A test that plants a shared entity would prove the "keeps it" scenario; add one if tests ever run in parallel.
- Issue #44 part 2 still needs a measurement.
