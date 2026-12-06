package cli_test

import (
	"os"
	"path/filepath"
	"testing"
)

func TestArtifacts(t *testing.T) {
	h := newHarness(t)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(os.MkdirAll(h.cfgDir, 0o700))
	file := func(name, content string) string {
		p := filepath.Join(h.cfgDir, name)
		must(os.WriteFile(p, []byte(content), 0o600))
		return p
	}
	h.koll("victor", "task", "create", "--board", "house", "--title", "Paint the house", "--driver", "pm")
	h.koll("victor", "step", "add", "paint-the-house", "Phone the painters", "--slug", "call", "--owner", "human")

	h.koll("pm", "artifact", "add-note", "paint-the-house/call", "-f", file("phone-script.md", "# Script\n\nAsk for a quote.\n"))
	h.exec(run{as: "pm", stdin: "- Anna, 070-123\n", args: []string{"artifact", "add-note", "paint-the-house", "-f", "-", "--title", "Painters"}})
	h.koll("pm", "artifact", "add-note", "paint-the-house", "-f", "-")
	h.koll("pm", "artifact", "edit-note", "1", "--version", "1", "-f", file("v2.md", "# Script\n\nAsk for a written quote.\n"))
	h.koll("victor", "artifact", "edit-note", "#1", "--version", "1", "--title", "Phone script")
	h.koll("victor", "artifact", "edit-note", "1", "--version", "2", "--title", "Phone script")
	h.koll("victor", "artifact", "edit-note", "1")
	h.koll("pm", "artifact", "get", "1")
	h.koll("pm", "artifact", "get", "1", "--version", "1")
	h.koll("pm", "artifact", "get", "1", "-o", filepath.Join(h.cfgDir, "out.md"))

	h.koll("pm", "artifact", "add-link", "paint-the-house", "https://example.com/painters", "--title", "Painters' guild", "--note", "lists local painters")
	h.koll("pm", "artifact", "add-link", "paint-the-house", "javascript:alert(1)")
	h.koll("pm", "artifact", "get", "3")

	h.koll("victor", "artifact", "upload", "paint-the-house/call", file("quote.pdf", "%PDF-1.4 a quote"))
	h.koll("victor", "artifact", "upload", "paint-the-house", file("photo", "\xff\xd8\xff\xe0 a photo"), "--title", "The wall")
	h.koll("victor", "artifact", "get", "4")
	h.koll("victor", "artifact", "get", "4", "--json")
	h.koll("victor", "artifact", "list", "paint-the-house")
	h.koll("victor", "artifact", "list", "paint-the-house/call")
	h.koll("victor", "artifact", "rm", "3", "--reason", "wrong guild")
	h.koll("victor", "artifact", "get", "3")
	h.koll("victor", "artifact", "get", "x")
	h.koll("eva", "artifact", "get", "1")
	h.koll("pm", "show", "paint-the-house")
	h.koll("pm", "show", "paint-the-house/call")
	h.koll("victor", "log", "paint-the-house")
	h.golden("artifacts")

	b, err := os.ReadFile(filepath.Join(h.cfgDir, "out.md"))
	must(err)
	if string(b) != "# Script\n\nAsk for a written quote.\n" {
		t.Fatalf("artifact get -o wrote %q", b)
	}
}
