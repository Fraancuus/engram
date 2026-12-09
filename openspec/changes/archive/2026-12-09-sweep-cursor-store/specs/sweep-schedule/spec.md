## MODIFIED Requirements

### Requirement: First pass after the first delay
`Sweeper.Run(ctx, firstDelay, claim, save)` MUST make its first attempt once `firstDelay` has elapsed,
then one per interval. A pass runs only when `claim` grants it; a nil `claim` always
grants and starts at the front. A zero `firstDelay` MUST attempt at once. `Run` MUST return when `ctx` is cancelled, while
waiting for the first delay or a tick. `cmd/engramd` MUST use a first delay of one minute, an
interval of one hour and a window of 24 hours, and MUST name all three in its startup log.

#### Scenario: Delay boundary at fixed virtual time
- **WHEN** `Run` starts at virtual schedule time S with a first delay of one minute, an interval of one hour and a nil claim
- **THEN** no pass has run at S plus one minute minus one nanosecond, exactly one has run at S plus one minute, and exactly two at S plus one minute plus one hour

#### Scenario: Zero first delay
- **WHEN** `Run` starts with a first delay of zero and a nil claim
- **THEN** one pass completes before any schedule time elapses

#### Scenario: Cancelled during the first delay
- **WHEN** `ctx` is cancelled 30 seconds into a one-minute first delay
- **THEN** `Run` returns, the claim was never asked, no pass has run and `Stats()` is the zero value

#### Scenario: Cancelled between passes
- **WHEN** `ctx` is cancelled after the first pass and before the next tick
- **THEN** `Run` returns and exactly one pass has run

#### Scenario: Every attempt asks for the claim
- **WHEN** `Run` starts at virtual schedule time S with a first delay of one minute, and the claim is denied at the first attempt and granted at the second
- **THEN** at S plus one minute the claim was asked once and no pass has run, and at S plus one minute plus one hour it was asked twice and exactly one pass has run

#### Scenario: engramd names its schedule
- **WHEN** `engramd` starts
- **THEN** its startup log line names the first delay of one minute, the interval of one hour and the window of 24 hours

#### Scenario: A session longer than the first delay
- **WHEN** `engramd` has served for more than one minute, its first attempt was granted and its pass completed without error, and `memory_stats` is called
- **THEN** `sweep.last_run_at` is an RFC 3339 timestamp

#### Scenario: A session whose claim was denied
- **WHEN** `engramd` has served for more than one minute, another process swept the same store less than 24 hours earlier, and `memory_stats` is called
- **THEN** `sweep.last_run_at` is null and both counts are 0

### Requirement: A granted attempt walks the backlog page by page
After a granted claim, the attempt MUST read candidates a page per pass with the same `now`, each page starting after the last id of the one before, until a page is shorter than the batch or 24 passes have run. A page that prunes nothing MUST NOT end the walk. Its cursor is stored as in "The cursor travels through the claim and save". `Stats()` MUST record the attempt once; a failed first pass records nothing.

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
- **THEN** the first runs 24 passes, prunes 240 and saves the last id it read, and the second starts after it, runs 7 passes, prunes 60 and saves empty

#### Scenario: More than 24 pages of survivors ahead
- **WHEN** with a batch of 10 the first 300 candidates by id have R above the floor, followed by 100 below it, and two attempts are granted in turn, the second by a new `Sweeper` over the same claim and save
- **THEN** the first runs 24 passes and prunes 0, and the second starts after the 240th id, prunes 100 and leaves the 300 survivors

#### Scenario: A reset cursor starts at the front
- **WHEN** an attempt has reached a short page and saved empty, and a further attempt is granted
- **THEN** its first read has an empty cursor

#### Scenario: A later pass fails
- **WHEN** with a batch of 2 the first pass prunes 2 rows and the second pass fails
- **THEN** the attempt runs two passes, records `LastPruned` 2, and logs exactly one error-level record

## ADDED Requirements

### Requirement: The cursor travels through the claim and save
A granted attempt MUST start after the cursor its claim returned. An attempt that stops at the bound MUST give `save` the last id it reached; one that reaches a short page MUST give it empty. A failed `save` MUST be logged once at error level and MUST NOT fail the attempt or change what `Stats()` records. A cancelled attempt MUST NOT call `save`. With a nil `claim` or `save` nothing is stored. `Sweeper` MUST keep no cursor itself.

#### Scenario: A nil claim starts at the front
- **WHEN** attempts run with a nil claim and a backlog deeper than the bound
- **THEN** every attempt starts with an empty cursor and `save` is not called

#### Scenario: A failed save
- **WHEN** a granted attempt prunes rows and `save` returns an error
- **THEN** exactly one error-level record is logged, `Stats()` records the attempt with its prunes, and the next claim returns the older stored cursor

#### Scenario: Cancelled before the save
- **WHEN** `ctx` is cancelled during a granted attempt
- **THEN** `save` is not called and no error-level record is logged
