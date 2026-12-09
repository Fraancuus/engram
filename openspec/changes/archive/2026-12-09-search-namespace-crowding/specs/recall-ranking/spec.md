## ADDED Requirements

### Requirement: A namespace filter does not starve the vector search
`(*neo4j.Store).Search` MUST return min(k, n) rows when the requested namespaces hold n matching rows
within a bounded candidate window, however many closer rows other namespaces hold. It MUST widen the
candidate count while fewer than k rows pass the filter and the index returned a full set, and MUST
stop at 10,000 candidates.

#### Scenario: Small namespace next to a large one
- **WHEN** one namespace holds 200 rows closer to the query than the 3 rows of another, and `Search` is called for the small one with k 5
- **THEN** it returns the 3 rows of the small namespace

#### Scenario: Namespace with fewer rows than k in a small store
- **WHEN** the index holds fewer rows than the first candidate count
- **THEN** `Search` runs one query and returns the matching rows
