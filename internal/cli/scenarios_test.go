package cli_test

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/boivie/koll/internal/domain"
)

// The scenarios walk the four use cases v1 is for, end to end through the
// CLI, with the clock moved by hand. Each transcript is a golden file that
// reads as the story, with what each command sent to webhooks and ntfy
// printed under it; the helpers also fail the test as soon as a step of the
// story goes another way than it should.

// member adds a member with a token to some boards.
func (h *harness) member(handle, kind string, boards ...string) {
	h.t.Helper()
	ctx, op := context.Background(), domain.OperatorActor()
	if _, err := h.svc.CreateMember(ctx, op, domain.NewMember{Handle: handle, Kind: kind}); err != nil {
		h.t.Fatal(err)
	}
	_, token, err := h.svc.CreateToken(ctx, op, handle, "tests")
	if err != nil {
		h.t.Fatal(err)
	}
	h.tokens[handle] = token
	for _, b := range boards {
		if err := h.svc.SetBoardMember(ctx, op, b, handle, true); err != nil {
			h.t.Fatal(err)
		}
	}
}

// listen subscribes a webhook to every event and gives victor an ntfy
// topic, so the transcript shows who each change wakes. Nothing is sent:
// no scheduler runs, and the rows are only read back.
func (h *harness) listen() {
	h.t.Helper()
	ctx, op := context.Background(), domain.OperatorActor()
	u := "http://runner.test/hooks/koll"
	if _, _, err := h.svc.CreateWebhook(ctx, op, domain.WebhookSpec{URL: &u}); err != nil {
		h.t.Fatal(err)
	}
	if _, err := h.svc.SetNtfyTarget(ctx, op, "victor", "https://ntfy.test/victor-koll", ""); err != nil {
		h.t.Fatal(err)
	}
	h.delivered = h.outboxLen()
}

func (h *harness) outboxLen() int {
	h.t.Helper()
	rows, err := h.st.OutboxRows(context.Background())
	if err != nil {
		h.t.Fatal(err)
	}
	return len(rows)
}

// deliveries writes the webhook events and pushes written since the last
// call to the transcript, and answers them one per line.
func (h *harness) deliveries() []string {
	h.t.Helper()
	rows, err := h.st.OutboxRows(context.Background())
	if err != nil {
		h.t.Fatal(err)
	}
	var lines []string
	for _, r := range rows[min(h.delivered, len(rows)):] {
		switch r.Target {
		case "webhook":
			var evs []domain.Event
			if err := json.Unmarshal(r.Payload, &evs); err != nil {
				h.t.Fatal(err)
			}
			for _, ev := range evs {
				what := ev.Task.Path
				if ev.Step != nil {
					what = ev.Step.Path
				}
				by := "the clock"
				if ev.Actor != "" {
					by = ev.Actor
				}
				line := fmt.Sprintf("webhook| %s %s for %s by %s: %s",
					ev.Type, what, strings.Join(ev.Members, ","), by, ev.Reason)
				if r, p := ev.Round, ev.PushedBack; r != nil && p != nil {
					line += fmt.Sprintf(" [round %d of %s, pushed back by %s at %s: %s]",
						r.Number, r.Gate, p.By, p.At.UTC().Format(time.RFC3339), p.Note)
				}
				if len(ev.Instead) > 0 {
					line += " [instead " + strings.Join(ev.Instead, ", ") + "]"
				}
				lines = append(lines, line)
			}
		case "ntfy":
			var evs []domain.Event
			if err := json.Unmarshal(r.Payload, &evs); err != nil {
				h.t.Fatal(err)
			}
			for _, ev := range evs {
				what := ev.Task.Path
				if ev.Step != nil {
					what = ev.Step.Path
				}
				lines = append(lines, fmt.Sprintf("ntfy| push to %s: %s %s", h.handle(r.MemberID), ev.Type, what))
			}
		}
	}
	h.delivered = len(rows)
	if len(lines) > 0 {
		h.out.WriteString(strings.Join(lines, "\n") + "\n\n")
	}
	return lines
}

