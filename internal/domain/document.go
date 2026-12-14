package domain

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"unicode/utf8"

	jsonschema "github.com/santhosh-tekuri/jsonschema/v6"
	"go.yaml.in/yaml/v3"
	"golang.org/x/text/language"
	"golang.org/x/text/message"

	"github.com/boivie/koll/internal/slug"
)

//go:embed docs/plan.schema.json
var planSchema []byte

//go:embed docs/starter.md
var starterText string

// PlanSchema is the JSON Schema of the plan document.
func PlanSchema() []byte { return planSchema }

// Document is a plan document: a task with its plan, or sections and steps
// to add to a task that exists.
type Document struct {
	Board       string            `json:"board"`
	Title       string            `json:"title"`
	Sentence    string            `json:"sentence"`
	Slug        string            `json:"slug"`
	Description string            `json:"description"`
	Driver      string            `json:"driver"`
	Due         string            `json:"due"`
	OnHold      bool              `json:"on_hold"`
	Summary     string            `json:"summary"`
	Decisions   map[string]string `json:"decisions"`
	Sections    []DocSection      `json:"sections"`
	// keys are the top-level keys the document has, so plan apply can tell
	// a task-level key given as false or empty from one left out.
	keys []string
}

// DocSection is a section of a plan document.
type DocSection struct {
	Slug  string    `json:"slug"`
	Title string    `json:"title"`
	Steps []DocStep `json:"steps"`
}

// DocStep is a step of a plan document.
type DocStep struct {
	Slug        string     `json:"slug"`
	Title       string     `json:"title"`
	Description string     `json:"description"`
	Owner       string     `json:"owner"`
	After       []string   `json:"after"`
	Due         string     `json:"due"`
	Fields      []DocField `json:"fields"`
	Params      Params     `json:"params"`
	Kind        string     `json:"kind"`
	Within      string     `json:"within"`
	Every       string     `json:"every"`
	For         string     `json:"for"`
	Until       string     `json:"until"`
	// Rework is the step's prepared rework; the schema keeps after, due,
	// until and rework out of its entries.
	Rework []ReworkStep `json:"rework"`
}

// timing is the step's kind and times, as NewStep takes them.
func (st DocStep) timing() Timing {
	return Timing{Kind: st.Kind, Due: st.Due, Within: st.Within, Every: st.Every, For: st.For, Until: st.Until}
}

// DocField defines a field in a plan document.
type DocField struct {
	Key      string `json:"key"`
	Label    string `json:"label"`
	Optional bool   `json:"optional"`
}

// The step a task started from a sentence gets.
const (
	starterStepSlug  = "scope-this-task"
	starterStepTitle = "Scope this task and propose a plan"
	starterTitleLen  = 80
)

var (
	compileOnce sync.Once
	compiled    *jsonschema.Schema
	compileErr  error
)

func schema() (*jsonschema.Schema, error) {
	compileOnce.Do(func() {
		doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(planSchema))
		if err != nil {
			compileErr = fmt.Errorf("plan schema: %w", err)
			return
		}
		c := jsonschema.NewCompiler()
		if err := c.AddResource("plan.json", doc); err != nil {
			compileErr = fmt.Errorf("plan schema: %w", err)
			return
		}
		compiled, compileErr = c.Compile("plan.json")
	})
	return compiled, compileErr
}

