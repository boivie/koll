// Package types holds the HTTP API's request and response bodies. The Huma
// handlers and the CLI's HTTP client both use them, so the two cannot drift;
// it imports nothing from the rest of Koll, so the CLI stays a thin client.
package types

import "time"

// Version is GET /api/v1/version.
type Version struct {
	ServerVersion    string `json:"server_version" doc:"The server binary's version."`
	MinClientVersion string `json:"min_client_version" doc:"The oldest koll CLI this server accepts."`
	SchemaVersion    int    `json:"schema_version" doc:"The database schema version."`
}

// Error is the body of every error response.
type Error struct {
	Code    string        `json:"code" doc:"A stable code: not_found, invalid, conflict, claimed, not_ready, missing_fields, reason_required, forbidden, forbidden_for_agents, client_too_old, unauthenticated, internal."`
	Message string        `json:"message" doc:"What went wrong and what to do about it."`
	Details *ErrorDetails `json:"details,omitempty"`
}

// ErrorDetails says more about some errors.
type ErrorDetails struct {
	MissingFields []string     `json:"missing_fields,omitempty" doc:"Fields that must be filled before the step can be completed."`
	Claimant      string       `json:"claimant,omitempty" doc:"Who holds the claim."`
	Errors        []FieldError `json:"errors,omitempty" doc:"Every validation error, so all can be fixed at once."`
	// CurrentVersion is set on a version conflict.
	CurrentVersion int `json:"current_version,omitempty" doc:"On a version conflict: the version the task or step is at now."`
	// Candidates is set when a short reference is ambiguous.
	Candidates []string `json:"candidates,omitempty" doc:"On an ambiguous reference: every full path it could mean."`
}

// FieldError is one validation error.
type FieldError struct {
	Location string `json:"location,omitempty" doc:"Where the error is, such as body.title, or sections[0].steps[1].after in a plan document."`
	Message  string `json:"message"`
}

// Member is a human or an agent.
type Member struct {
	Handle      string     `json:"handle" doc:"Unique; used for @mentions, owners and ask targets."`
	DisplayName string     `json:"display_name"`
	Kind        string     `json:"kind" enum:"human,agent"`
	IsAdmin     bool       `json:"is_admin"`
	TimeZone    string     `json:"time_zone,omitempty" doc:"The member's own IANA time zone; empty means the instance default."`
	CreatedAt   time.Time  `json:"created_at"`
	DisabledAt  *time.Time `json:"disabled_at,omitempty" doc:"Set when the member is disabled and can no longer sign in or use a token."`
}

// MemberRef names a member where the rest of them is not needed.
type MemberRef struct {
	Handle      string `json:"handle"`
	DisplayName string `json:"display_name"`
	Kind        string `json:"kind" enum:"human,agent"`
}

// Members is a list of members.
type Members struct {
	Members []Member `json:"members"`
}

// Me is the calling member, GET /me.
type Me struct {
	Member            Member       `json:"member"`
	EffectiveTimeZone string       `json:"effective_time_zone" doc:"The zone times are read in: the member's own, else the instance default."`
	Boards            []Board      `json:"boards" doc:"The boards the member is on."`
	TokenKind         string       `json:"token_kind,omitempty" enum:"full,session" doc:"The kind of API token the request was sent with; empty for a browser session."`
	Session           *TaskSession `json:"session,omitempty" doc:"The task session the request was sent in (the Koll-Session header)."`
}

// UpdateMe is PATCH /me.
type UpdateMe struct {
	TimeZone *string `json:"time_zone,omitempty" doc:"An IANA time zone such as Europe/Stockholm; empty goes back to the instance default."`
}

// Board is a board. Members is filled where the request asks for a board's
// detail.
type Board struct {
	Slug       string      `json:"slug"`
	Name       string      `json:"name"`
	CreatedAt  time.Time   `json:"created_at"`
	ArchivedAt *time.Time  `json:"archived_at,omitempty"`
	Members    []MemberRef `json:"members,omitempty"`
}

// BoardPresence is GET /boards/{board}/presence: who on the board is online,
// and where.
type BoardPresence struct {
	Members []MemberPresence `json:"members"`
}

// MemberPresence is one member's presence. A member is online on a task
// when it is online itself or in a session on that task, and online on the
// board when it is online itself or in any of its sessions.
type MemberPresence struct {
	Handle     string            `json:"handle"`
	Online     bool              `json:"online" doc:"Online outside any task session, and so on every task: a live stream open, or a request in the last 5 minutes."`
	LastSeenAt *time.Time        `json:"last_seen_at,omitempty" doc:"Its last request outside a session, or its last stream closing; absent when not heard from since the server started."`
	Sessions   []SessionPresence `json:"sessions" doc:"Its live task sessions on the board's tasks, each online on its own task alone."`
}

// SessionPresence is a live task session's presence.
type SessionPresence struct {
	ID         int64     `json:"id"`
	Task       string    `json:"task" doc:"The task's path."`
	Label      string    `json:"label,omitempty"`
	Online     bool      `json:"online" doc:"A live stream open in the session, or a request in it in the last 5 minutes."`
	LastSeenAt time.Time `json:"last_seen_at"`
}

// TaskPeople is GET /boards/{board}/tasks/{task}/people: who is involved in
// a task, the driver first, then those with steps to do, questions to answer
// or something to look at, then the rest, the most recently active first.
type TaskPeople struct {
	People []TaskPerson `json:"people"`
}

// TaskPerson is one member involved in a task.
type TaskPerson struct {
	Handle       string     `json:"handle"`
	Driver       bool       `json:"driver,omitempty"`
	OpenSteps    int        `json:"open_steps" doc:"Steps not done or dropped that it owns by name, or holds."`
	Asked        bool       `json:"asked,omitempty" doc:"An open question on one of the task's steps is for it by name."`
	AskedToLook  bool       `json:"asked_to_look,omitempty" doc:"It has an open Attention item on the task: the task's attention says why."`
	InSession    bool       `json:"in_session,omitempty" doc:"It has a live task session on the task."`
	Changes      int        `json:"changes" doc:"How many of the task's history entries it made."`
	LastChangeAt *time.Time `json:"last_change_at,omitempty"`
}

// Boards is a list of boards.
type Boards struct {
	Boards []Board `json:"boards"`
}

// CreateMember is POST /admin/members.
type CreateMember struct {
	Handle      string `json:"handle" doc:"Lowercase letters, digits and single hyphens, starting with a letter. human and agent are reserved."`
	DisplayName string `json:"display_name,omitempty" doc:"Defaults to the handle."`
	Kind        string `json:"kind" enum:"human,agent"`
	IsAdmin     bool   `json:"is_admin,omitempty" doc:"Only humans can be admins."`
}

// UpdateMember is PATCH /admin/members/{handle}.
type UpdateMember struct {
	IsAdmin  *bool `json:"is_admin,omitempty"`
	Disabled *bool `json:"disabled,omitempty" doc:"A disabled member's sessions and tokens stop working until they are enabled again."`
}

// CreateBoard is POST /admin/boards.
type CreateBoard struct {
	Name string `json:"name"`
	Slug string `json:"slug,omitempty" doc:"Generated from the name when left out."`
}

// UpdateBoard is PATCH /admin/boards/{board}.
type UpdateBoard struct {
	Archived bool `json:"archived" doc:"Archive the board, or bring it back."`
}

// SignInLink is a one-time link a human signs in with.
type SignInLink struct {
	ID        int64      `json:"id"`
	Member    string     `json:"member"`
	CreatedAt time.Time  `json:"created_at"`
	ExpiresAt time.Time  `json:"expires_at"`
	UsedAt    *time.Time `json:"used_at,omitempty"`
	URL       string     `json:"url,omitempty" doc:"Only when the link is created: it is not stored and cannot be shown again."`
}

// SignInLinks is a list of sign-in links.
type SignInLinks struct {
	Links []SignInLink `json:"links"`
}

// APIToken is a member's API token, without its secret.
type APIToken struct {
	ID         int64      `json:"id"`
	Member     string     `json:"member"`
	Label      string     `json:"label,omitempty"`
	CreatedAt  time.Time  `json:"created_at"`
	LastUsedAt *time.Time `json:"last_used_at,omitempty"`
	RevokedAt  *time.Time `json:"revoked_at,omitempty"`
	Kind       string     `json:"kind" enum:"full,session" doc:"full: acts as its member anywhere; session: writes only to tasks its member has a live task session on."`
}

