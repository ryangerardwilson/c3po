# Remove the harness

## Why
c3po currently owns both the agent harness and the tooling commands. The harness now lives in k2so. Leaving `c3po harness`, `c3po claude`, `c3po codex`, `c3po grok`, and `c3po fork` on c3po would keep two launchers and two installers writing the same dispatchers.

## What
- Remove the harness package and the commands `c3po harness`, `c3po claude`, `c3po codex`, `c3po grok`, and `c3po fork`. Those names become unknown commands.
- `c3po help` lists the tooling apps only.
- `install.sh` no longer writes Omarchy agent dispatchers or the session PATH hook. k2so owns those.
- The README describes c3po as the tooling CLI. k2so is the harness.
- The harness specs leave this repository. Their behavior is k2so's.
- `c3po ast` still forwards sandbox writes to the broker socket named by `C3PO_BROKER`. The sqlite file still holds harness tables, because k2so still records Sessions there.
- The version becomes 9.0.0, because those commands used to succeed.

## Non-goals
- Renaming `C3PO_BROKER`, `C3PO_SESSION`, or the `# c3po shim` marker.
- Moving harness tables out of the c3po sqlite file.
- Changing `c3po ast`, gmail, skills, or the other tools.

## Capabilities
- `scout`
- `harness-runtime`
- `harness-root`
- `harness-peers`
- `harness-cleanup`

## Migration
Callers use `k2so harness`, `k2so claude`, `k2so codex`, `k2so grok`, and `k2so fork`. Bare `claude`, `codex`, and `grok` reach k2so after k2so is installed.