// ParseDocument reads a plan document, YAML or JSON, and checks it against
// the schema. A document that does not match is refused with every
// mismatch; what its values mean is checked when it is applied.
func ParseDocument(raw []byte) (Document, error) {
	if len(bytes.TrimSpace(raw)) == 0 {
		return Document{}, Errorf(CodeInvalid, "the plan document is empty")
	}
	var node yaml.Node
	if err := yaml.Unmarshal(raw, &node); err != nil {
		return Document{}, Errorf(CodeInvalid, "the plan document is not valid YAML or JSON: %s", strings.TrimPrefix(err.Error(), "yaml: "))
	}
	var problems []FieldError
	v := plain(&node, "", &problems)
	if len(problems) > 0 {
		return Document{}, documentErrors("cannot read the plan document", problems)
	}
	// Through JSON, so the schema sees exactly the types a JSON document has.
	b, err := json.Marshal(v)
	if err != nil {
		return Document{}, err
	}
	inst, err := jsonschema.UnmarshalJSON(bytes.NewReader(b))
	if err != nil {
		return Document{}, err
	}
	sch, err := schema()
	if err != nil {
		return Document{}, err
	}
	if err := sch.Validate(inst); err != nil {
		var ve *jsonschema.ValidationError
		if !errors.As(err, &ve) {
			return Document{}, err
		}
		return Document{}, documentErrors("cannot read the plan document", schemaProblems(ve))
	}
	var d Document
	if err := json.Unmarshal(b, &d); err != nil {
		return Document{}, Errorf(CodeInvalid, "the plan document cannot be read: %s", err)
	}
	if m, ok := v.(mapping); ok {
		d.keys = append(d.keys, m.keys...)
		sort.Strings(d.keys)
	}
	return d, nil
}

// plain turns a YAML node into the values a JSON decoder makes. Scalars are
// read as YAML 1.2 core types except that anything not a number, a boolean
// or null stays text exactly as written: a date such as 2027-03-01 is a time
// for Koll to read in the sender's time zone, not a UTC timestamp.
func plain(n *yaml.Node, loc string, problems *[]FieldError) any {
	switch n.Kind {
	case yaml.DocumentNode:
		if len(n.Content) == 0 {
			return nil
		}
		return plain(n.Content[0], loc, problems)
	case yaml.AliasNode:
		return plain(n.Alias, loc, problems)
	case yaml.SequenceNode:
		out := make([]any, len(n.Content))
		for i, c := range n.Content {
			out[i] = plain(c, fmt.Sprintf("%s[%d]", loc, i), problems)
		}
		return out
	case yaml.MappingNode:
		out := mapping{vals: map[string]any{}}
		for i := 0; i+1 < len(n.Content); i += 2 {
			k := n.Content[i].Value
			at := k
			if loc != "" {
				at = loc + "." + k
			}
			if _, dup := out.vals[k]; dup {
				*problems = append(*problems, FieldError{Location: at, Message: fmt.Sprintf("%q is given twice", k)})
			} else {
				out.keys = append(out.keys, k)
			}
			out.vals[k] = plain(n.Content[i+1], at, problems)
		}
		return out
	}
	switch n.ShortTag() {
	case "!!null":
		return nil
	case "!!bool":
		var b bool
		if n.Decode(&b) == nil {
			return b
		}
	case "!!int", "!!float":
		var f float64
		if n.Decode(&f) == nil && !math.IsInf(f, 0) && !math.IsNaN(f) {
			return json.Number(strconv.FormatFloat(f, 'f', -1, 64))
		}
	}
	return n.Value
}

// mapping is a YAML mapping with its keys in the order written, which JSON
// keeps: a step's params are kept in the order the document gives them.
type mapping struct {
	keys []string
	vals map[string]any
}

func (m mapping) MarshalJSON() ([]byte, error) {
	var b bytes.Buffer
	b.WriteByte('{')
	for i, k := range m.keys {
		if i > 0 {
			b.WriteByte(',')
		}
		kj, err := json.Marshal(k)
		if err != nil {
			return nil, err
		}
		vj, err := json.Marshal(m.vals[k])
		if err != nil {
			return nil, err
		}
		b.Write(kj)
		b.WriteByte(':')
		b.Write(vj)
	}
	b.WriteByte('}')
	return b.Bytes(), nil
}

// schemaProblems lists every leaf of a schema mismatch with where it is.
func schemaProblems(ve *jsonschema.ValidationError) []FieldError {
	var out []FieldError
	seen := map[FieldError]bool{}
	var walk func(e *jsonschema.ValidationError)
	walk = func(e *jsonschema.ValidationError) {
		if len(e.Causes) > 0 {
			for _, c := range e.Causes {
				walk(c)
			}
			return
		}
		fe := FieldError{Location: location(e.InstanceLocation), Message: e.ErrorKind.LocalizedString(message.NewPrinter(language.English))}
		if !seen[fe] {
			seen[fe] = true
			out = append(out, fe)
		}
	}
	walk(ve)
	// The schema checks properties in no fixed order.
	sort.Slice(out, func(i, j int) bool {
		if out[i].Location != out[j].Location {
			return out[i].Location < out[j].Location
		}
		return out[i].Message < out[j].Message
	})
	return joinWants(out)
}