func (h *harness) handle(id int64) string {
	h.t.Helper()
	ms, err := h.svc.Members(context.Background(), domain.OperatorActor())
	if err != nil {
		h.t.Fatal(err)
	}
	for _, m := range ms {
		if m.ID == id {
			return m.Handle
		}
	}
	return fmt.Sprint(id)
}

// ok runs a command that must succeed, then shows what it delivered.
func (h *harness) ok(as string, args ...string) []string {
	h.t.Helper()
	return h.okIn(as, "", args...)
}

func (h *harness) okIn(as, stdin string, args ...string) []string {
	h.t.Helper()
	if code := h.exec(run{as: as, stdin: stdin, args: args}); code != 0 {
		h.t.Fatalf("%s$ koll %s: exit %d\n%s", as, quoteArgs(args), code, h.out.String())
	}
	return h.deliveries()
}

// refused runs a command a rule must refuse (exit 3).
func (h *harness) refused(as string, args ...string) {
	h.t.Helper()
	if code := h.koll(as, args...); code != 3 {
		h.t.Fatalf("%s$ koll %s: exit %d, want 3\n%s", as, quoteArgs(args), code, h.out.String())
	}
	if lines := h.deliveries(); len(lines) > 0 {
		h.t.Fatalf("a refused command delivered %v", lines)
	}
}

// says checks that the last command's output holds every one of want.
func (h *harness) says(want ...string) {
	h.t.Helper()
	s := h.out.String()
	last := s[strings.LastIndex(strings.TrimRight(s, "\n"), "$ koll "):]
	for _, w := range want {
		if !strings.Contains(last, w) {
			h.t.Fatalf("the last command's output lacks %q:\n%s", w, last)
		}
	}
}

// note is a line of the story.
func (h *harness) note(s string) {
	fmt.Fprintf(&h.out, "# %s\n\n", s)
}

// later moves the clock on and lets the scheduler end the waits that came
// due, as it does when it wakes.
func (h *harness) later(d time.Duration, why string) []string {
	h.t.Helper()
	h.clock.Advance(d)
	n, err := h.svc.ExpireDueWaits(context.Background())
	if err != nil {
		h.t.Fatal(err)
	}
	span := strings.TrimSuffix(d.String(), "0m0s")
	if d >= 24*time.Hour {
		span = fmt.Sprintf("%d days", d/(24*time.Hour))
	}
	fmt.Fprintf(&h.out, "# %s later (%s), now %s: the scheduler ended %d wait(s)\n\n",
		span, why, h.clock.Now().UTC().Format(time.RFC3339), n)
	return h.deliveries()
}

func has(lines []string, want string) bool {
	for _, l := range lines {
		if strings.Contains(l, want) {
			return true
		}
	}
	return false
}

func (h *harness) expect(lines []string, want ...string) {
	h.t.Helper()
	for _, w := range want {
		if !has(lines, w) {
			out := h.out.String()
			h.t.Fatalf("no delivery says %q; got %v\n...%s", w, lines, out[max(0, len(out)-2000):])
		}
	}
}

