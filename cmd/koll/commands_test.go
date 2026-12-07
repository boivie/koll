package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/boivie/koll/internal/cli"
	"github.com/boivie/koll/internal/version"
)

var update = flag.Bool("update", false, "rewrite the golden files: testdata/commands.txt and the docs' reference pages")

const snapshotPath = "testdata/commands.txt"

// commandTree lists every command with its arguments and flags, one per
// line, in a stable order.
func commandTree(root *cobra.Command) string {
	var lines []string
	var walk func(c *cobra.Command)
	walk = func(c *cobra.Command) {
		if c.Name() == "help" {
			return
		}
		line := c.CommandPath()
		if _, args, ok := strings.Cut(c.Use, " "); ok {
			line += " " + args
		}
		var flags []string
		c.LocalFlags().VisitAll(func(f *pflag.Flag) {
			if f.Name == "help" {
				return
			}
			flags = append(flags, fmt.Sprintf("--%s %s", f.Name, f.Value.Type()))
		})
		sort.Strings(flags)
		if len(flags) > 0 {
			line += " [" + strings.Join(flags, ", ") + "]"
		}
		lines = append(lines, line)
		for _, sub := range c.Commands() {
			walk(sub)
		}
	}
	walk(root)
	return strings.Join(lines, "\n") + "\n"
}

// TestCommandTree pins the command and flag tree to the minimum client
// version. The server owns the help text, so a CLI that lacks a command the
// help describes must be refused; that holds only if every change to the tree
// raises version.MinClientVersion. Changing the tree fails here until the
// snapshot is rewritten, and rewriting it is refused until the minimum has
// been raised.
func TestCommandTree(t *testing.T) {
	tree := commandTree(newRootCmd(cli.DefaultEnv()))
	got := "min_client_version " + version.MinClientVersion + "\n" + tree

	b, err := os.ReadFile(snapshotPath)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	want := string(b)
	if got == want {
		return
	}
	wantVersion, wantTree, _ := strings.Cut(want, "\n")
	wantVersion = strings.TrimPrefix(wantVersion, "min_client_version ")
	treeChanged := wantTree != tree
	if treeChanged && wantVersion == version.MinClientVersion && want != "" {
		t.Fatalf("the command tree changed but version.MinClientVersion is still %s: raise it, then run go test ./cmd/koll -update\n--- now:\n%s",
			version.MinClientVersion, tree)
	}
	if !*update {
		t.Fatalf("%s is out of date; run go test ./cmd/koll -update and read the diff", snapshotPath)
	}
	if err := os.MkdirAll(filepath.Dir(snapshotPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(snapshotPath, []byte(got), 0o644); err != nil {
		t.Fatal(err)
	}
}