// joinWants makes one problem of the type mismatches anyOf reports at one
// place, one per type it takes: got array, want boolean, number or string.
func joinWants(ps []FieldError) []FieldError {
	var out []FieldError
	for i := 0; i < len(ps); {
		got, want, ok := strings.Cut(ps[i].Message, ", want ")
		j := i + 1
		wants := []string{want}
		for ok && j < len(ps) && ps[j].Location == ps[i].Location {
			g, w, ok2 := strings.Cut(ps[j].Message, ", want ")
			if !ok2 || g != got {
				break
			}
			wants = append(wants, w)
			j++
		}
		if j-i < 2 {
			out = append(out, ps[i])
			i++
			continue
		}
		last := len(wants) - 1
		out = append(out, FieldError{Location: ps[i].Location,
			Message: got + ", want " + strings.Join(wants[:last], ", ") + " or " + wants[last]})
		i = j
	}
	return out
}

// location writes a place in the document as sections[0].steps[1].after.
func location(parts []string) string {
	var b strings.Builder
	for _, p := range parts {
		if _, err := strconv.Atoi(p); err == nil {
			fmt.Fprintf(&b, "[%s]", p)
			continue
		}
		if b.Len() > 0 {
			b.WriteByte('.')
		}
		b.WriteString(p)
	}
	return b.String()
}

// documentErrors refuses a document with every problem it has, after what
// could not be done: "cannot create the task".
func documentErrors(what string, problems []FieldError) *Error {
	n := "1 error"
	if len(problems) != 1 {
		n = fmt.Sprintf("%d errors", len(problems))
	}
	e := Errorf(CodeInvalid, "%s, %s:", what, n)
	e.Details.Errors = problems
	return e
}

// docCheck collects a document's problems while it is checked.
type docCheck struct {
	problems []FieldError
}

// add notes err at loc. A refusal's message is kept; anything else is a
// fault and is answered as one.
func (dc *docCheck) add(loc string, err error) error {
	if err == nil {
		return nil
	}
	e, ok := AsError(err)
	if !ok {
		return err
	}
	dc.problems = append(dc.problems, FieldError{Location: loc, Message: e.Message})
	return nil
}

func (dc *docCheck) addf(loc, format string, args ...any) {
	dc.problems = append(dc.problems, FieldError{Location: loc, Message: fmt.Sprintf(format, args...)})
}

// docPlan is a checked document's plan, as it will be applied: every
// section and step with the slug it gets.
type docPlan struct {
	sections []docSection
	steps    []docStep // in document order
}

type docSection struct {
	slug, title string
	existing    bool // plan apply: a section the task has, appended to
}

type docStep struct {
	sec   int // index into docPlan.sections
	loc   string
	step  DocStep
	slug  string
	after []int // indexes into docPlan.steps of the document steps it comes after
}

