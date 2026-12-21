## ADDED Requirements

### Requirement: A skill save requires YAML frontmatter

A public save, a private save, and an applied promote SHALL read `SKILL.md` and SHALL refuse the write unless the file starts with YAML frontmatter. The frontmatter SHALL be a YAML mapping whose `name` and `description` are non-empty strings. A folded `description` SHALL be accepted. The refusal SHALL happen before the skills checkout, the private store, or `~/.agents/skills` changes. c3po SHALL NOT insert or rewrite the frontmatter. Preview promote SHALL still print the diff when the file lacks frontmatter, and SHALL NOT write.

#### Scenario: A save without frontmatter writes nothing

- **WHEN** the operator saves a public or private skill whose `SKILL.md` starts with Markdown and has no frontmatter
- **THEN** the save SHALL fail
- **AND** the skills checkout, the private store, and `~/.agents/skills` SHALL stay as they were

#### Scenario: A save with name and description is stored

- **WHEN** the operator saves a skill whose `SKILL.md` starts with YAML frontmatter holding a non-empty `name` and `description`
- **THEN** the stored `SKILL.md` SHALL be the bytes that were saved
