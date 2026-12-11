package cli_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/boivie/koll/internal/api/types"
	"github.com/boivie/koll/internal/domain"
)

// queryWorld adds to the harness: anna (a human) and dev (an agent) on
// house, dev on work, and a board garden with anna and pm that victor is
// not on. It then builds tasks with steps in every state, Attention items
// and history for the queries to read.
func queryWorld(t *testing.T) *harness {
	h := newHarness(t)
	ctx := context.Background()
	op := domain.OperatorActor()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	ids := map[string]domain.Actor{}
	for _, m := range []domain.NewMember{
		{Handle: "anna", Kind: domain.KindHuman},
		{Handle: "dev", Kind: domain.KindAgent},
	} {
		_, err := h.svc.CreateMember(ctx, op, m)
		must(err)
		_, token, err := h.svc.CreateToken(ctx, op, m.Handle, "tests")
		must(err)
		h.tokens[m.Handle] = token
	}
	ms, err := h.svc.Members(ctx, op)
	must(err)
	for _, m := range ms {
		ids[m.Handle] = domain.MemberActor(m.ID)
	}
	_, err = h.svc.CreateBoard(ctx, op, domain.NewBoard{Name: "Garden"})
	must(err)
	for _, bm := range [][2]string{{"house", "anna"}, {"house", "dev"}, {"work", "dev"}, {"garden", "anna"}, {"garden", "pm"}} {
		must(h.svc.SetBoardMember(ctx, op, bm[0], bm[1], true))
	}
	victor, pm, anna, dev := ids["victor"], ids["pm"], ids["anna"], ids["dev"]

	task := func(as domain.Actor, nt domain.NewTask) domain.TaskRef {
		t.Helper()
		ref, err := h.svc.CreateTask(ctx, as, nt)
		must(err)
		return ref
	}
	step := func(ref domain.TaskRef, ns domain.NewStep) domain.SectionRef {
		t.Helper()
		ns.Reason = "planning"
		sl, err := h.svc.AddStep(ctx, victor, ref, ns)
		must(err)
		return domain.SectionRef{Board: ref.Board, Task: ref.Task, Name: sl}
	}
	tick := func() { h.clock.Advance(time.Minute) }

	paint := task(victor, domain.NewTask{Board: "house", Title: "Paint the house", Driver: "pm", Due: "2027-03-20"})
	colour := step(paint, domain.NewStep{Title: "Pick a colour", Slug: "colour", Owner: "pm"})
	step(paint, domain.NewStep{Title: "Get quotes", Slug: "quotes", Owner: "human", Due: "2027-03-05"})
	step(paint, domain.NewStep{Title: "Call the painters", Slug: "call", Owner: "victor", After: []string{"quotes"}})
	budget := step(paint, domain.NewStep{Title: "Set a budget", Slug: "budget", Owner: "pm"})
	permit := step(paint, domain.NewStep{Title: "Check the permit", Slug: "permit", Owner: "pm"})
	ladder := step(paint, domain.NewStep{Title: "Borrow a ladder", Slug: "ladder", Owner: "dev"})
	step(paint, domain.NewStep{Title: "Not before spring", Slug: "spring", Kind: domain.StepKindTimer, Until: "2027-04-01"})
	_, err = h.svc.WaitStep(ctx, victor, step(paint, domain.NewStep{Title: "Book the painters", Slug: "book", Owner: "pm"}),
		domain.WaitSpec{On: "Painters say when they can come", Owner: "pm", Until: "2027-03-12 12:00", Due: "2027-03-15", Note: "Call them Thursday."})
	must(err)
	old := step(paint, domain.NewStep{Title: "Measure the walls", Slug: "measure", Owner: "victor"})
	skip := step(paint, domain.NewStep{Title: "Pressure wash", Slug: "wash"})
	step(paint, domain.NewStep{Title: "Buy brushes", Slug: "brushes"})
	step(paint, domain.NewStep{Title: "Draft the painter email", Slug: "email", Owner: "agent"})
	devAsk := step(paint, domain.NewStep{Title: "Find a scaffold", Slug: "scaffold", Owner: "victor"})
	tick()
	must(h.svc.ClaimStep(ctx, pm, colour))
	tick()
	must(h.svc.ClaimStep(ctx, dev, ladder))
	tick()
	must(h.svc.AskStep(ctx, pm, budget, domain.Ask{To: []string{"victor"}, Prompt: "What is the budget?\nIn SEK, please."}))
	tick()
	must(h.svc.AskStep(ctx, pm, permit, domain.Ask{To: []string{"human"}, Prompt: "Does anyone know if we need a permit?"}))
	tick()
	must(h.svc.AskStep(ctx, victor, devAsk, domain.Ask{To: []string{"dev"}, Prompt: "Can you find a scaffold to rent?"}))
	tick()
	must(h.svc.CompleteStep(ctx, victor, old, nil))
	must(h.svc.DropStep(ctx, victor, skip, "The walls are clean."))
	tick()
	_, err = h.svc.AddComment(ctx, victor, paint, domain.NewComment{Body: "Let's go with red. @anna, any objections?"})
	must(err)
	tick()
	must(h.svc.AddAttention(ctx, pm, paint, "victor", "call", "the painters want a call back"))

	task(victor, domain.NewTask{Board: "house", Title: "Internet is down", Driver: "pm", OnHold: true})
	task(victor, domain.NewTask{Board: "house", Title: "Fix the roof"})
	tick()
	gutters := task(anna, domain.NewTask{Board: "house", Title: "Clean the gutters", Driver: "anna"})
	must(h.svc.SetTaskState(ctx, anna, gutters, domain.TaskDone, "", ""))

	report := task(victor, domain.NewTask{Board: "work", Title: "Quarterly report", Due: "2027-03-02"})
	step(report, domain.NewStep{Title: "Write it", Slug: "write", Owner: "victor"})
	_, err = h.svc.AddComment(ctx, victor, report, domain.NewComment{Body: "@dev please gather the numbers"})
	must(err)

	plant := task(anna, domain.NewTask{Board: "garden", Title: "Plant tomatoes", Driver: "pm"})
	sow := step2(t, h, anna, plant, domain.NewStep{Title: "Sow the seeds", Slug: "sow", Owner: "anna"})
	_ = sow

	// A day passes: the quotes step is overdue, and so is the report.
	h.clock.Advance(5 * 24 * time.Hour)
	return h
}

