package main

import (
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"

	"github.com/boivie/koll/internal/cli"
)

// TestSkill holds the agent skill to what agents load it by, a front matter
// with a name and a description, and to this command tree: every koll
// command it names must exist and take the flags it gives.
func TestSkill(t *testing.T) {
	text := cli.Skill()
	rest, ok := strings.CutPrefix(text, "---\n")
	front, body, ok2 := strings.Cut(rest, "\n---\n")
	if !ok || !ok2 {
		t.Fatalf("the skill does not start with a --- front matter:\n%s", text)
	}
	var meta struct {
		Name        string `yaml:"name"`
		Description string `yaml:"description"`
	}
	if err := yaml.Unmarshal([]byte(front), &meta); err != nil {
		t.Fatalf("the skill's front matter does not parse: %v", err)
	}
	if meta.Name != "koll" {
		t.Errorf("the skill is named %q, want koll", meta.Name)
	}
	// Agents read descriptions to choose a skill and cap them at 1024 characters.
	if meta.Description == "" || len(meta.Description) > 1024 {
		t.Errorf("the skill's description is %d characters, want 1 to 1024", len(meta.Description))
	}
	n := 0
	for _, m := range inlineKoll.FindAllStringSubmatch(body, -1) {
		n++
		for _, p := range exampleProblems(m[1], false) {
			t.Errorf("%q: %s", m[1], p)
		}
	}
	if n < 10 {
		t.Errorf("found only %d koll commands in the skill; is the extraction broken?", n)
	}
}