// checkPlan checks a document's sections and steps against the plan pc
// (nil for a task about to be created) and works out every slug. It uses the
// same checks as the single commands, so a document is held to the same
// rules, but it goes on past the first problem to report them all.
func (c *cmd) checkPlan(dc *docCheck, tc *taskCtx, pc *planCtx, d Document) (docPlan, error) {
	var dp docPlan
	// kind of each name: "section" or "step", from the task and the document.
	names := map[string]string{}
	where := map[string]string{} // document location of a name the document gives
	if pc != nil {
		for _, s := range pc.sections {
			names[s.Slug] = "section"
		}
		for _, s := range pc.steps {
			names[s.Slug] = "step"
		}
	}
	claim := func(loc, sl, kind string) bool {
		if !slug.Valid(sl) {
			dc.addf(loc+".slug", "slug %q: use lowercase letters, digits and single hyphens, at most %d characters", sl, slug.MaxLen)
			return false
		}
		if w, ok := where[sl]; ok {
			dc.addf(loc+".slug", "slug %q is already used by %s", sl, w)
			return false
		}
		if k, ok := names[sl]; ok {
			dc.addf(loc+".slug", "slug %q is taken by a %s of %s", sl, k, tc.path())
			return false
		}
		names[sl], where[sl] = kind, loc
		return true
	}

	// Slugs the document gives come first, so a generated one never takes
	// a slug the document names later.
	for i, s := range d.Sections {
		loc := fmt.Sprintf("sections[%d]", i)
		ds := docSection{slug: s.Slug, title: strings.TrimSpace(s.Title)}
		if pc != nil && s.Slug != "" && names[s.Slug] == "section" {
			ds.existing = true
			sec, _ := pc.section(s.Slug)
			if ds.title != "" && ds.title != sec.Title {
				dc.addf(loc+".title", "section %s is titled %q; leave the title out to add to it, or rename it with koll section rename", tc.itemPath(s.Slug), sec.Title)
			}
		} else {
			if s.Slug != "" {
				claim(loc, s.Slug, "section")
			}
			title, err := cleanTitle("section title", s.Title)
			switch {
			case err == nil:
			case strings.TrimSpace(s.Title) == "" && s.Slug != "" && pc != nil:
				dc.addf(loc+".title", "task %s has no section %q: give it a title to add it", tc.path(), s.Slug)
			default:
				_ = dc.add(loc+".title", err)
			}
			ds.title = title
		}
		dp.sections = append(dp.sections, ds)
		for j, st := range s.Steps {
			sloc := fmt.Sprintf("%s.steps[%d]", loc, j)
			if st.Slug != "" {
				claim(sloc, st.Slug, "step")
			}
			dp.steps = append(dp.steps, docStep{sec: i, loc: sloc, step: st, slug: st.Slug})
		}
	}
	taken := func(sl string) (bool, error) { _, ok := names[sl]; return ok, nil }
	gen := func(title, fallback, kind string) (string, error) {
		sl, err := slug.Unique(slug.Make(title), fallback, taken)
		if err == nil {
			names[sl] = kind
		}
		return sl, err
	}
	for i := range dp.sections {
		ds := &dp.sections[i]
		if ds.slug == "" && ds.title != "" {
			var err error
			if ds.slug, err = gen(ds.title, "section", "section"); err != nil {
				return dp, err
			}
		}
	}
	index := map[string]int{}
	for i := range dp.steps {
		s := &dp.steps[i]
		if s.slug == "" && strings.TrimSpace(s.step.Title) != "" {
			var err error
			if s.slug, err = gen(strings.TrimSpace(s.step.Title), "step", "step"); err != nil {
				return dp, err
			}
		}
		if _, dup := index[s.slug]; s.slug != "" && !dup {
			index[s.slug] = i
		}
	}

	for i := range dp.steps {
		s := &dp.steps[i]
		st := s.step
		if _, err := cleanTitle("step title", st.Title); dc.add(s.loc+".title", err) != nil {
			return dp, err
		}
		if err := dc.add(s.loc+".description", checkText("description", st.Description, maxTextLen)); err != nil {
			return dp, err
		}
		if _, _, _, err := c.owner(tc, st.Owner); dc.add(s.loc+".owner", err) != nil {
			return dp, err
		}
		tm, err := c.newTiming(tc, st.timing())
		if dc.add(s.loc+".kind", err) != nil {
			return dp, err
		}
		if _, err := checkFields(fieldDefs(st.Fields)); dc.add(s.loc+".fields", err) != nil {
			return dp, err
		}
		if _, err := checkParams(st.Params); dc.add(s.loc+".params", err) != nil {
			return dp, err
		}
		if err == nil {
			ownerKind, _, _, _ := c.owner(tc, st.Owner)
			if ownerKind == "" && st.Owner != "" {
				ownerKind = "member" // an owner the check above refused
			}
			if err := dc.add(s.loc+".kind", checkTimerShape(tm.kind, ownerKind, len(st.Fields), len(st.Params))); err != nil {
				return dp, err
			}
			if tm.kind == StepKindTimer && len(st.Rework) > 0 {
				_ = dc.add(s.loc+".rework", errReworkOnTimer())
			}
		}
		for k, rs := range st.Rework {
			if _, err := c.checkReworkStep(tc, rs); dc.add(fmt.Sprintf("%s.rework[%d]", s.loc, k), err) != nil {
				return dp, err
			}
		}
		for k, a := range st.After {
			aloc := fmt.Sprintf("%s.after[%d]", s.loc, k)
			name := strings.TrimSpace(a)
			if p := strings.LastIndexByte(name, '/'); p >= 0 {
				name = name[p+1:]
			}
			if j, ok := index[name]; ok {
				if j == i {
					dc.addf(aloc, "a step cannot come after itself")
				} else if !slices.Contains(s.after, j) {
					s.after = append(s.after, j)
				}
				continue
			}
			switch names[name] {
			case "step":
				// A step the task has; nothing in the document can come before it.
			case "section":
				dc.addf(aloc, "%q is a section, not a step", name)
			default:
				where := "the document"
				if pc != nil {
					where += " or in task " + tc.path()
				}
				dc.addf(aloc, "no step %q in %s", name, where)
			}
		}
	}
	for _, cyc := range cycles(dp.steps) {
		names := make([]string, len(cyc))
		for k, i := range cyc {
			names[k] = dp.steps[i].slug
		}
		dc.addf(dp.steps[cyc[0]].loc+".after", "after makes a cycle: %s", strings.Join(names, " after "))
	}
	return dp, nil
}

