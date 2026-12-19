package sqlxdb

import (
	"strconv"
	"strings"
	"time"
)

// migration is one versioned change to the c3po database. Migrations run in
// version order. Each runs in one immediate transaction together with its
// schema_migration row, so a migration and its version commit together or not
// at all. Each sql is also safe to apply twice, so an older ledger that lost a
// row cannot damage data.
type migration struct {
	version int
	name    string
	sql     string
}

const migrationTable = "CREATE TABLE IF NOT EXISTS schema_migration (\n" +
	"  version INTEGER PRIMARY KEY,\n" +
	"  name TEXT NOT NULL,\n" +
	"  applied_at INTEGER NOT NULL\n" +
	") STRICT"

// migrations is the c3po schema history. Append only; never edit an applied entry.
func migrations() []migration {
	return []migration{
		{1, "baseline", "" +
			"CREATE TABLE IF NOT EXISTS meta (id INTEGER PRIMARY KEY, key TEXT NOT NULL, value TEXT);\n" +
			"CREATE TABLE IF NOT EXISTS record (id INTEGER PRIMARY KEY, app TEXT NOT NULL, kind TEXT NOT NULL, item_key TEXT NOT NULL, body TEXT NOT NULL);\n" +
			"CREATE TABLE IF NOT EXISTS usage (id INTEGER PRIMARY KEY, feature TEXT NOT NULL, actor TEXT NOT NULL, day TEXT NOT NULL, n INTEGER NOT NULL, ok INTEGER NOT NULL, last INTEGER NOT NULL);\n" +
			"CREATE UNIQUE INDEX IF NOT EXISTS usage_feature_actor_day ON usage(feature, actor, day)"},
		// A record keeps its id across writes. Duplicate keys keep the newest row.
		{2, "record-stable-key", "" +
			"DELETE FROM record WHERE id NOT IN (SELECT MAX(id) FROM record GROUP BY app, kind, item_key);\n" +
			"CREATE UNIQUE INDEX IF NOT EXISTS record_app_kind_key ON record(app, kind, item_key)"},
		// The record key is the one place for an idea id and a topic name.
		{3, "idealake-body-key", "" +
			"UPDATE record SET body = json_remove(body, '$.id') WHERE app = 'idealake' AND kind = 'idea' AND json_valid(body);\n" +
			"UPDATE record SET body = json_remove(body, '$.topic') WHERE app = 'idealake' AND kind = 'topic' AND json_valid(body)"},
		// A Drive sync entry's parent is derived from its relpath.
		{4, "gdrive-state-parent", "" +
			"UPDATE record SET body = json_set(body, '$.entries', " +
			"(SELECT json_group_array(json_remove(value, '$.parent_relpath')) FROM json_each(record.body, '$.entries'))) " +
			"WHERE app = 'gdrive' AND kind = 'state' AND json_valid(body) AND json_type(body, '$.entries') = 'array'"},
		// The record key is the session id; the session body holds screen and workspace.
		{5, "tui-active-copies", "" +
			"UPDATE record SET body = json_remove(body, '$.session_id', '$.screen', '$.cwd') WHERE app = 'tui' AND kind = 'active' AND json_valid(body);\n" +
			"UPDATE record SET body = json_remove(body, '$.id') WHERE app = 'tui' AND kind = 'session' AND json_valid(body)"},
		// schema_migration replaces the app_once ledger. Every app_once entry is
		// one of the versions above.
		{6, "drop-app-once", "DROP TABLE IF EXISTS app_once"},
		// A screen session and its running process become tables. The active
		// row belongs to its session and goes with it. A session record with
		// a bad id or no screen cannot be opened and is not copied. An active
		// record whose session is missing is not copied. args is NULL when the
		// screen noted no args; [] is an explicit empty list.
		{7, "tui-tables", "" +
			"CREATE TABLE IF NOT EXISTS tui_session (\n" +
			"  id TEXT PRIMARY KEY CHECK (length(id) = 36),\n" +
			"  screen TEXT NOT NULL CHECK (screen <> ''),\n" +
			"  cwd TEXT NOT NULL DEFAULT '',\n" +
			"  path TEXT NOT NULL DEFAULT '',\n" +
			"  cursor TEXT NOT NULL DEFAULT '',\n" +
			"  args TEXT CHECK (args IS NULL OR json_type(args) = 'array')\n" +
			") STRICT;\n" +
			"CREATE TABLE IF NOT EXISTS tui_active (\n" +
			"  session_id TEXT PRIMARY KEY REFERENCES tui_session(id) ON DELETE CASCADE,\n" +
			"  pid INTEGER NOT NULL CHECK (pid > 0),\n" +
			"  pid_start INTEGER NOT NULL DEFAULT 0\n" +
			") STRICT;\n" +
			"INSERT OR IGNORE INTO tui_session(id, screen, cwd, path, cursor, args) " +
			"SELECT item_key, json_extract(body, '$.screen'), coalesce(json_extract(body, '$.cwd'), ''), coalesce(json_extract(body, '$.path'), ''), " +
			"coalesce(json_extract(body, '$.cursor'), ''), CASE WHEN json_type(body, '$.args') = 'array' THEN json_extract(body, '$.args') END " +
			"FROM record WHERE app = 'tui' AND kind = 'session' AND json_valid(body) AND length(item_key) = 36 AND coalesce(json_extract(body, '$.screen'), '') <> '';\n" +
			"INSERT OR IGNORE INTO tui_active(session_id, pid, pid_start) " +
			"SELECT item_key, json_extract(body, '$.pid'), coalesce(json_extract(body, '$.pid_start'), 0) " +
			"FROM record WHERE app = 'tui' AND kind = 'active' AND json_valid(body) AND json_extract(body, '$.pid') > 0 AND item_key IN (SELECT id FROM tui_session);\n" +
			"DELETE FROM record WHERE app = 'tui'"},
		// Topics and ideas become tables. Every topic an idea names becomes a
		// topic. The idea id sequence starts past the old next counter, so a
		// removed id is never issued again. An idea record without text or a
		// numeric id cannot be shown and is not copied, and neither can a topic or
		// idea that breaks the length and one-line rules idealake add enforces.
		// model and embedding are NULL together when an idea was stored
		// without an embedding.
		{8, "idealake-tables", "" +
			"CREATE TABLE IF NOT EXISTS idealake_topic (\n" +
			"  id INTEGER PRIMARY KEY,\n" +
			"  name TEXT NOT NULL UNIQUE CHECK (name <> '' AND length(name) <= 80 AND name NOT GLOB '*[' || char(10, 13) || ']*'),\n" +
			"  created_at INTEGER NOT NULL\n" +
			") STRICT;\n" +
			"CREATE TABLE IF NOT EXISTS idealake_idea (\n" +
			"  id INTEGER PRIMARY KEY AUTOINCREMENT,\n" +
			"  topic_id INTEGER NOT NULL REFERENCES idealake_topic(id) ON DELETE RESTRICT,\n" +
			"  text TEXT NOT NULL CHECK (text <> '' AND length(text) <= 300 AND text NOT GLOB '*[' || char(10, 13) || ']*'),\n" +
			"  created_at INTEGER NOT NULL,\n" +
			"  model TEXT,\n" +
			"  embedding TEXT CHECK (embedding IS NULL OR json_type(embedding) = 'array'),\n" +
			"  CHECK ((model IS NULL) = (embedding IS NULL))\n" +
			") STRICT;\n" +
			"CREATE INDEX IF NOT EXISTS idealake_idea_topic ON idealake_idea(topic_id);\n" +
			"INSERT OR IGNORE INTO idealake_topic(name, created_at) " +
			"SELECT item_key, coalesce(unixepoch(json_extract(body, '$.created')), unixepoch()) FROM record " +
			"WHERE app = 'idealake' AND kind = 'topic' AND item_key <> '' AND json_valid(body);\n" +
			"INSERT OR IGNORE INTO idealake_topic(name, created_at) " +
			"SELECT json_extract(body, '$.topic'), min(coalesce(unixepoch(json_extract(body, '$.created')), unixepoch())) FROM record " +
			"WHERE app = 'idealake' AND kind = 'idea' AND json_valid(body) AND coalesce(json_extract(body, '$.topic'), '') <> '' GROUP BY 1;\n" +
			"INSERT OR IGNORE INTO idealake_idea(id, topic_id, text, created_at, model, embedding) " +
			"SELECT CAST(r.item_key AS INTEGER), t.id, json_extract(r.body, '$.text'), coalesce(unixepoch(json_extract(r.body, '$.created')), unixepoch()), " +
			"CASE WHEN json_type(r.body, '$.embedding') = 'array' THEN coalesce(json_extract(r.body, '$.model'), '') END, " +
			"CASE WHEN json_type(r.body, '$.embedding') = 'array' THEN json_extract(r.body, '$.embedding') END " +
			"FROM record r JOIN idealake_topic t ON t.name = json_extract(r.body, '$.topic') " +
			"WHERE r.app = 'idealake' AND r.kind = 'idea' AND json_valid(r.body) AND r.item_key <> '' AND r.item_key NOT GLOB '*[^0-9]*' " +
			"AND coalesce(json_extract(r.body, '$.text'), '') <> '';\n" +
			"INSERT INTO sqlite_sequence(name, seq) SELECT 'idealake_idea', 0 " +
			"WHERE NOT EXISTS (SELECT 1 FROM sqlite_sequence WHERE name = 'idealake_idea');\n" +
			"UPDATE sqlite_sequence SET seq = max(seq, coalesce((SELECT max(id) FROM idealake_idea), 0), " +
			"coalesce((SELECT CAST(body AS INTEGER) FROM record WHERE app = 'idealake' AND kind = 'meta' AND item_key = 'next'), 0)) " +
			"WHERE name = 'idealake_idea';\n" +
			"DELETE FROM record WHERE app = 'idealake'"},
		// A looptab jobs file and a Drive sync entry become rows. A sync entry
		// belongs to one preset and registration from the operator's Drive
		// config. A state record key is <preset>-<registration>. An entry
		// without a relpath or a file or dir kind is not copied, and neither is a
		// jobs file whose name is not the one lowercase word looptab add derives.
		{9, "looptab-gdrive-tables", "" +
			"CREATE TABLE IF NOT EXISTS looptab_file (\n" +
			"  id INTEGER PRIMARY KEY,\n" +
			"  name TEXT NOT NULL UNIQUE CHECK (name <> '' AND name <> '.' AND name = lower(name) AND name NOT GLOB '*[ /' || char(9) || ']*'),\n" +
			"  path TEXT NOT NULL CHECK (path <> '')\n" +
			") STRICT;\n" +
			"CREATE TABLE IF NOT EXISTS gdrive_sync_entry (\n" +
			"  id INTEGER PRIMARY KEY,\n" +
			"  preset TEXT NOT NULL CHECK (preset <> ''),\n" +
			"  registration TEXT NOT NULL CHECK (registration <> ''),\n" +
			"  relpath TEXT NOT NULL CHECK (relpath <> ''),\n" +
			"  kind TEXT NOT NULL CHECK (kind IN ('file', 'dir')),\n" +
			"  drive_id TEXT NOT NULL,\n" +
			"  size INTEGER NOT NULL DEFAULT 0 CHECK (size >= 0),\n" +
			"  mtime_ns INTEGER NOT NULL DEFAULT 0,\n" +
			"  sha1 TEXT NOT NULL DEFAULT '',\n" +
			"  UNIQUE (preset, registration, relpath)\n" +
			") STRICT;\n" +
			"INSERT OR IGNORE INTO looptab_file(name, path) " +
			"SELECT json_extract(f.value, '$.name'), json_extract(f.value, '$.path') FROM record r, json_each(r.body, '$.files') f " +
			"WHERE r.app = 'looptab' AND r.kind = 'files' AND json_valid(r.body) AND coalesce(json_extract(f.value, '$.name'), '') <> '' " +
			"AND coalesce(json_extract(f.value, '$.path'), '') <> '' ORDER BY f.key;\n" +
			gdriveStateMove + ";\n" +
			"DELETE FROM record WHERE app = 'looptab'"},
		// An OAuth token becomes a row keyed by app and account email. Its
		// document stays the google-auth authorized-user JSON, so the same
		// token works with google-auth tools and unknown keys are kept.
		{10, "google-token-table", "" +
			"CREATE TABLE IF NOT EXISTS google_token (\n" +
			"  id INTEGER PRIMARY KEY,\n" +
			"  app TEXT NOT NULL CHECK (app IN ('gmail', 'gcal', 'gdrive')),\n" +
			"  email TEXT NOT NULL CHECK (email <> ''),\n" +
			"  document TEXT NOT NULL CHECK (json_valid(document) AND json_type(document) = 'object'),\n" +
			"  UNIQUE (app, email)\n" +
			") STRICT;\n" + tokenMove},
		// A usage day becomes the number of whole UTC days since 1970-01-01.
		// A usage row keeps its counter rules: a known actor, at least one
		// run, and no more successes than runs. A row that breaks them or
		// whose day is not a YYYY-MM-DD date is not copied.
		{11, "usage-checks", "" +
			"CREATE TABLE usage_v2 (\n" +
			"  id INTEGER PRIMARY KEY,\n" +
			"  feature TEXT NOT NULL CHECK (feature <> ''),\n" +
			"  actor TEXT NOT NULL CHECK (actor IN ('human', 'agent', 'service')),\n" +
			"  day INTEGER NOT NULL CHECK (day >= 0),\n" +
			"  n INTEGER NOT NULL CHECK (n >= 1),\n" +
			"  ok INTEGER NOT NULL CHECK (ok BETWEEN 0 AND n),\n" +
			"  last INTEGER NOT NULL,\n" +
			"  UNIQUE (feature, actor, day)\n" +
			") STRICT;\n" +
			"INSERT OR IGNORE INTO usage_v2(id, feature, actor, day, n, ok, last) SELECT id, feature, actor, " +
			"CASE WHEN typeof(day) = 'integer' THEN day ELSE unixepoch(day) / 86400 END, n, ok, last FROM usage " +
			"WHERE typeof(day) = 'integer' OR (typeof(day) = 'text' AND date(day) = day);\n" +
			"DROP TABLE usage;\n" +
			"ALTER TABLE usage_v2 RENAME TO usage"},
		// A usage batch applies once: the worker records its id in the same
		// transaction as its increments, so a worker that dies before it
		// clears the batch cannot apply it again. Ids older than 30 days are
		// pruned. No backfill: earlier batches are already in usage. Rollback:
		// DROP TABLE usage_batch; the previous binary does not read it.
		{12, "usage-batch", "" +
			"CREATE TABLE IF NOT EXISTS usage_batch (\n" +
			"  id TEXT PRIMARY KEY CHECK (id <> ''),\n" +
			"  applied INTEGER NOT NULL\n" +
			") STRICT"},
		// The harness broker's records: Tasks, Sessions, Steps, Checks,
		// Guards, Errors, Leases, and the last hash the broker recorded
		// for each worktree file. Every row names its Session; harness_
		// keeps the names apart from tui_session. Probability and trust are
		// derived and have no column. Rollback: drop the harness_ tables;
		// the previous binary does not read them.
		{13, "harness-records", harnessTables + harnessRules},
		// A Task records the Session that asked the broker for it with c3po
		// harness task; NULL is a Task the operator started. The table is
		// rebuilt instead of altered so the sql is safe to apply twice: the
		// copy takes requested_by when the column is already there and NULL
		// when it is not. Session rows keep pointing at their Task through
		// the deferred foreign key check. Rollback: the previous binary
		// ignores the column.
		{14, "harness-task-requested-by", harnessTaskRequestedBy},
		// A Step may be a fetch or a rebase, for c3po harness fetch and
		// rebase. The check constraint cannot be altered, so harness_step is
		// rebuilt as version 14 rebuilds harness_task: every row is copied
		// with its id, Checks and Errors keep pointing at their Step through
		// the deferred foreign key check, and the outcome trigger the drop
		// took is made again. Rollback: the previous binary never writes
		// the new actions.
		{15, "harness-step-publish", harnessStepPublish},
		// A peer is a pane of a tesseract-managed session, with an id that
		// carries no meaning. A top-level Session names its peer; a peer has
		// at most one open top-level Session. harness_session is rebuilt as
		// version 14 rebuilds harness_task, and the trigger the drop took is
		// made again after the copy. Rollback: the previous binary ignores
		// harness_peer and the column.
		{16, "harness-peers", harnessPeers},
		// A link is the operator's permission for one peer to message
		// another; a message is a report or a task sent along one, never
		// updated; a receipt is when the recipient's pane was told and when
		// it was read. Rollback: the previous binary ignores the tables.
		{17, "harness-links-and-messages", harnessLinksAndMessages},
		// An assignment ties a task message to the child Session the broker
		// opened for it under the recipient's open Session. Rollback: the
		// previous binary ignores it.
		{18, "harness-assignments", harnessAssignments},
		// A Session records the c3po version that opened it, so the
		// operator can see which running Sessions predate an installed fix.
		// harness_session is rebuilt as version 16 rebuilt it, existing rows
		// get '', and the index and triggers the drop took are made again.
		// Rollback: the previous binary ignores the column.
		{19, "harness-session-version", harnessSessionVersion},
		// Root: an intervention or jfdi request a harnessed agent files,
		// the root run the operator's release starts, and each file a run
		// wrote in an open Session's worktree. A root run is not a Session.
		// Rollback: the previous binary ignores the tables.
		{20, "harness-root", harnessRoot},
		// A guard an intervention added or changed records the request.
		// harness_guard is rebuilt with its ids, so Checks keep pointing at
		// their guard through the deferred foreign key check. Rollback: the
		// previous binary ignores the column.
		{21, "harness-guard-request", harnessGuardRequest},
		// An ask is a third kind of link and message: a question for the
		// agent in the named pane, answered by a report. The check
		// constraints cannot be altered, so harness_link and
		// harness_message are rebuilt as version 21 rebuilds harness_guard:
		// every row is copied with its id, receipts, assignments, and
		// replies keep pointing at their message through the deferred
		// foreign key check, and the index and triggers the drops took are
		// made again after the copy. Rollback: the previous binary never
		// writes an ask.
		{22, "harness-ask", harnessAsk},
		// An agent the operator starts in the root session is a Session
		// that names its root peer, so the two triggers that let a
		// top-level Session name only a harnessed peer are made again to
		// let it name a root one too. A child still names none. Dropping
		// and making a trigger is safe to apply twice. Rollback: the
		// previous binary writes no root peer on a Session.
		{23, "harness-session-root-peer", harnessSessionRootPeer},
		// A Step may be a land, for c3po harness land, which fast-forwards
		// a [[task]] checkout to a task branch. harness_step is rebuilt as
		// version 15 rebuilt it, with every row copied with its id and the
		// outcome trigger the drop took made again. Rollback: the previous
		// binary never writes a land.
		{24, "harness-step-land", harnessStepLand},
		// A Task records the branch it was cut from when c3po harness task
		// named one with --base; NULL is a commit, another ref, or HEAD.
		// c3po harness land fast-forwards that branch when the checkout
		// cannot. harness_task is rebuilt as version 14 rebuilt it: the
		// copy takes base_branch when the column is already there and NULL
		// when it is not, and Session rows keep pointing at their Task
		// through the deferred foreign key check. Rollback: the previous
		// binary ignores the column.
		{25, "harness-task-base-branch", harnessTaskBaseBranch},
		// jfdi and interventionist are gone. The root request, run, and
		// write tables are dropped, and harness_guard is rebuilt without
		// request_id. Checks keep pointing at their guard. Rollback: the
		// previous binary expects the dropped tables.
		{26, "drop-harness-root", harnessDropRoot},
	}
}

