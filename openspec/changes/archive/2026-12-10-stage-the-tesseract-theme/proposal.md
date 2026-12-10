## Why

A harnessed agent cannot edit `OpenSource/tesseract/theme` and get that edit on screen. `c3po ast` writes only its worktree, and the theme reaches the screen through `~/.config/omarchy/themes/tesseract` and `~/.local/state/omarchy/current/theme`, which the sandbox cannot write. Staging `tesseract apply theme` as a bare argv would not help: run later from the operator's home, it would read the main checkout, not the bytes the agent edited.

`c3po harness watch` and `watch jfdi` are implemented in the broker and written in the help, but `Run` never sends `watch` to the broker, so the command exits as unknown.

## What Changes

- `apply theme` joins the default `[tesseract] stage` list. Inside a Session the broker copies the worktree's `theme/` into the Session's deploy directory and stages `tesseract apply theme <that copy>`. It writes a diff against the installed theme, keeps a copy of both installed themes, prints a sha256 that covers the argv and every staged file, and copies the apply line to the clipboard, as a launcher or desktop stage does.
- `c3po harness tesseract apply --session <id> --expect-hash <hex>` runs that argv outside the Session with the operator's environment. A staged file changed after review changes the hash, and nothing is written.
- `c3po harness watch` reaches the broker beside `inbox` and `read`.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `harness-runtime`: the theme stage and `watch` reaching the broker.

## Impact

- Code: `harness/theme.go`, `harness/tesseract.go`, `harness/profile.go`, `harness/command.go` and `harness/launch.go` help.
- Needs tesseract 2.2.0, which has `tesseract apply theme <dir>`.
- Version: minor, 3.2.0.
