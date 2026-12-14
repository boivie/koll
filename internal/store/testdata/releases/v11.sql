-- A release's database at schema version 11: its schema and a row in every table.
-- Written by TestWriteReleaseFixture (release_fixture_test.go); never edited.

PRAGMA user_version = 11;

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

CREATE TABLE sessions (
    id           INTEGER PRIMARY KEY,
    member_id    INTEGER NOT NULL REFERENCES members(id),
    token_hash   TEXT    NOT NULL UNIQUE,
    created_at   TEXT    NOT NULL,
    last_seen_at TEXT    NOT NULL,
    revoked_at   TEXT
) STRICT;

CREATE INDEX sessions_member ON sessions(member_id);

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

CREATE TABLE instance_settings (
    id                INTEGER PRIMARY KEY CHECK (id = 1),
    default_time_zone TEXT    NOT NULL DEFAULT 'UTC',
    public_url        TEXT    NOT NULL DEFAULT ''
) STRICT;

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

CREATE TABLE sections (
    id       INTEGER PRIMARY KEY,
    task_id  INTEGER NOT NULL REFERENCES tasks(id),
    slug     TEXT    NOT NULL,
    title    TEXT    NOT NULL,
    position INTEGER NOT NULL,
    UNIQUE (task_id, slug)
) STRICT;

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

CREATE INDEX steps_wait_due ON steps(due)
    WHERE kind = 'wait' AND overdue_at IS NULL AND started_at IS NOT NULL AND state IN ('open', 'waiting');

CREATE TABLE step_after (
    step_id       INTEGER NOT NULL REFERENCES steps(id),
    after_step_id INTEGER NOT NULL REFERENCES steps(id),
    PRIMARY KEY (step_id, after_step_id),
    CHECK (step_id <> after_step_id)
) STRICT, WITHOUT ROWID;

CREATE INDEX step_after_after ON step_after(after_step_id);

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

CREATE INDEX waits_until ON waits(until) WHERE resolved_at IS NULL AND until IS NOT NULL;

CREATE INDEX waits_ask_due ON waits(due) WHERE resolved_at IS NULL AND overdue_at IS NULL AND due IS NOT NULL;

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

CREATE TABLE round_steps (
    step_id     INTEGER PRIMARY KEY REFERENCES steps(id),
    pushback_id INTEGER NOT NULL REFERENCES pushbacks(id)
) STRICT;

CREATE INDEX round_steps_pushback ON round_steps(pushback_id);

CREATE TABLE replacements (
    step_id INTEGER NOT NULL REFERENCES steps(id),
    by_id   INTEGER NOT NULL REFERENCES steps(id),
    PRIMARY KEY (step_id, by_id)
) STRICT, WITHOUT ROWID;

CREATE TABLE member_cursors (
    member_id            INTEGER PRIMARY KEY REFERENCES members(id),
    last_seen_history_id INTEGER NOT NULL
) STRICT;

CREATE INDEX steps_running ON steps(claimed_by) WHERE state = 'running';

CREATE INDEX wait_targets_pool ON wait_targets(pool) WHERE pool IS NOT NULL;

CREATE TABLE blobs (
    sha256     TEXT    PRIMARY KEY,
    size       INTEGER NOT NULL,
    created_at TEXT    NOT NULL
) STRICT, WITHOUT ROWID;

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

CREATE TABLE note_versions (
    artifact_id INTEGER NOT NULL REFERENCES artifacts(id),
    version     INTEGER NOT NULL,
    body        TEXT    NOT NULL,
    created_by  INTEGER NOT NULL REFERENCES members(id),
    created_at  TEXT    NOT NULL,
    PRIMARY KEY (artifact_id, version)
) STRICT, WITHOUT ROWID;

