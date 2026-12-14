package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/boivie/koll/internal/api/types"
)

// A task session belongs to a directory: koll session start records it in
// the config directory, under the workspace it was run in, and every later
// command run in that workspace sends it. Nothing is written into the
// workspace itself.

// sessionEntry is one directory's task session on one server.
type sessionEntry struct {
	Root  string `json:"root"` // the workspace, symlinks resolved
	URL   string `json:"url"`
	ID    int64  `json:"id"`
	Task  string `json:"task"`
	Label string `json:"label,omitempty"`
}

type sessionFile struct {
	Sessions []sessionEntry `json:"sessions"`
}

func (a *app) sessionsPath() (string, error) {
	p, err := a.configPath()
	if err != nil {
		return "", err
	}
	return filepath.Join(filepath.Dir(p), "sessions.json"), nil
}

// readSessions reads the recorded sessions, leaving out those whose
// directory is gone.
func (a *app) readSessions() ([]sessionEntry, error) {
	p, err := a.sessionsPath()
	if err != nil {
		return nil, err
	}
	b, err := os.ReadFile(p)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var f sessionFile
	if err := json.Unmarshal(b, &f); err != nil {
		return nil, fmt.Errorf("read %s: %w; delete it and run koll session start again", p, err)
	}
	keep := f.Sessions[:0]
	for _, e := range f.Sessions {
		if _, err := os.Stat(e.Root); err == nil {
			keep = append(keep, e)
		}
	}
	return keep, nil
}

// updateSessions rewrites the recorded sessions as change makes them, under
// a lock and from a fresh read, so two directories starting sessions at once both
// keep their entry. Directories that are gone are forgotten on the way.
func (a *app) updateSessions(change func([]sessionEntry) []sessionEntry) error {
	p, err := a.sessionsPath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return err
	}
	unlock, err := lockFile(p + ".lock")
	if err != nil {
		return err
	}
	defer unlock()
	es, err := a.readSessions()
	if err != nil {
		return err
	}
	return a.writeSessions(change(es))
}

// lockWait is how long a command waits for another to finish writing the
// sessions file; a lock older than lockStale was left by one that died.
const (
	lockWait  = 10 * time.Second
	lockStale = 30 * time.Second
)

