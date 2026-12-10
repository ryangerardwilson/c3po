## Decisions

- **Derived, never stored.** The inbox count is messages to the peer whose receipt has no `read_at`; running assignments are assignment children whose parent is the peer's open Session and whose `ended_at` is NULL.
- **Outside Sessions only**, like every peer command: tesseract and the operator call it.
- **JSON is the contract** tesseract reads; the text form is for the operator.