CREATE TABLE webhook_subscriptions (
    id          INTEGER PRIMARY KEY,
    url         TEXT    NOT NULL,
    secret      TEXT    NOT NULL,
    board_ids   TEXT    CHECK (board_ids IS NULL OR json_valid(board_ids)),
    event_types TEXT    NOT NULL DEFAULT '[]' CHECK (json_valid(event_types)),
    created_at  TEXT    NOT NULL,
    disabled_at TEXT
) STRICT;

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

CREATE TABLE ntfy_targets (
    member_id   INTEGER PRIMARY KEY REFERENCES members(id),
    url         TEXT    NOT NULL,
    token       TEXT,
    created_at  TEXT    NOT NULL,
    disabled_at TEXT
) STRICT;

INSERT INTO members (id, handle, display_name, kind, is_admin, time_zone, created_at, disabled_at) VALUES (1, 'ada', 'Ada', 'human', 1, 'Europe/Stockholm', '2027-01-04T08:00:00.000000000Z', NULL);
INSERT INTO members (id, handle, display_name, kind, is_admin, time_zone, created_at, disabled_at) VALUES (2, 'scout', 'Scout', 'agent', 0, NULL, '2027-01-04T08:05:00.000000000Z', NULL);
INSERT INTO members (id, handle, display_name, kind, is_admin, time_zone, created_at, disabled_at) VALUES (3, 'bo', 'Bo', 'human', 0, NULL, '2027-01-04T08:10:00.000000000Z', '2027-01-20T12:00:00.000000000Z');
INSERT INTO boards (id, slug, name, created_at, archived_at) VALUES (1, 'home', 'Home', '2027-01-04T08:01:00.000000000Z', NULL);
INSERT INTO board_members (board_id, member_id, added_at) VALUES (1, 1, '2027-01-04T08:01:00.000000000Z');
INSERT INTO board_members (board_id, member_id, added_at) VALUES (1, 2, '2027-01-04T08:06:00.000000000Z');
INSERT INTO api_tokens (id, member_id, token_hash, label, created_at, last_used_at, revoked_at, kind) VALUES (1, 2, '9b74c9897bac770ffc029102a200c5de9b74c9897bac770ffc029102a200c5de', 'laptop', '2027-01-04T08:06:00.000000000Z', '2027-01-05T10:00:00.000000000Z', NULL, 'session');
INSERT INTO sign_in_links (id, member_id, token_hash, created_at, expires_at, used_at) VALUES (1, 1, '2c26b46b68ffc68ff99b453c1d30413413422d706483bfa0f98a5e886266e7ae', '2027-01-04T08:00:00.000000000Z', '2027-01-04T08:15:00.000000000Z', '2027-01-04T08:02:00.000000000Z');
INSERT INTO sessions (id, member_id, token_hash, created_at, last_seen_at, revoked_at) VALUES (1, 1, 'fcde2b2edba56bf408601fb721fe9b5c338d10ee429ea04fae5511b68fbf8fb9', '2027-01-04T08:02:00.000000000Z', '2027-01-05T09:00:00.000000000Z', NULL);
INSERT INTO task_sessions (id, member_id, task_id, token_id, label, created_at, last_seen_at, ended_at, ended_reason, ended_by, replaced_by, url) VALUES (1, 2, 1, 1, 'gate-a', '2027-01-05T08:00:00.000000000Z', '2027-01-05T08:30:00.000000000Z', '2027-01-05T08:55:00.000000000Z', 'taken_over', 2, 2, '');
INSERT INTO task_sessions (id, member_id, task_id, token_id, label, created_at, last_seen_at, ended_at, ended_reason, ended_by, replaced_by, url) VALUES (2, 2, 1, 1, 'gate-b', '2027-01-05T08:55:00.000000000Z', '2027-01-05T10:00:00.000000000Z', NULL, NULL, NULL, NULL, 'https://claude.ai/code/session_01abc');
INSERT INTO instance_settings (id, default_time_zone, public_url) VALUES (1, 'Europe/Stockholm', 'https://koll.example.com');
INSERT INTO tasks (id, board_id, slug, title, description, summary, state, state_reason, driver_id, due, unattended, version, created_by, created_at, updated_at) VALUES (1, 1, 'fix-the-gate', 'Fix the gate', 'It sticks when it rains.', 'Hinges bought; asking about a painter.', 'active', '', 1, '2027-02-01T17:00:00.000000000Z', 0, 2, 1, '2027-01-04T09:00:00.000000000Z', '2027-01-05T10:00:00.000000000Z');
INSERT INTO decisions (task_id, key, value, updated_by, updated_at) VALUES (1, 'paint', 'green', 1, '2027-01-04T09:30:00.000000000Z');
INSERT INTO sections (id, task_id, slug, title, position) VALUES (1, 1, 'prep', 'Preparation', 1);
INSERT INTO step_groups (id, task_id, slug, title, description, version, created_by, created_at, updated_at) VALUES (1, 1, 'paint-the-gate', 'Paint the gate', 'Two coats, the old colour.', 1, 1, '2027-01-05T10:05:00.000000000Z', '2027-01-05T10:05:00.000000000Z');
INSERT INTO steps (id, task_id, slug, section_id, position, title, description, state, owner_kind, owner_member_id, due, claimed_by, claimed_at, drop_reason, ready, version, created_by, created_at, updated_at, finished_by, finished_at, kind, started_at, within, every, time_zone, overdue_at, session_id, rework, params, group_id) VALUES (1, 1, 'buy-hinges', 1, 1, 'Buy hinges', 'Brass, two of them.', 'done', 'member', 1, NULL, 1, '2027-01-04T10:00:00.000000000Z', '', 0, 3, 1, '2027-01-04T09:00:00.000000000Z', '2027-01-04T15:00:00.000000000Z', 1, '2027-01-04T15:00:00.000000000Z', 'work', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL);
INSERT INTO steps (id, task_id, slug, section_id, position, title, description, state, owner_kind, owner_member_id, due, claimed_by, claimed_at, drop_reason, ready, version, created_by, created_at, updated_at, finished_by, finished_at, kind, started_at, within, every, time_zone, overdue_at, session_id, rework, params, group_id) VALUES (2, 1, 'find-a-painter', 1, 2, 'Find a painter', '', 'waiting', 'agent', NULL, '2027-01-20T17:00:00.000000000Z', 2, '2027-01-05T09:00:00.000000000Z', '', 0, 2, 1, '2027-01-04T09:00:00.000000000Z', '2027-01-05T10:00:00.000000000Z', NULL, NULL, 'work', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL);
INSERT INTO steps (id, task_id, slug, section_id, position, title, description, state, owner_kind, owner_member_id, due, claimed_by, claimed_at, drop_reason, ready, version, created_by, created_at, updated_at, finished_by, finished_at, kind, started_at, within, every, time_zone, overdue_at, session_id, rework, params, group_id) VALUES (3, 1, 'ask-the-neighbours', 1, 3, 'Ask the neighbours', '', 'dropped', 'member', 1, NULL, NULL, NULL, '', 0, 1, 1, '2027-01-05T10:02:00.000000000Z', '2027-01-05T10:03:00.000000000Z', NULL, NULL, 'work', NULL, NULL, NULL, NULL, NULL, NULL, '[{"title":"Ask again"}]', '[{"key":"street","value":"Storgatan"}]', NULL);
INSERT INTO steps (id, task_id, slug, section_id, position, title, description, state, owner_kind, owner_member_id, due, claimed_by, claimed_at, drop_reason, ready, version, created_by, created_at, updated_at, finished_by, finished_at, kind, started_at, within, every, time_zone, overdue_at, session_id, rework, params, group_id) VALUES (4, 1, 'paint-the-gate-prime', 1, 4, 'Prime it', '', 'open', 'human', NULL, NULL, NULL, NULL, '', 0, 1, 1, '2027-01-05T10:05:00.000000000Z', '2027-01-05T10:05:00.000000000Z', NULL, NULL, 'work', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 1);
INSERT INTO steps (id, task_id, slug, section_id, position, title, description, state, owner_kind, owner_member_id, due, claimed_by, claimed_at, drop_reason, ready, version, created_by, created_at, updated_at, finished_by, finished_at, kind, started_at, within, every, time_zone, overdue_at, session_id, rework, params, group_id) VALUES (5, 1, 'paint-the-gate-coats', 1, 5, 'Two coats', '', 'open', 'human', NULL, NULL, NULL, NULL, '', 0, 1, 1, '2027-01-05T10:05:00.000000000Z', '2027-01-05T10:05:00.000000000Z', NULL, NULL, 'work', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 1);
INSERT INTO step_after (step_id, after_step_id) VALUES (2, 1);
INSERT INTO step_fields (step_id, key, label, required, position, value, filled_by, filled_at) VALUES (1, 'receipt', 'Receipt number', 1, 1, 'K-1042', 1, '2027-01-04T15:00:00.000000000Z');
INSERT INTO history (id, board_id, task_id, step_id, actor_id, at, kind, reason, data, session_id) VALUES (1, 1, 1, NULL, 1, '2027-01-04T09:00:00.000000000Z', 'task.created', '', '{"title":"Fix the gate"}', NULL);
INSERT INTO history (id, board_id, task_id, step_id, actor_id, at, kind, reason, data, session_id) VALUES (2, 1, 1, 1, NULL, '2027-01-04T14:00:00.000000000Z', 'step.resumed', 'the shop called', '{}', NULL);
INSERT INTO history (id, board_id, task_id, step_id, actor_id, at, kind, reason, data, session_id) VALUES (3, 1, 1, 1, 1, '2027-01-04T15:00:00.000000000Z', 'step.completed', '', '{}', NULL);
INSERT INTO history (id, board_id, task_id, step_id, actor_id, at, kind, reason, data, session_id) VALUES (4, 1, 1, 2, 2, '2027-01-05T10:00:00.000000000Z', 'step.asked', '', '{"wait_id":2}', 2);
INSERT INTO history (id, board_id, task_id, step_id, actor_id, at, kind, reason, data, session_id) VALUES (5, 1, 1, 2, 2, '2027-01-05T10:00:00.000000000Z', 'attention.added', '', '{"member":"ada","reason":"mention"}', 2);
INSERT INTO attention (id, task_id, member_id, step_id, reason_kind, reason_text, source_history_id, created_at, cleared_at, cleared_by) VALUES (1, 1, 1, 2, 'mention', 'Which painter?', 5, '2027-01-05T10:00:00.000000000Z', NULL, NULL);
INSERT INTO waits (id, step_id, flavor, waiting_on, until, prompt, answer, created_by, created_at, resolved_at, resolved_by, due, overdue_at) VALUES (1, 1, 'wait', 'the hardware shop', '2027-01-04T14:00:00.000000000Z', 'Hinges on order', NULL, 1, '2027-01-04T11:00:00.000000000Z', '2027-01-04T14:00:00.000000000Z', NULL, NULL, NULL);
INSERT INTO waits (id, step_id, flavor, waiting_on, until, prompt, answer, created_by, created_at, resolved_at, resolved_by, due, overdue_at) VALUES (2, 2, 'ask', '', NULL, 'Which painter do we use?', NULL, 2, '2027-01-05T10:00:00.000000000Z', NULL, NULL, NULL, NULL);
INSERT INTO wait_targets (wait_id, member_id, pool) VALUES (2, NULL, 'human');
INSERT INTO wait_targets (wait_id, member_id, pool) VALUES (2, 1, NULL);
INSERT INTO comments (id, task_id, step_id, author_id, body, created_at) VALUES (1, 1, 2, 2, 'Two quotes so far; see the case file.', '2027-01-05T10:01:00.000000000Z');
INSERT INTO pushbacks (id, task_id, gate_id, number, turn_started_at, pushed_back_at, pushed_back_by, comment_id, key) VALUES (1, 1, 2, 1, '2027-01-05T09:00:00.000000000Z', '2027-01-05T10:01:00.000000000Z', 2, 1, 'quote-7');
INSERT INTO round_steps (step_id, pushback_id) VALUES (3, 1);
INSERT INTO replacements (step_id, by_id) VALUES (3, 1);
INSERT INTO member_cursors (member_id, last_seen_history_id) VALUES (1, 3);
INSERT INTO blobs (sha256, size, created_at) VALUES ('3a6eb0790f39ac87c94f3856b2dd2c5d110e6811602261a9a923d3bb23adc8b7', 1234, '2027-01-04T15:00:00.000000000Z');
INSERT INTO artifacts (id, task_id, step_id, kind, title, url, note, blob_sha256, file_name, media_type, size, version, created_by, created_at, updated_at, deleted_at) VALUES (1, 1, NULL, 'note', 'Measurements', '', '', NULL, '', '', 0, 2, 1, '2027-01-04T09:10:00.000000000Z', '2027-01-04T09:20:00.000000000Z', NULL);
INSERT INTO artifacts (id, task_id, step_id, kind, title, url, note, blob_sha256, file_name, media_type, size, version, created_by, created_at, updated_at, deleted_at) VALUES (2, 1, 1, 'file', 'Receipt', '', '', '3a6eb0790f39ac87c94f3856b2dd2c5d110e6811602261a9a923d3bb23adc8b7', 'receipt.pdf', 'application/pdf', 1234, 1, 1, '2027-01-04T15:00:00.000000000Z', '2027-01-04T15:00:00.000000000Z', NULL);
INSERT INTO artifacts (id, task_id, step_id, kind, title, url, note, blob_sha256, file_name, media_type, size, version, created_by, created_at, updated_at, deleted_at) VALUES (3, 1, NULL, 'link', 'Hinge shop', 'https://example.com/hinges', 'the brass ones', NULL, '', '', 0, 1, 2, '2027-01-04T09:15:00.000000000Z', '2027-01-04T09:15:00.000000000Z', '2027-01-04T16:00:00.000000000Z');
INSERT INTO note_versions (artifact_id, version, body, created_by, created_at) VALUES (1, 1, 'The gate is 90 cm.', 1, '2027-01-04T09:10:00.000000000Z');
INSERT INTO note_versions (artifact_id, version, body, created_by, created_at) VALUES (1, 2, 'The gate is 92 cm.', 1, '2027-01-04T09:20:00.000000000Z');
INSERT INTO webhook_subscriptions (id, url, secret, board_ids, event_types, created_at, disabled_at) VALUES (1, 'https://example.com/koll-hook', 'whsec_0123456789abcdef', '[1]', '["step.completed"]', '2027-01-04T08:30:00.000000000Z', NULL);
INSERT INTO outbox (id, target, subscription_id, member_id, payload, attempts, created_at, next_attempt_at, delivered_at, failed_at, last_error) VALUES (1, 'webhook', 1, NULL, '[{"type":"step.completed","board":"home","task":"fix-the-gate","step":"buy-hinges"}]', 1, '2027-01-04T15:00:00.000000000Z', '2027-01-04T15:00:00.000000000Z', '2027-01-04T15:00:01.000000000Z', NULL, '');
INSERT INTO outbox (id, target, subscription_id, member_id, payload, attempts, created_at, next_attempt_at, delivered_at, failed_at, last_error) VALUES (2, 'ntfy', NULL, 1, '[{"type":"attention.added","board":"home","task":"fix-the-gate"}]', 3, '2027-01-05T10:00:00.000000000Z', '2027-01-05T10:04:00.000000000Z', NULL, NULL, 'connection refused');
INSERT INTO ntfy_targets (member_id, url, token, created_at, disabled_at) VALUES (1, 'https://ntfy.example.com/koll-ada', 'tk_0123456789abcdef', '2027-01-04T08:20:00.000000000Z', NULL);