// CreatedAPIToken is a new API token with its secret, shown this once.
type CreatedAPIToken struct {
	APIToken APIToken `json:"api_token"`
	Token    string   `json:"token" doc:"The secret, sent as Authorization: Bearer. It is not stored and cannot be shown again."`
}

// APITokens is a list of API tokens.
type APITokens struct {
	Tokens []APIToken `json:"tokens"`
}

// CreateAPIToken is POST /admin/members/{handle}/tokens.
type CreateAPIToken struct {
	Label string `json:"label,omitempty" doc:"What the token is for, such as the machine it runs on."`
	Kind  string `json:"kind,omitempty" enum:"full,session" doc:"full (the default) acts as its member anywhere; session writes only to tasks its member has a live task session on (koll session start)."`
}

// Session is a browser session.
type Session struct {
	ID         int64      `json:"id"`
	Member     string     `json:"member"`
	CreatedAt  time.Time  `json:"created_at"`
	LastSeenAt time.Time  `json:"last_seen_at"`
	RevokedAt  *time.Time `json:"revoked_at,omitempty"`
}

// Sessions is a list of sessions.
type Sessions struct {
	Sessions []Session `json:"sessions"`
}

// Settings are the instance settings.
type Settings struct {
	DefaultTimeZone string `json:"default_time_zone" doc:"The IANA time zone for members who have not set their own."`
}

// UpdateSettings is PATCH /admin/settings.
type UpdateSettings struct {
	DefaultTimeZone *string `json:"default_time_zone,omitempty"`
}

// ClientVersionHeader carries the CLI's version on every request, so the
// server can refuse a CLI older than the help it serves describes.
const ClientVersionHeader = "Koll-Client-Version"

// SessionHeader carries the id of the task session a request is sent in:
// the CLI sends it from a directory koll session start was run in.
const SessionHeader = "Koll-Session"

// TaskSession is one run of an agent on one task, started by koll session start.
type TaskSession struct {
	ID          int64      `json:"id"`
	Member      string     `json:"member"`
	Task        string     `json:"task" doc:"The task's path."`
	TaskTitle   string     `json:"task_title"`
	Label       string     `json:"label,omitempty" doc:"What the session is, such as its directory's name."`
	URL         string     `json:"url,omitempty" doc:"A link to the agent's own session, such as its Claude Code session; the steps it claims carry it as their session_url param."`
	CreatedAt   time.Time  `json:"created_at"`
	LastSeenAt  time.Time  `json:"last_seen_at" doc:"When a request was last made in it, to the minute."`
	EndedAt     *time.Time `json:"ended_at,omitempty"`
	EndedReason string     `json:"ended_reason,omitempty" enum:"taken_over,switched,deactivated,ended,token_revoked"`
	EndedBy     string     `json:"ended_by,omitempty" doc:"Who ended it, when a member did."`
	ReplacedBy  int64      `json:"replaced_by,omitempty" doc:"The session that took it over, or that its directory switched to."`
	// ReplacedByLabel names ReplacedBy to people.
	ReplacedByLabel string `json:"replaced_by_label,omitempty" doc:"The label of the session that replaced it."`
	// Running is filled in GET /me/sessions alone.
	Running []string `json:"running,omitempty" doc:"The paths of the steps it holds running; in GET /me/sessions only."`
}

// Activated is a task session just started, POST .../sessions.
type Activated struct {
	TaskSession
	TookOver *TaskSession `json:"took_over,omitempty" doc:"Your live session on the task that this one took over, as it ended."`
}

// TaskSessions is live task sessions: a task's (GET .../sessions), or
// yours across every task (GET /me/sessions).
type TaskSessions struct {
	Sessions []TaskSession `json:"sessions"`
}

// Activate is POST .../sessions: start a task session.
type Activate struct {
	Label    string `json:"label,omitempty" doc:"What the session is, such as its directory's name."`
	URL      string `json:"url,omitempty" doc:"A link to the agent's own session (an absolute http or https URL), such as its Claude Code or Antigravity session: the steps it claims carry it as their session_url param."`
	Replaces int64  `json:"replaces,omitempty" doc:"The session the directory was in, if any: one on another task ends (refused while it holds running steps); one on this task is taken over like any other."`
}

// Task is task-level inspect, GET /boards/{board}/tasks/{task}: the Task
// Brief, the sections and a compact list of steps, without step
// descriptions.
type Task struct {
	Path        string      `json:"path" doc:"board/task: how to refer to the task."`
	Board       string      `json:"board"`
	Slug        string      `json:"slug"`
	Title       string      `json:"title"`
	Description string      `json:"description"`
	Summary     string      `json:"summary" doc:"Where things stand right now, in 1-3 sentences."`
	State       string      `json:"state" enum:"active,on_hold,done,abandoned"`
	StateReason string      `json:"state_reason,omitempty" doc:"Why the task got its state, such as why it was abandoned."`
	Driver      string      `json:"driver" doc:"The member who answers for the task as a whole."`
	Due         *time.Time  `json:"due,omitempty"`
	Version     int         `json:"version" doc:"Send this back to overwrite the title, description, due or summary."`
	CreatedBy   string      `json:"created_by"`
	CreatedAt   time.Time   `json:"created_at"`
	UpdatedAt   time.Time   `json:"updated_at"`
	Decisions   []Decision  `json:"decisions" doc:"Lasting facts and choices, by key."`
	Sections    []Section   `json:"sections" doc:"The plan: sections in order, each with its steps in order."`
	Unattended  bool        `json:"unattended" doc:"Active, and no step is running, waiting or ready: it is the driver's turn."`
	Attention   []Attention `json:"attention" doc:"Open Attention items: who is asked to look at the task, and why."`
	Comments    []Comment   `json:"comments" doc:"The most recent comments (up to 20), oldest first."`
	Artifacts   []Artifact  `json:"artifacts" doc:"The case file: artifacts on the task and on its steps, oldest first, without a note's text."`
	Turns       []TurnLine  `json:"turns" doc:"The gates' ended turns, in plan order: each a line, not a step, where the no happened."`
}

// TurnLine is a gate's ended turn as the plan shows it: it stands before
// the first step of the round its pushback opened, in the gate's section.
type TurnLine struct {
	Gate      string    `json:"gate" doc:"The gate's path."`
	GateTitle string    `json:"gate_title"`
	Number    int       `json:"number" doc:"The turn that ended in no, and the pushback's number. Turn 1 never folds; turn n folds with round n once it is over."`
	By        string    `json:"by" doc:"Who pushed back."`
	At        time.Time `json:"at"`
	Note      string    `json:"note" doc:"What came back."`
	CommentID int64     `json:"comment_id" doc:"The comment the note is kept as, on the gate."`
	Before    string    `json:"before" doc:"The path of the step the line stands before; the gate's own while the round has no steps in its section (held, or dropped right after its no), when the gate's row carries the no."`
}

// Round is the round a step is in: the gate whose pushback opened it, and
// the round's number.
type Round struct {
	Gate   string `json:"gate" doc:"The gate's path."`
	Number int    `json:"number" doc:"2 for the round the gate's first no opened."`
	Over   bool   `json:"over,omitempty" doc:"The gate's turn that ends the round has ended: it came back no again, or is done. The plan folds rounds that are over."`
}

// PushedBack is the pushback that opened a step's round.
type PushedBack struct {
	By        string    `json:"by"`
	At        time.Time `json:"at"`
	Note      string    `json:"note" doc:"What came back."`
	CommentID int64     `json:"comment_id" doc:"The comment the note is kept as, on the gate."`
}

// Pushback is one no of a gate: the turn it ended and the round it opened.
type Pushback struct {
	Number        int       `json:"number" doc:"The gate's number-th no; it opened round number+1."`
	TurnStartedAt time.Time `json:"turn_started_at" doc:"When the turn it ended began."`
	PushedBackAt  time.Time `json:"pushed_back_at"`
	PushedBackBy  string    `json:"pushed_back_by"`
	Note          string    `json:"note" doc:"What came back."`
	Key           string    `json:"key,omitempty" doc:"What came back, by id, when the pusher gave one."`
	CommentID     int64     `json:"comment_id" doc:"The comment the note is kept as, on the gate."`
	Steps         []string  `json:"steps" doc:"Paths of the steps of the round it opened, in plan order; empty while the gate is held."`
	RoundOver     bool      `json:"round_over,omitempty" doc:"The round it opened is over: the gate came back no again, or is done."`
}

