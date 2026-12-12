## ADDED Requirements

### Requirement: A Session lists runs on its worktree's origin or a task repo

`gh run list` and `gh pr list` MAY carry `-R <owner/name>` or `--repo <owner/name>`, once, without a number. The broker SHALL resolve that slug as it does for every other `gh` shape: it MUST equal, ignoring case, the `git remote get-url origin` slug of the Session's worktree or of a repo listed under `[[task]]` in the harness config, the broker SHALL pass that origin as git spells it after `--repo`, never the agent's string, and it MUST refuse any other slug, naming the harness config, without starting `gh`. A `run list` or `pr list` without `-R` SHALL run as before, in the Session's worktree against its own origin, with no `--repo`.

`run list`, and no other shape, MAY also carry each of these once:
- `--workflow <name>`, where the name is one argument of letters, digits, `.`, `_`, and `-` that does not start with `-`.
- `--branch <name>`, where the name is one argument of letters, digits, `.`, `_`, `-`, and `/` that does not start with `-`.
- `--commit <sha>`, where the sha is 7 to 40 hexadecimal digits.

The broker SHALL put the accepted filters on the `gh` command line it composes, after `--repo` when there is one and after `--limit`. A filter on any other shape, `run view` and `run watch` among them, a filter given twice or with any other value, and every other flag, `--json`, `--jq`, `--template`, `--status`, `--event`, `--user`, and `--all` among them, MUST be refused without starting `gh`. Each list SHALL be an executed run Step whose lever is verified; each refusal SHALL be a refused run Step.

`~/.config/gh` SHALL stay hidden from the Session, and the broker SHALL keep running `gh`. The harness prompt SHALL say that `gh run list -R <owner/name>` lists runs for the worktree's origin or a `[[task]]` repo, that `--workflow`, `--branch`, and `--commit` narrow that list, and that `run view` and `run watch` take the id from that list and the same `-R`.

#### Scenario: A Session lists the deploy runs of a task repo

- **GIVEN** a Session whose worktree's origin is `self/repo`, and a repo under `[[task]]` whose origin is `git@github.com:Owner/Mono.git`
- **WHEN** it runs `gh run list -R owner/mono --workflow deploy.yml --branch release/next --commit abc1234`
- **THEN** the broker SHALL run `gh run list --repo Owner/Mono --workflow deploy.yml --branch release/next --commit abc1234` in the Session's worktree
- **AND** the run Step SHALL be verified

#### Scenario: Another repository is refused

- **WHEN** a Session runs `gh run list -R other/repo` or `gh pr list -R other/repo`, and `other/repo` is neither its worktree's origin nor a `[[task]]` repo's
- **THEN** the broker SHALL refuse it, saying it is not the origin of this Session's worktree or of a repo under `[[task]]`
- **AND** `gh` MUST NOT be started
- **AND** the run Step SHALL be refused

#### Scenario: A list without -R is unchanged

- **WHEN** a Session runs `gh run list --limit 5`
- **THEN** the broker SHALL run `gh run list --limit 5` in the Session's worktree, with no `--repo`

#### Scenario: A bad filter or another flag is refused

- **WHEN** a Session runs `gh run list --commit xyz1234`, `gh run list --commit abc12`, `gh run list --branch -x`, `gh run list --status success`, `gh pr list --branch next`, or `gh run view 9 --workflow deploy.yml`
- **THEN** the broker SHALL refuse it
- **AND** `gh` MUST NOT be started
