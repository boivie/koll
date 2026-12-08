package scheduler

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/jonboulle/clockwork"
	"go.uber.org/zap"

	"github.com/boivie/koll/internal/domain"
	"github.com/boivie/koll/internal/store"
)

type fixture struct {
	t     *testing.T
	ctx   context.Context
	svc   *domain.Service
	st    *store.Store
	clock *clockwork.FakeClock
	pm    domain.Actor
	task  domain.TaskRef
}

// newFixture makes an instance with pm on board house and a task with no
// steps yet.
func newFixture(t *testing.T) *fixture {
	t.Helper()
	dir := t.TempDir()
	ctx := context.Background()
	clock := clockwork.NewFakeClockAt(time.Date(2027, 3, 1, 9, 0, 0, 0, time.UTC))
	st, err := store.Open(ctx, filepath.Join(dir, "koll.db"), store.Options{BackupsDir: filepath.Join(dir, "backups"), Clock: clock})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() }) //nolint:errcheck
	f := &fixture{t: t, ctx: ctx, svc: domain.New(st, clock, zap.NewNop()), st: st, clock: clock}
	op := domain.OperatorActor()
	m, err := f.svc.CreateMember(ctx, op, domain.NewMember{Handle: "pm", Kind: domain.KindAgent})
	f.must(err)
	f.pm = domain.MemberActor(m.ID)
	_, err = f.svc.CreateBoard(ctx, op, domain.NewBoard{Name: "House"})
	f.must(err)
	f.must(f.svc.SetBoardMember(ctx, op, "house", "pm", true))
	f.task, err = f.svc.CreateTask(ctx, f.pm, domain.NewTask{Board: "house", Title: "Deploy"})
	f.must(err)
	return f
}

func (f *fixture) must(err error) {
	f.t.Helper()
	if err != nil {
		f.t.Fatal(err)
	}
}

// waitingStep adds a step and a wait step in front of it, its look at the
// given time, and answers the wait step.
func (f *fixture) waitingStep(title, until string) domain.SectionRef {
	f.t.Helper()
	sl, err := f.svc.AddStep(f.ctx, f.pm, f.task, domain.NewStep{Title: title, Reason: "r"})
	f.must(err)
	ref := domain.SectionRef{Board: f.task.Board, Task: f.task.Task, Name: sl}
	ref.Name, err = f.svc.WaitStep(f.ctx, f.pm, ref, domain.WaitSpec{On: title + " deployed", Until: until, Due: "+30d"})
	f.must(err)
	return ref
}

func (f *fixture) state(ref domain.SectionRef) string {
	f.t.Helper()
	d, err := f.svc.StepDetail(f.ctx, f.pm, ref)
	f.must(err)
	return d.Step.Step.State
}

// expiries counts the task's step.wait_expired entries.
func (f *fixture) expiries() int {
	f.t.Helper()
	v, err := f.svc.TaskView(f.ctx, f.pm, f.task)
	f.must(err)
	rows, err := f.st.HistoryForTask(f.ctx, v.Task.ID)
	f.must(err)
	n := 0
	for _, r := range rows {
		if r.Kind == "step.wait_expired" {
			n++
		}
	}
	return n
}

// start runs a scheduler until the test ends, and answers a function that
// stops it and waits for it to return.
func (f *fixture) start() (*Scheduler, func()) {
	f.t.Helper()
	s := New(f.svc, f.clock, zap.NewNop())
	ctx, cancel := context.WithCancel(f.ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		s.Run(ctx)
	}()
	stop := func() {
		cancel()
		<-done
	}
	f.t.Cleanup(stop)
	return s, stop
}

// eventually polls cond in real time, since the scheduler works in its own
// goroutine.
func (f *fixture) eventually(what string, cond func() bool) {
	f.t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			f.t.Fatalf("timed out waiting until %s", what)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// sleeping waits until both of the scheduler's loops sleep on the clock.
func (f *fixture) sleeping() {
	f.t.Helper()
	ctx, cancel := context.WithTimeout(f.ctx, 10*time.Second)
	defer cancel()
	f.must(f.clock.BlockUntilContext(ctx, 2))
}

// TestExpiresOnTime: a wait ends exactly when its until passes, once.
func TestExpiresOnTime(t *testing.T) {
	f := newFixture(t)
	step := f.waitingStep("Check", "+1h")
	_, stop := f.start()
	f.sleeping()
	f.clock.Advance(59 * time.Minute)
	f.sleeping()
	if f.state(step) != domain.StepWaiting || f.expiries() != 0 {
		t.Fatal("expired early")
	}
	f.clock.Advance(time.Minute)
	f.eventually("the wait expires", func() bool { return f.state(step) == domain.StepOpen })
	f.sleeping()
	f.clock.Advance(3 * time.Hour)
	f.sleeping()
	stop()
	if n, err := f.svc.ExpireDueWaits(f.ctx); err != nil || n != 0 || f.expiries() != 1 {
		t.Fatalf("expired again: %d, %v; %d entries", n, err, f.expiries())
	}
}

// TestCatchesUpOnStart: waits whose time passed while no scheduler ran
// (the server was stopped) expire when it starts, once each.
func TestCatchesUpOnStart(t *testing.T) {
	f := newFixture(t)
	a := f.waitingStep("A", "+1h")
	b := f.waitingStep("B", "+2h")
	c := f.waitingStep("C", "+30h")
	f.clock.Advance(5 * time.Hour)
	_, stop := f.start()
	f.eventually("the past waits expire", func() bool {
		return f.state(a) == domain.StepOpen && f.state(b) == domain.StepOpen
	})
	f.sleeping()
	stop()
	// A restart finds nothing more to do.
	_, stop = f.start()
	f.sleeping()
	stop()
	if f.expiries() != 2 || f.state(c) != domain.StepWaiting {
		t.Fatalf("%d expiries, c %s", f.expiries(), f.state(c))
	}
}

// TestWokenByAnEarlierWait: a wait made while the scheduler sleeps towards
// a later time still expires on time.
func TestWokenByAnEarlierWait(t *testing.T) {
	f := newFixture(t)
	f.waitingStep("Late", "+50m")
	f.start()
	f.sleeping()
	early := f.waitingStep("Early", "+10m")
	// The scheduler may not have seen the new wait when the clock moves, so
	// move it a minute at a time; it must not need to reach the later wait.
	for i := 0; f.state(early) != domain.StepOpen; i++ {
		if i == 40 {
			t.Fatal("the earlier wait did not expire before the later one was due")
		}
		f.sleeping()
		f.clock.Advance(time.Minute)
		time.Sleep(2 * time.Millisecond)
	}
}

func TestPrunesExpiredSignInLinks(t *testing.T) {
	f := newFixture(t)
	op := domain.OperatorActor()
	f.must(f.svc.RecordPublicURL(f.ctx, "http://localhost:8080"))
	_, err := f.svc.CreateMember(f.ctx, op, domain.NewMember{Handle: "victor", Kind: domain.KindHuman, IsAdmin: true})
	f.must(err)
	_, err = f.svc.IssueSignInLink(f.ctx, op, "victor")
	f.must(err)
	_, stop := f.start()
	f.sleeping()
	f.clock.Advance(domain.SignInLinkTTL + time.Hour)
	f.sleeping()
	stop()
	// The scheduler pruned it: there is nothing left to prune.
	n, err := f.svc.PruneSignInLinks(f.ctx)
	if err != nil || n != 0 {
		t.Fatalf("pruned %d more, %v", n, err)
	}
}
