package cli_test

import (
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestHelpPrintsTheServersGuide(t *testing.T) {
	h := newHarness(t)
	resp, err := http.Get(h.srv.URL + "/api/v1/guide")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close() //nolint:errcheck
	served, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"--help"}, {"-h"}, {}, {"help"}} {
		h.out.Reset()
		// No token: the guide is for anyone who can reach the server.
		if code := h.exec(run{args: args}); code != 0 {
			t.Fatalf("koll %v: exit %d\n%s", args, code, h.out.String())
		}
		got := h.out.String()
		got = got[strings.Index(got, "\n")+1:] // the command line
		if want := strings.ReplaceAll(string(served), h.srv.URL, "$URL") + "\n"; got != want {
			t.Errorf("koll %v printed something other than the server's guide:\n%s", args, got)
		}
		for _, want := range []string{"## The work loop", "## Commands", "  claim <step>", "## Topics"} {
			if !strings.Contains(got, want) {
				t.Errorf("koll %v: the guide lacks %q", args, want)
			}
		}
		if strings.Contains(got, "# Plan documents") {
			t.Errorf("koll %v should print the entrypoint guide, not every topic", args)
		}
	}
}

func TestHelp(t *testing.T) {
	h := newHarness(t)
	noServer := map[string]string{"KOLL_URL": ""}
	h.exec(run{env: noServer, args: []string{"--help"}})
	h.exec(run{env: noServer, args: []string{"help", "install"}})
	h.exec(run{env: noServer, args: []string{"help", "claim"}})
	h.koll("pm", "help", "install")
	h.koll("pm", "help", "nope")
	h.koll("pm", "help", "claim")
	h.koll("pm", "help", "step", "add")
	h.koll("pm", "claim", "--help")
	h.exec(run{as: "pm", env: map[string]string{"KOLL_TOKEN": "koll_revoked"}, args: []string{"help", "install"}})
	h.exec(run{as: "pm", version: "0.0.1", args: []string{"--help"}})
	h.exec(run{env: map[string]string{"KOLL_URL": "http://127.0.0.1:1"}, args: []string{"--help"}})
	h.golden("help")
}
