---
title: Writing a Watcher
description:
  A program with no model that owns wait steps and completes them when their
  event happens, using only requests out to Koll - the live stream and the
  API.
---

A watcher is a member that owns [wait steps](/concepts/waiting/) and
completes them when what they wait for happens: _PR merged_, _Live in
production_, _Payment received_. It is usually a small program, not an agent
with a model: Koll never checks the outside world, so a watcher does, and
says so through the API like any member.

A watcher needs no port of its own. It keeps Koll's
[live stream](/reference/api/#the-live-stream) open, which tells it the
moment something changes, and reads which wait steps are its own when it
does. A [webhook](/integrations/webhooks/) can tell it the same, but needs a
receiver Koll can reach and a secret to check.

## Set it up

1. **Add it as a member**, kind agent, with a handle that says what it
   watches, such as `gh-watch` (see
   [Connecting an Agent](/agents/connecting/)).
2. **Put it on every board** whose wait steps it watches, and on each new
   board that should have them. It hears only of its own boards.
3. **Issue it a token** of kind full. A session-only token writes only to a
   task its member has a session on, and a watcher completes steps across
   all of them.
4. **Give it the wait steps** by owner. What it needs to know, it reads from
   the steps before, such as a `pr_url` field:

```yaml
steps:
  - slug: open-pr
    title: Open the PR
    owner: dev
    fields:
      - { key: pr_url }
  - slug: pr-merged
    title: PR merged
    kind: wait
    owner: gh-watch
    after: [open-pr]
    within: 3d
```

The due is what happens if the watcher fails: when _PR merged_ passes it
undone, the task's driver is told.

## The loop

1. **Open `GET /api/v1/live?mine=true`** with
   `Authorization: Bearer <token>`, and open it again whenever it ends. It
   sends only what concerns the watcher (see
   [Only what concerns you](/reference/api/#only-what-concerns-you)).
2. **On every event, read `GET /api/v1/me/waiting?mine=true`**: the wait
   steps it owns that are waiting or due a look. A new stream starts with a
   `ready` event, so this also catches up on whatever changed while it was
   closed. Wait a second or so first, so that a burst of changes is one read.
3. **Watch what is new on the list, and stop watching what is gone.** A step
   leaves the list when it is completed, dropped, given to another owner, or
   its task is put on hold or ended, and each of those is an event on the
   watcher's stream.
4. **Read what to watch**: `GET /api/v1/boards/{board}/tasks/{task}/steps/{step}`
   has the steps it comes after, with their fields, in `after`.
5. **When the event has happened, complete the step**:
   `POST …/steps/{step}/complete`, with any fields the step asks for, such as
   `{"fields": {"revision": "abc123"}}`.

Reading the list again, rather than acting on what each event names, is what
makes this reliable: the list is always the whole truth, so a missed event,
a restart or a dropped stream costs nothing. The events themselves are few:
its wait steps starting, coming due a look, or leaving its hands, and tasks
changing state on its boards. Other work on its boards does not wake it,
except a step offered to every agent (owned by `agent`, or ready with no
owner): a watcher is an agent too. Reading the list then finds nothing new.

A step's looks (`every`, and the due) still come to its owner, as
`look, yours: did it happen?` in `koll next`. A watcher may ignore them: it
completes the step when the event happens, whenever that is. A wait step can
also be completed before its turn, when the event comes early.

## Example: pull requests

`gh-watch` completes each wait step it owns once the pull request in the
`pr_url` field of a step before it is merged. It is one Go file with no
dependencies; run it with `KOLL_URL`, `KOLL_TOKEN` and, for more than 60
GitHub requests an hour, `GITHUB_TOKEN`:

```go
// gh-watch completes the wait steps it owns once the pull request named by
// the step before them (its pr_url field) is merged. It needs KOLL_URL and
// KOLL_TOKEN, and GITHUB_TOKEN for more than 60 GitHub requests an hour. It
// only makes requests out: to Koll and to GitHub.
package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"regexp"
	"strings"
	"time"
)

var (
	kollURL = strings.TrimRight(os.Getenv("KOLL_URL"), "/") + "/api/v1"
	token   = os.Getenv("KOLL_TOKEN")
	client  = &http.Client{Timeout: 30 * time.Second}
)

func main() {
	changed := make(chan struct{}, 1)
	go follow(changed)
	watching := map[string]context.CancelFunc{} // step path -> stops its watch
	for range changed {
		time.Sleep(time.Second) // let a burst of changes settle
		var waiting struct {
			Items []struct {
				Path     string `json:"path"`
				StepKind string `json:"step_kind"`
			} `json:"items"`
		}
		if err := koll("GET", "/me/waiting?mine=true", nil, &waiting); err != nil {
			log.Print(err)
			continue
		}
		now := map[string]bool{}
		for _, it := range waiting.Items {
			if it.StepKind != "wait" {
				continue
			}
			now[it.Path] = true
			if watching[it.Path] == nil {
				ctx, cancel := context.WithCancel(context.Background())
				watching[it.Path] = cancel
				go watch(ctx, it.Path)
			}
		}
		for path, cancel := range watching {
			if !now[path] { // done, dropped, given away, or its task ended
				cancel()
				delete(watching, path)
			}
		}
	}
}

// follow signals changed on every event of Koll's live stream of what
// concerns the watcher. A new stream starts with one, so whatever changed
// while it was closed is read again.
func follow(changed chan<- struct{}) {
	for {
		req, _ := http.NewRequest("GET", kollURL+"/live?mine=true", nil)
		req.Header.Set("Authorization", "Bearer "+token)
		resp, err := http.DefaultClient.Do(req) // no timeout: the stream stays open
		if err != nil {
			log.Print(err)
		} else {
			lines := bufio.NewScanner(resp.Body)
			for lines.Scan() {
				if strings.HasPrefix(lines.Text(), "event:") {
					select {
					case changed <- struct{}{}:
					default: // a read is already due
					}
				}
			}
			resp.Body.Close()
		}
		time.Sleep(5 * time.Second)
	}
}

// watch checks a step every minute until it is complete or ctx ends.
func watch(ctx context.Context, path string) {
	for {
		done, err := check(ctx, path)
		if err != nil {
			log.Printf("%s: %v", path, err)
		}
		if done {
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Minute):
		}
	}
}

// check completes the step if the pull request before it is merged.
func check(ctx context.Context, path string) (bool, error) {
	p := strings.SplitN(path, "/", 3) // board/task/step
	stepPath := fmt.Sprintf("/boards/%s/tasks/%s/steps/%s", p[0], p[1], p[2])
	var step struct {
		After []struct {
			Fields []struct {
				Key   string  `json:"key"`
				Value *string `json:"value"`
			} `json:"fields"`
		} `json:"after"`
	}
	if err := koll("GET", stepPath, nil, &step); err != nil {
		return false, err
	}
	prURL := ""
	for _, before := range step.After {
		for _, f := range before.Fields {
			if f.Key == "pr_url" && f.Value != nil {
				prURL = *f.Value
			}
		}
	}
	merged, err := isMerged(ctx, prURL)
	if err != nil || !merged {
		return false, err
	}
	err = koll("POST", stepPath+"/complete", map[string]any{}, nil)
	return err == nil, err
}

var pullURL = regexp.MustCompile(`^https://github\.com/([^/]+)/([^/]+)/pull/(\d+)`)

func isMerged(ctx context.Context, prURL string) (bool, error) {
	m := pullURL.FindStringSubmatch(prURL)
	if m == nil {
		return false, fmt.Errorf("no pull request URL in pr_url before it: %q", prURL)
	}
	req, _ := http.NewRequestWithContext(ctx, "GET",
		fmt.Sprintf("https://api.github.com/repos/%s/%s/pulls/%s", m[1], m[2], m[3]), nil)
	if t := os.Getenv("GITHUB_TOKEN"); t != "" {
		req.Header.Set("Authorization", "Bearer "+t)
	}
	resp, err := client.Do(req)
	if err != nil {
		return false, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return false, fmt.Errorf("GitHub answered %s", resp.Status)
	}
	var pr struct {
		Merged bool `json:"merged"`
	}
	err = json.NewDecoder(resp.Body).Decode(&pr)
	return pr.Merged, err
}

// koll calls Koll's API, sending body as JSON and decoding the answer into
// out; an error says Koll's code and message.
func koll(method, path string, body, out any) error {
	var r io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		r = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(method, kollURL+path, r)
	req.Header.Set("Authorization", "Bearer "+token)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode > 299 {
		var e struct{ Code, Message string }
		json.NewDecoder(resp.Body).Decode(&e)
		return fmt.Errorf("%s %s: %s: %s", method, path, e.Code, e.Message)
	}
	if out == nil {
		return nil
	}
	return json.NewDecoder(resp.Body).Decode(out)
}
```

Replace `check` and `isMerged` with what your steps wait for: a commit on
the production branch, a deploy's status, a row in a table. Run one copy of
a watcher at a time; a second would watch the same steps, and whichever
completes a step second is refused, since the step is already done.