// Comment is a comment on a task, maybe about one of its steps.
type Comment struct {
	ID        int64     `json:"id"`
	Task      string    `json:"task" doc:"The task's path."`
	Step      string    `json:"step,omitempty" doc:"The path of the step it is about, if any."`
	Author    string    `json:"author"`
	Body      string    `json:"body"`
	CreatedAt time.Time `json:"created_at"`
	// Set only in the answer to posting it.
	Mentioned []string `json:"mentioned,omitempty" doc:"Only when posted: the board members it @mentions, now in the task's Attention."`
	Ignored   []string `json:"ignored,omitempty" doc:"Only when posted: @handles that name no member of the board, so nobody was told."`
	Steered   []string `json:"steered,omitempty" doc:"Only when posted: who a human's comment on an active task added to Attention (the driver, and agents working its steps)."`
	Asked     bool     `json:"asked,omitempty" doc:"Only when posted: the step was paused as an ask to the members mentioned."`
}

// Wait is why a waiting step is paused, now or before.
type Wait struct {
	ID         int64      `json:"id"`
	Flavor     string     `json:"flavor" enum:"ask,wait" doc:"ask: waiting on members to answer; wait: on something outside Koll, or on the clock."`
	To         []string   `json:"to,omitempty" doc:"Whom an ask is for: members' handles, human or agent."`
	WaitingOn  string     `json:"waiting_on,omitempty" doc:"What a wait waits on."`
	Until      *time.Time `json:"until,omitempty" doc:"When a wait ends by itself and the step opens again."`
	Prompt     string     `json:"prompt,omitempty" doc:"An ask's question; left out of a task's compact step list."`
	Note       string     `json:"note,omitempty" doc:"A wait's note; left out of a task's compact step list."`
	Answer     *string    `json:"answer,omitempty" doc:"An ask's answer, verbatim."`
	Due        *time.Time `json:"due,omitempty" doc:"When an ask should be answered by."`
	CreatedBy  string     `json:"created_by"`
	CreatedAt  time.Time  `json:"created_at"`
	ResolvedAt *time.Time `json:"resolved_at,omitempty" doc:"When the wait ended; absent while it is current."`
	ResolvedBy string     `json:"resolved_by,omitempty" doc:"Who ended it; absent when its until passed."`
	Turn       bool       `json:"turn,omitempty" doc:"A wait step's or timer's wait that its turn started: nobody did, whatever created_by says."`
	Look       bool       `json:"look,omitempty" doc:"A wait step's not yet: created_by looked at created_at and it had not happened; the note says what they saw, until is the next look they chose."`
	DueBefore  *time.Time `json:"due_before,omitempty" doc:"A look that moved the step's due: the due before."`
	DueMoved   *time.Time `json:"due_moved,omitempty" doc:"A look that moved the step's due: the due it moved it to."`
}

// Attention is an open Attention item on a task.
type Attention struct {
	ID         int64     `json:"id"`
	Member     string    `json:"member"`
	Step       string    `json:"step,omitempty" doc:"The path of the step it is about, if any."`
	Reason     string    `json:"reason" enum:"mention,steering,unattended,driver,manual,overdue,pushed_back"`
	ReasonText string    `json:"reason_text,omitempty"`
	CreatedAt  time.Time `json:"created_at"`
}

// Decision is one of a task's Decisions.
type Decision struct {
	Key       string    `json:"key"`
	Value     string    `json:"value"`
	UpdatedBy string    `json:"updated_by"`
	UpdatedAt time.Time `json:"updated_at"`
}

// Section is a section of a task's plan, with its steps in order.
type Section struct {
	Path   string        `json:"path" doc:"board/task/section."`
	Slug   string        `json:"slug"`
	Title  string        `json:"title"`
	Steps  []StepSummary `json:"steps" doc:"Every step in order, those in groups among them: a step's group says which."`
	Groups []Group       `json:"groups" doc:"Its groups of steps, in plan order: each sits where its first step does, and its steps run on from there."`
}

// Group is a group of steps: a run of a section's steps that lands as one,
// such as a commit, with a description that is its spec. It is not a step:
// it has no owner, turn or state of its own, and where it stands is worked
// out from its steps.
type Group struct {
	Path        string   `json:"path" doc:"board/task/group: how to refer to the group."`
	Slug        string   `json:"slug" doc:"Its steps' slugs start with it and a dash."`
	Title       string   `json:"title"`
	Description string   `json:"description" doc:"The spec: what the whole thing is. Its steps say only their part."`
	Section     string   `json:"section" doc:"The slug of its section."`
	State       string   `json:"state" enum:"not_reached,under_way,done,dropped" doc:"not_reached: no step has had its turn. under_way: one has, and one is unfinished. done: every step is done or dropped, and one is done. dropped: every step is dropped."`
	Progress    Progress `json:"progress" doc:"Its steps, counted as a task's progress is, leaving out the rework of rounds that are over."`
	Steps       []string `json:"steps" doc:"The paths of its steps, in plan order."`
	Current     []string `json:"current" doc:"The paths of its steps whose turn it is: running, waiting, ready or held."`
	Rounds      int      `json:"rounds,omitempty" doc:"How far its gate went round: while it is under way the round in progress (2 after the first no), once it is finished how many rounds it took. Absent before any no."`
	After       []string `json:"after" doc:"The paths of the steps outside it that its first steps come after. To change them, edit its first step's after."`
	Version     int      `json:"version" doc:"Send this back to change the description."`
}

// GroupField is a filled field of a step in a group: what the whole thing
// has so far, whichever of its steps filled it.
type GroupField struct {
	Step     string     `json:"step" doc:"The path of the step that has the field."`
	Key      string     `json:"key"`
	Label    string     `json:"label,omitempty"`
	Value    string     `json:"value"`
	FilledBy string     `json:"filled_by,omitempty"`
	FilledAt *time.Time `json:"filled_at,omitempty"`
}

// GroupDetail is group-level inspect: the group with its spec, what it
// comes after, and its steps in full with their rounds.
type GroupDetail struct {
	Group     Group         `json:"group"`
	Task      string        `json:"task" doc:"The task's path, board/task."`
	TaskTitle string        `json:"task_title"`
	TaskState string        `json:"task_state" enum:"active,on_hold,done,abandoned"`
	After     []StepSummary `json:"after" doc:"The steps outside it that its first steps come after, with their state and fields."`
	Steps     []StepSummary `json:"steps" doc:"Its steps, in plan order, with every round."`
	Turns     []TurnLine    `json:"turns" doc:"Its gates' ended turns, in plan order."`
}

// PlanExport is GET /boards/{board}/tasks/{task}/plan: the task's whole
// plan as a plan document.
type PlanExport struct {
	Document string `json:"document" doc:"The plan document (YAML): valid input to task create, with where each step stands in comments."`
}

// CreateGroup is POST /boards/{board}/tasks/{task}/groups: wrap a run of
// steps that sit together in one section, in no group, in a new group.
type CreateGroup struct {
	Title       string   `json:"title"`
	Slug        string   `json:"slug,omitempty" doc:"Generated from the title when left out."`
	Description string   `json:"description,omitempty" doc:"The spec its steps are worked from."`
	Steps       []string `json:"steps" doc:"The steps to wrap, by slug or path: they sit together in one section and are in no group; they keep their slugs and after links."`
	Reason      string   `json:"reason,omitempty" doc:"Required from agents."`
}

// UpdateGroup is PATCH /boards/{board}/tasks/{task}/groups/{group}.
type UpdateGroup struct {
	Version     int     `json:"version,omitempty" doc:"The group's version you last read: required to change the description, checked whenever given."`
	Title       *string `json:"title,omitempty"`
	Description *string `json:"description,omitempty" doc:"The spec its steps are worked from."`
	Reason      string  `json:"reason,omitempty" doc:"Required from agents."`
}

