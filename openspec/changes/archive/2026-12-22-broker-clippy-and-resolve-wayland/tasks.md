# Tasks

- [x] 1.1 Export `clippy.CopyOp` and `clippy.ResolveWaylandDisplay` in `clippy/clip.go`, and use live Wayland socket resolution in `WLCopy.Copy`
- [x] 1.2 Forward non-empty copies to `C3PO_BROKER` via `brokerwire.Call` in `clippy/run.go`
- [x] 1.3 Add unit tests in `clippy/clip_test.go` and `clippy/clippy_test.go` covering live Wayland socket discovery, stale `WAYLAND_DISPLAY` replacement, lock-file filtering, and broker forwarding
- [x] 1.4 Update `README.md` to note brokered `c3po clippy` inside k2so sessions
- [x] 1.5 Run `openspec validate broker-clippy-and-resolve-wayland --strict --no-interactive` and `GOWORK=off go test ./...`