// cycles finds the cycles among the document's steps, each once, as the
// chain of steps from one back to itself.
func cycles(steps []docStep) [][]int {
	const (
		unseen = iota
		onPath
		done
	)
	state := make([]int, len(steps))
	var out [][]int
	var path []int
	var visit func(i int)
	visit = func(i int) {
		state[i] = onPath
		path = append(path, i)
		for _, j := range steps[i].after {
			switch state[j] {
			case unseen:
				visit(j)
			case onPath:
				start := slices.Index(path, j)
				cyc := append(slices.Clone(path[start:]), j)
				out = append(out, cyc)
			}
		}
		path = path[:len(path)-1]
		state[i] = done
	}
	for i := range steps {
		if state[i] == unseen {
			visit(i)
		}
	}
	return out
}

func fieldDefs(fs []DocField) []FieldDef {
	out := make([]FieldDef, len(fs))
	for i, f := range fs {
		out[i] = FieldDef{Key: f.Key, Label: f.Label, Optional: f.Optional}
	}
	return out
}

// applyPlan adds a checked document's sections and steps through the single
// commands' own functions. Steps go in an order where every step comes after
// the document steps it names, each at the position that leaves the
// sections in document order.
func (c *cmd) applyPlan(pc *planCtx, dp docPlan, skipFirst bool, reason string) error {
	for i, ds := range dp.sections {
		if ds.existing || (skipFirst && i == 0) {
			continue
		}
		if _, err := c.addSection(pc, NewSection{Title: ds.title, Slug: ds.slug, Reason: reason}); err != nil {
			return err
		}
	}
	base := map[int]int{} // steps a section had before the document's
	for i, ds := range dp.sections {
		sec, err := pc.section(ds.slug)
		if err != nil {
			return err
		}
		base[i] = len(pc.inSection(sec.ID))
	}
	added := make([]bool, len(dp.steps))
	for range dp.steps {
		next := -1
		for i, s := range dp.steps {
			if !added[i] && !slices.ContainsFunc(s.after, func(j int) bool { return !added[j] }) {
				next = i
				break
			}
		}
		if next < 0 {
			return Errorf(CodeInvalid, "the plan document's after links make a cycle")
		}
		s := dp.steps[next]
		pos := base[s.sec] + 1
		for i := range next {
			if added[i] && dp.steps[i].sec == s.sec {
				pos++
			}
		}
		st := s.step
		ns := NewStep{
			Title: st.Title, Slug: s.slug, Section: dp.sections[s.sec].slug, Position: pos, After: st.After,
			Owner: st.Owner, Due: st.Due, Description: st.Description, Fields: fieldDefs(st.Fields), Params: st.Params,
			Kind: st.Kind, Within: st.Within, Every: st.Every, For: st.For, Until: st.Until, Rework: st.Rework, Reason: reason,
		}
		if _, err := c.addStep(pc, ns); err != nil {
			return err
		}
		added[next] = true
	}
	return nil
}

