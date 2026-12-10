## Decisions

- **The version is `version.String()`**: the semantic version plus `+<commit>` when the build stamped one, so two installs of the same version from different commits differ.
- **Stale is derived** by comparing with the c3po that answers the question, which for tesseract is the installed binary. Never stored.
- **A resume records the binary that resumed.** A grok resume reopens the row and starts the new process under the running binary, so it takes the running version.
- **Existing rows** get `''`, which is never the running version, so every Session opened before this build shows stale once it is installed. That is true: they run the older harness.
