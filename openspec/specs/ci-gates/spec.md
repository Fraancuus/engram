# ci-gates Specification

## Purpose
What the CI test step MUST do so a slow package does not fail a change that did not slow it.

## Requirements

### Requirement: CI test step timeout
The CI test step MUST run `go test` with an explicit `-timeout` of at least 20 minutes, so a package that takes up to 490 s under `-race` does not fail on runner variance.

#### Scenario: The eval package runs slowly
- **WHEN** `./eval` takes 600 s under `-race` on a slow runner
- **THEN** the CI test step passes it, because the timeout is 20 minutes and not Go's 10-minute default
