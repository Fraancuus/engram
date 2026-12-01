# tool-error-text Specification

## Purpose
What the MCP tools echo back in an error: an invalid input value is quoted at most 32 runes, and a missing memory is reported without store wording.

## Requirements

### Requirement: An invalid type or mode is quoted at most 32 runes
`remember` MUST quote at most the first 32 runes of an invalid `type` in its error, and `forget` at
most the first 32 runes of an invalid `mode`. The rest of each message MUST NOT change, and a value
of 32 runes or fewer MUST read exactly as before. The value MUST be rejected before any embed or
store call.

#### Scenario: Long ASCII value
- **WHEN** `remember` gets a `type` of 100 000 ASCII bytes, or `forget` a `mode` of 100 000 ASCII bytes
- **THEN** the error is `invalid type "<first 32 bytes>": want episodic, semantic, or procedural`, or `invalid mode "<first 32 bytes>": want soft, hard, pin, or supersede`, and no store call runs, so no content is stored

#### Scenario: Multi-byte value
- **WHEN** the `type` or the `mode` is 40 repetitions of `語`
- **THEN** the quoted value holds the first 32 runes, unescaped and valid UTF-8

#### Scenario: Short wrong value
- **WHEN** the `type` is `reference`, or the `mode` is `nuke`
- **THEN** the error is `invalid type "reference": want episodic, semantic, or procedural`, or `invalid mode "nuke": want soft, hard, pin, or supersede`

### Requirement: forget reports a missing memory without store text
When the store reports `engram.ErrNotFound`, `forget` MUST answer `forget "<id>": memory not found`,
built from `engram.ErrNotFound` and not from the store's error. `errors.Is` MUST match the reply to
`engram.ErrNotFound`. The id MUST be quoted whole, since it is bounded to 256 bytes before use.

#### Scenario: Store wording dropped
- **WHEN** `forget` with mode `pin` gets `pin "missing": memory not found` from the store, wrapping `engram.ErrNotFound`
- **THEN** the reply is exactly `forget "missing": memory not found`, and `errors.Is` matches it to `engram.ErrNotFound`

#### Scenario: Id at its bound
- **WHEN** `forget` with mode `hard` names a 256-byte id that the store reports as not found
- **THEN** the reply quotes the whole id followed by `: memory not found`