// taskKeys are the document's task-level keys, which only creating a task
// reads.
var taskKeys = []string{"board", "title", "sentence", "slug", "description", "driver", "due", "on_hold", "summary", "decisions"}

// CreateTaskFromDocument creates a task on board with everything the
// document gives it: the Brief, Decisions, and a plan of sections and steps,
// or the starter template's one step for a task started from a sentence. It
// is one command: a document with any problem changes nothing and is
// refused with every problem it has. The plan a task is created with is part
// of creating it, so it needs no reason, from agents either.
func (s *Service) CreateTaskFromDocument(ctx context.Context, actor Actor, board string, d Document) (TaskRef, error) {
	var ref TaskRef
	_, err := s.run(ctx, actor, func(c *cmd) error {
		tc, err := c.newTaskCtx(board)
		if err != nil {
			return err
		}
		dc := &docCheck{}
		nt, err := c.checkTask(dc, tc, d)
		if err != nil {
			return err
		}
		dp, err := c.checkPlan(dc, tc, nil, d)
		if err != nil {
			return err
		}
		if len(dc.problems) > 0 {
			return documentErrors("cannot create the task", dc.problems)
		}
		var first NewSection
		if len(dp.sections) > 0 {
			first = NewSection{Title: dp.sections[0].title, Slug: dp.sections[0].slug}
		}
		tc, err = c.createTask(nt, first)
		if err != nil {
			return err
		}
		pc := &planCtx{taskCtx: tc}
		if err := c.reloadPlan(pc); err != nil {
			return err
		}
		if d.Summary != "" {
			if err := c.setSummary(tc, 0, d.Summary); err != nil {
				return err
			}
		}
		keys := make([]string, 0, len(d.Decisions))
		for k := range d.Decisions {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			if err := c.setDecision(tc, k, d.Decisions[k], ""); err != nil {
				return err
			}
		}
		if err := c.applyPlan(pc, dp, true, ""); err != nil {
			return err
		}
		if d.Sentence != "" {
			ns, err := c.starterStep(pc)
			if err != nil {
				return err
			}
			if _, err := c.addStep(pc, ns); err != nil {
				return err
			}
		}
		ref = TaskRef{Board: tc.board.Slug, Task: tc.task.Slug}
		return c.reconcile(tc)
	})
	return ref, err
}

// checkTask checks a document's task-level keys and answers the task they
// describe.
func (c *cmd) checkTask(dc *docCheck, tc *taskCtx, d Document) (NewTask, error) {
	nt := NewTask{Board: tc.board.Slug, Title: d.Title, Slug: d.Slug, Description: d.Description,
		Driver: d.Driver, Due: d.Due, OnHold: d.OnHold}
	if d.Board != "" && d.Board != tc.board.Slug {
		dc.addf("board", "the document is for board %q but was sent to board %s", d.Board, tc.board.Slug)
	}
	switch {
	case d.Sentence != "":
		for _, k := range []string{"title", "description", "sections"} {
			if slices.Contains(d.keys, k) {
				dc.addf(k, "a task started from a sentence gets its title, description and plan from the starter template: leave out %s, or leave out sentence", k)
			}
		}
		if err := dc.add("sentence", checkText("sentence", d.Sentence, maxTextLen)); err != nil {
			return nt, err
		}
		nt.Title, nt.Description = starterTitle(d.Sentence), d.Sentence
		if nt.Title == "" {
			dc.addf("sentence", "the sentence is empty")
		}
	case strings.TrimSpace(d.Title) == "":
		dc.addf("title", "give the task a title, or a sentence to start it from")
	default:
		if _, err := cleanTitle("title", d.Title); dc.add("title", err) != nil {
			return nt, err
		}
	}
	if err := dc.add("description", checkText("description", d.Description, maxTextLen)); err != nil {
		return nt, err
	}
	if d.Slug != "" {
		taken := func(sl string) (bool, error) { return c.tx.TaskSlugTaken(c.ctx, tc.board.ID, sl) }
		if _, err := pickSlug(d.Slug, "", "task", "a task on board "+tc.board.Slug, taken); dc.add("slug", err) != nil {
			return nt, err
		}
	}
	if _, err := c.driverFor(tc, d.Driver); dc.add("driver", err) != nil {
		return nt, err
	}
	if _, err := c.parseDue(tc, d.Due); dc.add("due", err) != nil {
		return nt, err
	}
	if err := dc.add("summary", checkText("summary", strings.TrimSpace(d.Summary), maxSummaryLen)); err != nil {
		return nt, err
	}
	keys := make([]string, 0, len(d.Decisions))
	for k := range d.Decisions {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		_, err := checkDecision(k, d.Decisions[k])
		if err := dc.add("decisions."+k, err); err != nil {
			return nt, err
		}
	}
	return nt, nil
}

