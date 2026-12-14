package domain

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"time"

	"github.com/boivie/koll/internal/store"
)

// mentionPattern finds @handle mentions: an @ at the start or after
// something that cannot be part of a word or an address, so
// victor@example.com mentions nobody. The handle ends where a handle must.
var mentionPattern = regexp.MustCompile(`(?:^|[^\pL\pN_.@-])@([a-zA-Z][a-zA-Z0-9]*(?:-[a-zA-Z0-9]+)*)`)

// mentions lists the handles a comment mentions, each once, in order.
func mentions(body string) []string {
	var out []string
	seen := map[string]bool{}
	for _, m := range mentionPattern.FindAllStringSubmatch(body, -1) {
		h := strings.ToLower(m[1])
		if !seen[h] {
			seen[h] = true
			out = append(out, h)
		}
	}
	return out
}

// NewComment is what AddComment needs.
type NewComment struct {
	Body string
	Step string // the slug of the step it is about; "" for the task as a whole
	// PauseAsAsk also pauses the step as an ask to the members the comment
	// mentions, with the comment as the prompt.
	PauseAsAsk bool
}

// CommentView is a comment, and what posting it did.
type CommentView struct {
	ID        int64
	Step      string // the step's slug, or ""
	Author    string
	Body      string
	CreatedAt time.Time
	// Set only in the answer to AddComment:
	Mentioned []string // board members the comment mentioned, who were added to Attention
	Ignored   []string // mentioned handles that name no member of the board
	Steered   []string // members added to Attention because a human steered the task
	Asked     bool     // the step was paused as an ask to Mentioned
}

// AddComment posts a comment on a task, optionally about one of its steps.
// Members it @mentions who are on the board are added to Attention; a
// human's comment on an active task also adds the driver and the agents
// who own or work its unfinished steps (steering). Nobody is added for
// their own comment. Any member may.
func (s *Service) AddComment(ctx context.Context, actor Actor, ref TaskRef, nc NewComment) (CommentView, error) {
	var out CommentView
	_, err := s.run(ctx, actor, func(c *cmd) error {
		pc, err := c.openPlan(ref.Board, ref.Task)
		if err != nil {
			return err
		}
		if strings.TrimSpace(nc.Body) == "" {
			return Errorf(CodeInvalid, "a comment cannot be empty")
		}
		if err := checkText("comment", nc.Body, maxTextLen); err != nil {
			return err
		}
		var st store.Step
		if nc.Step != "" {
			if st, err = c.step(pc, nc.Step); err != nil {
				return err
			}
		}
		mentioned, ignored, err := c.mentioned(pc.taskCtx, nc.Body)
		if err != nil {
			return err
		}
		if nc.PauseAsAsk {
			switch {
			case st.ID == 0:
				return Errorf(CodeInvalid, "to pause a step as an ask, say which step the comment is about (--step)")
			case len(mentioned) == 0:
				return Errorf(CodeInvalid, "to pause a step as an ask, @mention whom you are asking (a member of board %s)", pc.board.Slug)
			}
		}
		id, err := c.tx.InsertComment(c.ctx, store.Comment{TaskID: pc.task.ID, StepID: st.ID, AuthorID: pc.me.ID, Body: nc.Body, CreatedAt: c.now})
		if err != nil {
			return err
		}
		out = CommentView{ID: id, Step: st.Slug, Author: pc.me.Handle, Body: nc.Body, CreatedAt: c.now,
			Mentioned: []string{}, Ignored: ignored, Steered: []string{}}
		data := map[string]any{"comment_id": id, "body": nc.Body}
		if st.ID != 0 {
			data["step"] = pc.itemPath(st.Slug)
		}
		got := map[int64]bool{pc.me.ID: true}
		for _, m := range mentioned {
			got[m.ID] = true
			out.Mentioned = append(out.Mentioned, m.Handle)
		}
		data["mentions"] = out.Mentioned
		var steered []Member
		if pc.me.Kind == KindHuman && pc.task.State == TaskActive {
			if steered, err = c.steeringTargets(pc, got); err != nil {
				return err
			}
		}
		for _, m := range steered {
			out.Steered = append(out.Steered, m.Handle)
		}
		data["steering"] = out.Steered
		c.recordTask(pc.taskCtx, st.ID, "comment.added", "", data)
		for _, m := range mentioned {
			if err := c.addAttentionOnce(pc.taskCtx, m.ID, st.ID, AttentionMention, pc.me.Handle+" mentioned you in a comment"); err != nil {
				return err
			}
		}
		for _, m := range steered {
			if err := c.addAttentionOnce(pc.taskCtx, m.ID, st.ID, AttentionSteering, pc.me.Handle+" commented on the task"); err != nil {
				return err
			}
		}
		if nc.PauseAsAsk {
			if err := c.startAsk(pc, st, out.Mentioned, nc.Body, "", map[string]any{"comment_id": id}); err != nil {
				return err
			}
			out.Asked = true
		}
		if err := c.tx.TouchTask(c.ctx, pc.task.ID, c.now); err != nil {
			return err
		}
		return c.reconcile(pc.taskCtx)
	})
	if err != nil {
		return CommentView{}, err
	}
	return out, nil
}