// A larger software feature: a plan scoped upstream, an implementer agent
// that works it without a project manager, a human who verifies, and a
// deploy that takes longer than one check.
func TestScenario_SoftwareFeature(t *testing.T) {
	h := newHarness(t)
	h.member("implementer", domain.KindAgent, "work")
	h.listen()

	h.note("Victor scoped the feature upstream and writes the plan as one document.")
	h.okIn("victor", `board: work
title: Export reports as CSV
slug: csv-export
description: |
  Add a CSV export to the reports page. Code in github.com/acme/reports.
  The implementer may merge once victor has verified on staging.
driver: victor
summary: Planned upstream; ready for the implementer.
decisions:
  delimiter: ";"
sections:
  - slug: build
    title: Build
    steps:
      - slug: implement
        title: Implement the export
        owner: implementer
        description: |
          Add GET /reports/{id}.csv and a button on the reports page.
          Done when: the PR is open and its checks pass.
        fields:
          - { key: pr_url, label: The pull request }
      - slug: verify
        title: Verify on staging
        owner: victor
        after: [implement]
        description: |
          Download a report as CSV from staging and open it in a spreadsheet.
          Done when: it opens with the right columns.
        fields:
          - { key: verdict }
  - slug: ship
    title: Ship
    steps:
      - slug: deploy
        title: Merge and deploy to production
        owner: implementer
        after: [verify]
        description: |
          Merge the PR and wait for the production deploy.
          Done when: production serves the CSV export.
        fields:
          - { key: release, label: The release that has it }
`, "task", "create", "-f", "-")
	h.says("created work/csv-export")

	h.note("The implementer is woken (by the webhook above) and runs its loop.")
	h.ok("implementer", "next")
	h.says("work/csv-export/implement", "ready, yours")
	h.ok("implementer", "show", "work/csv-export/implement")
	h.ok("implementer", "claim", "work/csv-export/implement")
	h.refused("victor", "claim", "work/csv-export/implement")
	h.refused("implementer", "complete", "work/csv-export/implement")
	h.says("missing_fields", "pr_url")
	d := h.ok("implementer", "complete", "work/csv-export/implement", "--field", "pr_url=https://github.com/acme/reports/pull/42")
	h.expect(d, "step.ready work/csv-export/verify for victor", "ntfy| push to victor")
	h.ok("implementer", "next")
	h.says("nothing needs you now")

	h.note("Victor's phone buzzes; he verifies on staging.")
	h.ok("victor", "needs")
	h.says("work/csv-export/verify")
	h.ok("victor", "complete", "work/csv-export/verify", "--field", "verdict=Opens in Numbers and Excel; columns right.")

	h.note("The implementer merges, then puts the deploy in the plan as a wait instead of holding the step.")
	h.ok("implementer", "next")
	h.says("work/csv-export/deploy", "ready, yours")
	h.ok("implementer", "claim", "work/csv-export/deploy")
	d = h.ok("implementer", "wait", "work/csv-export/deploy", "--on", "Production serves the release", "--until", "+1h", "--due", "+1d")
	h.says("added wait step work/csv-export/production-serves-the-release before work/csv-export/deploy")
	h.expect(d, "step.waiting work/csv-export/production-serves-the-release for implementer")
	h.ok("implementer", "next")
	h.says("nothing needs you now")
	h.ok("implementer", "waiting", "--mine")
	h.says("work/csv-export/production-serves-the-release", "next look")
	h.ok("victor", "waiting")
	h.says("work/csv-export/production-serves-the-release", "owner implementer")
	h.ok("victor", "board", "work")

	d = h.later(time.Hour, "the implementer's look is due")
	h.expect(d, "step.ready work/csv-export/production-serves-the-release for implementer by the clock")
	h.ok("implementer", "next")
	h.says("work/csv-export/production-serves-the-release", "look, yours: did it happen?")
	h.note("Production still serves the old release: not yet, look again in an hour.")
	h.ok("implementer", "wait", "work/csv-export/production-serves-the-release", "--until", "+1h", "--note", "still v2.13.2")

	d = h.later(time.Hour, "the second look is due")
	h.expect(d, "step.ready work/csv-export/production-serves-the-release for implementer by the clock")
	d = h.ok("implementer", "complete", "work/csv-export/production-serves-the-release")
	h.expect(d, "step.ready work/csv-export/deploy for implementer")
	h.ok("implementer", "claim", "work/csv-export/deploy")
	d = h.ok("implementer", "complete", "work/csv-export/deploy", "--field", "release=v2.14.0")
	h.expect(d, "attention.added work/csv-export for victor")
	h.ok("implementer", "summary", "set", "work/csv-export", "Shipped in v2.14.0.")

	h.note("Every step is done, so the turn is victor's, the driver's.")
	h.ok("victor", "needs")
	h.says("work/csv-export", "unattended")
	d = h.ok("victor", "task", "done", "work/csv-export")
	h.expect(d, "task.state_changed work/csv-export")
	h.ok("victor", "show", "work/csv-export/deploy")
	h.ok("victor", "show", "work/csv-export")
	h.ok("victor", "needs")
	h.says("nothing needs you now")
	h.golden("scenario-software-feature")
}

