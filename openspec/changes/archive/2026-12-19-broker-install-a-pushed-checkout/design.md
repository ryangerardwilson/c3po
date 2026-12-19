## Context

Theme apply already runs outside the sandbox: the broker copies the Session's `theme/` and runs `tesseract apply theme` as the operator. Install is the same shape. The checkout listed under `[[task]]` is the only install source, and only after that checkout is clean and `HEAD` is `origin/main`.

## Goals / Non-Goals

**Goals:**
- A confined Session can install a landed, pushed `[[task]]` checkout without gaining write access to live install paths.
- Claude, Codex, and Grok start from the real binary, not a mise shim or wrapper.
- A requester can repair a finished task from a diff in its own scratch.
- The tmux socket stays outside the Session.

**Non-Goals:**
- Do not open the sandbox, and do not make live install paths writable.
- Do not give the Session the tmux socket, and do not let a Session run `tesseract resolve` or `tesseract ensure root`.
- Do not install a dirty checkout, a checkout whose `HEAD` is not `origin/main`, or a repo that is not listed under `[[task]]`.
- Do not restart the display watcher, tmux restore, or the Slack timer.

## Decisions

- Install runs `bash <checkout>/install.sh from <checkout>` with the operator's environment, minus the Session markers. For every checkout the broker also sets `TM_INSTALL_ACTIVATE_SYSTEMD=0` and `TESSERACT_INSTALL_LOGIN_THEME=0`. Those variables are ignored by an installer that does not read them, and they keep a tesseract install from restarting live units or the login theme.
- The Step action is `run`, the same action theme apply records. A new `harness_step` action would need a schema rebuild and is not required for the command.
- The installed version is printed from `~/.local/bin/<checkout name> version` when that command exists, after `install.sh` returns.
- A mise candidate is a path under `mise/shims`, a symlink whose target is named `mise`, or a script whose first 512 bytes invoke `mise`.

## Risks / Trade-offs

- The first install of this change still needs a normal shell, because the installed broker does not yet have `c3po harness install`.
- An installer that writes outside the usual paths still runs as the operator. The gate is the clean pushed `[[task]]` checkout, not a review of the installer's writes.