// step2 adds a step as someone other than victor.
func step2(t *testing.T, h *harness, as domain.Actor, ref domain.TaskRef, ns domain.NewStep) domain.SectionRef {
	t.Helper()
	sl, err := h.svc.AddStep(context.Background(), as, ref, ns)
	if err != nil {
		t.Fatal(err)
	}
	return domain.SectionRef{Board: ref.Board, Task: ref.Task, Name: sl}
}

// api sends a request straight to the API as a member and writes the
// response to the transcript, for queries the CLI has no command for.
func (h *harness) api(as, method, path string, body any) []byte {
	h.t.Helper()
	raw, status := h.send(as, method, path, body)
	var pretty bytes.Buffer
	if err := json.Indent(&pretty, bytes.TrimSpace(raw), "", "  "); err != nil {
		pretty.Write(raw)
	}
	fmt.Fprintf(&h.out, "%s> %s /api/v1%s\n%d\n%s\n\n", as, method, path, status, strings.TrimRight(pretty.String(), "\n"))
	return raw
}

// sinceLines reads "since you last looked" and writes it to the transcript
// one line per entry, which is how a long page is easiest to review.
func (h *harness) sinceLines(as, query string) types.Since {
	h.t.Helper()
	raw, status := h.send(as, "GET", "/me/since"+query, nil)
	var s types.Since
	if err := json.Unmarshal(raw, &s); err != nil {
		h.t.Fatalf("%d %s: %v", status, raw, err)
	}
	fmt.Fprintf(&h.out, "%s> GET /api/v1/me/since%s\n%d · cursor %d · last_id %d · more %v\n", as, query, status, s.Cursor, s.LastID, s.More)
	for _, t := range s.Tasks {
		fmt.Fprintf(&h.out, "%s · %s\n", t.Task, t.Title)
		for _, e := range t.Entries {
			flag := ""
			if e.HumanOwnedByAgent {
				flag = " [agent changed a human's step]"
			}
			reason := ""
			if e.Reason != "" {
				reason = " (reason: " + e.Reason + ")"
			}
			who := e.Actor
			if who == "" {
				who = "clock"
			}
			fmt.Fprintf(&h.out, "  #%d %s %s: %s%s%s\n", e.ID, e.Kind, who, e.Text, reason, flag)
		}
	}
	h.out.WriteString("\n")
	return s
}

func (h *harness) send(as, method, path string, body any) ([]byte, int) {
	h.t.Helper()
	var in io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			h.t.Fatal(err)
		}
		in = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, h.srv.URL+"/api/v1"+path, in)
	if err != nil {
		h.t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+h.tokens[as])
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := h.srv.Client().Do(req)
	if err != nil {
		h.t.Fatal(err)
	}
	defer resp.Body.Close() //nolint:errcheck
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		h.t.Fatal(err)
	}
	return raw, resp.StatusCode
}

func TestQueries(t *testing.T) {
	h := queryWorld(t)
	h.koll("pm", "next")
	h.koll("dev", "next")
	h.koll("victor", "needs")
	h.koll("anna", "next")
	h.koll("eva", "next")
	h.koll("dev", "next", "--json")

	h.koll("victor", "waiting")
	h.koll("pm", "waiting")
	h.koll("eva", "waiting")

	h.koll("victor", "board", "house")
	h.koll("victor", "board", "work")
	h.koll("pm", "board", "garden")
	h.koll("victor", "board", "garden")
	h.koll("pm", "board", "house", "--json")

	h.koll("victor", "log", "paint-the-house", "--limit", "8")
	h.koll("victor", "log", "house/paint-the-house", "--limit", "3", "--before", "20")
	h.koll("victor", "log", "house/fix-the-roof")
	h.koll("victor", "log", "garden/plant-tomatoes")
	h.golden("queries")
}

func TestSince(t *testing.T) {
	h := queryWorld(t)
	s := h.sinceLines("anna", "?limit=25")
	h.api("anna", "POST", "/me/since/seen", map[string]int64{"up_to": s.LastID})
	s = h.sinceLines("anna", "")
	h.api("anna", "POST", "/me/since/seen", map[string]int64{"up_to": s.LastID})
	h.koll("anna", "comment", "paint-the-house", "Red is fine.")
	h.koll("pm", "complete", "house/paint-the-house/colour")
	h.koll("pm", "step", "edit", "house/paint-the-house/quotes", "--title", "Get three quotes", "--reason", "victor wants three")
	h.api("anna", "GET", "/me/since", nil)
	h.api("anna", "POST", "/me/since/seen", map[string]int64{"up_to": 1})
	h.api("anna", "POST", "/me/since/seen", map[string]int64{"up_to": 100000})
	h.golden("since")
}