// mentioned resolves the @mentions of a comment by the caller: the board
// members it adds to Attention (never the author), and the handles that
// name nobody on the board, so the author can tell.
func (c *cmd) mentioned(tc *taskCtx, body string) ([]Member, []string, error) {
	var out []Member
	ignored := []string{}
	for _, h := range mentions(body) {
		m, ok, err := c.attentionTarget(tc, h)
		switch {
		case err != nil:
			return nil, nil, err
		case !ok && !reservedHandles[h]:
			ignored = append(ignored, h)
		case ok && m.ID != tc.me.ID:
			out = append(out, m)
		}
	}
	return out, ignored, nil
}

// addAttentionOnce opens an Attention item unless the member already has an
// open one for the same reason and step: a second comment mentioning them
// asks nothing new, and their queue should not list it twice.
func (c *cmd) addAttentionOnce(tc *taskCtx, memberID, stepID int64, kind, text string) error {
	items, err := c.tx.OpenAttentionOf(c.ctx, tc.task.ID, memberID)
	if err != nil {
		return err
	}
	for _, a := range items {
		if a.ReasonKind == kind && a.StepID == stepID {
			return nil
		}
	}
	return c.addAttention(tc, memberID, stepID, kind, text)
}

// attentionTarget resolves a handle to a member who can be added to a
// task's Attention: on its board and not disabled. ok is false for anyone
// else, a pool or an unknown handle included.
func (c *cmd) attentionTarget(tc *taskCtx, handle string) (Member, bool, error) {
	if reservedHandles[handle] {
		return Member{}, false, nil
	}
	m, err := c.tx.MemberByHandle(c.ctx, handle)
	if errors.Is(err, store.ErrNotFound) {
		return Member{}, false, nil
	}
	if err != nil {
		return Member{}, false, err
	}
	on, err := c.tx.IsBoardMember(c.ctx, tc.board.ID, m.ID)
	if err != nil {
		return Member{}, false, err
	}
	return m, on && m.DisabledAt == nil, nil
}

// steeringTargets are whom a human's comment steers: the task's driver, and
// the agents who own its unfinished steps, hold their claims or asked what
// its waiting steps wait on. skip holds who is already covered (the author
// and the members the comment mentions).
func (c *cmd) steeringTargets(pc *planCtx, skip map[int64]bool) ([]Member, error) {
	var out []Member
	add := func(id int64, agentsOnly bool) error {
		if id == 0 || skip[id] {
			return nil
		}
		m, err := c.tx.MemberByID(c.ctx, id)
		if err != nil {
			return err
		}
		if agentsOnly && m.Kind != KindAgent {
			return nil
		}
		m, ok, err := c.attentionTarget(pc.taskCtx, m.Handle)
		if err != nil || !ok {
			return err
		}
		skip[id] = true
		out = append(out, m)
		return nil
	}
	if err := add(pc.task.DriverID, false); err != nil {
		return nil, err
	}
	for _, st := range pc.steps {
		if st.State == StepDone || st.State == StepDropped {
			continue
		}
		if err := add(st.OwnerMemberID, true); err != nil {
			return nil, err
		}
		if err := add(st.ClaimedBy, true); err != nil {
			return nil, err
		}
		if st.State == StepWaiting {
			w, err := c.tx.CurrentWait(c.ctx, st.ID)
			if err != nil {
				return nil, err
			}
			if err := add(w.CreatedBy, true); err != nil {
				return nil, err
			}
		}
	}
	return out, nil
}

// AddAttention adds a member to a task's Attention by hand, optionally about
// one of its steps, such as pulling a partner into a step you still own. A
// member may add themselves, to keep something open for later. Any member
// may.
func (s *Service) AddAttention(ctx context.Context, actor Actor, ref TaskRef, handle, step, text string) error {
	_, err := s.run(ctx, actor, func(c *cmd) error {
		pc, err := c.openPlan(ref.Board, ref.Task)
		if err != nil {
			return err
		}
		handle = strings.TrimPrefix(strings.TrimSpace(handle), "@")
		if reservedHandles[handle] {
			return Errorf(CodeInvalid, "Attention is for one member, not the %s pool", handle)
		}
		m, err := c.boardMember(pc.taskCtx, handle, "member")
		if err != nil {
			return err
		}
		var stepID int64
		if step != "" {
			st, err := c.step(pc, step)
			if err != nil {
				return err
			}
			stepID = st.ID
		}
		text = strings.TrimSpace(text)
		if err := checkText("reason", text, maxStateReasonLen); err != nil {
			return err
		}
		if text == "" && m.ID != pc.me.ID {
			text = "added by " + pc.me.Handle
		}
		return c.addAttentionOnce(pc.taskCtx, m.ID, stepID, AttentionManual, text)
	})
	return err
}
