## Context

`c3po skills` is the only skill write. A public skill is a directory in the skills checkout. A private skill is one `SKILL.md` in nebula s3. Grok Build, and the other agents, load `~/.agents/skills/<name>/SKILL.md`. That directory currently holds only the Omarchy skills.

## Goals / Non-Goals

**Goals:**
- Publish a derived discovery copy after each skill write, and on an explicit sync.
- Keep the checkout and the s3 object as the only sources of truth.
- Refuse an agent, and lock the discovery directory inside a confined Session.

**Non-Goals:**
- Choosing a project `.agents` folder per skill. No skill record names one, and a public checkout must not hardcode a machine path.
- Replacing the plugin install.

## Decisions

- The discovery root is `~/.agents/skills`, from `os.UserHomeDir`. Tests set `HOME`.
- A published directory contains the skill files and an empty marker `.c3po-agents`. Sync deletes only directories that hold that marker.
- An existing unmarked directory with the same name is left untouched and the publish fails, so an Omarchy skill is never overwritten.
- A public publish copies the skill directory. A private publish writes one `SKILL.md`.
- A failed publish does not roll back the store write. The caller sees the publish error.
- `sync` requires `--repo` so the public names come from the checkout r2d2 already keeps.

## Risks / Trade-offs

- A session already running does not reload skills until it restarts.
- `~/.agents` is gitignored in the home repository, so the derived copies are not a second git source.