// StepSummary is a step as task-level inspect lists it: no description.
type StepSummary struct {
	Path    string     `json:"path" doc:"board/task/step: how to refer to the step."`
	Slug    string     `json:"slug"`
	Title   string     `json:"title"`
	Section string     `json:"section" doc:"The slug of the step's section."`
	Group   string     `json:"group,omitempty" doc:"The slug of the group the step is in; absent when it is in none."`
	Kind    string     `json:"kind" enum:"work,wait,timer" doc:"work: something a member does. wait: something outside Koll happens; its owner completes it. timer: time passes; the clock completes it."`
	State   string     `json:"state" enum:"open,running,waiting,done,dropped"`
	Ready   bool       `json:"ready" doc:"Open, on an active task, and every step it comes after is done or dropped."`
	Owner   string     `json:"owner,omitempty" doc:"A member's handle, human or agent (any of them), or empty for nobody."`
	Due     *time.Time `json:"due,omitempty" doc:"A wait step's or timer's is fixed at its turn when it is counted from it."`
	Overdue bool       `json:"overdue,omitempty" doc:"A wait step past its due, still to happen."`
	Timing
	ClaimedBy  string       `json:"claimed_by,omitempty"`
	ClaimedAt  *time.Time   `json:"claimed_at,omitempty"`
	FinishedBy string       `json:"finished_by,omitempty" doc:"Who completed or dropped the step, while it is done or dropped."`
	FinishedAt *time.Time   `json:"finished_at,omitempty"`
	After      []string     `json:"after" doc:"Paths of the steps this one comes after."`
	Fields     []Field      `json:"fields"`
	Params     []Param      `json:"params" doc:"The step's inputs, in order."`
	Version    int          `json:"version" doc:"Send this back to change the description."`
	Wait       *Wait        `json:"wait,omitempty" doc:"While the step is waiting: what on, without the prompt or note."`
	Round      *Round       `json:"round,omitempty" doc:"A step in a round: the gate and the round's number."`
	PushedBack *PushedBack  `json:"pushed_back,omitempty" doc:"A step in a round: the pushback that opened it."`
	Rework     []ReworkStep `json:"rework,omitempty" doc:"Prepared rework, without descriptions: the steps every pushback of this step adds in front of it."`
	Held       bool         `json:"held,omitempty" doc:"A gate that came back no with nothing put in front of it: open, neither ready nor waiting, and its driver's turn to say what follows."`
	Pushbacks  []Pushback   `json:"pushbacks,omitempty" doc:"A gate's: each time it came back no, oldest first."`
	Instead    []string     `json:"instead,omitempty" doc:"While the step is dropped with instead: the paths of the steps that replaced it."`
}

// Step is step-level inspect, GET /boards/{board}/tasks/{task}/steps/{step}:
// the step in full and the outcomes of the steps it comes after.
type Step struct {
	Path      string     `json:"path" doc:"board/task/step."`
	Slug      string     `json:"slug"`
	Title     string     `json:"title"`
	Task      string     `json:"task" doc:"The task's path, board/task."`
	TaskTitle string     `json:"task_title"`
	TaskState string     `json:"task_state" enum:"active,on_hold,done,abandoned"`
	Section   string     `json:"section"`
	Kind      string     `json:"kind" enum:"work,wait,timer" doc:"work: something a member does. wait: something outside Koll happens; its owner completes it. timer: time passes; the clock completes it."`
	State     string     `json:"state" enum:"open,running,waiting,done,dropped"`
	Ready     bool       `json:"ready"`
	Owner     string     `json:"owner,omitempty"`
	Due       *time.Time `json:"due,omitempty"`
	Overdue   bool       `json:"overdue,omitempty" doc:"A wait step past its due, still to happen."`
	Timing
	ClaimedBy   string        `json:"claimed_by,omitempty"`
	ClaimedAt   *time.Time    `json:"claimed_at,omitempty"`
	FinishedBy  string        `json:"finished_by,omitempty" doc:"Who completed or dropped the step, while it is done or dropped."`
	FinishedAt  *time.Time    `json:"finished_at,omitempty"`
	DropReason  string        `json:"drop_reason,omitempty"`
	Description string        `json:"description"`
	After       []StepSummary `json:"after" doc:"The steps this one comes after, with their state and fields."`
	Fields      []Field       `json:"fields"`
	Params      []Param       `json:"params" doc:"The step's inputs, set when it was planned, in order: what its owner reads to work or watch it, such as the pull request a watcher follows. Koll never reads them."`
	Wait        *Wait         `json:"wait,omitempty" doc:"While the step is waiting: what on."`
	PastWaits   []Wait        `json:"past_waits" doc:"The waits the step had before, oldest first, with any answers."`
	Artifacts   []Artifact    `json:"artifacts" doc:"The artifacts on the step, oldest first, without a note's text."`
	Rework      []ReworkStep  `json:"rework,omitempty" doc:"Prepared rework: the steps every pushback of this step adds in front of it."`
	Instead     []string      `json:"instead,omitempty" doc:"While the step is dropped with instead: the paths of the steps that replaced it."`
	Round       *Round        `json:"round,omitempty" doc:"A step in a round: the gate and the round's number."`
	PushedBack  *PushedBack   `json:"pushed_back,omitempty" doc:"A step in a round: the pushback that opened it."`
	Held        bool          `json:"held,omitempty" doc:"A gate that came back no with nothing put in front of it: open, neither ready nor waiting, and its driver's turn to say what follows."`
	Pushbacks   []Pushback    `json:"pushbacks,omitempty" doc:"A gate's: each time it came back no, oldest first."`
	Group       *Group        `json:"group,omitempty" doc:"The group the step is in, with its description, the spec of the whole; absent when it is in none."`
	GroupFields []GroupField  `json:"group_fields" doc:"The filled fields of the group's other steps, in plan order: what the whole has so far."`
	Version     int           `json:"version" doc:"Send this back to change the description."`
	CreatedBy   string        `json:"created_by"`
	CreatedAt   time.Time     `json:"created_at"`
	UpdatedAt   time.Time     `json:"updated_at"`
}

// Timing is a wait step's or timer's times besides its due.
type Timing struct {
	StartedAt *time.Time `json:"started_at,omitempty" doc:"When the step's turn first came: the steps it comes after were finished. Reopening clears it."`
	Within    string     `json:"within,omitempty" doc:"A wait step's due, counted from its turn, such as 5d."`
	Every     string     `json:"every,omitempty" doc:"How often a wait step's owner looks, such as 2d."`
	For       string     `json:"for,omitempty" doc:"How long a timer waits from its turn, such as 2d."`
}

// Field is one of a step's fields: a structured output.
type Field struct {
	Key      string     `json:"key"`
	Label    string     `json:"label,omitempty"`
	Required bool       `json:"required" doc:"The step cannot be completed until it is filled."`
	Value    *string    `json:"value,omitempty" doc:"Absent until the field is filled."`
	FilledBy string     `json:"filled_by,omitempty"`
	FilledAt *time.Time `json:"filled_at,omitempty"`
}

// Param is one of a step's params: a named input, set by whoever plans the
// step and read by whoever works or watches it.
type Param struct {
	Key   string `json:"key" doc:"snake_case, such as pr_url; one ending in _url holds one full http or https URL."`
	Value string `json:"value" doc:"One line of text."`
}

// FieldDef defines a field on a step.
type FieldDef struct {
	Key      string `json:"key" doc:"snake_case, such as call_notes."`
	Label    string `json:"label,omitempty"`
	Optional bool   `json:"optional,omitempty" doc:"Fields are required unless optional."`
}

// ReworkStep is one step of a step's prepared rework, as in a plan
// document: a step without after, due or until.
type ReworkStep struct {
	Slug        string     `json:"slug,omitempty" doc:"The name the step gets at each pushback, with -2, -3 when it is taken; made from the title when left out."`
	Title       string     `json:"title"`
	Description string     `json:"description,omitempty"`
	Owner       string     `json:"owner,omitempty" doc:"A board member's handle, human or agent; left out, nobody."`
	Fields      []FieldDef `json:"fields,omitempty"`
	Params      []Param    `json:"params,omitempty" doc:"The params the step is added with at each pushback, in order."`
	Kind        string     `json:"kind,omitempty" enum:"work,wait,timer" doc:"work when left out; a wait step needs within, a timer for."`
	Within      string     `json:"within,omitempty" doc:"A wait step's due, counted from its turn, such as 2d."`
	Every       string     `json:"every,omitempty" doc:"A wait step's owner looks this often until its due, such as 1d."`
	For         string     `json:"for,omitempty" doc:"A timer waits this long from its turn, such as 1d."`
}

