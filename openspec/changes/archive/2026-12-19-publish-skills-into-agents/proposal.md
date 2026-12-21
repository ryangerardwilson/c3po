## Why

Agents discover skills from `~/.agents/skills`. A public skill reaches an agent only after a plugin install, and a private skill stays in nebula s3, which an agent cannot read. The home, Wiom, and ADE context skills are private, so a session starts without them. Agents must not edit skill files. The stores r2d2 skills writes stay the source of truth.

## What Changes

- After a public or private save, remove, rename, or applied promote, c3po writes a derived copy of that skill under `~/.agents/skills/<name>/`. The copy holds the skill files and a marker that c3po owns the directory.
- `c3po skills sync --repo <checkout>` rebuilds those copies from the public checkout and the private store, and removes a marked copy whose skill is gone. It leaves every unmarked directory in `~/.agents/skills` alone.
- A name that already exists in `~/.agents/skills` without the marker is refused. Nothing in that directory is overwritten.
- An agent caller is refused sync, as it is refused every other skills command.
- A confined Session cannot write `~/.agents/skills`.
- The public checkout and the private object stay the source of truth. The `.agents` copy is derived and is rewritten from those stores.

## Capabilities

### New Capabilities

- `skills`: c3po publishes each public and private skill into `~/.agents/skills` so agents can discover it, and a confined Session cannot change that copy.

### Modified Capabilities

- `harness-runtime`: `~/.agents/skills` is a locked path for Claude Code, Codex, and Grok Build.

## Impact

- `skills/`: publish and sync, called from save, remove, rename, and promote.
- `harness/profile.go`: lock `~/.agents/skills` for each agent.
- Version: minor, from 8.0.0 to 8.1.0. Existing skill writes still succeed; they also publish the discovery copy.
- r2d2 skills calls the new sync when a list opens. That screen change is r2d2 `publish-skills-into-agents`.

## Non-goals

- Skill text is not edited.
- Plugin refresh for Grok Build, Claude Code, and Codex stays as it is.
- Project checkouts do not receive a `.agents` directory. `~/.agents/skills` is the folder every agent scans from the home directory.
- Agents still cannot run `c3po skills`.