const harnessTaskBaseBranch = "" +
	"CREATE TEMP TABLE harness_task_keep AS SELECT id, repo, requested_at, ended_at, status, requested_by, base_branch " +
	"FROM harness_task NATURAL LEFT JOIN (SELECT NULL AS base_branch);\n" +
	"PRAGMA defer_foreign_keys = ON;\n" +
	"DROP TABLE harness_task;\n" +
	"CREATE TABLE harness_task (\n" +
	"  id TEXT PRIMARY KEY CHECK (id <> ''),\n" +
	"  repo TEXT NOT NULL CHECK (repo <> ''),\n" +
	"  requested_at INTEGER NOT NULL,\n" +
	"  ended_at INTEGER,\n" +
	"  status TEXT NOT NULL CHECK (status IN ('running', 'ended', 'abandoned')),\n" +
	"  requested_by TEXT CHECK (requested_by IS NULL OR requested_by <> ''),\n" +
	"  base_branch TEXT CHECK (base_branch IS NULL OR base_branch <> '')\n" +
	") STRICT;\n" +
	"INSERT INTO harness_task(id, repo, requested_at, ended_at, status, requested_by, base_branch) " +
	"SELECT id, repo, requested_at, ended_at, status, requested_by, base_branch FROM temp.harness_task_keep;\n" +
	"DROP TABLE temp.harness_task_keep"

