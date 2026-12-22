# Design: Broker clippy and Wayland socket resolution

## Broker forwarding

- Export `clippy.CopyOp = "clippy"`, matching `pass.MapOp = "passmap"`.
- `clippy.Run` reads `brokerwire.Socket()` (`C3PO_BROKER`). Unconfined super sessions only set `C3PO_SUPER_BROKER` and continue running `wl-copy` locally.
- Local validation (`help`, `version`, interactive terminal with no args, payload read, empty refusal) runs before contacting the broker so exit codes and usage text stay identical.
- The text travels in `brokerwire.Request.Stdin` and never in `Args`. On transport failure, `c3po clippy` prints the broker error on stderr and exits 1 without printing the text.

## Live Wayland socket discovery

- `clippy.ResolveWaylandDisplay(env []string) (string, bool)` inspects `WAYLAND_DISPLAY` and `XDG_RUNTIME_DIR`.
- A socket path is considered live when `os.Stat` reports `os.ModeSocket` and a short `net.DialTimeout("unix", path, 200*time.Millisecond)` connects cleanly (then closes immediately).
- If `WAYLAND_DISPLAY` is set and live, it is kept as-is.
- Otherwise, `XDG_RUNTIME_DIR/wayland-*` entries (sorted, skipping `*.lock`) are checked and the first live socket's basename is returned.
- If no live socket exists in `XDG_RUNTIME_DIR`, `ResolveWaylandDisplay` returns `("", false)` and leaves `env` unchanged so fake `wl-copy` tests using synthetic `WAYLAND_DISPLAY` values are unaffected.
