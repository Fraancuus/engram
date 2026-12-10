# Retrospective: link-namespace-guard

The date is 2026-12-10, written after the merge (backfilled). Scale: 3 tasks, 1 modified capability, 1 requirement added.

## What went well

- **The fix was one `AND` in the query.** A cross-namespace target falls out of the `MATCH` like a missing one, so the retry loop and the parameters did not change.
- **The integration run caught a fixture** (`TestStoreCountsScopeEitherEndpoint`) that relied on the old behaviour.
- **The review caught a vacuous test** the green run could not show.

## What went wrong

- **A test became vacuous silently.** `TestM2ScopedRecallExcludesCrossNamespaceLink` still passed once `Link` stopped writing its cross-namespace edge, so the `Neighbors` scope filter was untested until the review.
- **The implementer skipped the superspec artifacts.** It used `openspec archive -y` directly; the archive held four artifacts until this backfill.

## Lessons to promote

Proposals, not yet applied.

1. A behaviour change that removes a write path can make tests vacuous that depended on that path. Grep the tests that use the old behaviour and make each still able to fail.
2. Briefs must name all superspec artifacts, not only the archive step.
3. A fixture that needs a now-forbidden state should seed it directly, not through the public API.

## Left open

- None. Existing cross-namespace edges were removed from the local dev store by hand; `Neighbors` still filters by scope for any others.
