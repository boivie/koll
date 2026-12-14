-- The schema at SchemaVersion: what a new database is created with. A
-- database from an earlier release reaches the same shape through the
-- migrations in migrate.go instead, and TestMigratedEqualsFresh holds the two
-- to one result, so a change here ships with the migration that makes it. A
-- column a migration adds with ALTER TABLE ADD COLUMN goes after the table's
-- last column here, since that is where SQLite puts it.

-- Accounts and access.

-- members are humans and agents. time_zone NULL means the instance default.
-- Only humans can be admins: agents never manage accounts, boards or
-- membership.
CREATE TABLE members (
    id           INTEGER PRIMARY KEY,
    handle       TEXT    NOT NULL UNIQUE,
    display_name TEXT    NOT NULL,
    kind         TEXT    NOT NULL CHECK (kind IN ('human', 'agent')),
    is_admin     INTEGER NOT NULL DEFAULT 0 CHECK (is_admin IN (0, 1)),
    time_zone    TEXT,
    created_at   TEXT    NOT NULL,
    disabled_at  TEXT,
    CHECK (is_admin = 0 OR kind = 'human')
) STRICT;

CREATE TABLE boards (
    id          INTEGER PRIMARY KEY,
    slug        TEXT    NOT NULL UNIQUE,
    name        TEXT    NOT NULL,
    created_at  TEXT    NOT NULL,
    archived_at TEXT
) STRICT;

CREATE TABLE board_members (
    board_id  INTEGER NOT NULL REFERENCES boards(id),
    member_id INTEGER NOT NULL REFERENCES members(id),
    added_at  TEXT    NOT NULL,
    PRIMARY KEY (board_id, member_id)
) STRICT, WITHOUT ROWID;
CREATE INDEX board_members_member ON board_members(member_id, board_id);

-- The secrets in api_tokens, sign_in_links and sessions are stored as their
-- SHA-256 only, so a copy of the database signs nobody in. A token's kind is
-- 'full' (it acts as its member anywhere) or 'session' (it writes only to a
-- task its member has a live task session on).
CREATE TABLE api_tokens (
    id           INTEGER PRIMARY KEY,
    member_id    INTEGER NOT NULL REFERENCES members(id),
    token_hash   TEXT    NOT NULL UNIQUE,
    label        TEXT    NOT NULL DEFAULT '',
    created_at   TEXT    NOT NULL,
    last_used_at TEXT,
    revoked_at   TEXT,
    kind         TEXT    NOT NULL DEFAULT 'full' CHECK (kind IN ('full', 'session'))
) STRICT;
CREATE INDEX api_tokens_member ON api_tokens(member_id);

CREATE TABLE sign_in_links (
    id         INTEGER PRIMARY KEY,
    member_id  INTEGER NOT NULL REFERENCES members(id),
    token_hash TEXT    NOT NULL UNIQUE,
    created_at TEXT    NOT NULL,
    expires_at TEXT    NOT NULL,
    used_at    TEXT
) STRICT;
CREATE INDEX sign_in_links_member ON sign_in_links(member_id);
CREATE INDEX sign_in_links_expires ON sign_in_links(expires_at);

-- A session lasts a year from when it was last seen, so a phone in use stays
-- signed in.
CREATE TABLE sessions (
    id           INTEGER PRIMARY KEY,
    member_id    INTEGER NOT NULL REFERENCES members(id),
    token_hash   TEXT    NOT NULL UNIQUE,
    created_at   TEXT    NOT NULL,
    last_seen_at TEXT    NOT NULL,
    revoked_at   TEXT
) STRICT;
CREATE INDEX sessions_member ON sessions(member_id);

-- A task session is one run of an agent on one task (koll session start): a
-- member may have several, on different tasks, but one live session per
-- task. It is live until ended_at is set: taken over by a newer session on
-- the same task, or switched from to another task (replaced_by is the
-- newer one), deactivated, ended by a human (ended_by), or ended when the
-- token that started it (token_id) was revoked.
CREATE TABLE task_sessions (
    id           INTEGER PRIMARY KEY,
    member_id    INTEGER NOT NULL REFERENCES members(id),
    task_id      INTEGER NOT NULL REFERENCES tasks(id),
    token_id     INTEGER REFERENCES api_tokens(id),
    label        TEXT    NOT NULL DEFAULT '',
    created_at   TEXT    NOT NULL,
    last_seen_at TEXT    NOT NULL,
    ended_at     TEXT,
    ended_reason TEXT    CHECK (ended_reason IN ('taken_over', 'switched', 'deactivated', 'ended', 'token_revoked')),
    ended_by     INTEGER REFERENCES members(id),
    replaced_by  INTEGER REFERENCES task_sessions(id),
    url          TEXT    NOT NULL DEFAULT '',  -- the agent's own session, such as its Claude Code session's link
    CHECK ((ended_at IS NULL) = (ended_reason IS NULL))
) STRICT;
CREATE UNIQUE INDEX task_sessions_live ON task_sessions(member_id, task_id) WHERE ended_at IS NULL;
CREATE INDEX task_sessions_task ON task_sessions(task_id) WHERE ended_at IS NULL;
CREATE INDEX task_sessions_token ON task_sessions(token_id) WHERE ended_at IS NULL;

