## Context

c3po skills is the write path for public and private skills. Antigravity discovers the published copy and requires YAML frontmatter.

## Decisions

- Check `SKILL.md` in save and in applied promote, before any store write.
- Accept a YAML mapping with non-empty string `name` and `description`, including a folded description.
- Do not rewrite the file. The caller supplies the frontmatter.
- Preview promote still prints the diff. Only `--apply` refuses a file without frontmatter.

## Risks

- Existing tests that save a bare Markdown body must use frontmatter.
