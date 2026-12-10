package main

import (
	"bytes"
	"errors"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/boivie/koll/internal/cli"
	"github.com/boivie/koll/internal/guide"
)

// The guide is served from the server binary's own command tree, which is
// this one: these tests hold the guide to it.

func fullGuide(t *testing.T) string {
	t.Helper()
	g, err := guide.New(guide.Options{Root: newRootCmd(cli.DefaultEnv()), ServerVersion: "v1.2.3",
		MinClientVersion: "0.0.9", InstallLine: "install koll v1.2.3", PublicURL: "https://koll.example.com"})
	if err != nil {
		t.Fatal(err)
	}
	return g.Full()
}

func TestReferenceHasEveryCommand(t *testing.T) {
	ref := guide.Reference(newRootCmd(cli.DefaultEnv()))
	for _, c := range guide.Commands(newRootCmd(cli.DefaultEnv()))[1:] {
		line := c.CommandPath()
		if _, args, ok := strings.Cut(c.Use, " "); ok {
			line += " " + args
		}
		if !strings.Contains(ref, "\n  "+line+"\n      "+c.Short+"\n") {
			t.Errorf("the command reference lacks %s", line)
		}
	}
}

func TestSummaryHasEveryTopLevelCommand(t *testing.T) {
	root := newRootCmd(cli.DefaultEnv())
	sum := guide.Summary(root)
	for _, c := range root.Commands() {
		if c.Hidden || c.Name() == "help" || c.Name() == "completion" || c.Name() == "serve" {
			continue
		}
		label := c.Use
		if c.HasSubCommands() {
			label = c.Name()
		}
		if !strings.Contains(sum, "\n  "+label+"  ") {
			t.Errorf("the command summary lacks %q:\n%s", label, sum)
		}
	}
}

func TestSubcommandSeeAlsoTopicsExist(t *testing.T) {
	var buf bytes.Buffer
	env := cli.DefaultEnv()
	env.Stdout = &buf
	env.Stderr = &buf
	root := newRootCmd(env)
	g, err := guide.New(guide.Options{Root: root, ServerVersion: "v1.2.3", MinClientVersion: "0.0.9"})
	if err != nil {
		t.Fatal(err)
	}
	found := 0
	for _, c := range guide.Commands(root)[1:] {
		buf.Reset()
		if err := c.Help(); err != nil {
			t.Fatalf("%s --help: %v", c.CommandPath(), err)
		}
		for _, line := range strings.Split(buf.String(), "\n") {
			rest, ok := strings.CutPrefix(line, "See also: ")
			if !ok {
				continue
			}
			for _, ref := range strings.Split(rest, ", ") {
				found++
				topic, ok := strings.CutPrefix(ref, "koll help ")
				if !ok {
					t.Errorf("%s: bad See also entry %q", c.CommandPath(), ref)
					continue
				}
				if _, ok := g.Topic(topic); !ok {
					t.Errorf("%s: See also references unknown topic %q", c.CommandPath(), topic)
				}
			}
		}
	}
	if found == 0 {
		t.Error("found no See also topic hints on any subcommand")
	}
}

var (
	fenced     = regexp.MustCompile("(?s)```[a-z]*\n(.*?)```")
	inlineKoll = regexp.MustCompile("`(koll [^`]+)`")
)

// TestGuideExamplesExist runs every koll command the guide shows through
// the command tree: the command must exist and take the flags given and,
// for the commands in code blocks, which an agent may copy whole, the
// arguments and required flags too.
func TestGuideExamplesExist(t *testing.T) {
	text := fullGuide(t)
	// The reference is generated from the tree; the prose is what can drift.
	prose := text[:strings.Index(text, "\n# Commands\n")]
	n := 0
	check := func(example string, strict bool) {
		n++
		for _, p := range exampleProblems(example, strict) {
			t.Errorf("%q: %s", example, p)
		}
	}
	for _, block := range fenced.FindAllStringSubmatch(prose, -1) {
		for _, line := range strings.Split(block[1], "\n") {
			line = strings.TrimPrefix(strings.TrimSpace(line), "$ ")
			if strings.HasPrefix(line, "koll ") {
				check(line, true)
			}
		}
	}
	for _, m := range inlineKoll.FindAllStringSubmatch(fenced.ReplaceAllString(prose, ""), -1) {
		check(m[1], false)
	}
	if n < 40 {
		t.Errorf("found only %d examples; is the extraction broken?", n)
	}
}

// TestCommandExamples holds koll <command> --help to the same standard: an
// agent learns a command from its examples, so every command that takes
// arguments or flags has one, and every example is a call of that command
// that the tree accepts whole.
func TestCommandExamples(t *testing.T) {
	for _, c := range guide.Commands(newRootCmd(cli.DefaultEnv()))[1:] {
		path := c.CommandPath()
		// A group only lists its subcommands.
		if c.HasSubCommands() && len(guide.Flags(c)) == 0 {
			continue
		}
		if !c.HasExample() {
			if strings.Contains(c.Use, " ") || len(guide.Flags(c)) > 0 {
				t.Errorf("%s takes arguments or flags but has no Example", path)
			}
			continue
		}
		for _, line := range strings.Split(c.Example, "\n") {
			line = strings.TrimSpace(line)
			if line == "" || strings.HasPrefix(line, "# ") {
				continue
			}
			if !strings.HasPrefix(line, path+" ") && line != path {
				t.Errorf("%s: example %q is not a call of it", path, line)
				continue
			}
			// The shell's redirection and pipes are not koll's arguments.
			line, _, _ = strings.Cut(line, " < ")
			line, _, _ = strings.Cut(line, " | ")
			for _, p := range exampleProblems(line, true) {
				t.Errorf("%s: example %q: %s", path, line, p)
			}
		}
	}
}

