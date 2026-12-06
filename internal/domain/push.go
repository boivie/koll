package domain

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"

	"go.uber.org/zap"

	"github.com/boivie/koll/internal/store"
)

// TargetNtfy is the delivery target of a push to one human.
const TargetNtfy = "ntfy"

// pushRetryFor is how long a push is retried: one that arrives a day late
// is noise, and Needs me still shows what it was about.
const pushRetryFor = time.Hour

// maxPushLines bounds a push's message; the rest is "and N more".
const maxPushLines = 5

// pushTypes are the events that put something in a human's Needs me, and
// so make a push.
var pushTypes = []string{EventStepAsked, EventStepReady, EventAttentionAdded}

// Push is one push notification: titles and short reasons, never task
// content, since the ntfy server may be a third party.
type Push struct {
	Title   string
	Message string
	Click   string
}

// enqueuePushes writes one outbox row per human the commit's events put
// something in front of: an ask to them or to the human pool on their
// board, a step they or the human pool own becoming ready, or an Attention
// item for them. Only humans with an ntfy target get one, and never for a
// change they made themselves. evs must be filled.
func (c *cmd) enqueuePushes(evs []Event, targets []store.NtfyTarget) (int, error) {
	ids := map[string]int64{}
	for _, t := range targets {
		ids[t.Handle] = t.MemberID
	}
	// humansOn caches, per board, its humans who have a target.
	humansOn := map[int64][]string{}
	var order []string
	got := map[string][]Event{}
	for _, ev := range evs {
		if !slices.Contains(pushTypes, ev.Type) {
			continue
		}
		var to []string
		for _, m := range ev.Members {
			switch m {
			case KindAgent:
			case KindHuman:
				hs, ok := humansOn[ev.boardID]
				if !ok {
					ms, err := c.tx.BoardMembers(c.ctx, ev.boardID)
					if err != nil {
						return 0, err
					}
					hs = []string{}
					for _, bm := range ms {
						if bm.Kind == KindHuman && ids[bm.Handle] != 0 {
							hs = append(hs, bm.Handle)
						}
					}
					humansOn[ev.boardID] = hs
				}
				to = append(to, hs...)
			default:
				to = append(to, m)
			}
		}
		for _, h := range to {
			if ids[h] == 0 || h == ev.Actor || slices.ContainsFunc(got[h], func(e Event) bool { return e.ID == ev.ID }) {
				continue
			}
			if got[h] == nil {
				order = append(order, h)
			}
			got[h] = append(got[h], ev)
		}
	}
	for _, h := range order {
		payload, err := json.Marshal(got[h])
		if err != nil {
			return 0, fmt.Errorf("encode events: %w", err)
		}
		if _, err := c.tx.InsertOutbox(c.ctx, store.Outbox{
			Target: TargetNtfy, MemberID: ids[h], Payload: payload, CreatedAt: c.now, NextAttemptAt: c.now,
		}); err != nil {
			return 0, err
		}
	}
	return len(order), nil
}

// pushOf writes the push for handle's events of one commit: the task's
// title and what happened, or a count when there is more than one thing,
// opening the task, or Needs me when the events span tasks.
func pushOf(handle string, evs []Event, needsURL string) Push {
	var tasks []string
	for _, ev := range evs {
		if ev.Task != nil && !slices.Contains(tasks, ev.Task.Path) {
			tasks = append(tasks, ev.Task.Path)
		}
	}
	one := len(tasks) == 1
	var lines []string
	for _, ev := range evs {
		line := pushLine(handle, ev)
		if !one && ev.Task != nil {
			line = ev.Task.Title + ": " + line
		}
		lines = append(lines, line)
	}
	if len(lines) > maxPushLines {
		lines = append(lines[:maxPushLines-1], fmt.Sprintf("and %d more", len(lines)-maxPushLines+1))
	}
	p := Push{Message: strings.Join(lines, "\n"), Click: needsURL}
	things := fmt.Sprintf("%d things need you", len(evs))
	switch {
	case one && len(evs) == 1:
		p.Title, p.Click = evs[0].Task.Title, evs[0].Task.URL
	case one:
		p.Title, p.Click = evs[0].Task.Title+": "+things, evs[0].Task.URL
	default:
		p.Title = things
	}
	return p
}

// pushLine says what one event asks of handle, with the step's title.
func pushLine(handle string, ev Event) string {
	step := ""
	if ev.Step != nil {
		step = ev.Step.Title
	}
	switch ev.Type {
	case EventStepAsked:
		whom := "you"
		if !slices.Contains(ev.Members, handle) {
			whom = "any human"
		}
		return fmt.Sprintf("%s asked %s about %s", orClock(ev.Actor), whom, step)
	case EventStepReady:
		if ev.Step != nil && ev.Step.Owner == handle {
			return step + " is ready for you"
		}
		return step + " is ready for any human"
	}
	if step != "" {
		return ev.Reason + " (" + step + ")"
	}
	return ev.Reason
}

// needsURL is the web UI's Needs me.
func needsURL(publicURL string) string { return publicURL + "/needs" }

// ntfy targets

// NtfyTarget is where a human's pushes go, without its access token.
type NtfyTarget struct {
	Member    string
	URL       string
	HasToken  bool
	CreatedAt time.Time
}

var ntfyTopic = regexp.MustCompile(`^[-_A-Za-z0-9]{1,64}$`)

