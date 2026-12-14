package domain

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/boivie/koll/internal/store"
)

// Param is one of a step's params: a named input, set by whoever plans the
// step and read by whoever works or watches it, such as the pull request a
// watcher follows. Koll keeps, shows and versions params but never reads
// their values: what a key means is agreed between the planner and the
// member who reads it. Fields are the other way round: a step's outputs,
// filled when it is completed.
type Param struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

// Params are a step's params, in the order they were written. In a plan
// document and in prepared rework they are a mapping (pr_url: …), so they
// read and write as a JSON object, keys in order.
type Params []Param

// Param limits: params are identifiers and settings, not prose, which goes
// in the description.
const (
	maxParams        = 20
	maxParamValueLen = 500
)

// MarshalJSON writes the params as an object, keys in order.
func (ps Params) MarshalJSON() ([]byte, error) {
	var b bytes.Buffer
	b.WriteByte('{')
	for i, p := range ps {
		if i > 0 {
			b.WriteByte(',')
		}
		k, err := json.Marshal(p.Key)
		if err != nil {
			return nil, err
		}
		v, err := json.Marshal(p.Value)
		if err != nil {
			return nil, err
		}
		b.Write(k)
		b.WriteByte(':')
		b.Write(v)
	}
	b.WriteByte('}')
	return b.Bytes(), nil
}

// UnmarshalJSON reads an object, keys in order. A number or a boolean is
// kept as its text, so pr: 147 in a plan document is the param "147".
func (ps *Params) UnmarshalJSON(raw []byte) error {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	t, err := dec.Token()
	if err != nil {
		return err
	}
	if t == nil {
		*ps = nil
		return nil
	}
	if d, ok := t.(json.Delim); !ok || d != '{' {
		return fmt.Errorf("params: want an object of key to value")
	}
	out := Params{}
	for dec.More() {
		t, err := dec.Token()
		if err != nil {
			return err
		}
		key, _ := t.(string)
		if t, err = dec.Token(); err != nil {
			return err
		}
		var value string
		switch v := t.(type) {
		case string:
			value = v
		case json.Number:
			value = v.String()
		case bool:
			value = fmt.Sprint(v)
		default:
			return fmt.Errorf("param %q: want text, a number or a boolean", key)
		}
		out = append(out, Param{Key: key, Value: value})
	}
	if _, err := dec.Token(); err != nil {
		return err
	}
	*ps = out
	return nil
}

// get answers the value of key, and whether the params have it.
func (ps Params) get(key string) (string, bool) {
	for _, p := range ps {
		if p.Key == key {
			return p.Value, true
		}
	}
	return "", false
}

// checkParams holds params to their rules and answers them as they are
// kept: keys as field keys, each once; a value one line of text, never
// empty, and one URL for a key ending in _url; at most maxParams.
func checkParams(ps Params) (Params, error) {
	if len(ps) > maxParams {
		return nil, Errorf(CodeInvalid, "a step has at most %d params, not %d: put what does not fit in the description", maxParams, len(ps))
	}
	out := make(Params, 0, len(ps))
	seen := map[string]bool{}
	for _, p := range ps {
		if err := checkKey("param", p.Key); err != nil {
			return nil, err
		}
		if seen[p.Key] {
			return nil, Errorf(CodeInvalid, "param %q is given twice", p.Key)
		}
		seen[p.Key] = true
		v, err := checkParamValue(p.Key, p.Value)
		if err != nil {
			return nil, err
		}
		out = append(out, Param{Key: p.Key, Value: v})
	}
	return out, nil
}

func checkParamValue(key, value string) (string, error) {
	v := strings.TrimSpace(value)
	if v == "" {
		return "", Errorf(CodeInvalid, "param %s has no value: give one, or leave the param out", key)
	}
	if strings.ContainsAny(v, "\r\n") {
		return "", Errorf(CodeInvalid, "param %s is one line: put longer text in the step's description", key)
	}
	if utf8.RuneCountInString(v) > maxParamValueLen {
		return "", Errorf(CodeInvalid, "param %s is longer than %d characters: put longer text in the step's description", key, maxParamValueLen)
	}
	return checkLink("param", key, v)
}

// editParams applies edits to a step's params, in order: a value sets its
// key (a new key goes last), and an empty one removes it. Keys not named
// keep their values. It answers the params after, and what changed as
// history records it: each key touched, with its value before and after
// (before left out for a new key, after for a removed one).
func editParams(current Params, edits []Param) (Params, map[string]any, error) {
	out := append(Params{}, current...)
	for _, e := range edits {
		if err := checkKey("param", e.Key); err != nil {
			return nil, nil, err
		}
		i := -1
		for j, p := range out {
			if p.Key == e.Key {
				i = j
			}
		}
		if strings.TrimSpace(e.Value) == "" {
			if i >= 0 {
				out = append(out[:i], out[i+1:]...)
			}
			continue
		}
		v, err := checkParamValue(e.Key, e.Value)
		if err != nil {
			return nil, nil, err
		}
		if i >= 0 {
			out[i].Value = v
		} else {
			out = append(out, Param{Key: e.Key, Value: v})
		}
	}
	out, err := checkParams(out)
	if err != nil {
		return nil, nil, err
	}
	changes := map[string]any{}
	for _, e := range edits {
		before, had := current.get(e.Key)
		after, has := out.get(e.Key)
		if had == has && before == after {
			continue
		}
		ch := map[string]string{}
		if had {
			ch["before"] = before
		}
		if has {
			ch["after"] = after
		}
		changes[e.Key] = ch
	}
	return out, changes, nil
}

// encodeParams is params as a step stores them: a JSON list of {key,
// value}, in order, or "" for none.
func encodeParams(ps Params) (string, error) {
	if len(ps) == 0 {
		return "", nil
	}
	b, err := json.Marshal([]Param(ps))
	if err != nil {
		return "", fmt.Errorf("encode params: %w", err)
	}
	return string(b), nil
}

// paramsOf reads a step's params; nil when it has none.
func paramsOf(st store.Step) (Params, error) {
	if st.Params == "" {
		return nil, nil
	}
	var out []Param
	if err := json.Unmarshal([]byte(st.Params), &out); err != nil {
		return nil, fmt.Errorf("step %d: read params: %w", st.ID, err)
	}
	return out, nil
}

func errParamsOnTimer() error {
	return Errorf(CodeInvalid, "a timer has no params: the clock completes it, and it has no owner to read them")
}