// lockFile takes the lock at p: a file that exists while it is held. It
// works the same on every platform the binary is built for.
func lockFile(p string) (unlock func(), err error) {
	deadline := time.Now().Add(lockWait)
	for {
		f, err := os.OpenFile(p, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if err == nil {
			_ = f.Close()
			return func() { _ = os.Remove(p) }, nil
		}
		if !errors.Is(err, os.ErrExist) {
			return nil, fmt.Errorf("lock %s: %w", p, err)
		}
		if st, serr := os.Stat(p); serr == nil && time.Since(st.ModTime()) > lockStale {
			_ = os.Remove(p)
			continue
		}
		if time.Now().After(deadline) {
			return nil, fmt.Errorf("%s is held by another koll command; delete it if none is running", p)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// writeSessions replaces the recorded sessions; updateSessions is how to
// change them. The file is written aside and renamed into place, so a
// command reading it never sees half of it.
func (a *app) writeSessions(es []sessionEntry) error {
	p, err := a.sessionsPath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return err
	}
	if es == nil {
		es = []sessionEntry{}
	}
	b, err := json.MarshalIndent(sessionFile{Sessions: es}, "", "  ")
	if err != nil {
		return err
	}
	tmp := p + ".tmp" + strconv.Itoa(os.Getpid())
	if err := os.WriteFile(tmp, append(b, '\n'), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, p)
}

// cwd is the directory the command runs in, symlinks resolved.
func (a *app) cwd() (string, error) {
	getwd := a.env.Getwd
	if getwd == nil {
		getwd = os.Getwd
	}
	dir, err := getwd()
	if err != nil {
		return "", fmt.Errorf("find the current directory: %w", err)
	}
	return filepath.EvalSymlinks(dir)
}

// workspaceRoot is the workspace dir is in: the nearest directory from it
// up holding .jj or .git, else dir itself.
func workspaceRoot(dir string) string {
	for d := dir; ; {
		for _, marker := range []string{".jj", ".git"} {
			if _, err := os.Stat(filepath.Join(d, marker)); err == nil {
				return d
			}
		}
		up := filepath.Dir(d)
		if up == d {
			return dir
		}
		d = up
	}
}

// within reports whether dir is root or below it.
func within(dir, root string) bool {
	return dir == root || strings.HasPrefix(dir, strings.TrimSuffix(root, string(filepath.Separator))+string(filepath.Separator))
}

// sessionFor is the session recorded for the deepest workspace holding dir
// on the server at url, if any.
func sessionFor(es []sessionEntry, url, dir string) (sessionEntry, bool) {
	var best sessionEntry
	found := false
	for _, e := range es {
		if e.URL == url && within(dir, e.Root) && (!found || len(e.Root) > len(best.Root)) {
			best, found = e, true
		}
	}
	return best, found
}

// currentSession is the session the current directory is in on the
// configured server, if any.
func (a *app) currentSession(url string) (sessionEntry, bool, error) {
	dir, err := a.cwd()
	if err != nil {
		return sessionEntry{}, false, err
	}
	es, err := a.readSessions()
	if err != nil {
		return sessionEntry{}, false, err
	}
	e, ok := sessionFor(es, strings.TrimRight(url, "/"), dir)
	return e, ok, nil
}

// sessionWords names a session: its label and id.
func sessionWords(id int64, label string) string {
	if label == "" {
		return fmt.Sprintf("#%d", id)
	}
	return fmt.Sprintf("%s (#%d)", label, id)
}

// sessionLong is koll session --help: all an agent needs to work in a
// session, since an agent given one task may read nothing else.
const sessionLong = `A task session ties the workspace you are in (the nearest directory up
holding .jj or .git, else this one) to one task, for one run of you. Every
koll command run there is sent in it: koll next lists that task's work
alone, and writes to other tasks are refused. Other runs of you may work
other tasks at the same time, each from a workspace and session of its own.

Start one when you were given one task to work on in this run, or when a
command fails with no_session:

  koll session start <task>   in the directory you work from; add --url
                              <link> when your harness gives this run a
                              URL (a Claude Code or Antigravity session),
                              and the steps you claim keep it
  koll next                   then work the loop as always
  koll session end            when you are done; refused while the session
                              holds running steps: complete, ask or release
                              them first
  koll session list           your live sessions on every task

Subagents you start in other directories need nothing: their reads work
from anywhere, and their writes to your task are made in your session.
They must not run koll session start, which from another directory takes
the task over from you; tell them so, and give them step paths.

When a command fails:

  no_session (exit 3)       your token writes only in a task session, and
                            you have none on that task: run koll session
                            start <task> here, then the command again.
  outside_session (exit 3)  from here you write only to the session's
                            task. Leave the other task alone unless you
                            were told to work on it; then work on it from a
                            directory of its own.
  session_ended (exit 1)    your session ended, most often because another
                            run of you started one on the same task and
                            took it over: stop working on the task here.
                            koll session show says how and when, and koll
                            session end forgets it here. Take the task
                            back (koll session start <task>) only when a
                            person tells you to.`

func (a *app) sessionCmd() *cobra.Command {
	g := group("session", "Work on one task from this directory: start, show and end a task session",
		a.sessionStartCmd(), a.sessionShowCmd(), a.sessionListCmd(), a.sessionEndCmd())
	g.Long = sessionLong
	return g
}

func (a *app) sessionStartCmd() *cobra.Command {
	var label, sessionURL string
	cmd := &cobra.Command{
		Use:   "start <task>",
		Short: "Start a task session for this directory: work on one task from here",
		Long: `Start a task session on a task for the workspace you are in (the nearest
directory up holding .jj or .git, else this one). From then on every koll
command run in it is sent in the session: koll next lists that task's work
alone, and writes to other tasks are refused. Your live session on the
task, if one runs elsewhere, is taken over: commands there fail from now
on, saying so. A subagent working in another directory needs no session:
its writes to this task land in yours. Starting a session on another task
from here switches this directory to it, refused while this session holds
running steps. The session's label is the workspace's name unless --label
says.

--url links the session to your own: if your harness gives this run a URL
(a Claude Code or Antigravity session's link), pass it, and every step you
claim in the session carries it as its session_url param, so whoever reads
the step later can open the run that worked it. It stays on the step after
the session ends.`,
		Example: `  koll session start house/paint-the-house
  # Link the session to the agent's own, when the harness gives it a URL
  koll session start house/paint-the-house --url https://claude.ai/code/session_01abc`,
		Args: exactArgs("<task>"),
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := a.config()
			if err != nil {
				return err
			}
			// Sent in no session: one that was taken over is what this
			// takes back.
			c := a.clientFor(cfg)
			r, err := a.resolve(cmd, c, args[0], "task")
			if err != nil {
				return err
			}
			dir, err := a.cwd()
			if err != nil {
				return err
			}
			root := workspaceRoot(dir)
			if label == "" {
				label = filepath.Base(root)
			}
			url := strings.TrimRight(cfg.URL, "/")
			es, err := a.readSessions()
			if err != nil {
				return err
			}
			in := types.Activate{Label: label, URL: sessionURL}
			var old sessionEntry
			var had bool
			for _, e := range es {
				if e.URL == url && e.Root == root {
					old, had, in.Replaces = e, true, e.ID
				}
			}
			var ts types.Activated
			raw, err := c.do(cmd.Context(), http.MethodPost, taskURL(r)+"/sessions", nil, in, &ts)
			if err != nil {
				return err
			}
			if err := a.updateSessions(func(es []sessionEntry) []sessionEntry {
				kept := []sessionEntry{}
				for _, e := range es {
					if e.URL != url || e.Root != root {
						kept = append(kept, e)
					}
				}
				return append(kept, sessionEntry{Root: root, URL: url, ID: ts.ID, Task: ts.Task, Label: ts.Label})
			}); err != nil {
				return err
			}
			return a.emit(raw, func(w io.Writer) {
				if had && old.Task != ts.Task {
					fmt.Fprintf(w, "left session %s on %s\n", sessionWords(old.ID, old.Label), old.Task)
				}
				fmt.Fprintf(w, "started session %s on %s · for %s and below\n", sessionWords(ts.ID, ts.Label), ts.Task, root)
				if t := ts.TookOver; t != nil {
					fmt.Fprintf(w, "took over session %s, last seen %s\n", sessionWords(t.ID, t.Label), fmtTime(t.LastSeenAt))
				}
			})
		},
	}
	cmd.Flags().StringVar(&label, "label", "", "what the session is called (default: the workspace directory's name)")
	cmd.Flags().StringVar(&sessionURL, "url", "", "a link to your own session (Claude Code, Antigravity), set as session_url on the steps you claim in it")
	return cmd
}

// dirSession is the task session recorded for the current directory, read
// from the server by id, so it answers also where that session has ended.
// unknown is a session recorded here that the server does not know as the
// caller's.
func (a *app) dirSession(cmd *cobra.Command, c *client, cfg config) (e sessionEntry, ts *types.TaskSession, unknown bool, err error) {
	e, in, err := a.currentSession(cfg.URL)
	if err != nil || !in {
		return e, nil, false, err
	}
	var s types.TaskSession
	_, err = c.do(cmd.Context(), http.MethodGet, fmt.Sprintf("/task-sessions/%d", e.ID), nil, nil, &s)
	var ae *APIError
	switch {
	case err == nil:
		return e, &s, false, nil
	case errors.As(err, &ae) && ae.Body.Code == "not_found":
		return e, nil, true, nil
	}
	return e, nil, false, err
}

// printUnknownSession says a session recorded here is not the caller's.
func printUnknownSession(w io.Writer, e sessionEntry) {
	fmt.Fprintf(w, "session: %s on %s, recorded here, is not one of yours on this server: koll session end forgets it\n",
		sessionWords(e.ID, e.Label), e.Task)
}

func (a *app) sessionShowCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "show",
		Short: "This directory's task session: its task, and how it ended if it has",
		Long: `Show the task session this directory is in: its task and since when, or,
once it has ended, how and when, and what to do. It works also in a
directory whose session has ended, where other commands fail.`,
		Args: noArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			cfg, err := a.config()
			if err != nil {
				return err
			}
			e, ts, unknown, err := a.dirSession(cmd, a.clientFor(cfg), cfg)
			if err != nil {
				return err
			}
			raw := []byte("null")
			if ts != nil {
				if raw, err = json.Marshal(ts); err != nil {
					return err
				}
			}
			return a.emit(raw, func(w io.Writer) {
				switch {
				case unknown:
					printUnknownSession(w, e)
				case ts != nil:
					fmt.Fprintf(w, "workspace: %s and below\n", e.Root)
					printSession(w, *ts)
				default:
					fmt.Fprintln(w, "this directory is in no task session (koll session start <task> starts one)")
				}
			})
		},
	}
}