// CreateTask is POST /boards/{board}/tasks without a plan: the task-level
// keys of a plan document, which that endpoint takes in full (YAML or
// JSON; the schema is at /api/v1/schema/plan.json).
type CreateTask struct {
	Title       string `json:"title,omitempty" doc:"Required unless sentence is given."`
	Sentence    string `json:"sentence,omitempty" doc:"Start the task from one sentence with the starter template: it becomes the description, its start the title, and the plan one step for an agent to scope the task."`
	Slug        string `json:"slug,omitempty" doc:"Generated from the title when left out."`
	Description string `json:"description,omitempty"`
	Driver      string `json:"driver,omitempty" doc:"A board member's handle; defaults to you."`
	Due         string `json:"due,omitempty" doc:"Such as 2027-03-01, 2027-03-01 09:00, +3d or fri 09:00, read in your time zone."`
	OnHold      bool   `json:"on_hold,omitempty" doc:"Create the task on hold instead of active."`
}

// UpdateTask is PATCH /boards/{board}/tasks/{task}.
type UpdateTask struct {
	Version     int     `json:"version" doc:"The task's version you last read."`
	Title       *string `json:"title,omitempty"`
	Description *string `json:"description,omitempty"`
	Due         *string `json:"due,omitempty" doc:"Empty clears it."`
}

// SetSummary is PUT /boards/{board}/tasks/{task}/summary.
type SetSummary struct {
	Version int    `json:"version,omitempty" doc:"The task's version you last read: checked when given. Without it the summary overwrites whatever is there."`
	Summary string `json:"summary"`
}

// SetTaskState is POST /boards/{board}/tasks/{task}/state.
type SetTaskState struct {
	State  string `json:"state" enum:"active,on_hold,done,abandoned"`
	Reason string `json:"reason,omitempty" doc:"Why, such as why the task is abandoned."`
	At     string `json:"at,omitempty" doc:"When a task marked done or abandoned late really finished, in the caller's time zone (2027-03-05 17:00, or any form a due takes): not in the future, nor before the task was created. Where the task's time ends; the change itself is still dated now."`
}

// SetDecision is PUT /boards/{board}/tasks/{task}/decisions/{key}.
type SetDecision struct {
	Value  string `json:"value"`
	Reason string `json:"reason,omitempty" doc:"Required from agents."`
}

// CreateSection is POST /boards/{board}/tasks/{task}/sections.
type CreateSection struct {
	Title    string `json:"title"`
	Slug     string `json:"slug,omitempty" doc:"Generated from the title when left out."`
	Position int    `json:"position,omitempty" doc:"1 is first; left out, the section goes last."`
	Reason   string `json:"reason,omitempty" doc:"Required from agents."`
}

// UpdateSection is PATCH /boards/{board}/tasks/{task}/sections/{section}.
type UpdateSection struct {
	Title  string `json:"title"`
	Reason string `json:"reason,omitempty" doc:"Required from agents."`
}

// MoveSection is POST /boards/{board}/tasks/{task}/sections/{section}/move.
type MoveSection struct {
	Position int    `json:"position" doc:"1 is first."`
	Reason   string `json:"reason,omitempty" doc:"Required from agents."`
}

// CreateStep is POST /boards/{board}/tasks/{task}/steps.
type CreateStep struct {
	Title       string       `json:"title"`
	Slug        string       `json:"slug,omitempty" doc:"Generated from the title when left out."`
	Section     string       `json:"section,omitempty" doc:"A section's slug; the first section when left out."`
	Position    int          `json:"position,omitempty" doc:"1 is first in the section; left out, the step goes last."`
	After       []string     `json:"after,omitempty" doc:"Slugs of the steps of this task it comes after."`
	Owner       string       `json:"owner,omitempty" doc:"A board member's handle, human or agent; left out, nobody."`
	Due         string       `json:"due,omitempty" doc:"A wait step's due, unless within is given."`
	Description string       `json:"description,omitempty"`
	Fields      []FieldDef   `json:"fields,omitempty"`
	Params      []Param      `json:"params,omitempty" doc:"The step's inputs, in order, such as the pull request a watcher follows. Not on a timer."`
	Kind        string       `json:"kind,omitempty" enum:"work,wait,timer" doc:"work when left out. A wait step needs due or within; a timer for or until, and has no owner, fields or params."`
	Within      string       `json:"within,omitempty" doc:"A wait step's due, counted from its turn, such as 5d."`
	Every       string       `json:"every,omitempty" doc:"A wait step's owner looks this often until its due, such as 2d."`
	For         string       `json:"for,omitempty" doc:"A timer waits this long from its turn, such as 2d."`
	Until       string       `json:"until,omitempty" doc:"A timer waits until this time, such as 2027-05-01."`
	Before      string       `json:"before,omitempty" doc:"A step of this task the new one goes in front of: in its after, and just before it in its section. Leave section and position out."`
	Rework      []ReworkStep `json:"rework,omitempty" doc:"Prepared rework: the steps every pushback of this step adds in front of it. Not on a timer."`
	Reason      string       `json:"reason,omitempty" doc:"Required from agents."`
}

// UpdateStep is PATCH /boards/{board}/tasks/{task}/steps/{step}. A field
// left out stays as it is.
type UpdateStep struct {
	Version     int           `json:"version,omitempty" doc:"The step's version you last read: required to change the description, checked whenever given."`
	Title       *string       `json:"title,omitempty"`
	Description *string       `json:"description,omitempty"`
	Owner       *string       `json:"owner,omitempty" doc:"Empty unassigns the step."`
	Due         *string       `json:"due,omitempty" doc:"Empty clears it."`
	After       *[]string     `json:"after,omitempty" doc:"Replaces the list; empty clears it."`
	Fields      *[]FieldDef   `json:"fields,omitempty" doc:"Replaces the definitions; a field whose key stays keeps its value."`
	Kind        *string       `json:"kind,omitempty" enum:"work,wait,timer" doc:"Only before the step's first turn."`
	Within      *string       `json:"within,omitempty" doc:"A wait step's due counted from its turn; only before its turn."`
	Every       *string       `json:"every,omitempty" doc:"How often a wait step's owner looks; empty stops the looks."`
	For         *string       `json:"for,omitempty" doc:"How long a timer waits from its turn; only before its turn."`
	Until       *string       `json:"until,omitempty" doc:"A timer's due."`
	Rework      *[]ReworkStep `json:"rework,omitempty" doc:"Replaces the prepared rework; empty removes it. Not on a timer, nor on a step in a round."`
	Params      []Param       `json:"params,omitempty" doc:"Each sets one param, a new key going last; an empty value removes its key. Params not named keep their values, so no version is needed."`
	Reason      string        `json:"reason,omitempty" doc:"Required from agents."`
}

// MoveStep is POST /boards/{board}/tasks/{task}/steps/{step}/move.
type MoveStep struct {
	Section  string `json:"section,omitempty" doc:"The section to move it to; its own when left out."`
	Position int    `json:"position,omitempty" doc:"1 is first; left out, the step goes last."`
	Reason   string `json:"reason,omitempty" doc:"Required from agents."`
}

// CompleteStep is POST /boards/{board}/tasks/{task}/steps/{step}/complete.
type CompleteStep struct {
	Fields map[string]string `json:"fields,omitempty" doc:"Field values to fill first, by key. A field already filled keeps its value."`
}

// SetField is PUT /boards/{board}/tasks/{task}/steps/{step}/fields/{key}.
type SetField struct {
	Value   string `json:"value"`
	Version int    `json:"version,omitempty" doc:"The step's version you last read: required to change a filled field, checked whenever given."`
}

// DropStep is POST /boards/{board}/tasks/{task}/steps/{step}/drop.
type DropStep struct {
	Reason  string   `json:"reason" doc:"Why the step is no longer needed; required."`
	Instead []string `json:"instead,omitempty" doc:"Slugs of the steps the plan goes on by instead: the unfinished steps after the dropped one, other than these, come after these."`
}

