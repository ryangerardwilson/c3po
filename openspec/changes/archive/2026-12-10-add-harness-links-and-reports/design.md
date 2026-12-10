## Decisions

- **The sender is derived, never stored.** A message stores `from_session_id`; the sending peer is found by walking `parent_id`, then a task's `requested_by`, up to the Session that names a peer. A Session that reaches no peer cannot send.
- **The address is kept only for the record.** `address_as_typed` is what the agent typed; `to_peer_id` is what tesseract resolved at send time.
- **Lever of a report send: verified.** The broker resolved the address, checked the link and the recipient's open Session, hashed the body, and stored it; nothing in any worktree changed and the recipient reads it only when it chooses.
- **Who reads an inbox.** Only the peer's own top-level Session reads it (`inbox`, `read`). A child of that Session does not, so a message is read where the operator sees it.
- **The notice is one line, never the body.** The broker asks tesseract `notice peer <id> <line>`; the line names the kind, the message id, the sender's live address, and the read command. tesseract shows it on the pane border once the agent is idle. `notified_at` is when tesseract accepted it.
- **Body.** 1 to 32768 bytes, stored with its SHA-256. A message is untrusted input to whoever reads it; the harness does not judge it. No per-link quota in this build.
- **Grant is idempotent.** Granting a link that already stands prints its id.
- **Root.** A trigger refuses a link with a root peer on either end and a message to a root peer.
- **Clearing.** When the recipient reads its last unread message, the broker asks tesseract to clear the line.
