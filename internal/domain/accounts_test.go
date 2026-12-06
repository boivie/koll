package domain

import (
	"context"
	"strings"
	"testing"
)

func code(err error) Code {
	if e, ok := AsError(err); ok {
		return e.Code
	}
	return ""
}

func TestBootstrap_OnlyOnAnEmptyInstance(t *testing.T) {
	s, _, _ := newTestService(t)
	ctx := context.Background()
	if _, _, err := s.Bootstrap(ctx, "admin"); code(err) != CodeInvalid {
		t.Fatalf("without a public URL: %v", err)
	}
	if err := s.RecordPublicURL(ctx, "https://koll.example.com"); err != nil {
		t.Fatal(err)
	}
	link, created, err := s.Bootstrap(ctx, "victor")
	if err != nil || !created || link.MemberHandle != "victor" || !strings.HasPrefix(link.URL, "https://koll.example.com/auth/link/") {
		t.Fatalf("got %+v, %v, %v", link, created, err)
	}
	if _, created, err := s.Bootstrap(ctx, "someone-else"); err != nil || created {
		t.Fatalf("second bootstrap: %v, %v", created, err)
	}
	ms, err := s.Members(ctx, OperatorActor())
	if err != nil || len(ms) != 1 || !ms[0].IsAdmin || ms[0].Kind != KindHuman {
		t.Fatalf("members: %+v, %v", ms, err)
	}
}

func TestAdminRules(t *testing.T) {
	s, _, _ := newTestService(t)
	ctx := context.Background()
	op := OperatorActor()
	admin, err := s.CreateMember(ctx, op, NewMember{Handle: "victor", Kind: KindHuman, IsAdmin: true})
	if err != nil {
		t.Fatal(err)
	}
	agent, _ := s.CreateMember(ctx, op, NewMember{Handle: "pm", Kind: KindAgent})
	human, _ := s.CreateMember(ctx, op, NewMember{Handle: "anna", Kind: KindHuman})

	if _, err := s.CreateBoard(ctx, MemberActor(agent.ID), NewBoard{Name: "House"}); code(err) != CodeForbiddenForAgents {
		t.Fatalf("agent: %v", err)
	}
	if _, err := s.CreateBoard(ctx, MemberActor(human.ID), NewBoard{Name: "House"}); code(err) != CodeForbidden {
		t.Fatalf("human: %v", err)
	}
	if _, err := s.CreateBoard(ctx, ClockActor(), NewBoard{Name: "House"}); code(err) != CodeForbidden {
		t.Fatalf("clock: %v", err)
	}
	b, err := s.CreateBoard(ctx, MemberActor(admin.ID), NewBoard{Name: "Måla huset"})
	if err != nil || b.Slug != "mala-huset" {
		t.Fatalf("admin: %+v, %v", b, err)
	}

	// A disabled admin is refused even with a request already authenticated.
	other, _ := s.CreateMember(ctx, op, NewMember{Handle: "eva", Kind: KindHuman, IsAdmin: true})
	yes := true
	if _, err := s.UpdateMember(ctx, MemberActor(admin.ID), "eva", MemberChange{Disabled: &yes}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateBoard(ctx, MemberActor(other.ID), NewBoard{Name: "Car"}); code(err) != CodeUnauthenticated {
		t.Fatalf("disabled admin: %v", err)
	}

	// Membership: visible only to members, not_found otherwise.
	if _, err := s.BoardFor(ctx, MemberActor(agent.ID), "mala-huset"); code(err) != CodeNotFound {
		t.Fatalf("before adding: %v", err)
	}
	if err := s.SetBoardMember(ctx, MemberActor(admin.ID), "mala-huset", "pm", true); err != nil {
		t.Fatal(err)
	}
	bm, err := s.BoardFor(ctx, MemberActor(agent.ID), "mala-huset")
	if err != nil || len(bm.Members) != 1 || bm.Members[0].Handle != "pm" {
		t.Fatalf("after adding: %+v, %v", bm, err)
	}
}