// PushbackStep is POST /boards/{board}/tasks/{task}/steps/{step}/pushback:
// the gate's turn ended in no.
type PushbackStep struct {
	Note   string        `json:"note" doc:"What came back, such as \"Changes requested by anna: <review url>\". Kept as a comment on the gate; @mentions work."`
	Key    string        `json:"key,omitempty" doc:"An id for what came back, such as the review's id: a second pushback of the gate with the same key changes nothing and answers what the first did."`
	Rework *[]ReworkStep `json:"rework,omitempty" doc:"The steps to put in front of the gate in place of its prepared rework; an empty list puts none there and holds the gate for its driver. Left out, the prepared rework."`
}

// PushbackResult answers a pushback: the round it opened and its steps, or
// that the gate is held for its driver.
type PushbackResult struct {
	Gate      string   `json:"gate" doc:"The gate's path."`
	Number    int      `json:"number" doc:"The gate's number-th no: the turn it ended."`
	Round     int      `json:"round" doc:"The round it opened: number+1."`
	Steps     []string `json:"steps" doc:"Paths of the round's steps; empty when the gate is held."`
	Held      bool     `json:"held" doc:"Nothing is in front of the gate: its driver has a pushed_back Attention item to say what follows."`
	Driver    string   `json:"driver" doc:"The task's driver."`
	CommentID int64    `json:"comment_id" doc:"The comment the note is kept as."`
	Repeated  bool     `json:"repeated,omitempty" doc:"The gate had a pushback with this key already: nothing changed, and the rest is about that pushback as it stands now."`
}

// ReopenStep is POST /boards/{board}/tasks/{task}/steps/{step}/reopen.
type ReopenStep struct {
	Reason string `json:"reason,omitempty" doc:"Required from agents reopening a dropped step."`
}

// AskStep is POST /boards/{board}/tasks/{task}/steps/{step}/ask.
type AskStep struct {
	To     []string `json:"to" doc:"Whom to ask: board members' handles, human (any human) or agent (any agent)."`
	Prompt string   `json:"prompt" doc:"The question or request, from one line to a phone script."`
	Due    string   `json:"due,omitempty" doc:"When it should be answered by, such as +4h, fri 09:00 or 2027-03-01, read in your time zone; two days from now when left out."`
}

// AnswerStep is POST /boards/{board}/tasks/{task}/steps/{step}/answer.
type AnswerStep struct {
	Answer string `json:"answer" doc:"Free text, kept verbatim."`
}

// WaitStep is POST /boards/{board}/tasks/{task}/steps/{step}/wait. On a
// wait step it says not yet; on a work step it adds a wait step in front of
// it, and until is required.
type WaitStep struct {
	WaitingOn string  `json:"waiting_on,omitempty" doc:"A work step: the title of the wait step added in front of it, the event waited for, such as CI on #212 green."`
	Until     string  `json:"until,omitempty" doc:"The next look, such as +1h, fri 09:00 or 2027-03-01, read in your time zone. On a wait step, the next every or the due when left out."`
	Due       string  `json:"due,omitempty" doc:"A wait step: its new due. A work step: the added wait step's due; until when left out."`
	Owner     string  `json:"owner,omitempty" doc:"A work step: who owns the added wait step (a handle, human or agent); you when left out."`
	Note      string  `json:"note,omitempty" doc:"What was seen, such as 2 of 3 quotes in."`
	Params    []Param `json:"params,omitempty" doc:"A work step: the added wait step's params, what its owner watches, such as pr_url."`
}

// CreateComment is POST /boards/{board}/tasks/{task}/comments.
type CreateComment struct {
	Body       string `json:"body" doc:"Markdown. @handle mentions a board member, adding them to the task's Attention."`
	Step       string `json:"step,omitempty" doc:"The slug of the step it is about."`
	PauseAsAsk bool   `json:"pause_as_ask,omitempty" doc:"Also pause the step as an ask to the members mentioned, with the comment as the prompt."`
}

// AddAttention is POST /boards/{board}/tasks/{task}/attention.
type AddAttention struct {
	Member string `json:"member" doc:"A board member's handle; yourself, to keep something open for later."`
	Step   string `json:"step,omitempty" doc:"The slug of the step it is about."`
	Reason string `json:"reason,omitempty" doc:"What to look at."`
}

// SetDriver is PUT /boards/{board}/tasks/{task}/driver.
type SetDriver struct {
	Driver string `json:"driver" doc:"A board member's handle."`
	Reason string `json:"reason,omitempty" doc:"Required from agents."`
}

// Resolved is GET /resolve: a reference turned into its full path.
type Resolved struct {
	Kind  string `json:"kind" enum:"task,step,section,group"`
	Path  string `json:"path"`
	Board string `json:"board"`
	Task  string `json:"task"`
	Name  string `json:"name,omitempty" doc:"The step's, section's or group's slug."`
}

// QueueItem is one thing that is your turn: a step you hold, a ready step
// for you, an ask for you, or an Attention item.
type QueueItem struct {
	Kind          string      `json:"kind" enum:"running,ready,ask,attention" doc:"running: you hold the step; ready: a ready step for you; ask: a question for you; attention: you are asked to look at the task."`
	Path          string      `json:"path" doc:"The step's path, or the task's for an Attention item about the task as a whole."`
	Task          string      `json:"task" doc:"The task's path."`
	TaskTitle     string      `json:"task_title"`
	Title         string      `json:"title" doc:"The step's title, or the task's."`
	StepKind      string      `json:"step_kind,omitempty" enum:"work,wait" doc:"ready: wait when it is a wait step's turn to be looked at: complete it if it happened, else koll wait (not yet)."`
	Reason        string      `json:"reason" doc:"Why it is yours, in a few words."`
	Due           *time.Time  `json:"due,omitempty" doc:"An ask's due; else the step's, else the task's."`
	Overdue       bool        `json:"overdue,omitempty"`
	Since         time.Time   `json:"since" doc:"When it became yours: claimed, created, asked or added."`
	Owner         string      `json:"owner,omitempty" doc:"ready: the step's owner (you, human, agent), or empty for nobody."`
	AskedBy       string      `json:"asked_by,omitempty" doc:"ask: who asked."`
	Prompt        string      `json:"prompt,omitempty" doc:"ask: the question."`
	WaitID        int64       `json:"wait_id,omitempty"`
	AttentionID   int64       `json:"attention_id,omitempty"`
	AttentionKind string      `json:"attention_reason,omitempty" enum:"mention,steering,unattended,driver,manual,overdue,pushed_back"`
	AttentionText string      `json:"attention_text,omitempty"`
	Session       string      `json:"session,omitempty" doc:"running: the live task session holding the step, by label; empty when it is to be resumed."`
	ThisSession   bool        `json:"this_session,omitempty" doc:"running: the step is held in the session the queue was read in."`
	Round         *Round      `json:"round,omitempty" doc:"running and ready: the round the step is in, if any."`
	PushedBack    *PushedBack `json:"pushed_back,omitempty" doc:"running and ready: the pushback that opened the step's round: what came back."`
	Group         string      `json:"group,omitempty" doc:"The path of the group the step is in, if any: read its description before working the step."`
	GroupTitle    string      `json:"group_title,omitempty"`
}

// Queue is GET /me/next (and /me/needs): what is your turn now, across your
// boards, by due date then age; in a task session, that task's alone.
type Queue struct {
	Session *TaskSession `json:"session,omitempty" doc:"The task session the queue was read in."`
	Items   []QueueItem  `json:"items"`
}

