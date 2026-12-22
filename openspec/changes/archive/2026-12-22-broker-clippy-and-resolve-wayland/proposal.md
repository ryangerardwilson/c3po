# Proposal: Broker clippy inside k2so sessions and resolve live Wayland sockets

## Problem

Inside a confined `k2so` harness Session, `WAYLAND_DISPLAY` is stripped and `$XDG_RUNTIME_DIR/wayland-*` sockets are hidden by Landlock so agents cannot read the operator's clipboard or inject Wayland input. Running `c3po clippy` inside a Session invokes `wl-copy` directly inside the sandbox, which fails with `Failed to connect to a Wayland server: No such file or directory`.

Outside a sandbox, `c3po clippy` also fails when `WAYLAND_DISPLAY` is unset or stale (for example after a compositor restart when `/run/user/1000/wayland-1` is live while `wl-copy` defaults to `wayland-0`).

## Outcome

- Inside a confined harness Session (`C3PO_BROKER` set), `c3po clippy` sends non-empty text to the broker via `brokerwire` (`Op: "clippy"`, on `Stdin`) while keeping `help`, `version`, terminal-with-no-args, and empty-text checks local.
- Outside a sandbox (and for callers of `clippy.WLCopy`), `clippy` resolves a live `wayland-*` socket in `XDG_RUNTIME_DIR` when `WAYLAND_DISPLAY` is unset or points to a non-live socket.

## Scope

- `clippy/clip.go`, `clippy/run.go`, `clippy/clip_test.go`, `clippy/clippy_test.go`
- `openspec/specs/clippy/spec.md`
- `README.md`

## Migration impact

Minor version bump (`9.1.2` -> `9.2.0`): adds broker forwarding when `C3PO_BROKER` is set and automatic live Wayland socket discovery without breaking existing callers or CLI contracts.