const harnessStepLand = "" +
	"CREATE TEMP TABLE harness_step_keep AS SELECT id, session_id, action, attempted_at, outcome, detail FROM harness_step;\n" +
	"PRAGMA defer_foreign_keys = ON;\n" +
	"DROP TABLE harness_step;\n" +
	"CREATE TABLE harness_step (\n" +
	"  id INTEGER PRIMARY KEY,\n" +
	"  session_id TEXT NOT NULL REFERENCES harness_session(id),\n" +
	"  action TEXT NOT NULL CHECK (action IN ('edit', 'run', 'commit', 'push', 'spawn', 'merge', 'message', 'delete', 'fetch', 'rebase', 'land')),\n" +
	"  attempted_at INTEGER NOT NULL,\n" +
	"  outcome TEXT NOT NULL CHECK (outcome IN ('refused', 'executed')),\n" +
	"  detail TEXT NOT NULL DEFAULT ''\n" +
	") STRICT;\n" +
	"INSERT INTO harness_step(id, session_id, action, attempted_at, outcome, detail) " +
	"SELECT id, session_id, action, attempted_at, outcome, detail FROM temp.harness_step_keep;\n" +
	"DROP TABLE temp.harness_step_keep;\n" +
	"CREATE TRIGGER IF NOT EXISTS harness_step_outcome BEFORE UPDATE OF outcome, session_id ON harness_step " +
	"BEGIN SELECT RAISE(ABORT, 'a step''s outcome does not change'); END"