// WaitingItem is something in flight outside your hands.
type WaitingItem struct {
	Kind      string     `json:"kind" enum:"wait,ask,running" doc:"wait: a wait step or timer waiting, or a wait step whose look has come (look_due); ask: a question for someone else; running: someone else holds the step."`
	StepKind  string     `json:"step_kind,omitempty" enum:"work,wait,timer" doc:"wait and ask: the step's kind."`
	Path      string     `json:"path" doc:"The step's path."`
	Task      string     `json:"task" doc:"The task's path."`
	TaskTitle string     `json:"task_title"`
	Title     string     `json:"title"`
	Due       *time.Time `json:"due,omitempty" doc:"An ask's due; else the step's, else the task's."`
	Overdue   bool       `json:"overdue,omitempty"`
	Since     time.Time  `json:"since" doc:"When the wait or the claim began; for a look due, when the look came."`
	WaitID    int64      `json:"wait_id,omitempty"`
	WaitingOn string     `json:"waiting_on,omitempty"`
	Until     *time.Time `json:"until,omitempty" doc:"wait: the next look, or a timer's due."`
	To        []string   `json:"to,omitempty" doc:"ask: whom it is for."`
	AskedBy   string     `json:"asked_by,omitempty" doc:"Who asked, or who started the wait."`
	ClaimedBy string     `json:"claimed_by,omitempty"`
	Owner     string     `json:"owner,omitempty" doc:"wait and ask: whom the step is for, a handle, human or agent; absent for nobody."`
	StartedAt *time.Time `json:"started_at,omitempty" doc:"wait: when the step's turn came, which its due is counted from."`
	LookDue   bool       `json:"look_due,omitempty" doc:"wait: the wait step's look has come and it is open, its owner's turn to say whether it happened (overdue once past its due). It has no next look."`
	Params    []Param    `json:"params,omitempty" doc:"wait and ask: the step's params, such as the pull request a watcher follows."`
}

// Waiting is GET /me/waiting: wait steps and timers by next look (those due
// a look first), then asks for others by due, then steps others hold.
type Waiting struct {
	Items []WaitingItem `json:"items"`
}

// HistoryEntry is one change, as the activity log and "since you last
// looked" show it.
type HistoryEntry struct {
	ID                int64          `json:"id"`
	At                time.Time      `json:"at"`
	Kind              string         `json:"kind" doc:"What kind of change, such as step.completed."`
	Actor             string         `json:"actor,omitempty" doc:"Who made it; absent when the clock did."`
	ActorKind         string         `json:"actor_kind,omitempty" enum:"human,agent"`
	Step              string         `json:"step,omitempty" doc:"The step's path, when it is about one."`
	Text              string         `json:"text" doc:"What happened, in one line."`
	Reason            string         `json:"reason,omitempty"`
	HumanOwnedByAgent bool           `json:"human_owned_by_agent,omitempty" doc:"An agent changed a step a human owns."`
	Data              map[string]any `json:"data" doc:"Everything the entry records, by kind."`
}

// TaskEntries is one task's entries in "since you last looked".
type TaskEntries struct {
	Task    string         `json:"task" doc:"The task's path."`
	Title   string         `json:"title"`
	Entries []HistoryEntry `json:"entries"`
}

// Since is GET /me/since: what changed on your boards since you last marked
// it seen, grouped by task, without your own changes.
type Since struct {
	Cursor int64         `json:"cursor" doc:"The history id you last marked as seen."`
	LastID int64         `json:"last_id" doc:"Mark this as seen (POST /me/since/seen) once you have shown the page."`
	More   bool          `json:"more" doc:"More entries follow last_id: mark this page seen, then read again."`
	Tasks  []TaskEntries `json:"tasks"`
}

// MarkSeen is the body of POST /me/since/seen.
type MarkSeen struct {
	UpTo int64 `json:"up_to" doc:"The last_id you were shown." minimum:"0"`
}

// SinceCursor answers POST /me/since/seen.
type SinceCursor struct {
	Cursor int64 `json:"cursor"`
}

// TaskHistory is GET /boards/{board}/tasks/{task}/history: a page of the
// task's activity log, oldest first.
type TaskHistory struct {
	Task    string         `json:"task" doc:"The task's path."`
	Title   string         `json:"title"`
	Entries []HistoryEntry `json:"entries"`
	Before  int64          `json:"before,omitempty" doc:"Pass as before for the next older page; absent when there is none."`
}

// TaskTime is GET /boards/{board}/tasks/{task}/time: where the task's time
// went, read from its history, from its creation to now or to when it was
// finished.
type TaskTime struct {
	Task     string        `json:"task" doc:"The task's path."`
	From     time.Time     `json:"from" doc:"When the task was created."`
	To       time.Time     `json:"to" doc:"Now, or when the task was done or abandoned."`
	Ended    bool          `json:"ended" doc:"The task is done or abandoned: the strip ends at to."`
	Segments []TimeSegment `json:"segments" doc:"What the task was doing, from from to to, oldest first."`
	Totals   TimeTotals    `json:"totals" doc:"Seconds spent each way."`
	Queued   []QueuedStep  `json:"queued" doc:"Work steps ready and unclaimed now, with since when."`
}

// TimeSegment is a stretch of a task's time spent one way.
type TimeSegment struct {
	Kind  string     `json:"kind" enum:"work,ask,world,queue,nothing" doc:"By precedence: work, someone held a step; ask, a step was paused on an ask; world, a wait step or timer was waiting; queue, a work step was ready and nobody held it; nothing, none of these or the task was not active."`
	From  time.Time  `json:"from"`
	To    time.Time  `json:"to"`
	Steps []TimeStep `json:"steps" doc:"The steps that made it so."`
}

// TimeStep names a step in a time segment.
type TimeStep struct {
	Path  string `json:"path"`
	Title string `json:"title"`
	Round int    `json:"round,omitempty" doc:"The round the step was in then: a gate that has been pushed back is in round n for its turn n, and a step put in front of a gate is in that round. Absent for any other step. Each of a gate's turns is a segment of its own."`
}

// TimeTotals is how many seconds a task spent each way.
type TimeTotals struct {
	Work    int64 `json:"work"`
	Ask     int64 `json:"ask"`
	World   int64 `json:"world"`
	Queue   int64 `json:"queue"`
	Nothing int64 `json:"nothing"`
}

// QueuedStep is a work step in a queue: ready and unclaimed since Since.
type QueuedStep struct {
	Path  string    `json:"path"`
	Since time.Time `json:"since"`
}

// Turn is whose turn an active task is.
type Turn struct {
	Needs      []TurnNeed    `json:"needs" doc:"Who the task needs and how many things of each: ready steps they own, asks for them, their Attention items."`
	Running    []TurnRunning `json:"running" doc:"Steps someone holds."`
	Waiting    []TurnWaiting `json:"waiting" doc:"Wait steps and timers waiting."`
	Unattended bool          `json:"unattended" doc:"Nothing is running, waiting or ready: it is the driver's turn."`
	Why        string        `json:"why,omitempty" doc:"Why the task is unattended."`
}

// TurnNeed is someone a task needs.
type TurnNeed struct {
	Who   string `json:"who" doc:"A handle, human, agent, or unassigned (a ready step nobody owns)."`
	Count int    `json:"count"`
}

// TurnRunning is a step someone holds.
type TurnRunning struct {
	Step   string    `json:"step" doc:"The step's path."`
	Member string    `json:"member"`
	Since  time.Time `json:"since"`
}

// TurnWaiting is a wait step or timer waiting.
type TurnWaiting struct {
	Step      string     `json:"step" doc:"The step's path."`
	StepKind  string     `json:"step_kind" enum:"wait,timer"`
	WaitingOn string     `json:"waiting_on,omitempty"`
	Owner     string     `json:"owner,omitempty" doc:"A wait step's owner: whoever will say it happened."`
	Until     *time.Time `json:"until,omitempty" doc:"The next look, or a timer's due."`
	Due       *time.Time `json:"due,omitempty"`
}

// BoardTask is a task in a board's task list.
type BoardTask struct {
	Path      string     `json:"path"`
	Title     string     `json:"title"`
	State     string     `json:"state" enum:"active,on_hold,done,abandoned"`
	Driver    string     `json:"driver"`
	Due       *time.Time `json:"due,omitempty"`
	Overdue   bool       `json:"overdue,omitempty"`
	Summary   string     `json:"summary,omitempty"`
	UpdatedAt time.Time  `json:"updated_at"`
	Turn      *Turn      `json:"turn,omitempty" doc:"Active tasks only."`
	Progress  Progress   `json:"progress"`
}

// Progress is how far a task's plan has come.
type Progress struct {
	Done  int `json:"done" doc:"Steps done."`
	Total int `json:"total" doc:"Steps that count: every step but the dropped ones."`
}

