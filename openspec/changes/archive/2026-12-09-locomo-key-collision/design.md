## Context

`sessionKeys` loops over a map and writes `turnsByN[n]` / `dateByN[n]`. Two keys with one parsed number overwrite each other in map order.

## Goals / Non-Goals

- Goal: refuse a repeated number, deterministic errors.
- Non-goal: any change to what a valid file loads to.

## Decisions

- **D1. Sorted key walk with a `first key per kind+n` map.** One loop, one extra map; the error names the first sorted key and the second. Alternative: a post-pass over the maps; rejected, it cannot name both keys.
- **D2. Error text** `conversation <id>: keys <a> and <b> are the same session number`, in the style of the neighbouring loader errors.

## Risks / Trade-offs

- [A future pinned file with such keys now fails to load] -> intended; the loader self-check names the cause.

## Migration Plan

None. The pinned file loads to the same `Stats` (checked, see verify.md).

## Open Questions

None.