// checkNtfyURL accepts a topic URL: http or https, ending in a topic name.
func checkNtfyURL(s string) (string, error) {
	s = strings.TrimSpace(s)
	u, err := url.Parse(s)
	ok := err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != "" && u.RawQuery == "" && u.Fragment == ""
	if ok {
		p := strings.TrimSuffix(u.Path, "/")
		ok = ntfyTopic.MatchString(p[strings.LastIndex(p, "/")+1:])
	}
	if !ok {
		return "", Errorf(CodeInvalid, "ntfy URL %q: want a topic URL such as https://ntfy.sh/a-long-random-topic (the topic is 1-64 letters, digits, - and _)", s)
	}
	return s, nil
}

// pushMember resolves whose target to read or change: the caller's own when
// handle is "" or theirs, anyone's for an admin. Only humans get pushes.
func (c *cmd) pushMember(handle string) (Member, error) {
	var m Member
	if handle == "" {
		var err error
		if m, err = c.caller(); err != nil {
			return Member{}, err
		}
	} else {
		var err error
		if m, err = c.tx.MemberByHandle(c.ctx, handle); err != nil {
			return Member{}, notFound(err, "no member %q", handle)
		}
		if id, ok := c.actor.MemberID(); !ok || id != m.ID {
			if err := c.requireAdmin(); err != nil {
				return Member{}, err
			}
		}
	}
	if m.Kind != KindHuman {
		return Member{}, Errorf(CodeInvalid, "%s is an agent: agents get no pushes, they are woken through webhooks", m.Handle)
	}
	return m, nil
}

// NtfyTargetOf reads a member's target, or the caller's when handle is "";
// URL is "" when none is set.
func (s *Service) NtfyTargetOf(ctx context.Context, actor Actor, handle string) (NtfyTarget, error) {
	var out NtfyTarget
	_, err := s.run(ctx, actor, func(c *cmd) error {
		m, err := c.pushMember(handle)
		if err != nil {
			return err
		}
		out = NtfyTarget{Member: m.Handle}
		t, err := c.tx.NtfyTargetOf(c.ctx, m.ID)
		if errors.Is(err, store.ErrNotFound) {
			return nil // none set
		}
		if err != nil {
			return err
		}
		if t.DisabledAt == nil {
			out.URL, out.HasToken, out.CreatedAt = t.URL, t.Token != "", t.CreatedAt
		}
		return nil
	})
	return out, err
}

// SetNtfyTarget sets where a member's pushes go, or the caller's when
// handle is "": a topic URL and, for a protected topic, an access token.
// Members set their own; admins anyone's.
func (s *Service) SetNtfyTarget(ctx context.Context, actor Actor, handle, topicURL, token string) (NtfyTarget, error) {
	var out NtfyTarget
	_, err := s.run(ctx, actor, func(c *cmd) error {
		m, err := c.pushMember(handle)
		if err != nil {
			return err
		}
		u, err := checkNtfyURL(topicURL)
		if err != nil {
			return err
		}
		token = strings.TrimSpace(token)
		if err := c.tx.SetNtfyTarget(c.ctx, store.NtfyTarget{MemberID: m.ID, URL: u, Token: token, CreatedAt: c.now}); err != nil {
			return err
		}
		out = NtfyTarget{Member: m.Handle, URL: u, HasToken: token != "", CreatedAt: c.now}
		return nil
	})
	if err != nil {
		return NtfyTarget{}, err
	}
	s.audit(actor, "ntfy.set", zap.String("member", out.Member))
	return out, nil
}

// RemoveNtfyTarget stops a member's pushes, or the caller's when handle is
// "", giving up on those still pending. Members remove their own; admins
// anyone's.
func (s *Service) RemoveNtfyTarget(ctx context.Context, actor Actor, handle string) error {
	var member string
	_, err := s.run(ctx, actor, func(c *cmd) error {
		m, err := c.pushMember(handle)
		if err != nil {
			return err
		}
		member = m.Handle
		return c.tx.DisableNtfyTarget(c.ctx, m.ID, c.now, "the ntfy target was removed")
	})
	if err != nil {
		return err
	}
	s.audit(actor, "ntfy.removed", zap.String("member", member))
	return nil
}

// TestPush is a test push for the caller's target, ready to send.
type TestPush struct {
	URL   string
	Token string
	Push  Push
}

// NtfyTest builds a test push for the caller's own target, to send at once
// outside the outbox, so they see the result now.
func (s *Service) NtfyTest(ctx context.Context, actor Actor) (TestPush, error) {
	var out TestPush
	_, err := s.run(ctx, actor, func(c *cmd) error {
		m, err := c.pushMember("")
		if err != nil {
			return err
		}
		t, err := c.tx.NtfyTargetOf(c.ctx, m.ID)
		if err == nil && t.DisabledAt != nil {
			err = store.ErrNotFound
		}
		if err != nil {
			return notFound(err, "%s has no ntfy target: set one first", m.Handle)
		}
		set, err := c.tx.Settings(c.ctx)
		if err != nil {
			return err
		}
		out = TestPush{URL: t.URL, Token: t.Token, Push: Push{
			Title:   "Koll",
			Message: fmt.Sprintf("A test push for %s: what needs you will be pushed here.", m.Handle),
			Click:   needsURL(set.PublicURL),
		}}
		return nil
	})
	return out, err
}
