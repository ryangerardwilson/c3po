## Why

Antigravity skips a skill whose `SKILL.md` has no YAML frontmatter. `c3po skills save` currently writes whatever file it is given, so a skill can be stored in a form Antigravity cannot parse. r2d2 skills saves through this write path.

## What Changes

- A public or private save, and an applied promote, refuse a `SKILL.md` that does not start with YAML frontmatter whose `name` and `description` are non-empty.
- The refusal happens before the checkout, the private store, or `~/.agents/skills` changes.
- A refused save writes nothing.

## Capabilities

### Modified Capabilities

- `skills`: save and applied promote require YAML frontmatter on `SKILL.md`.

## Impact

- `skills`: check frontmatter before a save or an applied promote.
- Version: minor, from 9.0.0 to 9.1.0. A save that used to succeed now fails when `SKILL.md` has no frontmatter.

## Non-goals

- Rename, remove, list, get, and sync stay as they are.
- c3po does not insert or rewrite frontmatter.
- Existing stored skills are not rewritten by this change.
