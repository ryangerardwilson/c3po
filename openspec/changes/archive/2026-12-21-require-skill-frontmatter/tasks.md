## 1. Spec

- [x] 1.1 Write the skills delta and validate `require-skill-frontmatter` with `--strict`

## 2. Write path

- [x] 2.1 Refuse a save or applied promote whose `SKILL.md` lacks YAML frontmatter
- [x] 2.2 Update the skills tests and help text

## 3. Verify

- [x] 3.1 `openspec validate require-skill-frontmatter --strict --no-interactive`
- [x] 3.2 `GOWORK=off go test ./skills`
- [x] 3.3 Archive the change
