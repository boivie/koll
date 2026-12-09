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

	"github.com/spf13/cobra"

	"github.com/boivie/koll/internal/api/types"
)

// A task session belongs to a directory: koll activate records it in the
// config directory, under the workspace it was run in, and every later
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

// readSessions reads the recorded sessions, leaving out (and writing back
// without) those whose directory is gone.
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
		return nil, fmt.Errorf("read %s: %w; delete it and run koll activate again", p, err)
	}
	keep := f.Sessions[:0]
	for _, e := range f.Sessions {
		if _, err := os.Stat(e.Root); err == nil {
			keep = append(keep, e)
		}
	}
	if len(keep) < len(f.Sessions) {
		if err := a.writeSessions(keep); err != nil {
			return nil, err
		}
	}
	return keep, nil
}

// writeSessions replaces the recorded sessions. The file is written aside
// and renamed into place, so a command reading it never sees half of it.
func (a *app) writeSessions(es []sessionEntry) error {
	p, err := a.sessionsPath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return err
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

func (a *app) activateCmd() *cobra.Command {
	var label string
	cmd := &cobra.Command{
		Use:   "activate <task>",
		Short: "Start a task session for this directory: work on one task from here",
		Long: `Start a task session on a task for the workspace you are in (the nearest
directory up holding .jj or .git, else this one). From then on every koll
command run in it is sent in the session: koll next lists that task's work
alone, and writes to other tasks are refused. Your live session on the
task, if one runs elsewhere, is taken over: commands there fail from now
on, saying so. A subagent working in another directory needs no session:
its writes to this task land in yours. Activating another task from here
switches this directory to it, refused while this session holds running
steps. The session's label is the workspace's name unless --label says.`,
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
			in := types.Activate{Label: label}
			var old sessionEntry
			var had bool
			for _, e := range es {
				if e.URL == url && e.Root == root {
					old, had, in.Replaces = e, true, e.ID
				}
			}
			var ts types.TaskSession
			raw, err := c.do(cmd.Context(), http.MethodPost, taskURL(r)+"/sessions", nil, in, &ts)
			if err != nil {
				return err
			}
			kept := []sessionEntry{}
			for _, e := range es {
				if e.URL != url || e.Root != root {
					kept = append(kept, e)
				}
			}
			kept = append(kept, sessionEntry{Root: root, URL: url, ID: ts.ID, Task: ts.Task, Label: ts.Label})
			if err := a.writeSessions(kept); err != nil {
				return err
			}
			return a.emit(raw, func(w io.Writer) {
				if had && old.Task != ts.Task {
					fmt.Fprintf(w, "left session %s on %s\n", sessionWords(old.ID, old.Label), old.Task)
				}
				fmt.Fprintf(w, "activated %s · session %s · for %s and below\n", ts.Task, sessionWords(ts.ID, ts.Label), root)
			})
		},
	}
	cmd.Flags().StringVar(&label, "label", "", "what the session is called (default: the workspace directory's name)")
	return cmd
}

func (a *app) deactivateCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "deactivate",
		Short: "End this directory's task session",
		Long: `End the task session this directory is in (koll activate). It is refused
while the session holds running steps: complete or release them first.
A session that has already ended is forgotten here.`,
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
			es, rerr := a.readSessions()
			if rerr != nil {
				return rerr
			}
			kept := []sessionEntry{}
			for _, x := range es {
				if x != e {
					kept = append(kept, x)
				}
			}
			if werr := a.writeSessions(kept); werr != nil {
				return werr
			}
			if err != nil {
				return err
			}
			return a.emit(raw, func(w io.Writer) {
				if ts.EndedReason == "deactivated" {
					fmt.Fprintf(w, "deactivated session %s on %s\n", sessionWords(ts.ID, ts.Label), ts.Task)
				} else {
					fmt.Fprintf(w, "session %s on %s had already ended (%s)\n", sessionWords(ts.ID, ts.Label), ts.Task, strings.ReplaceAll(ts.EndedReason, "_", " "))
				}
				fmt.Fprintf(w, "%s is in no task session now\n", e.Root)
			})
		},
	}
}
