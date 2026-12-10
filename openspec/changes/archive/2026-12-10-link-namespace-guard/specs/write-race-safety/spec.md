## ADDED Requirements

### Requirement: Link skips a target in another namespace
`Link`, on the Neo4j store and on `MemStore`, MUST skip a target whose namespace differs from the source's, as it skips a target that does not exist: it MUST return nil, create no edge for that target, and still create the edges to the other targets of the call. Its query MUST stay parameterized.

#### Scenario: One target in another namespace
- **WHEN** `Link` from a source in namespace a names one target in namespace a and one in namespace b
- **THEN** it returns nil, the source has a `LINKS` edge to the first and none to the second
