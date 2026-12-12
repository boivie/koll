package domain

import (
	"slices"
	"testing"
)

func TestLiveEntryMembers(t *testing.T) {
	for _, tc := range []struct {
		name    string
		kind    string
		data    map[string]any
		actor   string
		members []string
	}{
		{"a ready step names its owner", "step.ready",
			map[string]any{"step": "b/t/s", "owner": "pm", "actor": "victor"}, "victor", []string{"pm"}},
		{"a ready step nobody owns names nobody", "step.ready",
			map[string]any{"step": "b/t/s", "owner": ""}, "", []string{}},
		{"an ask names whom it asks, and the step's owner", "step.asked",
			map[string]any{"step": "b/t/s", "owner": "pm", "to": []any{"victor", "human"}, "actor": "pm"},
			"pm", []string{"victor", "human", "pm"}},
		{"a step dropped names its owner, though no webhook event does", "step.dropped",
			map[string]any{"step": "b/t/s", "owner": "gh-watch", "actor": "victor"}, "victor", []string{"gh-watch"}},
		{"a step given away names the owner before and after", "step.edited",
			map[string]any{"step": "b/t/s", "owner": "victor", "owner_before": "gh-watch", "actor": "victor"},
			"victor", []string{"victor", "gh-watch"}},
		{"a task's state names its driver", "task.state_changed",
			map[string]any{"driver": "pm", "from": "active", "to": "on_hold", "actor": "victor"}, "victor", []string{"pm"}},
		{"a task's entry names no step owner", "task.created",
			map[string]any{"owner": "pm"}, "", []string{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := liveEntry(1, 1, tc.kind, tc.data)
			if e.Actor != tc.actor || !slices.Equal(e.Members, tc.members) {
				t.Fatalf("actor %q members %q, want %q %q", e.Actor, e.Members, tc.actor, tc.members)
			}
		})
	}
}

func TestLiveConcerns(t *testing.T) {
	for _, tc := range []struct {
		name    string
		kind    string
		members []string
		handle  string
		mkind   string
		want    bool
	}{
		{"named by handle", "step.ready", []string{"pm"}, "pm", KindAgent, true},
		{"named by pool", "step.asked", []string{"human"}, "victor", KindHuman, true},
		{"someone else's", "step.ready", []string{"pm"}, "dev", KindAgent, false},
		{"another pool's", "step.asked", []string{"human"}, "pm", KindAgent, false},
		{"a ready step nobody owns, to an agent", "step.ready", []string{}, "pm", KindAgent, true},
		{"a ready step nobody owns, to a human", "step.ready", []string{}, "victor", KindHuman, false},
		{"another change nobody is named in", "step.completed", []string{}, "pm", KindAgent, false},
		{"a task's state, to everyone", "task.state_changed", []string{"pm"}, "gh-watch", KindAgent, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := LiveConcerns(tc.kind, tc.members, tc.handle, tc.mkind); got != tc.want {
				t.Fatalf("got %v", got)
			}
		})
	}
}