-- instance_settings has exactly one row. public_url is the last --public-url
-- koll serve ran with, so `koll serve sign-in-link` can build a link without
-- being told it again.
CREATE TABLE instance_settings (
    id                INTEGER PRIMARY KEY CHECK (id = 1),
    default_time_zone TEXT    NOT NULL DEFAULT 'UTC',
    public_url        TEXT    NOT NULL DEFAULT ''
) STRICT;
INSERT INTO instance_settings (id) VALUES (1);

-- Tasks and plans.

-- A task's slug is unique on its board, counting done and abandoned tasks, so
-- an old reference never comes to name a different task. version counts
-- overwriting edits (title, description, due, summary): a client sends the
-- version it last read and is refused if the row has moved on. unattended is
-- maintained by reconcile alone.
CREATE TABLE tasks (
    id           INTEGER PRIMARY KEY,
    board_id     INTEGER NOT NULL REFERENCES boards(id),
    slug         TEXT    NOT NULL,
    title        TEXT    NOT NULL,
    description  TEXT    NOT NULL DEFAULT '',
    summary      TEXT    NOT NULL DEFAULT '',
    state        TEXT    NOT NULL CHECK (state IN ('active', 'on_hold', 'done', 'abandoned')),
    state_reason TEXT    NOT NULL DEFAULT '',
    driver_id    INTEGER NOT NULL REFERENCES members(id),
    due          TEXT,
    unattended   INTEGER NOT NULL DEFAULT 0 CHECK (unattended IN (0, 1)),
    version      INTEGER NOT NULL DEFAULT 1,
    created_by   INTEGER NOT NULL REFERENCES members(id),
    created_at   TEXT    NOT NULL,
    updated_at   TEXT    NOT NULL,
    UNIQUE (board_id, slug)
) STRICT;
CREATE INDEX tasks_slug ON tasks(slug);

CREATE TABLE decisions (
    task_id    INTEGER NOT NULL REFERENCES tasks(id),
    key        TEXT    NOT NULL,
    value      TEXT    NOT NULL,
    updated_by INTEGER NOT NULL REFERENCES members(id),
    updated_at TEXT    NOT NULL,
    PRIMARY KEY (task_id, key)
) STRICT, WITHOUT ROWID;

-- Sections, groups and steps share one slug namespace per task (enforced by
-- the domain, since it spans three tables), so board/task/x names exactly one
-- of them. Positions are 1, 2, 3, … and renumbered on every move.
CREATE TABLE sections (
    id       INTEGER PRIMARY KEY,
    task_id  INTEGER NOT NULL REFERENCES tasks(id),
    slug     TEXT    NOT NULL,
    title    TEXT    NOT NULL,
    position INTEGER NOT NULL,
    UNIQUE (task_id, slug)
) STRICT;

-- A run of a section's steps that lands as one; its description is the spec.
-- It is not a step: it has no state, owner or turn, and is in no after link.
-- It has no section or position of its own: it sits where its first step
-- does, and its steps are in one section with no other step between them.
CREATE TABLE step_groups (
    id          INTEGER PRIMARY KEY,
    task_id     INTEGER NOT NULL REFERENCES tasks(id),
    slug        TEXT    NOT NULL,
    title       TEXT    NOT NULL,
    description TEXT    NOT NULL DEFAULT '',
    version     INTEGER NOT NULL DEFAULT 1,
    created_by  INTEGER NOT NULL REFERENCES members(id),
    created_at  TEXT    NOT NULL,
    updated_at  TEXT    NOT NULL,
    UNIQUE (task_id, slug)
) STRICT;

