package domain

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/boivie/koll/internal/slug"
	"github.com/boivie/koll/internal/store"
)

// ReworkStep is one step of a step's prepared rework: what every pushback
// of the step adds in front of it. It is a step without after, a due or
// until: its links are made at each pushback, and a fixed time would be
// the same moment for every round.
type ReworkStep struct {
	Slug        string     `json:"slug,omitempty"`
	Title       string     `json:"title"`
	Description string     `json:"description,omitempty"`
	Owner       string     `json:"owner,omitempty"`
	Fields      []DocField `json:"fields,omitempty"`
	Params      Params     `json:"params,omitempty"`
	Kind        string     `json:"kind,omitempty"`
	Within      string     `json:"within,omitempty"`
	Every       string     `json:"every,omitempty"`
	For         string     `json:"for,omitempty"`
}

// checkReworkStep holds one rework entry to a step's rules and answers it
// as it is kept.
func (c *cmd) checkReworkStep(tc *taskCtx, rs ReworkStep) (ReworkStep, error) {
	title, err := cleanTitle("step title", rs.Title)
	if err != nil {
		return rs, err
	}
	rs.Title = title
	rs.Slug = strings.TrimSpace(rs.Slug)
	if rs.Slug != "" && !slug.Valid(rs.Slug) {
		return rs, Errorf(CodeInvalid, "slug %q: use lowercase letters, digits and single hyphens, at most %d characters", rs.Slug, slug.MaxLen)
	}
	if err := checkText("description", rs.Description, maxTextLen); err != nil {
		return rs, err
	}
	rs.Owner = strings.TrimSpace(rs.Owner)
	ownerKind, _, _, err := c.owner(tc, rs.Owner)
	if err != nil {
		return rs, err
	}
	tm, err := c.newTiming(tc, Timing{Kind: rs.Kind, Within: rs.Within, Every: rs.Every, For: rs.For})
	if err != nil {
		return rs, err
	}
	if _, err := checkFields(fieldDefs(rs.Fields)); err != nil {
		return rs, err
	}
	if rs.Params, err = checkParams(rs.Params); err != nil {
		return rs, err
	}
	if len(rs.Params) == 0 {
		rs.Params = nil
	}
	if err := checkTimerShape(tm.kind, ownerKind, len(rs.Fields), len(rs.Params)); err != nil {
		return rs, err
	}
	if rs.Kind == StepKindWork {
		rs.Kind = ""
	}
	return rs, nil
}

// checkRework holds a step's prepared rework to a step's rules, each entry
// on its own, and answers it as it is stored: JSON, or "" for none. kind is
// the step's: a timer is completed by the clock, so nothing pushes it back.
func (c *cmd) checkRework(tc *taskCtx, kind string, list []ReworkStep) (string, error) {
	if len(list) == 0 {
		return "", nil
	}
	if kind == StepKindTimer {
		return "", errReworkOnTimer()
	}
	out := make([]ReworkStep, len(list))
	for i, rs := range list {
		var err error
		if out[i], err = c.checkReworkStep(tc, rs); err != nil {
			if e, ok := AsError(err); ok {
				return "", Errorf(e.Code, "rework[%d]: %s", i, e.Message)
			}
			return "", err
		}
	}
	return encodeRework(out)
}

func errReworkOnTimer() error {
	return Errorf(CodeInvalid, "a timer cannot carry rework: the clock completes it, so it is never pushed back; leave the rework out")
}

// errReworkInRound refuses rework on a step in a round: rounds do not nest.
func errReworkInRound(path string) error {
	return Errorf(CodeInvalid, "step %s is in a round, and rounds do not nest: put the rework on the gate the round is in front of", path)
}

func encodeRework(list []ReworkStep) (string, error) {
	if len(list) == 0 {
		return "", nil
	}
	b, err := json.Marshal(list)
	if err != nil {
		return "", fmt.Errorf("encode rework: %w", err)
	}
	return string(b), nil
}

// reworkOf reads a step's prepared rework; nil when it has none.
func reworkOf(st store.Step) ([]ReworkStep, error) {
	if st.Rework == "" {
		return nil, nil
	}
	var out []ReworkStep
	if err := json.Unmarshal([]byte(st.Rework), &out); err != nil {
		return nil, fmt.Errorf("step %d: read rework: %w", st.ID, err)
	}
	return out, nil
}

// reworkData is a step's prepared rework as history records it: a list,
// empty when it has none.
func reworkData(raw string) (any, error) {
	if raw == "" {
		return []any{}, nil
	}
	var v any
	if err := json.Unmarshal([]byte(raw), &v); err != nil {
		return nil, fmt.Errorf("read rework: %w", err)
	}
	return v, nil
}