func (a *app) sessionListCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "Your live task sessions on every task, and the steps each holds running",
		Long: `List your live task sessions on every task, oldest first: each one's task,
since when, when a command was last sent in it, and the steps it holds
running. The one this directory is in is marked. It is read outside any
session, so it works also in a directory whose session has ended.`,
		Args: noArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			cfg, err := a.config()
			if err != nil {
				return err
			}
			e, here, err := a.currentSession(cfg.URL)
			if err != nil {
				return err
			}
			var list types.TaskSessions
			raw, err := a.clientFor(cfg).do(cmd.Context(), http.MethodGet, "/me/sessions", nil, nil, &list)
			if err != nil {
				return err
			}
			return a.emit(raw, func(w io.Writer) {
				if len(list.Sessions) == 0 {
					fmt.Fprintln(w, "you have no live task session (koll session start <task> starts one)")
					return
				}
				for _, s := range list.Sessions {
					line := fmt.Sprintf("%s on %s · since %s · last seen %s", sessionWords(s.ID, s.Label), s.Task,
						fmtTime(s.CreatedAt), fmtTime(s.LastSeenAt))
					if s.URL != "" {
						line += " · " + s.URL
					}
					if here && e.ID == s.ID {
						line += " · this directory"
					}
					fmt.Fprintln(w, line)
					if len(s.Running) > 0 {
						fmt.Fprintf(w, "  running: %s\n", strings.Join(s.Running, ", "))
					}
				}
			})
		},
	}
}

