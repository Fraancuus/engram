## REMOVED Requirements

### Requirement: A granted attempt drains the backlog
**Reason**: Its drain stopped on a pass that pruned nothing, so a full batch of above-floor survivors ended the attempt (issue #48). The scenario "A pass that prunes nothing ends the attempt" is now false.
**Migration**: Replaced by "A granted attempt walks the backlog page by page".

## ADDED Requirements

### Requirement: A granted attempt walks the backlog page by page
After a granted claim, the attempt MUST read candidates a page per pass with the same `now`, each page starting after the last id of the one before, until a page is shorter than the batch or 24 passes have run. A page that prunes nothing MUST NOT end the walk. An attempt that stops at the bound MUST leave its cursor for the next granted attempt; one that reaches a short page MUST reset it. `Stats()` MUST record the attempt once; a failed first pass records nothing.

#### Scenario: Full pages stop at the bound
- **WHEN** at virtual time T every page holds a full batch of 2 candidates whose R is just below the floor, and the store ignores the cursor
- **THEN** the attempt runs 24 passes and records `LastPruned` 48 with `LastRunAt` T

#### Scenario: A short page ends the attempt
- **WHEN** with a batch of 2 a pass reads one candidate below the floor
- **THEN** the attempt runs one pass and records `LastPruned` 1

#### Scenario: A page of survivors does not end the attempt
- **WHEN** with a batch of 10 the first 10 candidates by id have R above the floor, followed by 100 below it
- **THEN** the attempt runs 12 passes (the last page empty), records `LastPruned` 100, and 10 rows remain

#### Scenario: Survivors fill the page just short
- **WHEN** with a batch of 10 the first 9 candidates by id have R above the floor, followed by 100 below it
- **THEN** the attempt runs 11 passes, records `LastPruned` 100, and 9 rows remain

#### Scenario: Survivors on every page
- **WHEN** with a batch of 10 every other candidate by id has R above the floor, 200 candidates in all
- **THEN** the attempt runs 21 passes and records `LastPruned` 100

#### Scenario: Page size equals the backlog
- **WHEN** with a batch of 10 there are exactly 20 candidates, the first 10 survivors
- **THEN** the attempt runs 3 passes, the last page empty, and records `LastPruned` 10

#### Scenario: Nothing past grace
- **WHEN** the store has no candidate
- **THEN** the attempt runs one pass and records `LastPruned` 0 with `LastRunAt` T

#### Scenario: A backlog deeper than the bound
- **WHEN** with a batch of 10 there are 300 candidates below the floor and two attempts are granted in turn
- **THEN** the first runs 24 passes and prunes 240, and the second resumes after the last id the first read, runs 7 passes, prunes 60 and resets the cursor

#### Scenario: More than 24 pages of survivors ahead
- **WHEN** with a batch of 10 the first 300 candidates by id have R above the floor, followed by 100 below it, and two attempts are granted in turn
- **THEN** the first runs 24 passes and prunes 0, and the second resumes after the 240th id, prunes 100 and leaves the 300 survivors

#### Scenario: A reset cursor starts at the front
- **WHEN** an attempt has reached a short page and a further attempt is granted
- **THEN** its first read has an empty cursor

#### Scenario: A later pass fails
- **WHEN** with a batch of 2 the first pass prunes 2 rows and the second pass fails
- **THEN** the attempt runs two passes, records `LastPruned` 2, and logs exactly one error-level record
