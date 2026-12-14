package domain

import (
	"bytes"
	"context"
	"fmt"
	"strings"
	"time"

	"go.yaml.in/yaml/v3"
)

// ExportPlan writes a task's whole plan as a plan document, to read or to
// refactor a large plan: its brief, sections, groups and steps, with every
// key a plan document takes. Where each step stands (its state, who
// finished it, the fields it filled) is written as YAML comments, which a
// plan document leaves out, so the document is valid input to koll task
// create -f and makes the same plan, with every step open again.
//
// Links are written so they resolve the same: a step in a group by its
// short slug when it carries the group's (a step wrapped in a group after it
// was made does not, and is written in full), a link inside a group left
// out when it is the chain a group makes anyway, and every other link
// written out, by the slug the step is stored under when the document is
// read.
func (s *Service) ExportPlan(ctx context.Context, actor Actor, ref TaskRef) (string, error) {
	p, err := s.readPlan(ctx, actor, ref)
	if err != nil {
		return "", err
	}
	ds, err := s.store.Decisions(ctx, p.task.ID)
	if err != nil {
		return "", err
	}
	e := exporter{p: p, group: map[string]GroupView{}}
	for _, g := range p.groups {
		e.group[g.Group.Slug] = g
	}

	t := p.task
	done, total := 0, 0
	for _, st := range p.steps {
		total++
		if st.Step.State == StepDone {
			done++
		}
	}
	root := ymap(fmt.Sprintf("%s/%s, %s, %d of %d steps done.\nWhere each step stands is in comments; koll task create -f reads the rest,\nand makes every step open again.",
		p.board.Slug, t.Slug, strings.ReplaceAll(t.State, "_", " "), done, total))
	root.put("board", scalar(p.board.Slug))
	root.put("title", scalar(t.Title))
	root.put("slug", scalar(t.Slug))
	if t.Description != "" {
		root.put("description", text(t.Description))
	}
	if d := p.handles[t.DriverID]; d != "" {
		root.put("driver", scalar(d))
	}
	if t.Due != nil {
		root.put("due", scalar(t.Due.UTC().Format(time.RFC3339)))
	}
	if t.State == TaskOnHold {
		root.put("on_hold", &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!bool", Value: "true"})
	}
	if t.Summary != "" {
		root.put("summary", text(t.Summary))
	}
	if len(ds) > 0 {
		m := ymap("")
		for _, d := range ds {
			m.put(d.Key, text(d.Value))
		}
		root.put("decisions", m.Node)
	}
	secs := &yaml.Node{Kind: yaml.SequenceNode}
	for _, sec := range p.sections {
		sm := ymap("")
		sm.put("slug", scalar(sec.Slug))
		sm.put("title", scalar(sec.Title))
		steps := &yaml.Node{Kind: yaml.SequenceNode}
		var open *yaml.Node  // the steps of the group being written
		var cur, prev string // that group's slug, and its step before, as stored now
		for _, st := range p.steps {
			if st.Section != sec.Slug {
				continue
			}
			if st.Group == "" {
				open, cur = nil, ""
				steps.Content = append(steps.Content, e.step(st, "", "", true).Node)
				continue
			}
			g := e.group[st.Group]
			if st.Group != cur {
				cur = st.Group
				gm := ymap(e.groupComment(g))
				gm.put("slug", scalar(g.Group.Slug))
				gm.put("title", scalar(g.Group.Title))
				if g.Group.Description != "" {
					gm.put("description", text(g.Group.Description))
				}
				open = &yaml.Node{Kind: yaml.SequenceNode}
				gm.put("steps", open)
				steps.Content = append(steps.Content, gm.Node)
				prev = ""
			}
			open.Content = append(open.Content, e.step(st, g.Group.Slug, prev, prev == "").Node)
			prev = st.Step.Slug
		}
		if len(steps.Content) == 0 {
			// A section with no steps yet; the schema wants a list.
			steps.Style = yaml.FlowStyle
		}
		sm.put("steps", steps)
		secs.Content = append(secs.Content, sm.Node)
	}
	root.put("sections", secs)

	var b bytes.Buffer
	enc := yaml.NewEncoder(&b)
	enc.SetIndent(2)
	if err := enc.Encode(&yaml.Node{Kind: yaml.DocumentNode, Content: []*yaml.Node{root.Node}}); err != nil {
		return "", err
	}
	if err := enc.Close(); err != nil {
		return "", err
	}
	return b.String(), nil
}

type exporter struct {
	p     plan
	group map[string]GroupView
}

// stored is the slug a step is stored under when the document is read: a
// step in a group carries the group's slug in front, whether or not it
// does now.
func (e exporter) stored(sl string) string {
	for _, st := range e.p.steps {
		if st.Step.Slug == sl {
			return inGroup(st.Group, sl)
		}
	}
	return sl
}

// step writes a step, in group g (or none). prev is the slug of the step
// before it in its group, as stored now; first says it is the group's first.
func (e exporter) step(st StepView, g, prev string, first bool) mapNode {
	m := ymap(e.stepComment(st))
	sl := st.Step.Slug
	if g != "" {
		sl = strings.TrimPrefix(sl, g+"-")
	}
	m.put("slug", scalar(sl))
	m.put("title", scalar(st.Step.Title))
	if st.Step.Description != "" {
		m.put("description", text(st.Step.Description))
	}
	if k := kindOf(st.Step); k != StepKindWork {
		m.put("kind", scalar(k))
	}
	if st.Owner != "" {
		m.put("owner", scalar(st.Owner))
	}
	switch {
	case g == "" || first:
		// Outside a group, and for a group's first step, the links are
		// written as they are; a group's first step written with none has
		// none.
		if len(st.After) > 0 {
			m.put("after", e.after(st.After))
		}
	case len(st.After) == 1 && st.After[0] == prev:
		// The chain a group makes: left out.
	case len(st.After) == 0:
		m.put("after", &yaml.Node{Kind: yaml.SequenceNode, Style: yaml.FlowStyle})
	default:
		m.put("after", e.after(st.After))
	}
	due := func() *yaml.Node { return scalar(st.Step.Due.UTC().Format(time.RFC3339)) }
	switch kindOf(st.Step) {
	case StepKindWork:
		if st.Step.Due != nil {
			m.put("due", due())
		}
	case StepKindWait:
		if st.Step.Within != "" {
			m.put("within", scalar(st.Step.Within))
		} else if st.Step.Due != nil {
			m.put("due", due())
		}
		if st.Step.Every != "" {
			m.put("every", scalar(st.Step.Every))
		}
	case StepKindTimer:
		if st.Step.Within != "" {
			m.put("for", scalar(st.Step.Within))
		} else if st.Step.Due != nil {
			m.put("until", due())
		}
	}
	if len(st.Fields) > 0 {
		m.put("fields", fieldList(fieldDocs(st.Fields)))
	}
	if len(st.Params) > 0 {
		m.put("params", paramMap(st.Params))
	}
	if len(st.Rework) > 0 {
		rw := &yaml.Node{Kind: yaml.SequenceNode}
		for _, r := range st.Rework {
			rm := ymap("")
			if r.Slug != "" {
				rm.put("slug", scalar(r.Slug))
			}
			rm.put("title", scalar(r.Title))
			if r.Description != "" {
				rm.put("description", text(r.Description))
			}
			if r.Kind != "" && r.Kind != StepKindWork {
				rm.put("kind", scalar(r.Kind))
			}
			if r.Owner != "" {
				rm.put("owner", scalar(r.Owner))
			}
			for _, kv := range [][2]string{{"within", r.Within}, {"every", r.Every}, {"for", r.For}} {
				if kv[1] != "" {
					rm.put(kv[0], scalar(kv[1]))
				}
			}
			if len(r.Fields) > 0 {
				rm.put("fields", fieldList(r.Fields))
			}
			if len(r.Params) > 0 {
				rm.put("params", paramMap(r.Params))
			}
			rw.Content = append(rw.Content, rm.Node)
		}
		m.put("rework", rw)
	}
	return m
}

func (e exporter) after(slugs []string) *yaml.Node {
	n := &yaml.Node{Kind: yaml.SequenceNode, Style: yaml.FlowStyle}
	for _, a := range slugs {
		n.Content = append(n.Content, scalar(e.stored(a)))
	}
	return n
}

// stepComment says where a step stands: its state, who has it or finished
// it, the round it is in, and the fields it filled.
func (e exporter) stepComment(st StepView) string {
	s := st.Step
	var b strings.Builder
	switch s.State {
	case StepOpen:
		b.WriteString("open")
		if s.Ready {
			b.WriteString(", ready")
		}
		if st.Held {
			b.WriteString(", held: it came back no")
		}
	case StepRunning:
		b.WriteString("running, claimed by " + st.ClaimedBy)
	case StepWaiting:
		b.WriteString("waiting")
	case StepDone:
		b.WriteString("done")
		if st.FinishedBy != "" {
			b.WriteString(" by " + st.FinishedBy)
		}
	case StepDropped:
		b.WriteString("dropped")
		if s.DropReason != "" {
			b.WriteString(": " + commentLine(s.DropReason))
		}
	}
	if st.Round != nil {
		fmt.Fprintf(&b, "; round %d of %s", st.Round.Number, e.stored(st.Round.Gate))
	}
	if n := len(st.Pushbacks); n > 0 {
		fmt.Fprintf(&b, "; came back no %d time", n)
		if n > 1 {
			b.WriteString("s")
		}
	}
	for _, f := range st.Fields {
		if f.Value != nil {
			fmt.Fprintf(&b, "\n%s: %s", f.Key, commentLine(*f.Value))
		}
	}
	return b.String()
}

func (e exporter) groupComment(g GroupView) string {
	c := "group, " + strings.ReplaceAll(g.State, "_", " ")
	if g.State == GroupUnderWay {
		c += fmt.Sprintf(", %d of %d", g.Progress.Done, g.Progress.Total)
	}
	for _, sl := range g.Steps {
		if !strings.HasPrefix(sl, g.Group.Slug+"-") {
			c += "\nIts steps were wrapped in it and do not carry its slug; made from this\ndocument, they do, and links to them are written that way."
			break
		}
	}
	return c
}

// commentLine is a value as one comment line.
func commentLine(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > 200 {
		s = string(r[:199]) + "…"
	}
	return s
}

func fieldDocs(fs []FieldView) []DocField {
	out := make([]DocField, len(fs))
	for i, f := range fs {
		out[i] = DocField{Key: f.Key, Label: f.Label, Optional: !f.Required}
	}
	return out
}

func fieldList(fs []DocField) *yaml.Node {
	n := &yaml.Node{Kind: yaml.SequenceNode}
	for _, f := range fs {
		m := ymap("")
		m.Style = yaml.FlowStyle
		m.put("key", scalar(f.Key))
		if f.Label != "" && f.Label != f.Key {
			m.put("label", scalar(f.Label))
		}
		if f.Optional {
			m.put("optional", &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!bool", Value: "true"})
		}
		n.Content = append(n.Content, m.Node)
	}
	return n
}

func paramMap(ps Params) *yaml.Node {
	m := ymap("")
	for _, p := range ps {
		m.put(p.Key, scalar(p.Value))
	}
	return m.Node
}

type mapNode struct{ *yaml.Node }

func ymap(comment string) mapNode {
	return mapNode{&yaml.Node{Kind: yaml.MappingNode, HeadComment: comment}}
}

func (m mapNode) put(key string, v *yaml.Node) {
	m.Content = append(m.Content, scalar(key), v)
}

// scalar is a plain string, quoted where YAML would read it as another type.
func scalar(s string) *yaml.Node {
	return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: s}
}

// text is a string that may span lines, written as a block when it does.
func text(s string) *yaml.Node {
	n := scalar(s)
	if strings.Contains(s, "\n") {
		n.Style = yaml.LiteralStyle
	}
	return n
}