const harnessAsk = "" +
	"CREATE TEMP TABLE harness_link_keep AS SELECT id, from_peer_id, to_peer_id, allows, granted_at, revoked_at FROM harness_link;\n" +
	"CREATE TEMP TABLE harness_message_keep AS SELECT id, from_session_id, to_peer_id, kind, body, body_sha256, reply_to_id, " +
	"address_as_typed, step_id, sent_at FROM harness_message;\n" +
	"PRAGMA defer_foreign_keys = ON;\n" +
	"DROP TABLE harness_link;\n" +
	"DROP TABLE harness_message;\n" +
	"CREATE TABLE harness_link (\n" +
	"  id INTEGER PRIMARY KEY,\n" +
	"  from_peer_id TEXT NOT NULL REFERENCES harness_peer(id),\n" +
	"  to_peer_id TEXT NOT NULL REFERENCES harness_peer(id),\n" +
	"  allows TEXT NOT NULL CHECK (allows IN ('report', 'task', 'ask')),\n" +
	"  granted_at INTEGER NOT NULL,\n" +
	"  revoked_at INTEGER,\n" +
	"  CHECK (from_peer_id <> to_peer_id)\n" +
	") STRICT;\n" +
	"CREATE TABLE harness_message (\n" +
	"  id INTEGER PRIMARY KEY,\n" +
	"  from_session_id TEXT NOT NULL REFERENCES harness_session(id),\n" +
	"  to_peer_id TEXT NOT NULL REFERENCES harness_peer(id),\n" +
	"  kind TEXT NOT NULL CHECK (kind IN ('report', 'task', 'ask')),\n" +
	"  body TEXT NOT NULL CHECK (length(CAST(body AS BLOB)) BETWEEN 1 AND 32768),\n" +
	"  body_sha256 TEXT NOT NULL CHECK (length(body_sha256) = 64),\n" +
	"  reply_to_id INTEGER REFERENCES harness_message(id),\n" +
	"  address_as_typed TEXT NOT NULL,\n" +
	"  step_id INTEGER NOT NULL UNIQUE REFERENCES harness_step(id),\n" +
	"  sent_at INTEGER NOT NULL\n" +
	") STRICT;\n" +
	"INSERT INTO harness_link(id, from_peer_id, to_peer_id, allows, granted_at, revoked_at) " +
	"SELECT id, from_peer_id, to_peer_id, allows, granted_at, revoked_at FROM temp.harness_link_keep;\n" +
	"INSERT INTO harness_message(id, from_session_id, to_peer_id, kind, body, body_sha256, reply_to_id, address_as_typed, step_id, sent_at) " +
	"SELECT id, from_session_id, to_peer_id, kind, body, body_sha256, reply_to_id, address_as_typed, step_id, sent_at FROM temp.harness_message_keep;\n" +
	"DROP TABLE temp.harness_link_keep;\n" +
	"DROP TABLE temp.harness_message_keep;\n" +
	"CREATE UNIQUE INDEX IF NOT EXISTS harness_link_standing ON harness_link(from_peer_id, to_peer_id, allows) WHERE revoked_at IS NULL;\n" +
	"CREATE TRIGGER IF NOT EXISTS harness_link_root BEFORE INSERT ON harness_link " +
	"WHEN (SELECT kind FROM harness_peer WHERE id = NEW.from_peer_id) IS NOT 'harnessed' " +
	"OR (SELECT kind FROM harness_peer WHERE id = NEW.to_peer_id) IS NOT 'harnessed' " +
	"BEGIN SELECT RAISE(ABORT, 'a link joins two harnessed peers, never a root peer'); END;\n" +
	"CREATE TRIGGER IF NOT EXISTS harness_link_kept BEFORE UPDATE ON harness_link " +
	"WHEN NEW.from_peer_id IS NOT OLD.from_peer_id OR NEW.to_peer_id IS NOT OLD.to_peer_id OR NEW.allows IS NOT OLD.allows " +
	"OR NEW.granted_at IS NOT OLD.granted_at OR OLD.revoked_at IS NOT NULL " +
	"BEGIN SELECT RAISE(ABORT, 'a link is only ever revoked, once'); END;\n" +
	"CREATE TRIGGER IF NOT EXISTS harness_message_step BEFORE INSERT ON harness_message " +
	"WHEN NOT EXISTS (SELECT 1 FROM harness_step WHERE id = NEW.step_id AND action = 'message' AND outcome = 'executed') " +
	"BEGIN SELECT RAISE(ABORT, 'a message is an executed message step'); END;\n" +
	"CREATE TRIGGER IF NOT EXISTS harness_message_root BEFORE INSERT ON harness_message " +
	"WHEN (SELECT kind FROM harness_peer WHERE id = NEW.to_peer_id) IS NOT 'harnessed' " +
	"BEGIN SELECT RAISE(ABORT, 'a message goes to a harnessed peer'); END;\n" +
	"CREATE TRIGGER IF NOT EXISTS harness_message_kept BEFORE UPDATE ON harness_message " +
	"BEGIN SELECT RAISE(ABORT, 'a message does not change'); END;\n" +
	"CREATE TRIGGER IF NOT EXISTS harness_message_stays BEFORE DELETE ON harness_message " +
	"BEGIN SELECT RAISE(ABORT, 'a message is kept'); END"

const harnessGuardRequest = "" +
	"CREATE TEMP TABLE harness_guard_keep AS SELECT id, name, kind, failure_class, evidence, removal_condition, request_id " +
	"FROM harness_guard NATURAL LEFT JOIN (SELECT NULL AS request_id);\n" +
	"PRAGMA defer_foreign_keys = ON;\n" +
	"DROP TABLE harness_guard;\n" +
	"CREATE TABLE harness_guard (\n" +
	"  id INTEGER PRIMARY KEY,\n" +
	"  name TEXT NOT NULL UNIQUE CHECK (name <> ''),\n" +
	"  kind TEXT NOT NULL CHECK (kind IN ('refuse', 'reverse', 'verify')),\n" +
	"  failure_class TEXT NOT NULL CHECK (failure_class <> ''),\n" +
	"  evidence TEXT NOT NULL CHECK (trim(evidence) <> ''),\n" +
	"  removal_condition TEXT NOT NULL CHECK (trim(removal_condition) <> ''),\n" +
	"  request_id INTEGER REFERENCES harness_root_request(id)\n" +
	") STRICT;\n" +
	"INSERT INTO harness_guard(id, name, kind, failure_class, evidence, removal_condition, request_id) " +
	"SELECT id, name, kind, failure_class, evidence, removal_condition, request_id FROM temp.harness_guard_keep;\n" +
	"DROP TABLE temp.harness_guard_keep;\n" +
	"CREATE TRIGGER IF NOT EXISTS harness_guard_request BEFORE UPDATE OF request_id ON harness_guard " +
	"WHEN NEW.request_id IS NOT NULL AND (SELECT kind FROM harness_root_request WHERE id = NEW.request_id) IS NOT 'intervention' " +
	"BEGIN SELECT RAISE(ABORT, 'a guard records the intervention that added or changed it'); END"

