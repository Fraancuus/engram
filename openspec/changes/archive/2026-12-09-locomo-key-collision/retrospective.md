# Retrospective: locomo-key-collision

The date is 2026-12-09. Scale: 3 tasks, 1 requirement, 1 new scenario.

## What went well

- The pinned-file proof ran as a throwaway test and printed only `Stats`.
- Red was shown on an assertion before the fix.

## What went wrong

- The "two bad keys" row is order-dependent on old code, so its red is chance, not guaranteed.
- A shell edit script hung the first time and left the test file unchanged; the Edit tool was the reliable route.

## Lessons to promote

None.

## Left open

None.
