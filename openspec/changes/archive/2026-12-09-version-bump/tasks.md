## 1. Commands

- [x] 1.1 Add `c3po version bump patch|minor|major` and `c3po version check [--root <dir>]`; keep `c3po version` and `c3po --version` printing only the version
- [x] 1.2 Keep the check in one function, `version.Check`, that the command and the harness call
- [x] 1.3 Name bump and check in the `c3po version` help line

## 2. Gates

- [x] 2.1 Build into a temp binary in `install.sh` and install only when its version check passes
- [x] 2.2 Run the check in `c3po harness commit` before `git add -A` and refuse an unmoved constant as a Step
- [x] 2.3 Tag v0.5.0 at f126d07 and bump 0.5.0 to 0.6.0

## 3. Check

- [x] 3.1 Test bump and check in temp git repos, and a harness commit with and without a version file
- [x] 3.2 Make the tests that asserted 0.5.0 follow `version.Version`
- [x] 3.3 Run `GOWORK=off go test ./internal/scout/ ./internal/version/ ./harness/ ./ast/internal/cli/ ./dirt/ ./gmail/internal/desk/ ./slack/`
- [x] 3.4 Validate this change with `openspec validate version-bump --strict --no-interactive` and archive it