const harnessRoot = "" +
	"CREATE TABLE IF NOT EXISTS harness_root_request (\n" +
	"  id INTEGER PRIMARY KEY,\n" +
	"  kind TEXT NOT NULL CHECK (kind IN ('intervention', 'jfdi')),\n" +
	"  requested_by_session_id TEXT NOT NULL REFERENCES harness_session(id),\n" +
	"  refused_step_id INTEGER REFERENCES harness_step(id),\n" +
	"  want TEXT NOT NULL CHECK (trim(want) <> '' AND length(CAST(want AS BLOB)) <= 8192),\n" +
	"  status TEXT NOT NULL CHECK (status IN ('requested', 'released', 'declined', 'resolved', 'abandoned')),\n" +
	"  change_ref TEXT,\n" +
	"  requested_at INTEGER NOT NULL,\n" +
	"  released_at INTEGER,\n" +
	"  resolved_at INTEGER,\n" +
	"  CHECK (kind = 'jfdi' OR refused_step_id IS NOT NULL)\n" +
	") STRICT;\n" +
	"CREATE TRIGGER IF NOT EXISTS harness_root_request_step BEFORE INSERT ON harness_root_request " +
	"WHEN NEW.refused_step_id IS NOT NULL AND NOT EXISTS (SELECT 1 FROM harness_step WHERE id = NEW.refused_step_id " +
	"AND session_id = NEW.requested_by_session_id AND outcome = 'refused') " +
	"BEGIN SELECT RAISE(ABORT, 'a request cites a refused step of the requesting session'); END;\n" +
	"CREATE TRIGGER IF NOT EXISTS harness_root_request_new BEFORE INSERT ON harness_root_request " +
	"WHEN NEW.status <> 'requested' OR NEW.released_at IS NOT NULL OR NEW.resolved_at IS NOT NULL " +
	"BEGIN SELECT RAISE(ABORT, 'a request starts requested'); END;\n" +
	"CREATE TRIGGER IF NOT EXISTS harness_root_request_moves BEFORE UPDATE ON harness_root_request " +
	"WHEN NEW.kind IS NOT OLD.kind OR NEW.requested_by_session_id IS NOT OLD.requested_by_session_id " +
	"OR NEW.refused_step_id IS NOT OLD.refused_step_id OR NEW.want IS NOT OLD.want OR NEW.requested_at IS NOT OLD.requested_at " +
	"OR NOT (NEW.status = OLD.status OR (OLD.status = 'requested' AND NEW.status IN ('released', 'declined', 'abandoned')) " +
	"OR (OLD.status = 'released' AND NEW.status IN ('resolved', 'abandoned'))) " +
	"BEGIN SELECT RAISE(ABORT, 'a request moves requested to released, declined, or abandoned, then released to resolved or abandoned'); END;\n" +
	"CREATE TABLE IF NOT EXISTS harness_root_run (\n" +
	"  id INTEGER PRIMARY KEY,\n" +
	"  peer_id TEXT NOT NULL REFERENCES harness_peer(id),\n" +
	"  agent TEXT NOT NULL CHECK (agent <> ''),\n" +
	"  mode TEXT NOT NULL CHECK (mode IN ('interventionist', 'jfdi')),\n" +
	"  request_id INTEGER UNIQUE REFERENCES harness_root_request(id),\n" +
	"  version_before TEXT NOT NULL,\n" +
	"  version_after TEXT,\n" +
	"  explained_by TEXT CHECK (explained_by IS NULL OR trim(explained_by) <> ''),\n" +
	"  repos TEXT NOT NULL DEFAULT '[]' CHECK (json_valid(repos) AND json_type(repos) = 'array'),\n" +
	"  started_at INTEGER NOT NULL,\n" +
	"  ended_at INTEGER,\n" +
	"  CHECK (mode = 'jfdi' OR request_id IS NOT NULL)\n" +
	") STRICT;\n" +
	"CREATE TRIGGER IF NOT EXISTS harness_root_run_peer BEFORE INSERT ON harness_root_run " +
	"WHEN (SELECT kind FROM harness_peer WHERE id = NEW.peer_id) IS NOT 'root' " +
	"BEGIN SELECT RAISE(ABORT, 'a root run runs in a root peer'); END;\n" +
	"CREATE TRIGGER IF NOT EXISTS harness_root_run_request BEFORE INSERT ON harness_root_run " +
	"WHEN NEW.request_id IS NOT NULL AND NOT EXISTS (SELECT 1 FROM harness_root_request WHERE id = NEW.request_id AND status = 'released' " +
	"AND ((kind = 'intervention' AND NEW.mode = 'interventionist') OR (kind = 'jfdi' AND NEW.mode = 'jfdi'))) " +
	"BEGIN SELECT RAISE(ABORT, 'a run from a request is released, interventionist for an intervention and jfdi for a jfdi'); END;\n" +
	"CREATE TRIGGER IF NOT EXISTS harness_root_run_kept BEFORE UPDATE ON harness_root_run " +
	"WHEN NEW.peer_id IS NOT OLD.peer_id OR NEW.agent IS NOT OLD.agent OR NEW.mode IS NOT OLD.mode OR NEW.request_id IS NOT OLD.request_id " +
	"OR NEW.version_before IS NOT OLD.version_before OR NEW.started_at IS NOT OLD.started_at " +
	"OR (OLD.ended_at IS NOT NULL AND NEW.ended_at IS NOT OLD.ended_at) OR (OLD.explained_by IS NOT NULL AND NEW.explained_by IS NOT OLD.explained_by) " +
	"BEGIN SELECT RAISE(ABORT, 'a root run only ends once and is explained once'); END;\n" +
	"CREATE TABLE IF NOT EXISTS harness_root_write (\n" +
	"  root_run_id INTEGER NOT NULL REFERENCES harness_root_run(id),\n" +
	"  session_id TEXT NOT NULL REFERENCES harness_session(id),\n" +
	"  path TEXT NOT NULL CHECK (path <> ''),\n" +
	"  hash TEXT NOT NULL,\n" +
	"  PRIMARY KEY (root_run_id, session_id, path)\n" +
	") STRICT"

const harnessSessionVersion = "" +
	"CREATE TEMP TABLE harness_session_keep AS SELECT id, task_id, agent, parent_id, repo, worktree, branch, base, " +
	"scratch_dir, build_dir, tmux_pane, started_at, ended_at, peer_id, harness_version " +
	"FROM harness_session NATURAL LEFT JOIN (SELECT NULL AS harness_version);\n" +
	"PRAGMA defer_foreign_keys = ON;\n" +
	"DROP TABLE harness_session;\n" +
	"CREATE TABLE harness_session (\n" +
	"  id TEXT PRIMARY KEY CHECK (id <> ''),\n" +
	"  task_id TEXT NOT NULL REFERENCES harness_task(id),\n" +
	"  agent TEXT NOT NULL CHECK (agent <> ''),\n" +
	"  parent_id TEXT REFERENCES harness_session(id),\n" +
	"  repo TEXT NOT NULL,\n" +
	"  worktree TEXT NOT NULL UNIQUE CHECK (worktree <> ''),\n" +
	"  branch TEXT NOT NULL,\n" +
	"  base TEXT NOT NULL,\n" +
	"  scratch_dir TEXT NOT NULL,\n" +
	"  build_dir TEXT NOT NULL,\n" +
	"  tmux_pane TEXT NOT NULL DEFAULT '',\n" +
	"  started_at INTEGER NOT NULL,\n" +
	"  ended_at INTEGER,\n" +
	"  peer_id TEXT REFERENCES harness_peer(id),\n" +
	"  harness_version TEXT NOT NULL DEFAULT ''\n" +
	") STRICT;\n" +
	"INSERT INTO harness_session(id, task_id, agent, parent_id, repo, worktree, branch, base, scratch_dir, build_dir, " +
	"tmux_pane, started_at, ended_at, peer_id, harness_version) SELECT id, task_id, agent, parent_id, repo, worktree, branch, base, " +
	"scratch_dir, build_dir, tmux_pane, started_at, ended_at, peer_id, COALESCE(harness_version, '') FROM temp.harness_session_keep;\n" +
	"DROP TABLE temp.harness_session_keep;\n" +
	harnessSessionRules

const harnessAssignments = "" +
	"CREATE TABLE IF NOT EXISTS harness_assignment (\n" +
	"  message_id INTEGER PRIMARY KEY REFERENCES harness_message(id),\n" +
	"  child_session_id TEXT NOT NULL UNIQUE REFERENCES harness_session(id),\n" +
	"  started_at INTEGER NOT NULL\n" +
	") STRICT;\n" +
	"CREATE TRIGGER IF NOT EXISTS harness_assignment_task BEFORE INSERT ON harness_assignment " +
	"WHEN (SELECT kind FROM harness_message WHERE id = NEW.message_id) IS NOT 'task' " +
	"BEGIN SELECT RAISE(ABORT, 'only a task has an assignment'); END;\n" +
	"CREATE TRIGGER IF NOT EXISTS harness_assignment_parent BEFORE INSERT ON harness_assignment " +
	"WHEN NOT EXISTS (SELECT 1 FROM harness_session c JOIN harness_session p ON p.id = c.parent_id " +
	"JOIN harness_message m ON m.id = NEW.message_id " +
	"WHERE c.id = NEW.child_session_id AND p.peer_id = m.to_peer_id AND p.ended_at IS NULL AND c.peer_id IS NULL AND c.tmux_pane = '') " +
	"BEGIN SELECT RAISE(ABORT, 'a task child has the recipient''s open session as parent, and no pane or peer'); END;\n" +
	"CREATE TRIGGER IF NOT EXISTS harness_assignment_kept BEFORE UPDATE ON harness_assignment " +
	"BEGIN SELECT RAISE(ABORT, 'an assignment does not change'); END"

