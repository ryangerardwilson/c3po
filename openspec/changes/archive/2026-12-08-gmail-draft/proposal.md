## Why

An agent that finishes an email can only send it. Saving it in Gmail, so a person can read it and send it, is not a command.

## What Changes

- `c3po gmail <preset> draft` creates one Gmail draft and does not send it. The words match send: `to`, `subject`, and `body` or `body from <path>`, with optional `cc`, `bcc`, and `attach`.
- A contact alias resolves the same way, and the signature file is appended the same way.
- Stdout is `draft id=<id> message_id=<id> thread_id=<id>`.
- `c3po gmail <preset> preview draft` prints the draft and creates nothing. `draft in editor` exits 2.
- The usage feature is `gmail draft`.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `gmail`: add the draft command.

## Impact

- Specs: `openspec/specs/gmail/spec.md`
- Code: `gmail/`, `internal/usage/`
- Docs: `AGENTS.md`
- Migration: none. Existing tokens already include `gmail.modify`, which can create a draft. The source version stays 0.5.0.
