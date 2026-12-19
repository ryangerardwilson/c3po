## Why

Books and music now live in nebula s3. `c3po gdrive` and the Drive screen are unused, and the hourly Drive timer is already off.

## What Changes

- **BREAKING** `c3po gdrive` is not a command. It exits 2 as an unknown command, and `c3po` and `c3po help` no longer list it.
- The `gdrive` package and the Drive screen are deleted.
- Applied migrations that mention `gdrive_sync_entry` and the `google_token` check stay, because an applied migration is not edited.
- Version: major. `c3po gdrive` used to succeed and now fails.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `scout`: `gdrive` is not an app, and Drive sync state is no longer a live requirement.
- `tui`: a resumed screen list no longer names `gdrive`.
- `notify`: the gdrive timer no longer writes a notify unit.

## Impact

- Deletes `gdrive/` and drops the command from scout, usage, README, and AGENTS.md.
