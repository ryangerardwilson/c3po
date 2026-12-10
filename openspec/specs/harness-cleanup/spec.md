# harness-cleanup Specification

## Purpose
Define how the harness removes ended, unused directories under its own root while keeping live work.
## Requirements
### Requirement: Defunct harness directories are swept when a Session starts
When a top-level harness Session starts, the broker SHALL remove, under its harness root only, what ended and went unused for 30 days, where unused means the later of the recorded end time and the path's modification time is more than 30 days ago. For such an ended Session it SHALL remove the scratch and build directories, SHALL run `git worktree remove` without `--force` on the worktree, and SHALL remove `sessions/<id>/` only when that succeeded. It SHALL remove `root-runs/<id>/` of such an ended root run and `assignments/<message>.log` of such a task whose child Session ended. It MUST NOT remove an open Session's worktree, scratch, or build directory or any path that holds one, any path without a harness record, or any path outside the harness root, and it MUST NOT touch `c3po mess` worktrees. The sweep SHALL be safe to run twice, and a failure SHALL be printed without stopping the launch.

#### Scenario: A clean ended Session goes
- **GIVEN** a Session ended 40 days ago whose directory was last modified 40 days ago and whose worktree is clean
- **WHEN** a harness Session starts
- **THEN** its worktree SHALL be removed with `git worktree remove` and SHALL no longer be listed by git
- **AND** its `sessions/<id>/` directory SHALL be gone

#### Scenario: A worktree with work is kept
- **GIVEN** a Session ended 40 days ago whose worktree has an untracked file
- **WHEN** a harness Session starts
- **THEN** `git worktree remove` SHALL fail and the worktree and `sessions/<id>/` SHALL stay
- **AND** the Session's scratch and build directories SHALL be gone

#### Scenario: Live and recent work stays
- **GIVEN** an open Session, a Session ended 5 days ago, a Session ended 40 days ago whose directory was modified today, and a directory under `sessions/` with no record
- **WHEN** a harness Session starts
- **THEN** each of them SHALL stay whole

#### Scenario: Running twice
- **WHEN** the sweep runs again right after it removed what was defunct
- **THEN** it SHALL remove nothing and SHALL report no failure

#### Scenario: Root runs and task logs
- **GIVEN** a root run that ended 40 days ago, one still running, and a task whose child Session is still open, each with a directory or log last modified 40 days ago
- **WHEN** a harness Session starts
- **THEN** only the ended root run's `root-runs/<id>/` SHALL be gone
- **AND** once the task's child Session has ended 40 days ago, its `assignments/<message>.log` SHALL be gone on the next sweep

