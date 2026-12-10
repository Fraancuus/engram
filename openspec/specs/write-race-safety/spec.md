# write-race-safety Specification

## Purpose
What a store writer and the `remember` and `recall` handlers do when the memory they write was deleted under them, so that no write is lost or acknowledged falsely.

## Requirements

### Requirement: A writer reports a row that is gone
On the Neo4j store, `Reinforce`, `Pin` and `SetForgotten` MUST return `engram.ErrNotFound` when the
memory does not exist once their write has taken effect, including when it was deleted while they
waited for its lock. They MUST NOT return nil for a memory that is gone. Each query MUST stay
parameterized.

#### Scenario: Unknown id
- **WHEN** `Reinforce`, `Pin` or `SetForgotten` is called with an id no memory has
- **THEN** it returns an error that `errors.Is` matches to `engram.ErrNotFound`

#### Scenario: No acknowledged write is lost, over many rounds
- **WHEN** `Reinforce` races `DeleteIfStale`, and `Pin` races `DeleteIfStale`, each on fresh stale memories and released together, round after round
- **THEN** every round ends in one of two states and both occur: the writer returns nil, `DeleteIfStale` returns false and the memory exists with the write applied; or the writer returns `engram.ErrNotFound`, `DeleteIfStale` returns true and the memory is gone

### Requirement: remember keeps the content when its dedup target is gone
When `remember` selects a dedup target and `Reinforce` on it returns `engram.ErrNotFound`, the
handler MUST store the incoming content as a new memory through its normal insert path, MUST answer
with the new id and `deduped: false`, and MUST apply `supersedes` as for any insert. It MUST NOT try
another dedup candidate. Any other `Reinforce` error MUST still answer `remember: store unavailable`
without storing the content.

#### Scenario: Target gone, content stored
- **WHEN** a `remember` scores 0.97 against a live memory, and that memory is deleted before the reinforce
- **THEN** a new memory holding the content is stored, the reply has `deduped: false` and the new id, and recall returns the new memory

#### Scenario: Target gone on a correction
- **WHEN** a semantic `remember` with `supersedes: [old]` dedups into its own earlier insert, and that insert is deleted before the reinforce
- **THEN** a new memory holding the content is stored, `old` is superseded, and the reply's `superseded` names it

#### Scenario: Target gone beside a second live candidate
- **WHEN** a `remember` scores 0.97 against one memory and 0.96 against another, and the first is deleted before the reinforce
- **THEN** a new memory holding the content is stored with `deduped: false`, and the second memory is not reinforced

#### Scenario: Target present
- **WHEN** a `remember` scores exactly 0.95 against a live memory that still exists
- **THEN** it dedups into that memory as before, and the content is carried by that memory

#### Scenario: Reinforce fails for another reason
- **WHEN** `Reinforce` on the dedup target returns an error that is not `engram.ErrNotFound`
- **THEN** the reply is the error `remember: store unavailable`, no memory is stored, and the content is not retrievable because the store refused the write

### Requirement: recall tolerates a hit that was deleted
When `Reinforce` on a recalled hit returns `engram.ErrNotFound`, `recall` MUST skip that hit's
reinforcement and neighbour propagation without logging at error level, and MUST still return the
hit. Any other reinforce error MUST be logged at error level and skipped, as before. Result order
MUST NOT change.

#### Scenario: Hit deleted before its reinforce, at fixed virtual time
- **WHEN** at virtual time T recall returns three hits and `Reinforce` on the second returns `engram.ErrNotFound`
- **THEN** all three hits are returned in the same order, no error-level record is logged, and `PropagateReinforce` is not called for the second

#### Scenario: Every hit deleted
- **WHEN** `Reinforce` returns `engram.ErrNotFound` for every hit of a recall
- **THEN** the hits are returned, no error-level record is logged, and no propagation runs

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

### Requirement: Link skips a target in another namespace
`Link`, on the Neo4j store and on `MemStore`, MUST skip a target whose namespace differs from the source's, as it skips a target that does not exist: it MUST return nil, create no edge for that target, and still create the edges to the other targets of the call. Its query MUST stay parameterized.

#### Scenario: One target in another namespace
- **WHEN** `Link` from a source in namespace a names one target in namespace a and one in namespace b
- **THEN** it returns nil, the source has a `LINKS` edge to the first and none to the second