// Renew car insurance: a sentence and the starter template, a PM agent that
// scopes it with one question, records what it learns and applies a small
// plan, and a human who answers, decides and signs.
func TestScenario_CarInsurance(t *testing.T) {
	h := newHarness(t)
	h.listen()

	h.note("Victor types one sentence; the PM drives.")
	d := h.ok("victor", "task", "create", "--board", "house", "--driver", "pm",
		"Renew the car insurance by April 1")
	h.says("house/renew-the-car-insurance-by-april-1/scope-this-task", "owner agent")
	h.expect(d, "step.ready house/renew-the-car-insurance-by-april-1/scope-this-task for agent")
	const task = "house/renew-the-car-insurance-by-april-1"
	const scope = task + "/scope-this-task"

	h.ok("pm", "next")
	h.says(scope, "ready, for any agent")
	h.ok("pm", "show", scope)
	h.says("--to victor")
	h.ok("pm", "claim", scope)
	d = h.ok("pm", "ask", scope, "--to", "victor", "--prompt",
		"Stay with Trygg or compare? What is the most you will pay a year, and do you want full cover?")
	h.expect(d, "step.asked "+scope+" for victor by pm", "ntfy| push to victor")
	h.ok("pm", "next")
	h.says("nothing needs you now")

	h.note("Victor answers from his phone.")
	h.ok("victor", "needs")
	h.says(scope, "asked by pm")
	d = h.ok("victor", "answer", scope, "Compare two insurers. At most 6000 SEK a year. Half cover is enough.")
	h.expect(d, "step.answered "+scope+" for pm by victor", "step.ready "+scope+" for agent")

	h.note("The PM turns the answer into Decisions and a small plan. Victor has said what he wants and decides in the plan's own step, so it needs no approval gate.")
	h.ok("pm", "next")
	h.says(scope, "ready, for any agent")
	h.ok("pm", "claim", scope)
	h.ok("pm", "show", scope)
	h.says("Compare two insurers")
	h.ok("pm", "decision", "set", task, "max_premium_sek", "6000", "--reason", "victor's answer")
	h.ok("pm", "decision", "set", task, "cover", "half", "--reason", "victor's answer")
	d = h.okIn("pm", `sections:
  - slug: steps
    steps:
      - slug: quotes
        title: Get two quotes
        owner: pm
        after: [scope-this-task]
        description: |
          Get renewal quotes from Trygg and one other insurer for half cover.
          Done when: both quotes are in the field below.
        fields:
          - { key: quotes }
      - slug: choose
        title: Choose the insurer
        owner: victor
        after: [quotes]
        fields:
          - { key: insurer }
      - slug: sign
        title: Sign the policy
        owner: human
        after: [choose]
`, "plan", "apply", task, "-f", "-", "--reason", "victor wants two quotes compared")
	h.expect(d, "step.human_owned_changed "+task+"/choose for victor by pm")
	h.ok("pm", "summary", "set", task, "Getting two quotes; victor picks, a human signs.")
	h.ok("pm", "complete", scope)

	h.ok("pm", "next")
	h.says(task+"/quotes", "ready, yours")
	h.ok("pm", "claim", task+"/quotes")
	d = h.ok("pm", "complete", task+"/quotes", "--field", "quotes=Trygg 5400 SEK, If 4900 SEK (half cover, same excess)")
	h.expect(d, "step.ready "+task+"/choose for victor", "ntfy| push to victor")

	h.note("Victor chooses, records it, and signs; no ceremony on the last step.")
	h.ok("victor", "needs")
	h.ok("victor", "complete", task+"/choose", "--field", "insurer=If")
	h.ok("victor", "decision", "set", task, "insurer", "If")
	d = h.ok("victor", "complete", task+"/sign")
	h.expect(d, "attention.added "+task+" for pm")

	h.note("The plan ran out, so the PM, the driver, has the turn again.")
	h.ok("pm", "next")
	h.says(task, "attention (unattended)")
	h.ok("pm", "summary", "set", task, "Renewed with If at 4900 SEK a year.")
	h.ok("pm", "task", "done", task)
	h.ok("pm", "next")
	h.says("nothing needs you now")
	h.ok("victor", "show", task)
	h.says("state done", "insurer: If", "max_premium_sek: 6000")
	h.golden("scenario-car-insurance")
}