func (a *app) sessionEndCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "end",
		Short: "End this directory's task session",
		Long: `End the task session this directory is in (koll session start). It is
refused while the session holds running steps: complete or release them
first. A session that has already ended is forgotten here.`,
		Args: noArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			cfg, err := a.config()
			if err != nil {
				return err
			}
			e, ok, err := a.currentSession(cfg.URL)
			if err != nil {
				return err
			}
			if !ok {
				return usagef("this directory is in no task session")
			}
			var ts types.TaskSession
			raw, err := a.clientFor(cfg).do(cmd.Context(), http.MethodPost, fmt.Sprintf("/task-sessions/%d/deactivate", e.ID), nil, nil, &ts)
			var ae *APIError
			if err != nil && !(errors.As(err, &ae) && ae.Body.Code == "not_found") {
				return err
			}
			if uerr := a.updateSessions(func(es []sessionEntry) []sessionEntry {
				kept := []sessionEntry{}
				for _, x := range es {
					if x != e {
						kept = append(kept, x)
					}
				}
				return kept
			}); uerr != nil {
				return uerr
			}
			if err != nil {
				return err
			}
			return a.emit(raw, func(w io.Writer) {
				if ts.EndedReason == "deactivated" {
					fmt.Fprintf(w, "ended session %s on %s\n", sessionWords(ts.ID, ts.Label), ts.Task)
				} else {
					fmt.Fprintf(w, "session %s on %s had already ended (%s)\n", sessionWords(ts.ID, ts.Label), ts.Task, strings.ReplaceAll(ts.EndedReason, "_", " "))
				}
				fmt.Fprintf(w, "%s is in no task session now\n", e.Root)
			})
		},
	}
}
