package guide_test

import (
	"regexp"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/boivie/koll/internal/domain"
	"github.com/boivie/koll/internal/guide"
)

func render(t *testing.T, root *cobra.Command) *guide.Guide {
	t.Helper()
	g, err := guide.New(guide.Options{
		Root: root, ServerVersion: "v1.2.3", MinClientVersion: "0.0.9",
		InstallLine: "install koll v1.2.3 from https://example.com", PublicURL: "https://koll.example.com/",
	})
	if err != nil {
		t.Fatal(err)
	}
	return g
}

func TestEveryTopicRenders(t *testing.T) {
	g := render(t, nil)
	overview := g.Overview()
	full := g.Full()
	if !strings.Contains(full, strings.TrimSpace(overview)) {
		t.Error("the full guide leaves out the overview")
	}
	if strings.Contains(overview, "{{") {
		t.Errorf("overview has a placeholder left: %s", overview[strings.Index(overview, "{{"):])
	}
	if got, ok := g.Topic("overview"); !ok || got != overview {
		t.Error("topic overview did not match Overview()")
	}
	if got, ok := g.Topic("all"); !ok || got != full {
		t.Error("topic all did not match Full()")
	}
	for _, name := range guide.Names() {
		text, ok := g.Topic(name)
		if !ok || strings.TrimSpace(text) == "" {
			t.Errorf("topic %s is empty", name)
		}
		if !strings.Contains(full, strings.TrimSpace(text)) {
			t.Errorf("the full guide leaves out topic %s", name)
		}
		if strings.Contains(text, "{{") {
			t.Errorf("topic %s has a placeholder left: %s", name, text[strings.Index(text, "{{"):])
		}
	}
	for _, want := range []string{"Koll v1.2.3", "accepts: 0.0.9", "install koll v1.2.3 from https://example.com",
		"https://koll.example.com/api/v1/schema/plan.json", "export KOLL_URL=https://koll.example.com\n"} {
		if !strings.Contains(full, want) {
			t.Errorf("the guide does not say %q", want)
		}
	}
	if _, ok := g.Topic("nope"); ok {
		t.Error("an unknown topic was found")
	}
}

var yamlBlock = regexp.MustCompile("(?s)```yaml\n(.*?)```")

// TestPlanExamplesValidate holds every plan document the guide shows to the
// schema the server checks documents against.
func TestPlanExamplesValidate(t *testing.T) {
	blocks := yamlBlock.FindAllStringSubmatch(render(t, nil).Full(), -1)
	if len(blocks) < 2 {
		t.Fatalf("found %d plan examples, want the plan-document example and the approval gate", len(blocks))
	}
	for _, b := range blocks {
		if _, err := domain.ParseDocument([]byte(b[1])); err != nil {
			t.Errorf("a plan example in the guide is refused: %v\n%s", err, b[1])
		}
	}
}

func TestReferenceListsCommandsAndFlags(t *testing.T) {
	root := &cobra.Command{Use: "koll"}
	var n int
	run := &cobra.Command{Use: "run <step>", Short: "Run a step", RunE: func(*cobra.Command, []string) error { return nil }}
	run.Flags().IntVar(&n, "limit", 50, "how many")
	run.Flags().StringArrayP("field", "f", nil, "a value (repeatable)")
	group := &cobra.Command{Use: "group", Short: "A group"}
	group.AddCommand(&cobra.Command{Use: "sub", Short: "A subcommand", Run: func(*cobra.Command, []string) {}})
	root.AddCommand(run, group, &cobra.Command{Use: "secret", Hidden: true, Run: func(*cobra.Command, []string) {}})
	got := guide.Reference(root)
	for _, want := range []string{
		"  koll run <step>\n      Run a step\n      -f, --field string: a value (repeatable)\n      --limit int: how many (default 50)\n",
		"  koll group\n      A group\n",
		"  koll group sub\n      A subcommand\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("the reference lacks %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "secret") {
		t.Error("the reference lists a hidden command")
	}
}

func TestSummaryListsCommandsAndGroups(t *testing.T) {
	root := &cobra.Command{Use: "koll"}
	run := &cobra.Command{Use: "run <step>", Short: "Run a step", RunE: func(*cobra.Command, []string) error { return nil }}
	group := &cobra.Command{Use: "group", Short: "A group"}
	group.AddCommand(&cobra.Command{Use: "child", Short: "A child command", Run: func(*cobra.Command, []string) {}})
	serve := &cobra.Command{Use: "serve", Short: "Run server"}
	serve.AddCommand(&cobra.Command{Use: "backup", Short: "Backup", Run: func(*cobra.Command, []string) {}})
	root.AddCommand(run, group, serve, &cobra.Command{Use: "secret", Hidden: true, Run: func(*cobra.Command, []string) {}})
	got := guide.Summary(root)
	for _, want := range []string{
		"Commands:\n  run <step>  Run a step\n",
		"Groups:\n  group       A group\n",
		"To run a server: `koll serve --help`.",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("the summary lacks %q:\n%s", want, got)
		}
	}
	for _, unwanted := range []string{"secret", "child", "backup"} {
		if strings.Contains(got, unwanted) {
			t.Errorf("the summary should not list %q:\n%s", unwanted, got)
		}
	}
}