// Paint the house next year: a plan in sections, gardened over months; a
// timer that puts the painting off until next spring; a human's steering comment that reaches
// the PM, who changes the plan, the summary and the Decisions.
func TestScenario_PaintTheHouse(t *testing.T) {
	h := newHarness(t)
	h.listen()
	const task = "house/i-want-my-house-painted-next-year"

	h.ok("victor", "task", "create", "--board", "house", "--driver", "pm", "I want my house painted next year")
	h.ok("pm", "next")
	h.ok("pm", "claim", task+"/scope-this-task")
	h.ok("pm", "ask", task+"/scope-this-task", "--to", "victor", "--prompt", "Which colour, and what is the budget?")
	h.ok("victor", "answer", task+"/scope-this-task", "Falu red. At most 45000 SEK.")
	h.ok("pm", "claim", task+"/scope-this-task")
	h.ok("pm", "decision", "set", task, "colour", "Falu red", "--reason", "victor's answer")
	h.ok("pm", "decision", "set", task, "budget_sek", "45000", "--reason", "victor's answer")

	h.note("The PM drafts a plan in sections, gated on victor's approval, with a timer putting the painting off until next spring.")
	h.okIn("pm", `sections:
  - slug: approval
    title: Approval
    steps:
      - slug: approve-plan
        title: Approve plan
        owner: victor
        description: Done when you agree with the plan, or have commented on what to change.
  - slug: quotes
    title: Get quotes
    steps:
      - slug: list-painters
        title: Find three local painters
        owner: pm
        after: [approve-plan]
        fields:
          - { key: painters }
      - slug: call-painters
        title: Phone the painters
        owner: human
        after: [list-painters]
        fields:
          - { key: call_notes }
  - slug: painting
    title: Painting
    steps:
      - slug: spring
        title: Not before spring
        kind: timer
        until: "2028-04-15"
      - slug: paint
        title: Paint the house
        owner: human
        after: [call-painters, spring]
`, "plan", "apply", task, "-f", "-", "--reason", "plan from victor's answers")
	h.ok("pm", "summary", "set", task, "Plan drafted; waiting for victor's approval.")
	h.ok("pm", "complete", task+"/scope-this-task")
	h.ok("victor", "show", task)
	h.says("approval", "painting", "Not before spring", "due 2028-04-15")
	h.ok("victor", "complete", task+"/approve-plan")

	h.ok("pm", "claim", task+"/list-painters")
	h.ok("pm", "complete", task+"/list-painters", "--field", "painters=Måleri AB 08-123; Färg & Fasad 08-456; Pensel 08-789")

	h.note("Victor steers: the north wall is out, and he wants an extra quote.")
	d := h.ok("victor", "comment", task, "Skip the north wall, we replace that siding in 2029. Also ask Måleri AB about a discount for April.")
	h.expect(d, "attention.added "+task+" for pm by victor")
	h.ok("pm", "next")
	h.says(task, "attention (steering)")
	h.ok("pm", "show", task)
	h.says("Skip the north wall")

	h.note("The PM changes a human's step, the summary and the Decisions; each change carries its reason.")
	h.refused("pm", "step", "edit", task+"/call-painters", "--description", "Ask for a quote for three walls (not the north wall), and for an April discount.")
	h.says("reason_required")
	d = h.ok("pm", "step", "edit", task+"/call-painters", "--description",
		"Ask for a quote for three walls (not the north wall), and for an April discount.\nDone when: all three have answered.",
		"--version", "1", "--reason", "victor: skip the north wall, ask about April")
	h.expect(d, "step.human_owned_changed "+task+"/call-painters for human by pm")
	h.ok("pm", "decision", "set", task, "walls", "east, south, west", "--reason", "north wall gets new siding in 2029")
	h.ok("pm", "summary", "set", task, "Painters listed; calls next. Three walls only.")
	h.ok("pm", "next")
	h.says("nothing needs you now")

	h.note("Victor's \"since you last looked\" flags the agent's change to a human's step.")
	s := h.sinceLines("victor", "")
	flagged := false
	for _, tk := range s.Tasks {
		for _, e := range tk.Entries {
			flagged = flagged || e.HumanOwnedByAgent
		}
	}
	if !flagged {
		t.Fatal("since you last looked does not flag the agent's edit to a human's step")
	}

	h.ok("victor", "complete", task+"/call-painters", "--field", "call_notes=Måleri AB 38k with April discount; others 44k and 52k.")
	h.ok("pm", "decision", "set", task, "painter", "Måleri AB", "--reason", "cheapest, and can do April")
	h.ok("pm", "board", "house")
	h.says("until 2028-04-15")

	d = h.later(412*24*time.Hour, "spring 2028")
	h.expect(d, "step.ready "+task+"/paint for human by the clock", "ntfy| push to victor")
	h.ok("victor", "needs")
	h.says(task+"/paint", "ready")
	h.ok("victor", "complete", task+"/paint")
	h.ok("pm", "next")
	h.says(task, "unattended")
	h.ok("pm", "task", "done", task)
	h.ok("victor", "log", task, "--limit", "12")
	h.golden("scenario-paint-the-house")
}

