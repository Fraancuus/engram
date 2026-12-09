## MODIFIED Requirements

### Requirement: Memories and questions from the file
`Load` MUST make one memory per dialog turn with content `<speaker> said, "<text>"`, followed by
` and shared <blip_caption>` when the turn has a `blip_caption` key. It MUST read each
`session_<n>_date_time` with layout `3:04 pm on 2 January, 2006` as UTC, MUST sort sessions by time
then number, and MUST keep questions of categories 1 to 4 in file order, skipping category 5. A date key with no session MUST be skipped and counted, not an error. Two `session_<n>` keys, or two `session_<n>_date_time` keys, with the same number MUST be an error naming the conversation and both keys.

#### Scenario: Content without a caption
- **WHEN** a turn is `{"speaker": "Ana", "dia_id": "D1:1", "text": "Hi Ben!"}`
- **THEN** its content is `Ana said, "Hi Ben!"`

#### Scenario: Content with a caption
- **WHEN** the same turn also has `"blip_caption": "a photo of a red kite"` and an `img_url`
- **THEN** its content is `Ana said, "Hi Ben!" and shared a photo of a red kite`

#### Scenario: Dates at fixed times
- **WHEN** session 1 is dated `8:00 pm on 3 March, 2023` and session 2 `8:00 am on 3 March, 2023`
- **THEN** session 2 comes first, at 2023-03-03T08:00:00Z, then session 1 at 2023-03-03T20:00:00Z

#### Scenario: Date key with no session
- **WHEN** a conversation has `session_2_date_time` with an unparseable value and no `session_2`
- **THEN** `Load` returns no error, `Stats.DanglingDates` is 1 and the session count is unchanged

#### Scenario: Unparseable date
- **WHEN** a session's date is `noon, 3 March 2023`
- **THEN** `Load` returns an error naming the conversation and the key

#### Scenario: Category 5 skipped
- **WHEN** a question has category 5 and `adversarial_answer`
- **THEN** it is not among the conversation's questions and `Stats.Category5` counts it

#### Scenario: Duplicate session number
- **WHEN** a conversation has both `session_01` and `session_1`
- **THEN** `Load` returns an error naming the conversation, `session_01` and `session_1`