-- owner_kind 'member' names owner_member_id; 'human' and 'agent' are the
-- pools; NULL is unassigned. finished_by and finished_at are set while the
-- step is done or dropped. ready is maintained by reconcile alone, so the
-- cross-board queries can read it from an index instead of walking every
-- task's dependencies.
--
-- kind is 'work' (a member does it), 'wait' (something outside Koll happens;
-- its owner says when) or 'timer' (time passes; the clock completes it, so it
-- has no owner). started_at is when the step's first turn came; reopening
-- clears it. A wait step or timer has a due, or within (a wait step's due, a
-- timer's for) to fix it from at its turn; every is how often a wait step's
-- owner looks. within and every are durations as written (3d), read in
-- time_zone, the zone of whoever set them. overdue_at is when a wait step
-- was reported past its current due, so it is reported once per due; moving
-- the due or reopening the step clears it. session_id is the task session
-- a running step was claimed under, if any. rework is the step's prepared
-- rework, the steps every pushback of it adds in front of it: a JSON list of
-- step definitions, NULL when it has none. params are the step's inputs,
-- set by whoever plans it and never read by Koll: a JSON list of {key,
-- value} in the order written, NULL when it has none; a timer has none.
-- group_id is the group a step is in, set when the step is made and never
-- changed; NULL for a step in none.
CREATE TABLE steps (
    id              INTEGER PRIMARY KEY,
    task_id         INTEGER NOT NULL REFERENCES tasks(id),
    slug            TEXT    NOT NULL,
    section_id      INTEGER NOT NULL REFERENCES sections(id),
    position        INTEGER NOT NULL,
    title           TEXT    NOT NULL,
    description     TEXT    NOT NULL DEFAULT '',
    state           TEXT    NOT NULL DEFAULT 'open'
                    CHECK (state IN ('open', 'running', 'waiting', 'done', 'dropped')),
    owner_kind      TEXT    CHECK (owner_kind IN ('member', 'human', 'agent')),
    owner_member_id INTEGER REFERENCES members(id),
    due             TEXT,
    claimed_by      INTEGER REFERENCES members(id),
    claimed_at      TEXT,
    drop_reason     TEXT    NOT NULL DEFAULT '',
    ready           INTEGER NOT NULL DEFAULT 0 CHECK (ready IN (0, 1)),
    version         INTEGER NOT NULL DEFAULT 1,
    created_by      INTEGER NOT NULL REFERENCES members(id),
    created_at      TEXT    NOT NULL,
    updated_at      TEXT    NOT NULL,
    finished_by     INTEGER REFERENCES members(id), -- who completed or dropped it
    finished_at     TEXT,
    kind            TEXT    NOT NULL DEFAULT 'work' CHECK (kind IN ('work', 'wait', 'timer'))
                    CHECK (kind <> 'timer' OR owner_kind IS NULL),
    started_at      TEXT,
    within          TEXT    CHECK (kind <> 'work' OR within IS NULL)
                    CHECK (kind = 'work' OR due IS NOT NULL OR within IS NOT NULL),
    every           TEXT    CHECK (kind = 'wait' OR every IS NULL),
    time_zone       TEXT,
    overdue_at      TEXT,
    session_id      INTEGER REFERENCES task_sessions(id),
    rework          TEXT,
    params          TEXT    CHECK (kind <> 'timer' OR params IS NULL),
    group_id        INTEGER REFERENCES step_groups(id),
    UNIQUE (task_id, slug),
    CHECK ((owner_kind = 'member') = (owner_member_id IS NOT NULL))
) STRICT;
CREATE INDEX steps_section ON steps(section_id, position);
CREATE INDEX steps_ready ON steps(ready, task_id) WHERE ready = 1;
CREATE INDEX steps_group ON steps(group_id) WHERE group_id IS NOT NULL;
-- The scheduler also sleeps until the earliest due of a started wait step
-- not yet reported past it.
CREATE INDEX steps_wait_due ON steps(due)
    WHERE kind = 'wait' AND overdue_at IS NULL AND started_at IS NOT NULL AND state IN ('open', 'waiting');

-- after links are within one task; cycles are refused when they are written.
CREATE TABLE step_after (
    step_id       INTEGER NOT NULL REFERENCES steps(id),
    after_step_id INTEGER NOT NULL REFERENCES steps(id),
    PRIMARY KEY (step_id, after_step_id),
    CHECK (step_id <> after_step_id)
) STRICT, WITHOUT ROWID;
CREATE INDEX step_after_after ON step_after(after_step_id);

-- A field's value is NULL until it is filled.
CREATE TABLE step_fields (
    step_id   INTEGER NOT NULL REFERENCES steps(id),
    key       TEXT    NOT NULL,
    label     TEXT    NOT NULL DEFAULT '',
    required  INTEGER NOT NULL DEFAULT 1 CHECK (required IN (0, 1)),
    position  INTEGER NOT NULL,
    value     TEXT,
    filled_by INTEGER REFERENCES members(id),
    filled_at TEXT,
    PRIMARY KEY (step_id, key)
) STRICT, WITHOUT ROWID;

-- history is append-only: one or more rows per command, written in the
-- command's transaction. AUTOINCREMENT because id doubles as a cursor ("since
-- you last looked", live-update replay), and a reused id would hide an entry
-- from a client that already passed it. Tasks and steps are never deleted, so
-- every row keeps its references. session_id is the task session the change
-- was made in, if any.
CREATE TABLE history (
    id       INTEGER PRIMARY KEY AUTOINCREMENT,
    board_id INTEGER NOT NULL REFERENCES boards(id),
    task_id  INTEGER NOT NULL REFERENCES tasks(id),
    step_id  INTEGER REFERENCES steps(id),
    actor_id INTEGER REFERENCES members(id), -- NULL when the clock made the change
    at       TEXT    NOT NULL,
    kind     TEXT    NOT NULL,
    reason   TEXT    NOT NULL DEFAULT '',
    data     TEXT    NOT NULL DEFAULT '{}' CHECK (json_valid(data)),
    session_id INTEGER REFERENCES task_sessions(id)
) STRICT;
CREATE INDEX history_task ON history(task_id, id);
CREATE INDEX history_board ON history(board_id, id);

-- Attention: who is asked to look at a task, and why. An item is open until
-- cleared_at is set; cleared items stay as the record of what was asked.
-- source_history_id is the attention.added entry that opened it. Items with
-- the reason 'unattended' are written by reconcile alone; 'overdue' ones are
-- added when a wait passes its due and cleared by reconcile once it is
-- finished or its due moves later; 'pushed_back' ones are reconcile's alone,
-- open for the driver while a gate is held.
CREATE TABLE attention (
    id                INTEGER PRIMARY KEY,
    task_id           INTEGER NOT NULL REFERENCES tasks(id),
    member_id         INTEGER NOT NULL REFERENCES members(id),
    step_id           INTEGER REFERENCES steps(id),
    reason_kind       TEXT    NOT NULL
                      CHECK (reason_kind IN ('mention', 'steering', 'unattended', 'driver', 'manual', 'overdue', 'pushed_back')),
    reason_text       TEXT    NOT NULL DEFAULT '',
    source_history_id INTEGER NOT NULL REFERENCES history(id),
    created_at        TEXT    NOT NULL,
    cleared_at        TEXT,
    cleared_by        INTEGER REFERENCES members(id) -- NULL when reconcile cleared it
) STRICT;
CREATE INDEX attention_open_task ON attention(task_id) WHERE cleared_at IS NULL;
CREATE INDEX attention_open_member ON attention(member_id, task_id) WHERE cleared_at IS NULL;

-- Waits: why a waiting step is paused. An 'ask' waits on members (its
-- targets are in wait_targets) and holds their answer; a 'wait' waits on
-- something outside Koll (waiting_on) or on the clock (until). prompt is an
-- ask's question or a wait's note. A step's current wait is the one with
-- resolved_at NULL, and a step is 'waiting' exactly while it has one.
-- resolved_by is NULL when the clock ended the wait (its until passed).
-- due is an ask's: when it should be answered by. overdue_at is when an ask
-- was reported past its due, so it is reported once.
CREATE TABLE waits (
    id          INTEGER PRIMARY KEY,
    step_id     INTEGER NOT NULL REFERENCES steps(id),
    flavor      TEXT    NOT NULL CHECK (flavor IN ('ask', 'wait')),
    waiting_on  TEXT    NOT NULL DEFAULT '',
    until       TEXT,
    prompt      TEXT    NOT NULL DEFAULT '',
    answer      TEXT,
    created_by  INTEGER NOT NULL REFERENCES members(id),
    created_at  TEXT    NOT NULL,
    resolved_at TEXT,
    resolved_by INTEGER REFERENCES members(id),
    due         TEXT    CHECK (flavor = 'ask' OR due IS NULL),
    overdue_at  TEXT,
    CHECK (flavor = 'wait' OR until IS NULL),
    CHECK (flavor = 'ask' OR answer IS NULL)
) STRICT;
CREATE INDEX waits_step ON waits(step_id, id);
CREATE UNIQUE INDEX waits_current ON waits(step_id) WHERE resolved_at IS NULL;
-- The scheduler sleeps until the earliest of these.
CREATE INDEX waits_until ON waits(until) WHERE resolved_at IS NULL AND until IS NOT NULL;
-- And until the earliest due of a current ask not yet reported past it.
CREATE INDEX waits_ask_due ON waits(due) WHERE resolved_at IS NULL AND overdue_at IS NULL AND due IS NOT NULL;

-- Who an ask is for: a member, or everyone in a pool.
CREATE TABLE wait_targets (
    wait_id   INTEGER NOT NULL REFERENCES waits(id),
    member_id INTEGER REFERENCES members(id),
    pool      TEXT    CHECK (pool IN ('human', 'agent')),
    CHECK ((member_id IS NULL) <> (pool IS NULL))
) STRICT;
CREATE INDEX wait_targets_wait ON wait_targets(wait_id);
CREATE INDEX wait_targets_member ON wait_targets(member_id) WHERE member_id IS NOT NULL;

CREATE TABLE comments (
    id         INTEGER PRIMARY KEY,
    task_id    INTEGER NOT NULL REFERENCES tasks(id),
    step_id    INTEGER REFERENCES steps(id),
    author_id  INTEGER NOT NULL REFERENCES members(id),
    body       TEXT    NOT NULL,
    created_at TEXT    NOT NULL
) STRICT;
CREATE INDEX comments_task ON comments(task_id, id);

-- A pushback is a no that ended a gate's turn: the gate's number-th, which
-- opened its round number+1. turn_started_at is when the turn it ended
-- began; the note is the comment. A key names what came back, so the same
-- answer pushes back once.
CREATE TABLE pushbacks (
    id              INTEGER PRIMARY KEY,
    task_id         INTEGER NOT NULL REFERENCES tasks(id),
    gate_id         INTEGER NOT NULL REFERENCES steps(id),
    number          INTEGER NOT NULL CHECK (number >= 1),
    turn_started_at TEXT    NOT NULL,
    pushed_back_at  TEXT    NOT NULL,
    pushed_back_by  INTEGER NOT NULL REFERENCES members(id),
    comment_id      INTEGER NOT NULL REFERENCES comments(id),
    key             TEXT,
    UNIQUE (gate_id, number),
    UNIQUE (gate_id, key)
) STRICT;
CREATE INDEX pushbacks_task ON pushbacks(task_id);

-- round_steps puts a step in the round a pushback opened. A step is in at
-- most one round, and stays in it.
CREATE TABLE round_steps (
    step_id     INTEGER PRIMARY KEY REFERENCES steps(id),
    pushback_id INTEGER NOT NULL REFERENCES pushbacks(id)
) STRICT;
CREATE INDEX round_steps_pushback ON round_steps(pushback_id);

-- replacements are the steps a step dropped with --instead named: the steps
-- after it came after them instead.
CREATE TABLE replacements (
    step_id INTEGER NOT NULL REFERENCES steps(id),
    by_id   INTEGER NOT NULL REFERENCES steps(id),
    PRIMARY KEY (step_id, by_id)
) STRICT, WITHOUT ROWID;

-- Queries.

-- member_cursors is how far each member has read "since you last looked": a
-- history id. It moves only when the member marks what they were shown as
-- seen, never on a read, so entries that arrive while a view is open are not
-- skipped.
CREATE TABLE member_cursors (
    member_id            INTEGER PRIMARY KEY REFERENCES members(id),
    last_seen_history_id INTEGER NOT NULL
) STRICT;

-- The queue's and Waiting's lookups: running steps by holder, and asks by the
-- pool they are for.
CREATE INDEX steps_running ON steps(claimed_by) WHERE state = 'running';
CREATE INDEX wait_targets_pool ON wait_targets(pool) WHERE pool IS NOT NULL;

-- Artifacts: a task's case file.

-- blobs registers every object in the blob store (blobs/sha256/<2>/<hash>).
-- Every reference to an object is a foreign key to this table, and the
-- startup sweep deletes only files with no row here, so a referenced object
-- always survives. Rows are never deleted in v1.
CREATE TABLE blobs (
    sha256     TEXT    PRIMARY KEY,
    size       INTEGER NOT NULL,
    created_at TEXT    NOT NULL
) STRICT, WITHOUT ROWID;

-- An artifact is on a task, or on one of its steps when step_id is set. A
-- note's text is in note_versions (version is its current one); a link has
-- a url and an optional note; a file names its object, with the name and
-- media type it was uploaded with. Deleting is soft: deleted_at is set and
-- a file's object stays.
CREATE TABLE artifacts (
    id          INTEGER PRIMARY KEY,
    task_id     INTEGER NOT NULL REFERENCES tasks(id),
    step_id     INTEGER REFERENCES steps(id),
    kind        TEXT    NOT NULL CHECK (kind IN ('note', 'link', 'file')),
    title       TEXT    NOT NULL,
    url         TEXT    NOT NULL DEFAULT '',
    note        TEXT    NOT NULL DEFAULT '',
    blob_sha256 TEXT    REFERENCES blobs(sha256),
    file_name   TEXT    NOT NULL DEFAULT '',
    media_type  TEXT    NOT NULL DEFAULT '',
    size        INTEGER NOT NULL DEFAULT 0,
    version     INTEGER NOT NULL DEFAULT 1,
    created_by  INTEGER NOT NULL REFERENCES members(id),
    created_at  TEXT    NOT NULL,
    updated_at  TEXT    NOT NULL,
    deleted_at  TEXT,
    CHECK ((kind = 'file') = (blob_sha256 IS NOT NULL)),
    CHECK ((kind = 'link') = (url <> ''))
) STRICT;
CREATE INDEX artifacts_task ON artifacts(task_id, id);

-- Every saved version of a note, so none is ever lost to an edit.
CREATE TABLE note_versions (
    artifact_id INTEGER NOT NULL REFERENCES artifacts(id),
    version     INTEGER NOT NULL,
    body        TEXT    NOT NULL,
    created_by  INTEGER NOT NULL REFERENCES members(id),
    created_at  TEXT    NOT NULL,
    PRIMARY KEY (artifact_id, version)
) STRICT, WITHOUT ROWID;

-- Delivery.

-- A webhook subscription is instance-wide: board_ids NULL means every board,
-- including boards made later, and an empty event_types list means every
-- event type. Both lists are JSON arrays. The secret signs every delivery, so
-- it is kept as given rather than hashed.
CREATE TABLE webhook_subscriptions (
    id          INTEGER PRIMARY KEY,
    url         TEXT    NOT NULL,
    secret      TEXT    NOT NULL,
    board_ids   TEXT    CHECK (board_ids IS NULL OR json_valid(board_ids)),
    event_types TEXT    NOT NULL DEFAULT '[]' CHECK (json_valid(event_types)),
    created_at  TEXT    NOT NULL,
    disabled_at TEXT
) STRICT;

-- The outbox: one row per delivery, written in the transaction of the
-- commit it reports, so a rolled-back change is never sent and a committed
-- one is never lost. payload is the list of events; the body sent wraps it
-- with the row's id and created_at, so every retry sends the same bytes. A
-- row is pending until delivered_at or failed_at is set.
CREATE TABLE outbox (
    id              INTEGER PRIMARY KEY,
    target          TEXT    NOT NULL CHECK (target IN ('webhook', 'ntfy')),
    subscription_id INTEGER REFERENCES webhook_subscriptions(id),
    member_id       INTEGER REFERENCES members(id),
    payload         TEXT    NOT NULL CHECK (json_valid(payload)),
    attempts        INTEGER NOT NULL DEFAULT 0,
    created_at      TEXT    NOT NULL,
    next_attempt_at TEXT    NOT NULL,
    delivered_at    TEXT,
    failed_at       TEXT,
    last_error      TEXT    NOT NULL DEFAULT '',
    CHECK ((target = 'webhook') = (subscription_id IS NOT NULL)),
    CHECK ((target = 'ntfy') = (member_id IS NOT NULL))
) STRICT;
CREATE INDEX outbox_pending ON outbox(next_attempt_at) WHERE delivered_at IS NULL AND failed_at IS NULL;
CREATE INDEX outbox_subscription ON outbox(subscription_id) WHERE subscription_id IS NOT NULL;
CREATE INDEX outbox_errors ON outbox(id) WHERE last_error <> '';

-- Where a human's push notifications go: an ntfy topic URL and, for a
-- protected topic, an access token, kept as given since it is sent. A
-- removed target keeps its row with disabled_at set; setting one again
-- replaces it.
CREATE TABLE ntfy_targets (
    member_id   INTEGER PRIMARY KEY REFERENCES members(id),
    url         TEXT    NOT NULL,
    token       TEXT,
    created_at  TEXT    NOT NULL,
    disabled_at TEXT
) STRICT;
