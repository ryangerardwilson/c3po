## 1. Scope

- [x] 1.1 `spawnRefusal` checks `--writable` paths against the parent's writable set and leases against the parent's leases, and no longer checks the child's agent state
- [x] 1.2 A `--writable` path that overlaps another agent's state is refused as `spawn_scope`
- [x] 1.3 `adopt-harness-runtime` "Child sessions are created by the broker", its scenario, and its design say the same

## 2. Check

- [x] 2.1 Tests: a Claude or Grok parent asking for `--writable /etc`, `--writable` of another repo, a lease it does not hold, or `~/.grok` for a Claude child is refused with no child; a Grok Session spawns Claude, whose child writes `~/.claude` and cannot read or write `~/.grok`, while the Grok parent still cannot read `~/.claude`; a Claude Session spawns Grok on the same terms (`env -u SQLX_ENGINE GOWORK=off go test ./harness/`)
- [x] 2.2 `openspec validate a-child-may-be-another-agent --strict`
- [x] 2.3 `c3po version bump minor`
