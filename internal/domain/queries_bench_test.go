package domain

import (
	"context"
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"github.com/jonboulle/clockwork"
	"go.uber.org/zap"

	"github.com/boivie/koll/internal/store"
)

// BenchmarkQueue answers `next` for an agent on a seeded instance of 20
// boards, 500 tasks and 10,000 steps in every state. The target is well
// under 20 ms on a laptop:
//
//	go test ./internal/domain -run '^$' -bench Queue -benchtime 200x
func BenchmarkQueue(b *testing.B) {
	ctx := context.Background()
	dir := b.TempDir()
	clock := clockwork.NewFakeClockAt(time.Date(2027, 3, 1, 9, 0, 0, 0, time.UTC))
	st, err := store.Open(ctx, filepath.Join(dir, "koll.db"), store.Options{BackupsDir: filepath.Join(dir, "backups"), Clock: clock})
	if err != nil {
		b.Fatal(err)
	}
	defer st.Close() //nolint:errcheck
	s := New(st, clock, zap.NewNop())
	op := OperatorActor()
	must := func(err error) {
		if err != nil {
			b.Fatal(err)
		}
	}
	actors := map[string]Actor{}
	for _, m := range []NewMember{{Handle: "victor", Kind: KindHuman}, {Handle: "pm", Kind: KindAgent}, {Handle: "dev", Kind: KindAgent}} {
		mm, err := s.CreateMember(ctx, op, m)
		must(err)
		actors[m.Handle] = MemberActor(mm.ID)
	}
	owners := []string{"pm", "dev", "agent", "human", "victor", ""}
	for bi := range 20 {
		board := fmt.Sprintf("b%d", bi)
		_, err := s.CreateBoard(ctx, op, NewBoard{Name: board})
		must(err)
		for _, h := range []string{"victor", "pm", "dev"} {
			must(s.SetBoardMember(ctx, op, board, h, true))
		}
		for ti := range 25 {
			var steps []DocStep
			for si := range 20 {
				ds := DocStep{Slug: fmt.Sprintf("s%d", si), Title: fmt.Sprintf("Step %d", si), Owner: owners[(ti+si)%len(owners)]}
				// Every other step comes after the one before it, so some are
				// not ready.
				if si%2 == 1 {
					ds.After = []string{fmt.Sprintf("s%d", si-1)}
				}
				steps = append(steps, ds)
			}
			ref, err := s.CreateTaskFromDocument(ctx, actors["victor"], board, Document{
				Title: fmt.Sprintf("Task %d", ti), Driver: "pm", Sections: []DocSection{{Slug: "steps", Title: "Steps", Steps: steps}},
			})
			must(err)
			step := func(i int) SectionRef {
				return SectionRef{Board: ref.Board, Task: ref.Task, Name: fmt.Sprintf("s%d", i)}
			}
			// Some steps done, some held, some asked about, some waiting.
			must(s.CompleteStep(ctx, actors["victor"], step(0), nil))
			must(s.ClaimStep(ctx, actors["dev"], step(2)))
			must(s.AskStep(ctx, actors["victor"], step(4), Ask{To: []string{"pm"}, Prompt: "?"}))
			must(s.AskStep(ctx, actors["pm"], step(6), Ask{To: []string{"human"}, Prompt: "?"}))
			_, err = s.WaitStep(ctx, actors["pm"], step(8), WaitSpec{On: "x", Until: "+3d"})
			must(err)
			must(s.DropStep(ctx, actors["victor"], step(10), "no"))
			if ti%5 == 0 {
				must(s.ClaimStep(ctx, actors["pm"], step(12)))
				_, err = s.AddComment(ctx, actors["victor"], ref, NewComment{Body: "@pm look"})
				must(err)
			}
		}
	}
	items, err := s.Queue(ctx, actors["pm"])
	must(err)
	b.Logf("pm's queue has %d items", len(items))
	b.ResetTimer()
	for b.Loop() {
		if _, err := s.Queue(ctx, actors["pm"]); err != nil {
			b.Fatal(err)
		}
	}
}