const harnessLinksAndMessages = "" +
	"CREATE TABLE IF NOT EXISTS harness_link (\n" +
	"  id INTEGER PRIMARY KEY,\n" +
	"  from_peer_id TEXT NOT NULL REFERENCES harness_peer(id),\n" +
	"  to_peer_id TEXT NOT NULL REFERENCES harness_peer(id),\n" +
	"  allows TEXT NOT NULL CHECK (allows IN ('report', 'task')),\n" +
	"  granted_at INTEGER NOT NULL,\n" +
	"  revoked_at INTEGER,\n" +
	"  CHECK (from_peer_id <> to_peer_id)\n" +
	") STRICT;\n" +
	"CREATE UNIQUE INDEX IF NOT EXISTS harness_link_standing ON harness_link(from_peer_id, to_peer_id, allows) WHERE revoked_at IS NULL;\n" +
	"CREATE TRIGGER IF NOT EXISTS harness_link_root BEFORE INSERT ON harness_link " +
	"WHEN (SELECT kind FROM harness_peer WHERE id = NEW.from_peer_id) IS NOT 'harnessed' " +
	"OR (SELECT kind FROM harness_peer WHERE id = NEW.to_peer_id) IS NOT 'harnessed' " +
	"BEGIN SELECT RAISE(ABORT, 'a link joins two harnessed peers, never a root peer'); END;\n" +
	"CREATE TRIGGER IF NOT EXISTS harness_link_kept BEFORE UPDATE ON harness_link " +
	"WHEN NEW.from_peer_id IS NOT OLD.from_peer_id OR NEW.to_peer_id IS NOT OLD.to_peer_id OR NEW.allows IS NOT OLD.allows " +
	"OR NEW.granted_at IS NOT OLD.granted_at OR OLD.revoked_at IS NOT NULL " +
	"BEGIN SELECT RAISE(ABORT, 'a link is only ever revoked, once'); END;\n" +
	"CREATE TABLE IF NOT EXISTS harness_message (\n" +
	"  id INTEGER PRIMARY KEY,\n" +
	"  from_session_id TEXT NOT NULL REFERENCES harness_session(id),\n" +
	"  to_peer_id TEXT NOT NULL REFERENCES harness_peer(id),\n" +
	"  kind TEXT NOT NULL CHECK (kind IN ('report', 'task')),\n" +
	"  body TEXT NOT NULL CHECK (length(CAST(body AS BLOB)) BETWEEN 1 AND 32768),\n" +
	"  body_sha256 TEXT NOT NULL CHECK (length(body_sha256) = 64),\n" +
	"  reply_to_id INTEGER REFERENCES harness_message(id),\n" +
	"  address_as_typed TEXT NOT NULL,\n" +
	"  step_id INTEGER NOT NULL UNIQUE REFERENCES harness_step(id),\n" +
	"  sent_at INTEGER NOT NULL\n" +
	") STRICT;\n" +
	"CREATE TRIGGER IF NOT EXISTS harness_message_step BEFORE INSERT ON harness_message " +
	"WHEN NOT EXISTS (SELECT 1 FROM harness_step WHERE id = NEW.step_id AND action = 'message' AND outcome = 'executed') " +
	"BEGIN SELECT RAISE(ABORT, 'a message is an executed message step'); END;\n" +
	"CREATE TRIGGER IF NOT EXISTS harness_message_root BEFORE INSERT ON harness_message " +
	"WHEN (SELECT kind FROM harness_peer WHERE id = NEW.to_peer_id) IS NOT 'harnessed' " +
	"BEGIN SELECT RAISE(ABORT, 'a message goes to a harnessed peer'); END;\n" +
	"CREATE TRIGGER IF NOT EXISTS harness_message_kept BEFORE UPDATE ON harness_message " +
	"BEGIN SELECT RAISE(ABORT, 'a message does not change'); END;\n" +
	"CREATE TRIGGER IF NOT EXISTS harness_message_stays BEFORE DELETE ON harness_message " +
	"BEGIN SELECT RAISE(ABORT, 'a message is kept'); END;\n" +
	"CREATE TABLE IF NOT EXISTS harness_receipt (\n" +
	"  message_id INTEGER PRIMARY KEY REFERENCES harness_message(id),\n" +
	"  notified_at INTEGER,\n" +
	"  read_at INTEGER\n" +
	") STRICT"

const harnessPeers = "" +
	"CREATE TABLE IF NOT EXISTS harness_peer (\n" +
	"  id TEXT PRIMARY KEY CHECK (id <> ''),\n" +
	"  kind TEXT NOT NULL CHECK (kind IN ('harnessed', 'root')),\n" +
	"  opened_at INTEGER NOT NULL,\n" +
	"  closed_at INTEGER\n" +
	") STRICT;\n" +
	"CREATE TEMP TABLE harness_session_keep AS SELECT id, task_id, agent, parent_id, repo, worktree, branch, base, " +
	"scratch_dir, build_dir, tmux_pane, started_at, ended_at, peer_id " +
	"FROM harness_session NATURAL LEFT JOIN (SELECT NULL AS peer_id);\n" +
	"PRAGMA defer_foreign_keys = ON;\n" +
	"DROP TABLE harness_session;\n" +
	"CREATE TABLE harness_session (\n" +
	"  id TEXT PRIMARY KEY CHECK (id <> ''),\n" +
	"  task_id TEXT NOT NULL REFERENCES harness_task(id),\n" +
	"  agent TEXT NOT NULL CHECK (agent <> ''),\n" +
	"  parent_id TEXT REFERENCES harness_session(id),\n" +
	"  repo TEXT NOT NULL,\n" +
	"  worktree TEXT NOT NULL UNIQUE CHECK (worktree <> ''),\n" +
	"  branch TEXT NOT NULL,\n" +
	"  base TEXT NOT NULL,\n" +
	"  scratch_dir TEXT NOT NULL,\n" +
	"  build_dir TEXT NOT NULL,\n" +
	"  tmux_pane TEXT NOT NULL DEFAULT '',\n" +
	"  started_at INTEGER NOT NULL,\n" +
	"  ended_at INTEGER,\n" +
	"  peer_id TEXT REFERENCES harness_peer(id)\n" +
	") STRICT;\n" +
	"INSERT INTO harness_session(id, task_id, agent, parent_id, repo, worktree, branch, base, scratch_dir, build_dir, " +
	"tmux_pane, started_at, ended_at, peer_id) SELECT id, task_id, agent, parent_id, repo, worktree, branch, base, " +
	"scratch_dir, build_dir, tmux_pane, started_at, ended_at, peer_id FROM temp.harness_session_keep;\n" +
	"DROP TABLE temp.harness_session_keep;\n" +
	harnessSessionRules

// harnessSessionRules are the rules on harness_session that a rebuild
// drops: a peer has one open Session, a child has its parent's Task, and
// only a top-level Session names a peer, a harnessed one.
const harnessSessionRules = "" +
	"CREATE UNIQUE INDEX IF NOT EXISTS harness_session_peer_open ON harness_session(peer_id) " +
	"WHERE peer_id IS NOT NULL AND ended_at IS NULL;\n" +
	harnessSessionTask + ";\n" +
	"CREATE TRIGGER IF NOT EXISTS harness_session_peer BEFORE INSERT ON harness_session " +
	"WHEN NEW.peer_id IS NOT NULL AND (NEW.parent_id IS NOT NULL OR (SELECT kind FROM harness_peer WHERE id = NEW.peer_id) IS NOT 'harnessed') " +
	"BEGIN SELECT RAISE(ABORT, 'only a top-level session names a peer, and only a harnessed one'); END;\n" +
	"CREATE TRIGGER IF NOT EXISTS harness_session_peer_kept BEFORE UPDATE OF peer_id ON harness_session " +
	"WHEN NEW.peer_id IS NOT NULL AND (NEW.parent_id IS NOT NULL OR (SELECT kind FROM harness_peer WHERE id = NEW.peer_id) IS NOT 'harnessed') " +
	"BEGIN SELECT RAISE(ABORT, 'only a top-level session names a peer, and only a harnessed one'); END"

// harnessSessionRootPeer lets a top-level Session name a harnessed or a
// root peer.
const harnessSessionRootPeer = "" +
	"DROP TRIGGER IF EXISTS harness_session_peer;\n" +
	"DROP TRIGGER IF EXISTS harness_session_peer_kept;\n" +
	"CREATE TRIGGER IF NOT EXISTS harness_session_peer BEFORE INSERT ON harness_session " +
	"WHEN NEW.peer_id IS NOT NULL AND (NEW.parent_id IS NOT NULL OR COALESCE((SELECT kind FROM harness_peer WHERE id = NEW.peer_id), '') NOT IN ('harnessed', 'root')) " +
	"BEGIN SELECT RAISE(ABORT, 'only a top-level session names a peer, and only a harnessed or root one'); END;\n" +
	"CREATE TRIGGER IF NOT EXISTS harness_session_peer_kept BEFORE UPDATE OF peer_id ON harness_session " +
	"WHEN NEW.peer_id IS NOT NULL AND (NEW.parent_id IS NOT NULL OR COALESCE((SELECT kind FROM harness_peer WHERE id = NEW.peer_id), '') NOT IN ('harnessed', 'root')) " +
	"BEGIN SELECT RAISE(ABORT, 'only a top-level session names a peer, and only a harnessed or root one'); END"