// starterTitle makes a title from the start of a sentence: its first
// sentence or line, cut at a word to a length that reads as a title.
func starterTitle(sentence string) string {
	s := strings.TrimSpace(sentence)
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = s[:i]
	}
	for _, end := range []string{". ", "? ", "! "} {
		if i := strings.Index(s, end); i >= 0 {
			s = s[:i+1]
		}
	}
	s = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(s), "."))
	if utf8.RuneCountInString(s) <= starterTitleLen {
		return s
	}
	r := []rune(s)[:starterTitleLen-1]
	cut := string(r)
	if i := strings.LastIndexByte(cut, ' '); i > 0 {
		cut = cut[:i]
	}
	return strings.TrimRight(cut, " ,;:") + "…"
}

// starterStep is the one step of a task started from a sentence: an agent
// scopes the task and proposes a plan.
func (c *cmd) starterStep(pc *planCtx) (NewStep, error) {
	human, to, err := c.scopeWith(pc.task.DriverID, pc.task.CreatedBy)
	if err != nil {
		return NewStep{}, err
	}
	desc := strings.NewReplacer(
		"{task}", pc.path(),
		"{step}", pc.itemPath(starterStepSlug),
		"{human}", human,
		"{to}", to,
	).Replace(starterText)
	return NewStep{Title: starterStepTitle, Slug: starterStepSlug, Owner: KindAgent, Description: desc}, nil
}

// scopeWith answers whom the scoping agent asks, as words and as an ask
// target: the driver when a human drives, else the human who created the
// task, else any human on the board. The scoping agent is often the driver
// itself, and asking itself would get it nowhere.
func (c *cmd) scopeWith(driverID, creatorID int64) (string, string, error) {
	for _, id := range []int64{driverID, creatorID} {
		if id == 0 {
			continue
		}
		m, err := c.tx.MemberByID(c.ctx, id)
		if err != nil {
			return "", "", err
		}
		if m.Kind == KindHuman {
			return m.Handle, m.Handle, nil
		}
	}
	return "a human on the board", KindHuman, nil
}

// ApplyPlan adds a document's sections and steps to a task's plan: a
// section the task already has is appended to, and new sections go after
// the task's. It is one command: a document with any problem changes
// nothing and is refused with every problem it has. Any member may; agents
// give a reason, as for each change on its own.
func (s *Service) ApplyPlan(ctx context.Context, actor Actor, ref TaskRef, d Document, reason string) error {
	_, err := s.run(ctx, actor, func(c *cmd) error {
		pc, err := c.openPlan(ref.Board, ref.Task)
		if err != nil {
			return err
		}
		if err := needReason(pc.taskCtx, reason, "change the plan"); err != nil {
			return err
		}
		dc := &docCheck{}
		for _, k := range d.keys {
			if slices.Contains(taskKeys, k) {
				dc.addf(k, "plan apply adds sections and steps; change the task itself with koll task edit, summary set or decision set")
			}
		}
		if len(d.Sections) == 0 {
			dc.addf("sections", "the document has no sections to add")
		}
		dp, err := c.checkPlan(dc, pc.taskCtx, pc, d)
		if err != nil {
			return err
		}
		if len(dc.problems) > 0 {
			return documentErrors("cannot apply the plan", dc.problems)
		}
		if err := c.applyPlan(pc, dp, false, reason); err != nil {
			return err
		}
		return c.reconcile(pc.taskCtx)
	})
	return err
}