// Internet is down: a human makes a task, plans it and works it alone. No
// agent is involved and none is woken.
func TestScenario_InternetIsDown(t *testing.T) {
	h := newHarness(t)
	h.listen()
	const task = "house/internet-is-down"

	h.ok("victor", "task", "create", "--board", "house", "--title", "Internet is down")
	h.says("driver victor")
	h.ok("victor", "step", "add", task, "Restart the router", "--slug", "restart", "--owner", "victor")
	h.ok("victor", "step", "add", task, "Check the outage map", "--slug", "outage", "--owner", "victor")
	h.ok("victor", "step", "add", task, "Call the ISP", "--slug", "call", "--owner", "victor", "--after", "restart,outage",
		"--field", "ticket", "--description", "Support: 0771-123 456. Done when: they have opened a ticket.")
	h.ok("victor", "needs")
	h.says(task+"/restart", task+"/outage")
	h.ok("pm", "next")
	h.says("nothing needs you now")

	h.ok("victor", "complete", task+"/restart")
	h.ok("victor", "drop", task+"/outage", "--reason", "phone has no data either")
	h.ok("victor", "needs")
	h.says(task+"/call", "ready")
	h.refused("victor", "complete", task+"/call")
	h.ok("victor", "complete", task+"/call", "--field", "ticket=INC-88213, technician Thursday")
	h.ok("victor", "needs")
	h.says(task, "unattended")
	h.ok("victor", "task", "done", task)
	h.ok("victor", "show", task)
	h.says("state done")
	h.ok("pm", "next")
	h.says("nothing needs you now")

	// Nothing was meant for an agent: every event is for victor, and he made
	// every change himself, so no push either.
	for _, l := range strings.Split(h.out.String(), "\n") {
		if strings.HasPrefix(l, "ntfy|") || (strings.HasPrefix(l, "webhook|") && !strings.Contains(l, " for victor by victor")) {
			t.Errorf("delivered %q", l)
		}
	}
	h.golden("scenario-internet-is-down")
}