const harnessStepPublish = "" +
	"CREATE TEMP TABLE harness_step_keep AS SELECT id, session_id, action, attempted_at, outcome, detail FROM harness_step;\n" +
	"PRAGMA defer_foreign_keys = ON;\n" +
	"DROP TABLE harness_step;\n" +
	"CREATE TABLE harness_step (\n" +
	"  id INTEGER PRIMARY KEY,\n" +
	"  session_id TEXT NOT NULL REFERENCES harness_session(id),\n" +
	"  action TEXT NOT NULL CHECK (action IN ('edit', 'run', 'commit', 'push', 'spawn', 'merge', 'message', 'delete', 'fetch', 'rebase')),\n" +
	"  attempted_at INTEGER NOT NULL,\n" +
	"  outcome TEXT NOT NULL CHECK (outcome IN ('refused', 'executed')),\n" +
	"  detail TEXT NOT NULL DEFAULT ''\n" +
	") STRICT;\n" +
	"INSERT INTO harness_step(id, session_id, action, attempted_at, outcome, detail) " +
	"SELECT id, session_id, action, attempted_at, outcome, detail FROM temp.harness_step_keep;\n" +
	"DROP TABLE temp.harness_step_keep;\n" +
	"CREATE TRIGGER IF NOT EXISTS harness_step_outcome BEFORE UPDATE OF outcome, session_id ON harness_step " +
	"BEGIN SELECT RAISE(ABORT, 'a step''s outcome does not change'); END"

const harnessTaskRequestedBy = "" +
	"CREATE TEMP TABLE harness_task_keep AS SELECT id, repo, requested_at, ended_at, status, requested_by " +
	"FROM harness_task NATURAL LEFT JOIN (SELECT NULL AS requested_by);\n" +
	"PRAGMA defer_foreign_keys = ON;\n" +
	"DROP TABLE harness_task;\n" +
	"CREATE TABLE harness_task (\n" +
	"  id TEXT PRIMARY KEY CHECK (id <> ''),\n" +
	"  repo TEXT NOT NULL CHECK (repo <> ''),\n" +
	"  requested_at INTEGER NOT NULL,\n" +
	"  ended_at INTEGER,\n" +
	"  status TEXT NOT NULL CHECK (status IN ('running', 'ended', 'abandoned')),\n" +
	"  requested_by TEXT CHECK (requested_by IS NULL OR requested_by <> '')\n" +
	") STRICT;\n" +
	"INSERT INTO harness_task(id, repo, requested_at, ended_at, status, requested_by) " +
	"SELECT id, repo, requested_at, ended_at, status, requested_by FROM temp.harness_task_keep;\n" +
	"DROP TABLE temp.harness_task_keep"

const harnessTables = "" +
	"CREATE TABLE IF NOT EXISTS harness_task (\n" +
	"  id TEXT PRIMARY KEY CHECK (id <> ''),\n" +
	"  repo TEXT NOT NULL CHECK (repo <> ''),\n" +
	"  requested_at INTEGER NOT NULL,\n" +
	"  ended_at INTEGER,\n" +
	"  status TEXT NOT NULL CHECK (status IN ('running', 'ended', 'abandoned'))\n" +
	") STRICT;\n" +
	"CREATE TABLE IF NOT EXISTS harness_session (\n" +
	"  id TEXT PRIMARY KEY CHECK (id <> ''),\n" +
	"  task_id TEXT NOT NULL REFERENCES harness_task(id),\n" +
	"  agent TEXT NOT NULL CHECK (agent <> ''),\n" +
	"  parent_id TEXT REFERENCES harness_session(id),\n" +
	"  repo TEXT NOT NULL,\n" +
	"  worktree TEXT NOT NULL UNIQUE CHECK (worktree <> ''),\n" +
	"  branch TEXT NOT NULL,\n" +
	"  base TEXT NOT NULL,\n" +
	"  scratch_dir TEXT NOT NULL,\n" +
	"  build_dir TEXT NOT NULL,\n" +
	"  tmux_pane TEXT NOT NULL DEFAULT '',\n" +
	"  started_at INTEGER NOT NULL,\n" +
	"  ended_at INTEGER\n" +
	") STRICT;\n" +
	"CREATE TABLE IF NOT EXISTS harness_step (\n" +
	"  id INTEGER PRIMARY KEY,\n" +
	"  session_id TEXT NOT NULL REFERENCES harness_session(id),\n" +
	"  action TEXT NOT NULL CHECK (action IN ('edit', 'run', 'commit', 'push', 'spawn', 'merge', 'message', 'delete')),\n" +
	"  attempted_at INTEGER NOT NULL,\n" +
	"  outcome TEXT NOT NULL CHECK (outcome IN ('refused', 'executed')),\n" +
	"  detail TEXT NOT NULL DEFAULT ''\n" +
	") STRICT;\n" +
	"CREATE TABLE IF NOT EXISTS harness_guard (\n" +
	"  id INTEGER PRIMARY KEY,\n" +
	"  name TEXT NOT NULL UNIQUE CHECK (name <> ''),\n" +
	"  kind TEXT NOT NULL CHECK (kind IN ('refuse', 'reverse', 'verify')),\n" +
	"  failure_class TEXT NOT NULL CHECK (failure_class <> ''),\n" +
	"  evidence TEXT NOT NULL CHECK (trim(evidence) <> ''),\n" +
	"  removal_condition TEXT NOT NULL CHECK (trim(removal_condition) <> '')\n" +
	") STRICT;\n" +
	"CREATE TABLE IF NOT EXISTS harness_check (\n" +
	"  id INTEGER PRIMARY KEY,\n" +
	"  session_id TEXT NOT NULL REFERENCES harness_session(id),\n" +
	"  step_id INTEGER NOT NULL REFERENCES harness_step(id),\n" +
	"  guard_id INTEGER REFERENCES harness_guard(id),\n" +
	"  name TEXT NOT NULL CHECK (name <> ''),\n" +
	"  result TEXT NOT NULL CHECK (result IN ('allowed', 'refused', 'passed', 'failed')),\n" +
	"  reversal_ref TEXT,\n" +
	"  detail TEXT NOT NULL DEFAULT ''\n" +
	") STRICT;\n" +
	"CREATE TABLE IF NOT EXISTS harness_error (\n" +
	"  id INTEGER PRIMARY KEY,\n" +
	"  session_id TEXT NOT NULL REFERENCES harness_session(id),\n" +
	"  step_id INTEGER NOT NULL REFERENCES harness_step(id),\n" +
	"  failure_class TEXT NOT NULL CHECK (failure_class <> ''),\n" +
	"  status TEXT NOT NULL CHECK (status IN ('caught', 'survived')),\n" +
	"  check_id INTEGER REFERENCES harness_check(id)\n" +
	") STRICT;\n" +
	"CREATE TABLE IF NOT EXISTS harness_lease (\n" +
	"  id INTEGER PRIMARY KEY,\n" +
	"  session_id TEXT NOT NULL REFERENCES harness_session(id),\n" +
	"  kind TEXT NOT NULL CHECK (kind IN ('port_range', 'database', 'tunnel', 'job')),\n" +
	"  name TEXT NOT NULL CHECK (name <> ''),\n" +
	"  parent_lease_id INTEGER REFERENCES harness_lease(id),\n" +
	"  granted_at INTEGER NOT NULL,\n" +
	"  released_at INTEGER\n" +
	") STRICT;\n" +
	"CREATE UNIQUE INDEX IF NOT EXISTS harness_lease_held ON harness_lease(kind, name) " +
	"WHERE released_at IS NULL AND parent_lease_id IS NULL;\n" +
	"CREATE TABLE IF NOT EXISTS harness_file (\n" +
	"  session_id TEXT NOT NULL REFERENCES harness_session(id),\n" +
	"  path TEXT NOT NULL CHECK (path <> ''),\n" +
	"  hash TEXT NOT NULL,\n" +
	"  PRIMARY KEY (session_id, path)\n" +
	") STRICT;\n"

// harnessSessionTask refuses a child Session outside its parent's Task.
const harnessSessionTask = "CREATE TRIGGER IF NOT EXISTS harness_session_task BEFORE INSERT ON harness_session " +
	"WHEN NEW.parent_id IS NOT NULL AND NEW.task_id IS NOT (SELECT task_id FROM harness_session WHERE id = NEW.parent_id) " +
	"BEGIN SELECT RAISE(ABORT, 'a child session has its parent''s task'); END"