// BoardTasks is GET /boards/{board}/tasks: active tasks, then on-hold ones
// (each by due date, then age), then finished ones (most recent first).
type BoardTasks struct {
	Board   string      `json:"board"`
	Name    string      `json:"name"`
	Members []MemberRef `json:"members" doc:"The board's members: the handles steps can be given to and asks sent to."`
	Tasks   []BoardTask `json:"tasks"`
}

// Artifact is a note, link or file in a task's case file, on the task or on
// one of its steps. Artifacts are referred to by id.
type Artifact struct {
	ID        int64      `json:"id"`
	Task      string     `json:"task" doc:"The task's path."`
	Step      string     `json:"step,omitempty" doc:"The path of the step it is on, if any."`
	Kind      string     `json:"kind" enum:"note,link,file"`
	Title     string     `json:"title"`
	URL       string     `json:"url,omitempty" doc:"A link's URL."`
	Note      string     `json:"note,omitempty" doc:"A link's note."`
	FileName  string     `json:"file_name,omitempty" doc:"A file's name, as uploaded."`
	MediaType string     `json:"media_type,omitempty" doc:"A file's media type, which it is served with."`
	Size      int64      `json:"size,omitempty" doc:"A file's size in bytes."`
	SHA256    string     `json:"sha256,omitempty" doc:"A file's SHA-256, in hex."`
	Version   int        `json:"version" doc:"A note's current version: send it back to edit the note. 1 for links and files."`
	Body      *string    `json:"body,omitempty" doc:"A note's markdown text, where one artifact is read; absent in lists."`
	CreatedBy string     `json:"created_by"`
	CreatedAt time.Time  `json:"created_at"`
	UpdatedAt time.Time  `json:"updated_at"`
	DeletedAt *time.Time `json:"deleted_at,omitempty" doc:"Only in the answer to deleting it."`
}

// Artifacts is a list of artifacts.
type Artifacts struct {
	Artifacts []Artifact `json:"artifacts"`
}

// NoteVersion is one saved version of a note.
type NoteVersion struct {
	Artifact  int64     `json:"artifact" doc:"The note's id."`
	Version   int       `json:"version"`
	Current   bool      `json:"current" doc:"Whether this is the note's current version."`
	Title     string    `json:"title" doc:"The note's current title."`
	Body      string    `json:"body"`
	CreatedBy string    `json:"created_by" doc:"Who saved this version."`
	CreatedAt time.Time `json:"created_at"`
}

// CreateNote is POST /boards/{board}/tasks/{task}/artifacts/notes.
type CreateNote struct {
	Title string `json:"title"`
	Body  string `json:"body" doc:"Markdown."`
	Step  string `json:"step,omitempty" doc:"The slug of the step it is on; left out, it is on the task."`
}

// UpdateNote is PATCH /artifacts/{id}: a new version of a note. A part left
// out stays as it is.
type UpdateNote struct {
	Version int     `json:"version" doc:"The note's version you last read; needed when something changes."`
	Title   *string `json:"title,omitempty"`
	Body    *string `json:"body,omitempty" doc:"Markdown: the whole new text."`
}

// CreateLink is POST /boards/{board}/tasks/{task}/artifacts/links.
type CreateLink struct {
	URL   string `json:"url" doc:"An absolute http or https URL."`
	Title string `json:"title,omitempty" doc:"The URL when left out."`
	Note  string `json:"note,omitempty"`
	Step  string `json:"step,omitempty" doc:"The slug of the step it is on; left out, it is on the task."`
}

// Webhook is a webhook subscription, without its secret.
type Webhook struct {
	ID         int64      `json:"id"`
	URL        string     `json:"url"`
	Boards     []string   `json:"boards" doc:"The boards it reports on; empty means every board, including boards made later."`
	EventTypes []string   `json:"event_types" doc:"The event types it receives; empty means every type."`
	CreatedAt  time.Time  `json:"created_at"`
	DisabledAt *time.Time `json:"disabled_at,omitempty"`
}

// Webhooks is a list of webhook subscriptions.
type Webhooks struct {
	Webhooks []Webhook `json:"webhooks"`
}

// CreateWebhook is POST /admin/webhooks.
type CreateWebhook struct {
	URL        string   `json:"url" doc:"Where deliveries are POSTed: an absolute http or https URL."`
	Boards     []string `json:"boards,omitempty" doc:"Board slugs to limit it to; leave out for every board."`
	EventTypes []string `json:"event_types,omitempty" doc:"Event types to limit it to (step.ready, step.asked, step.answered, attention.added, task.state_changed, step.human_owned_changed, step.waiting, step.overdue, step.pushed_back); leave out for every type."`
}

// CreatedWebhook is a new subscription with its secret, which is shown only
// in this response.
type CreatedWebhook struct {
	Webhook
	Secret string `json:"secret" doc:"Signs every delivery (X-Koll-Signature). Shown only now."`
}

// UpdateWebhook is PATCH /admin/webhooks/{id}. A field left out stays as it
// is.
type UpdateWebhook struct {
	URL        *string   `json:"url,omitempty"`
	Boards     *[]string `json:"boards,omitempty" doc:"Board slugs; an empty list means every board."`
	EventTypes *[]string `json:"event_types,omitempty" doc:"Event types; an empty list means every type."`
	Disabled   *bool     `json:"disabled,omitempty" doc:"Disabling gives up on its pending deliveries."`
}

// WebhookFailure is a delivery whose last attempt failed.
type WebhookFailure struct {
	DeliveryID    int64      `json:"delivery_id"`
	Webhook       int64      `json:"webhook"`
	URL           string     `json:"url"`
	EventTypes    []string   `json:"event_types" doc:"The types of the events it carries."`
	Attempts      int        `json:"attempts"`
	LastError     string     `json:"last_error"`
	CreatedAt     time.Time  `json:"created_at"`
	NextAttemptAt *time.Time `json:"next_attempt_at,omitempty" doc:"Set while it is still being retried."`
	FailedAt      *time.Time `json:"failed_at,omitempty" doc:"Set once it was given up on."`
}

// WebhookFailures lists recent failed deliveries, newest first.
type WebhookFailures struct {
	Failures []WebhookFailure `json:"failures"`
}

// PushFailure is an ntfy push whose last attempt failed.
type PushFailure struct {
	DeliveryID    int64      `json:"delivery_id"`
	Member        string     `json:"member" doc:"Whose push it is."`
	EventTypes    []string   `json:"event_types" doc:"The types of the events it carries."`
	Attempts      int        `json:"attempts"`
	LastError     string     `json:"last_error"`
	CreatedAt     time.Time  `json:"created_at"`
	NextAttemptAt *time.Time `json:"next_attempt_at,omitempty" doc:"Set while it is still being retried."`
	FailedAt      *time.Time `json:"failed_at,omitempty" doc:"Set once it was given up on."`
}

// PushFailures lists recent failed pushes, newest first.
type PushFailures struct {
	Failures []PushFailure `json:"failures"`
}

// WebhookTestResult says how a test delivery went.
type WebhookTestResult struct {
	Delivered bool   `json:"delivered"`
	Error     string `json:"error,omitempty" doc:"Why it was not delivered."`
}

// NtfyTarget is where a human's push notifications go. The access token is
// never shown.
type NtfyTarget struct {
	Member    string     `json:"member"`
	URL       string     `json:"url" doc:"The ntfy topic URL; empty when none is set, and then no pushes are sent."`
	HasToken  bool       `json:"has_token" doc:"Whether an access token is set."`
	CreatedAt *time.Time `json:"created_at,omitempty" doc:"When it was set."`
}

// SetNtfyTarget is PUT /me/ntfy and PUT /admin/members/{handle}/ntfy. It
// replaces the target, token included.
type SetNtfyTarget struct {
	URL   string `json:"url" doc:"An ntfy topic URL, such as https://ntfy.sh/a-long-random-topic or a self-hosted server's. On ntfy.sh anyone who knows the topic can read it, so make it long and random."`
	Token string `json:"token,omitempty" doc:"An access token for a protected topic, sent as a bearer token."`
}

// NtfyTestResult says how a test push went.
type NtfyTestResult struct {
	Delivered bool   `json:"delivered"`
	Error     string `json:"error,omitempty" doc:"Why it was not delivered."`
}