func TestExampleCheckCatchesMistakes(t *testing.T) {
	for _, tc := range []struct {
		example string
		strict  bool
	}{
		{"koll claimm house/paint-the-house/call", false},
		{"koll step ad <task> <title>", false},
		{"koll task hold|pause <task>", false},
		{"koll complete <step> --fields x=y", false},
		{"koll complete house/paint-the-house/call extra --field x=y", true},
		{"koll drop house/paint-the-house/call", true},
		{"koll help nonsense", false},
		{`koll comment house/x "unclosed`, true},
	} {
		if len(exampleProblems(tc.example, tc.strict)) == 0 {
			t.Errorf("%q passed the check", tc.example)
		}
	}
	for _, ok := range []string{"koll task hold|activate <task>", "koll <command> --help", "koll show <step> --json", "koll help attention"} {
		if p := exampleProblems(ok, false); len(p) > 0 {
			t.Errorf("%q: %v", ok, p)
		}
	}
}

// exampleProblems checks one example. A loose one (inline in the prose)
// may use placeholders such as <task> and … for arguments, and spell
// several commands at once as task hold|activate.
func exampleProblems(example string, strict bool) []string {
	words, err := splitWords(example)
	if err != nil {
		return []string{err.Error()}
	}
	words = words[1:] // koll
	if len(words) > 0 && words[0] == "help" {
		if len(words) > 1 && !strings.HasPrefix(words[1], "<") &&
			words[1] != "all" && words[1] != "overview" && !slices.Contains(guide.Names(), words[1]) {
			return []string{"no guide topic " + words[1]}
		}
		return nil
	}
	var out []string
	for _, alt := range alternatives(words) {
		out = append(out, commandProblems(alt, strict)...)
	}
	return out
}

// alternatives expands a|b in the command's path into one example each.
func alternatives(words []string) [][]string {
	for i, w := range words {
		if strings.HasPrefix(w, "-") || strings.HasPrefix(w, "<") {
			break
		}
		if strings.Contains(w, "|") {
			var out [][]string
			for _, part := range strings.Split(w, "|") {
				alt := slices.Clone(words)
				alt[i] = part
				out = append(out, alternatives(alt)...)
			}
			return out
		}
	}
	return [][]string{words}
}

func commandProblems(words []string, strict bool) []string {
	root := newRootCmd(cli.DefaultEnv())
	c, rest, err := root.Find(words)
	if err != nil {
		return []string{err.Error()}
	}
	if strict {
		if err := c.ParseFlags(rest); err != nil {
			return []string{err.Error()}
		}
		var out []string
		if err := c.ValidateArgs(c.Flags().Args()); err != nil {
			out = append(out, err.Error())
		}
		if err := c.ValidateRequiredFlags(); err != nil {
			out = append(out, err.Error())
		}
		return out
	}
	var out, args []string
	for _, w := range rest {
		if !strings.HasPrefix(w, "-") || w == "-" {
			args = append(args, w)
			continue
		}
		name, _, _ := strings.Cut(strings.TrimLeft(w, "-"), "=")
		if name == "help" || name == "h" {
			continue
		}
		var found bool
		if strings.HasPrefix(w, "--") {
			found = c.Flags().Lookup(name) != nil || c.InheritedFlags().Lookup(name) != nil
		} else {
			found = c.Flags().ShorthandLookup(name) != nil || c.InheritedFlags().ShorthandLookup(name) != nil
		}
		if !found {
			out = append(out, c.CommandPath()+" has no flag "+w)
		}
	}
	// A group takes no arguments, so a word left over is a subcommand
	// that does not exist (koll <command> stands for any).
	if c.HasSubCommands() && len(args) > 0 && !(c == root && strings.HasPrefix(args[0], "<")) {
		out = append(out, c.CommandPath()+" has no subcommand "+args[0])
	}
	return out
}

// splitWords splits a command line as a POSIX shell would, for the quoting
// the guide uses: single and double quotes, and backslashes.
func splitWords(s string) ([]string, error) {
	var words []string
	var cur strings.Builder
	inWord := false
	var quote rune
	runes := []rune(s)
	for i := 0; i < len(runes); i++ {
		r := runes[i]
		switch {
		case quote != 0:
			if r == quote {
				quote = 0
			} else if r == '\\' && quote == '"' && i+1 < len(runes) {
				i++
				cur.WriteRune(runes[i])
			} else {
				cur.WriteRune(r)
			}
		case r == '\'' || r == '"':
			quote, inWord = r, true
		case r == '\\' && i+1 < len(runes):
			i++
			cur.WriteRune(runes[i])
			inWord = true
		case r == ' ' || r == '\t' || r == '\n':
			if inWord {
				words = append(words, cur.String())
				cur.Reset()
				inWord = false
			}
		default:
			cur.WriteRune(r)
			inWord = true
		}
	}
	if quote != 0 {
		return nil, errors.New("unclosed quote")
	}
	if inWord {
		words = append(words, cur.String())
	}
	return words, nil
}