// harnessRules are the invariants a row cannot break: a child has its
// parent's task, a refused step has exactly one check and it is refused, no
// error points at a refused step, a step's outcome and a check's result do
// not change, and a child's lease sits inside an unreleased lease of its
// parent.
const harnessRules = harnessSessionTask + ";\n" +
	"CREATE TRIGGER IF NOT EXISTS harness_step_outcome BEFORE UPDATE OF outcome, session_id ON harness_step " +
	"BEGIN SELECT RAISE(ABORT, 'a step''s outcome does not change'); END;\n" +
	"CREATE TRIGGER IF NOT EXISTS harness_check_refused BEFORE INSERT ON harness_check " +
	"WHEN (SELECT outcome FROM harness_step WHERE id = NEW.step_id) = 'refused' " +
	"AND (NEW.result <> 'refused' OR EXISTS (SELECT 1 FROM harness_check WHERE step_id = NEW.step_id)) " +
	"BEGIN SELECT RAISE(ABORT, 'a refused step has exactly one check, and its result is refused'); END;\n" +
	"CREATE TRIGGER IF NOT EXISTS harness_check_session BEFORE INSERT ON harness_check " +
	"WHEN NEW.session_id IS NOT (SELECT session_id FROM harness_step WHERE id = NEW.step_id) " +
	"BEGIN SELECT RAISE(ABORT, 'a check is tagged with its step''s session'); END;\n" +
	"CREATE TRIGGER IF NOT EXISTS harness_check_result BEFORE UPDATE OF result, step_id, session_id ON harness_check " +
	"BEGIN SELECT RAISE(ABORT, 'a check''s result does not change'); END;\n" +
	"CREATE TRIGGER IF NOT EXISTS harness_check_kept BEFORE DELETE ON harness_check " +
	"WHEN (SELECT outcome FROM harness_step WHERE id = OLD.step_id) = 'refused' " +
	"BEGIN SELECT RAISE(ABORT, 'a refused step keeps its check'); END;\n" +
	"CREATE TRIGGER IF NOT EXISTS harness_error_refused BEFORE INSERT ON harness_error " +
	"WHEN (SELECT outcome FROM harness_step WHERE id = NEW.step_id) = 'refused' " +
	"BEGIN SELECT RAISE(ABORT, 'no error points at a refused step'); END;\n" +
	"CREATE TRIGGER IF NOT EXISTS harness_lease_inside BEFORE INSERT ON harness_lease " +
	"WHEN NEW.parent_lease_id IS NOT NULL AND NOT EXISTS (SELECT 1 FROM harness_lease p JOIN harness_session s ON s.id = NEW.session_id " +
	"WHERE p.id = NEW.parent_lease_id AND p.session_id = s.parent_id AND p.kind = NEW.kind AND p.released_at IS NULL) " +
	"BEGIN SELECT RAISE(ABORT, 'a child''s lease sits inside an unreleased lease of its parent'); END"

// gdriveStateMove copies Drive sync state records into gdrive_sync_entry and
// removes them. The legacy file import runs it again after importing.
const gdriveStateMove = "" +
	"INSERT OR IGNORE INTO gdrive_sync_entry(preset, registration, relpath, kind, drive_id, size, mtime_ns, sha1) " +
	"SELECT substr(r.item_key, 1, instr(r.item_key, '-') - 1), substr(r.item_key, instr(r.item_key, '-') + 1), " +
	"json_extract(e.value, '$.relpath'), json_extract(e.value, '$.kind'), coalesce(json_extract(e.value, '$.drive_id'), ''), " +
	"coalesce(json_extract(e.value, '$.size'), 0), coalesce(json_extract(e.value, '$.mtime_ns'), 0), coalesce(json_extract(e.value, '$.sha1'), '') " +
	"FROM record r, json_each(r.body, '$.entries') e " +
	"WHERE r.app = 'gdrive' AND r.kind = 'state' AND json_valid(r.body) AND instr(r.item_key, '-') > 1 " +
	"AND json_extract(e.value, '$.kind') IN ('file', 'dir') AND coalesce(json_extract(e.value, '$.relpath'), '') <> '';\n" +
	"DELETE FROM record WHERE app = 'gdrive' AND kind = 'state'"

// tokenMove copies OAuth token records into google_token and removes them.
// A token whose JSON is not an object cannot be read and is not copied.
const tokenMove = "" +
	"INSERT OR IGNORE INTO google_token(app, email, document) SELECT app, item_key, body FROM record " +
	"WHERE app IN ('gmail', 'gcal', 'gdrive') AND kind = 'token' AND item_key <> '' AND json_valid(body) AND json_type(body) = 'object';\n" +
	"DELETE FROM record WHERE app IN ('gmail', 'gcal', 'gdrive') AND kind = 'token'"

// schemaText is every migration in order, for the SQLX_ROOT schema file.
func schemaText() string {
	var b strings.Builder
	b.WriteString(migrationTable + ";\n")
	for _, m := range migrations() {
		b.WriteString("-- " + strconv.Itoa(m.version) + " " + m.name + "\n" + m.sql + ";\n")
	}
	return b.String()
}

// migrate applies every migration newer than the database's latest version.
// A process that waited for another to apply the same version finds its
// ledger row taken, rolls back, and goes on.
func migrate(path string) error {
	if err := sqliteExec(path, migrationTable); err != nil {
		return err
	}
	applied, err := appliedVersion(path)
	if err != nil {
		return err
	}
	for _, m := range migrations() {
		if m.version <= applied {
			continue
		}
		if err := sqliteExec(path, migrationScript(m)); err != nil {
			if now, verr := appliedVersion(path); verr == nil && now >= m.version {
				continue
			}
			return err
		}
	}
	return nil
}

func appliedVersion(path string) (int, error) {
	var rows []struct {
		V int `json:"v"`
	}
	if err := sqliteQueryJSON(path, "SELECT COALESCE(MAX(version), 0) AS v FROM schema_migration", &rows); err != nil {
		return 0, err
	}
	if len(rows) == 0 {
		return 0, nil
	}
	return rows[0].V, nil
}

// migrationScript claims the version's ledger row first, so the sql runs at
// most once even when two processes race.
func migrationScript(m migration) string {
	return ".bail on\nBEGIN IMMEDIATE;\n" +
		"INSERT INTO schema_migration(version, name, applied_at) VALUES (" +
		strconv.Itoa(m.version) + ", " + sqlQuote(m.name) + ", " + strconv.FormatInt(time.Now().UTC().Unix(), 10) + ");\n" +
		m.sql + ";\nCOMMIT;\n"
}

const harnessDropRoot = "" +
	"DROP TRIGGER IF EXISTS harness_guard_request;\n" +
	"DROP TABLE IF EXISTS harness_root_write;\n" +
	"DROP TABLE IF EXISTS harness_root_run;\n" +
	"CREATE TEMP TABLE harness_guard_keep AS SELECT id, name, kind, failure_class, evidence, removal_condition FROM harness_guard;\n" +
	"PRAGMA defer_foreign_keys = ON;\n" +
	"DROP TABLE harness_guard;\n" +
	"CREATE TABLE harness_guard (\n" +
	"  id INTEGER PRIMARY KEY,\n" +
	"  name TEXT NOT NULL UNIQUE CHECK (name <> ''),\n" +
	"  kind TEXT NOT NULL CHECK (kind IN ('refuse', 'reverse', 'verify')),\n" +
	"  failure_class TEXT NOT NULL CHECK (failure_class <> ''),\n" +
	"  evidence TEXT NOT NULL CHECK (trim(evidence) <> ''),\n" +
	"  removal_condition TEXT NOT NULL CHECK (trim(removal_condition) <> '')\n" +
	") STRICT;\n" +
	"INSERT INTO harness_guard(id, name, kind, failure_class, evidence, removal_condition) " +
	"SELECT id, name, kind, failure_class, evidence, removal_condition FROM temp.harness_guard_keep;\n" +
	"DROP TABLE temp.harness_guard_keep;\n" +
	"DROP TABLE IF EXISTS harness_root_request"
