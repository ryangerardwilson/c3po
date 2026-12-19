# gmail Specification

## Purpose
c3po gmail tidy deletes mail that matches each preset spam list, shows one progress bar for the run, and prints a table of messages trashed per preset. c3po gmail tidy audit lists frequent unread senders that are not already on that list.
## Requirements
### Requirement: Tidy deletes configured spam
`c3po gmail tidy` SHALL trash mail that matches each preset's spam senders, minus that preset's spam excludes. It SHALL NOT add a sender, SHALL NOT hardcode a sender, and SHALL NOT classify mail. It SHALL NOT mark mail read. The spam list SHALL stay unchanged. With no spam senders left after excludes, it SHALL trash nothing and SHALL exit 0. The command SHALL print `gmail tidy complete: presets=%d trashed=%d`. Spam cleanup SHALL query only the configured senders. It SHALL NOT query a domain the preset list omits.

#### Scenario: Tidy trashes configured spam
- **WHEN** a preset lists `spam@evil.test` and that sender has a message
- **THEN** that message SHALL be trashed
- **AND** the spam list SHALL stay unchanged
- **AND** the text SHALL contain `gmail tidy complete: presets=`

#### Scenario: An unlisted sender stays
- **WHEN** unread mail is from a sender that is not on the spam list
- **THEN** that mail SHALL stay untrashed
- **AND** cleanup SHALL NOT query a ClickUp domain that the list omits

### Requirement: Tidy audit lists frequent unread senders
`c3po gmail tidy audit` SHALL list unread senders for every preset from `is:unread -in:sent`. The list SHALL be the highest unread count first. Equal counts SHALL be ordered by sender. A sender already covered by that preset's spam list or spam excludes SHALL be omitted. An empty From SHALL be omitted. The command SHALL NOT trash mail and SHALL NOT change the spam list. Each row SHALL name the preset, the sender, and the unread count. The command SHALL print `gmail tidy audit complete: presets=%d senders=%d`.

#### Scenario: The busiest unread sender is first
- **WHEN** one preset has three unread messages from `a@bulk.test` and one from `b@bulk.test`
- **THEN** `a@bulk.test` SHALL appear before `b@bulk.test`
- **AND** the row SHALL show unread 3 for `a@bulk.test`
- **AND** no mail SHALL be trashed

#### Scenario: A listed spam sender is omitted
- **WHEN** the busiest unread sender is already on the spam list
- **THEN** that sender SHALL NOT appear in the audit

### Requirement: Tidy shows one progress bar
`c3po gmail tidy` SHALL draw one block progress bar for the whole run. The bar SHALL advance across every preset's sender groups. On a terminal, that bar SHALL update in place. The bar SHALL NOT name a preset or an email. When the run finishes, the bar line SHALL remain and SHALL show the bar and how many sender groups are done. Tidy SHALL then print a table with one row per preset. Each row SHALL name the preset, the email, and how many messages were trashed. The command SHALL NOT print one line per sender group and SHALL NOT print one bar per preset. The completion line SHALL remain `gmail tidy complete: presets=%d trashed=%d`. With no sender groups, tidy SHALL print no progress bar and SHALL print no table.

#### Scenario: A terminal redraws one line
- **WHEN** tidy cleans more than one preset on a terminal
- **THEN** the progress SHALL be redrawn on one line
- **AND** that line SHALL NOT name an email
- **AND** the output SHALL contain a table row for each preset

#### Scenario: A pipe does not print every group
- **WHEN** tidy cleans presets and stdout is not a terminal
- **THEN** the run SHALL produce one progress line
- **AND** the text SHALL NOT contain `processed group`
- **AND** the text SHALL contain a table header for preset, email, and trashed
- **AND** the text SHALL contain `gmail tidy complete: presets=`

### Requirement: An agent can save a Gmail draft
`c3po gmail <preset> draft` SHALL create one Gmail draft and SHALL NOT send it. Its words SHALL match send: `to`, `subject`, `body` or `body from <path>`, and optional `cc`, `bcc`, and `attach`. An alias and the signature SHALL be handled as send handles them. Stdout SHALL be `draft id=<id> message_id=<id> thread_id=<id>`. `preview draft` SHALL print `side_effects=none` and SHALL NOT create a draft. `draft in editor` SHALL exit 2. A failed create SHALL exit 1 and SHALL NOT print `draft id=`.

#### Scenario: A draft is saved and not sent
- **WHEN** the agent runs `c3po gmail <preset> draft to <alias> subject <subject> body <body>`
- **THEN** Gmail SHALL store one draft and SHALL NOT send a message
- **AND** stdout SHALL be `draft id=<id> message_id=<id> thread_id=<id>`

#### Scenario: Preview creates nothing
- **WHEN** the agent runs `c3po gmail <preset> preview draft to <alias> subject <subject> body <body>`
- **THEN** stdout SHALL contain `side_effects=none`
- **AND** no draft SHALL be created

#### Scenario: Editor mode is rejected
- **WHEN** the agent runs `c3po gmail <preset> draft in editor`
- **THEN** the command SHALL exit 2
- **AND** no draft SHALL be created

### Requirement: A background Gmail run does not wait for a sign-in
When the database has no Gmail token and the leftover JSON token file exists, Gmail SHALL adopt that file. When a sign-in is still required and stdin is not a terminal, `c3po gmail` SHALL fail and SHALL NOT wait for a browser authorization. The same refusal SHALL apply to `c3po gcal`.

#### Scenario: A background tidy fails instead of waiting
- **GIVEN** a preset has no usable token
- **WHEN** `c3po gmail tidy` runs with stdin that is not a terminal
- **THEN** the command SHALL fail
- **AND** it SHALL NOT print a Google sign-in URL

