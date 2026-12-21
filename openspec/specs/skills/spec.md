# skills Specification

## Purpose
TBD - created by archiving change publish-skills-into-agents. Update Purpose after archive.
## Requirements
### Requirement: A skill write publishes a discovery copy under the home agents folder

The source of truth for a public skill SHALL stay the skills checkout. The source of truth for a private skill SHALL stay `s3://skills/private/<name>/SKILL.md`. After a successful public or private save, remove, or rename, and after an applied promote, c3po SHALL update the derived copy at `~/.agents/skills/<name>/`. A public copy SHALL hold the skill directory's files. A private copy SHALL hold that skill's one `SKILL.md`. Each published directory SHALL hold the marker `.c3po-agents`. A remove SHALL delete the marked directory. A rename SHALL publish the new name and remove the old marked directory. The copy SHALL NOT be read back as the source of a later write.

When `~/.agents/skills/<name>` already exists and does not hold the marker, the publish MUST fail and MUST NOT change that directory. The store write SHALL stay. An agent caller MUST be refused, and nothing under `~/.agents/skills` SHALL change.

#### Scenario: A private save becomes discoverable

- **GIVEN** no `~/.agents/skills/notes` exists
- **WHEN** the operator saves the private skill `notes`
- **THEN** `~/.agents/skills/notes/SKILL.md` SHALL hold the same bytes as the stored skill
- **AND** `~/.agents/skills/notes/.c3po-agents` SHALL exist

#### Scenario: An unmarked directory is not overwritten

- **GIVEN** `~/.agents/skills/notes` exists and does not hold `.c3po-agents`
- **WHEN** the operator saves the private skill `notes`
- **THEN** the save SHALL fail
- **AND** `~/.agents/skills/notes` SHALL keep its previous bytes

#### Scenario: An agent cannot publish a skill

- **GIVEN** `C3PO_ACTOR=agent`
- **WHEN** the caller saves a private skill
- **THEN** the command SHALL be refused
- **AND** `~/.agents/skills` SHALL be unchanged

### Requirement: Sync rebuilds the discovery copies from the stores

`c3po skills sync --repo <checkout>` SHALL publish every public skill in that checkout and every private skill, and SHALL remove a marked directory whose name is in neither store. It SHALL NOT change an unmarked directory. `--repo` SHALL name the skills checkout. An agent caller MUST be refused.

#### Scenario: Sync publishes the stored skills and drops a stale copy

- **GIVEN** the checkout holds public skill `coding`, the private store holds `root`, and `~/.agents/skills/old` holds the marker
- **WHEN** the operator runs `c3po skills sync --repo <checkout>`
- **THEN** `~/.agents/skills/coding/SKILL.md` and `~/.agents/skills/root/SKILL.md` SHALL match those stores
- **AND** `~/.agents/skills/old` SHALL be gone

### Requirement: A skill save requires YAML frontmatter

A public save, a private save, and an applied promote SHALL read `SKILL.md` and SHALL refuse the write unless the file starts with YAML frontmatter. The frontmatter SHALL be a YAML mapping whose `name` and `description` are non-empty strings. A folded `description` SHALL be accepted. The refusal SHALL happen before the skills checkout, the private store, or `~/.agents/skills` changes. c3po SHALL NOT insert or rewrite the frontmatter. Preview promote SHALL still print the diff when the file lacks frontmatter, and SHALL NOT write.

#### Scenario: A save without frontmatter writes nothing

- **WHEN** the operator saves a public or private skill whose `SKILL.md` starts with Markdown and has no frontmatter
- **THEN** the save SHALL fail
- **AND** the skills checkout, the private store, and `~/.agents/skills` SHALL stay as they were

#### Scenario: A save with name and description is stored

- **WHEN** the operator saves a skill whose `SKILL.md` starts with YAML frontmatter holding a non-empty `name` and `description`
- **THEN** the stored `SKILL.md` SHALL be the bytes that were saved

