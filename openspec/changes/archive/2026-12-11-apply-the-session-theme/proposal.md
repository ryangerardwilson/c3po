## Why

A harnessed agent can edit `theme/` in a tesseract worktree but cannot get the edit on screen. `tesseract apply theme` in a Session only stages, and the operator must run `c3po harness tesseract apply` outside every Session. That gate exists because an agent must not approve its own stage. It fits a staged command that can do more than copy theme files: `apply desktop` renders Hypr binds, the launcher stage writes an executable script, and a staged `gh` merge changes a remote. A theme is not that. `tesseract apply theme` copies regular files onto `~/.config/omarchy/themes/tesseract` and, while tesseract is the live theme, `~/.local/state/omarchy/current/theme`. Then it reloads a wallpaper already on screen with `background setInstant`. It runs no `install.sh`, no `omarchy theme set`, and nothing from the theme.

## What Changes

- **BREAKING**: inside a Session, `tesseract apply theme` no longer stages. The broker already runs outside the sandbox. It copies the worktree's `theme/` with the same checks, writes the same diff, and keeps the same backup. Then, in the same request, it runs `tesseract apply theme <that copy>` outside the sandbox with the operator's environment. It prints what was written and where the backup is kept, with no operator apply line and nothing on the clipboard. The step records the sha256 over the argv and every copied file. A failed apply puts back every file it touched and says the previous theme is left.
- The in-session command still names no directory. The sandbox is not widened.
- `c3po harness tesseract apply` refuses a theme stage left by an older c3po. It still refuses inside a Session. Desktop, launcher, and `gh` stages still wait for the operator.
- Outside a Session, `tesseract apply theme [<dir>]` is unchanged.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `harness-runtime`: the broker applies the worktree's theme instead of staging it.

## Impact

- Code: `harness/theme.go`, `harness/tesseract.go`, `harness/command.go` and `harness/launch.go` help, `README.md`.
- Tesseract is unchanged.
- Version: major, 4.0.0. A caller that expected only a stage line now gets a live write.
