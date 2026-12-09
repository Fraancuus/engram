# integration-test-hygiene Specification

## Purpose
What an integration test run leaves in the shared dev store, and what keeps the ids and namespaces the tests generate unique, so repeated runs never change the store or mask a regression.

## Requirements

### Requirement: An integration run leaves the store as it found it
Each integration test SHALL delete, when it ends, the memories it wrote, by exact id or exact namespace, and the entities it created that no memory mentions. It MUST NOT delete a row it did not write.

#### Scenario: A full run changes no count
- **WHEN** the integration suite of `neo4j`, `mcp`, `sweep` and `cmd/engramd` runs against a store with the schema applied
- **THEN** the counts of `:Memory`, `:Entity`, `:OpsState` and relationships are the same before and after

#### Scenario: A test that fails still cleans up
- **WHEN** a test stops with `t.Fatalf` after writing rows
- **THEN** those rows are deleted by its cleanup

#### Scenario: An entity another memory mentions stays
- **WHEN** a test links a memory to an entity that a memory of another test also mentions
- **THEN** the cleanup keeps the entity

### Requirement: Test ids are unique within a run
The ids and namespaces integration tests generate SHALL differ from each other within one run, including on a platform whose clock returns the same nanosecond twice.

#### Scenario: Ids made back to back
- **WHEN** a test asks for many ids in a tight loop
- **THEN** no two are equal
