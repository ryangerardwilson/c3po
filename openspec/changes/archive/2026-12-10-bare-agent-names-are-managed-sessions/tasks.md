## 1. Entry

- [x] 1.1 `c3po harness dispatchers [<dir>]` writes the account dispatchers, marked as c3po shims, for each installed agent; `install.sh` runs it when Omarchy's account helper exists
- [x] 1.2 `withAccount` sets `CLAUDE_CONFIG_DIR`, `CODEX_HOME`, or `GROK_HOME` and the Omarchy pin from `omarchy-agent-account-home` when unset, before the program is looked up; an account home is the agent's writable state in the sandbox, with its settings files locked
- [x] 1.3 `agentBinary` and `tesseractBinary` skip Omarchy's dispatcher directory as well as shims and account wrappers

## 2. Placement

- [x] 2.1 Desk: `PaneSession` (`tesseract resolve session`), `Manage`, `StampPane`, `StartSession`
- [x] 2.2 `Launcher.Start`: root check (tmux session `root` and the pane's process an ancestor), then the confined-child branch, then outside tmux, then manage, then the confined launch

## 3. Root

- [x] 3.1 Root Session: root peer stamped when missing, Session row with no worktree made, a child of a live root Session on the same peer, broker limited to peer commands through `C3PO_ROOT_BROKER`, agent unconfined with the operator's environment and the root-session prompt
- [x] 3.2 Migration 23: a top-level Session may name a root peer

## 4. Check

- [x] 4.1 Tests: work session managed and confined, a refused manage, root unconfined and recorded with a stamped peer, a root agent's bare name is root again, a root pane this process is not in is refused, outside tmux makes a managed session, a confined child stays confined, the account is set before the program is chosen, the dispatcher script, the OCR tesseract is never called, migration 23 (`env -u SQLX_ENGINE GOWORK=off go test ./harness/ ./internal/sqlxdb/`)
- [x] 4.2 `openspec validate bare-agent-names-are-managed-sessions --strict`
- [x] 4.3 `c3po version bump major`
