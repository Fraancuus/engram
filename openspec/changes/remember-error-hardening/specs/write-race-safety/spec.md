## ADDED Requirements

### Requirement: Link skips a target deleted during its statement
On the Neo4j store, `Link` MUST skip a target that is deleted while its statement runs, as it skips
a target that is absent when the statement starts: it MUST return nil and create the edges to the
targets that still exist. It MUST return `engram.ErrNotFound` when the source is gone, and any other
error as before. It MUST run its statement at most the number of link targets plus two times in all,
and its query MUST stay parameterized.

#### Scenario: Target deleted during the statement, over many rounds
- **WHEN** `Link` from a fresh source to two targets is released together with a delete of one of them, 100 rounds against `Delete` and 100 against `DeleteIfStale`, with a head start that alternates sides
- **THEN** every `Link` returns nil, every delete succeeds, no deleted target exists, and each source has exactly one `LINKS` edge, to the target that stayed

#### Scenario: A sweep pass deletes several targets back to back
- **WHEN** `Link` from a fresh source to five stale targets and one kept target is released together with `DeleteIfStale` called back to back over the five, as the sweep does, 60 rounds
- **THEN** every `Link` returns nil, every delete succeeds, no deleted target exists, and each source has exactly one `LINKS` edge, to its kept target

#### Scenario: Source deleted during the statement
- **WHEN** `Link` from a fresh source to one target is released together with a `Delete` of the source, 60 rounds with a head start that alternates sides
- **THEN** every `Link` returns nil or an error that `errors.Is` matches to `engram.ErrNotFound`, never a raw `EntityNotFound`, and every delete succeeds

#### Scenario: Target absent before the statement
- **WHEN** `Link` names a target that no memory has
- **THEN** it returns nil and creates no edge for it

#### Scenario: Source gone
- **WHEN** `Link` is called with a source that no memory has
- **THEN** it returns an error that `errors.Is` matches to `engram.ErrNotFound`

#### Scenario: Only EntityNotFound is rerun
- **WHEN** the statement fails with a `Neo4jError` whose code is not `Neo.ClientError.Statement.EntityNotFound`, or with an error that is not a `Neo4jError` but whose text is that code
- **THEN** `Link` does not rerun the statement and returns the error wrapped with the source id

### Requirement: remember answers with its id when a link target is deleted
When `remember` stores a new memory and a target of its auto-links or explicit links is deleted
while `Link` runs, the handler MUST answer with the new id and `deduped: false`, and MUST apply
`supersedes`. When `Link` still returns an error, the handler MUST answer
`remember: store unavailable` as before, with no store detail.

#### Scenario: Link target deleted during the write
- **WHEN** a semantic `remember` with `supersedes: [old]` auto-links to a candidate scoring 0.93, and that candidate is deleted while `Link` runs
- **THEN** the reply has the new id, `deduped: false` and `superseded: [old]`, recall returns the new memory, and the deleted candidate has no edge

#### Scenario: Link still fails
- **WHEN** `Link` returns an error after its reruns, or the store is down while it runs
- **THEN** the reply is `remember: store unavailable` and contains no store detail; the content is stored and retrievable without its links, and `supersedes` is not applied until the same call is retried, which dedups onto the stored memory
