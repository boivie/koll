package archtest

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
)

const modulePath = "github.com/boivie/koll"

// file is one production Go file, parsed.
type file struct {
	path string // relative to the module root, slash-separated
	pkg  string // its package directory, relative to the module root
	fset *token.FileSet
	ast  *ast.File
}

// imports lists the file's import paths with their lines.
func (f file) imports() map[string]int {
	out := map[string]int{}
	for _, imp := range f.ast.Imports {
		p, _ := strconv.Unquote(imp.Path.Value)
		out[p] = f.fset.Position(imp.Pos()).Line
	}
	return out
}

func moduleRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("go.mod not found above the working directory")
		}
		dir = parent
	}
}

// productionFiles parses every non-test .go file under cmd/ and internal/.
// Build tags are ignored on purpose: the union of every file's imports is the
// conservative graph.
func productionFiles(t *testing.T) []file {
	t.Helper()
	root := moduleRoot(t)
	fset := token.NewFileSet()
	var files []file
	for _, top := range []string{"cmd", "internal"} {
		err := filepath.WalkDir(filepath.Join(root, top), func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			name := d.Name()
			if d.IsDir() {
				if name == "testdata" || name == "node_modules" || strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_") {
					return filepath.SkipDir
				}
				return nil
			}
			if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
				return nil
			}
			parsed, err := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
			if err != nil {
				return err
			}
			rel, _ := filepath.Rel(root, path)
			rel = filepath.ToSlash(rel)
			files = append(files, file{path: rel, pkg: filepath.ToSlash(filepath.Dir(rel)), fset: fset, ast: parsed})
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	sort.Slice(files, func(i, j int) bool { return files[i].path < files[j].path })
	if len(files) == 0 {
		t.Fatal("no production files found")
	}
	return files
}

// under reports whether pkg is dir or inside it.
func under(pkg, dir string) bool { return pkg == dir || strings.HasPrefix(pkg, dir+"/") }

// matches reports whether import path p is any of the prefixes (a prefix
// matches itself and the packages beneath it).
func matches(p string, prefixes []string) bool {
	for _, pre := range prefixes {
		if p == pre || strings.HasPrefix(p, pre+"/") {
			return true
		}
	}
	return false
}

func local(dir string) string { return modulePath + "/" + dir }

// importRule says what the packages under dir may not import. allowOnly,
// when set, instead lists the only module packages they may import (their
// own subtree is always allowed); stdlibOnly forbids anything outside the
// standard library.
type importRule struct {
	dir        string
	why        string
	forbid     []string
	allowOnly  []string
	stdlibOnly bool
}

var importRules = []importRule{
	{
		dir: "internal/domain",
		why: "the domain holds the rules and knows neither HTTP nor SQL; it reaches the database only through the store's methods",
		forbid: []string{
			"net/http", "database/sql", "github.com/danielgtaylor/huma", "modernc.org/sqlite",
			local("internal/api"), local("internal/cli"),
		},
	},
	{
		dir:    "internal/api",
		why:    "handlers go through the domain, where the rules are, never straight to the database",
		forbid: []string{local("internal/store"), "database/sql", local("internal/cli")},
	},
	{
		dir:        "internal/api/types",
		why:        "the CLI imports these types, so they must not pull the server in with them",
		stdlibOnly: true,
	},
	{
		dir:        "internal/blob",
		why:        "the blob store knows nothing of the database or the domain, so another backend can stand in for it",
		stdlibOnly: true,
	},
	{
		dir:        "internal/webhook",
		why:        "webhook signing and sending knows nothing of the domain, so receivers' docs can quote it as it is",
		stdlibOnly: true,
	},
	{
		dir:        "internal/ntfy",
		why:        "publishing a push knows nothing of the domain, which alone decides what a push may say",
		stdlibOnly: true,
	},
	{
		dir:        "internal/live",
		why:        "the live broker reads membership and history through the source it is handed, so the streams cannot bypass the domain's rules",
		stdlibOnly: true,
	},
	{
		dir:    "internal/metrics",
		why:    "metrics are told what happened and read the outbox through a function they are handed, so they never reach into the domain or the database",
		forbid: []string{local("internal"), "database/sql"},
	},
	{
		dir:       "internal/cli",
		why:       "the CLI is a thin HTTP client sharing only the API's types; it never runs domain code itself",
		allowOnly: []string{local("internal/api/types"), local("internal/version")},
		forbid:    []string{"database/sql", "github.com/danielgtaylor/huma", "modernc.org/sqlite"},
	},
	{
		dir:    "internal/guide",
		why:    "the guide is text plus the command tree it is handed, so it describes the binary serving it and nothing else",
		forbid: []string{local("internal")},
	},
	{
		dir:    "internal/store",
		why:    "the store is below the domain and the API",
		forbid: []string{local("internal/domain"), local("internal/api"), local("internal/cli")},
	},
}

func isStdlib(p string) bool {
	first, _, _ := strings.Cut(p, "/")
	return !strings.Contains(first, ".")
}

func TestImportRules(t *testing.T) {
	for _, f := range productionFiles(t) {
		for p, line := range f.imports() {
			for _, r := range importRules {
				if !under(f.pkg, r.dir) {
					continue
				}
				if msg := r.check(p); msg != "" {
					t.Errorf("%s:%d imports %s: %s (%s)", f.path, line, p, msg, r.why)
				}
			}
		}
	}
}

func (r importRule) check(p string) string {
	if matches(p, r.forbid) {
		return "forbidden in " + r.dir
	}
	if r.stdlibOnly && !isStdlib(p) {
		return r.dir + " may import only the standard library"
	}
	if r.allowOnly != nil && strings.HasPrefix(p, modulePath+"/") && !matches(p, append([]string{local(r.dir)}, r.allowOnly...)) {
		return fmt.Sprintf("%s may import only %s from Koll", r.dir, strings.Join(r.allowOnly, ", "))
	}
	return ""
}

// sqlString matches a string literal holding a SQL statement, as Koll writes
// them (keywords in capitals), without matching prose such as "select a step".
var sqlString = regexp.MustCompile(`(?s)\b(SELECT\b.+\bFROM|INSERT\s+INTO|UPDATE\s+\w+\s+SET|DELETE\s+FROM|(CREATE|ALTER|DROP)\s+(TABLE|INDEX|VIEW|TRIGGER)|PRAGMA\s+\w+)\b`)

// TestDomainHasNoSQL keeps queries in the store, so the domain's rules read
// as Go and a schema change touches one package.
func TestDomainHasNoSQL(t *testing.T) {
	for _, f := range productionFiles(t) {
		if !under(f.pkg, "internal/domain") {
			continue
		}
		ast.Inspect(f.ast, func(n ast.Node) bool {
			lit, ok := n.(*ast.BasicLit)
			if !ok || lit.Kind != token.STRING {
				return true
			}
			s, err := strconv.Unquote(lit.Value)
			if err == nil && sqlString.MatchString(s) {
				t.Errorf("%s: a SQL string in the domain; move the query into internal/store", f.fset.Position(lit.Pos()))
			}
			return true
		})
	}
}

// TestNoWallClockInDomainOrStore holds the domain, the store and the time
// parser to the injected clock, so tests can move time instead of sleeping.
func TestNoWallClockInDomainOrStore(t *testing.T) {
	for _, f := range productionFiles(t) {
		if !under(f.pkg, "internal/domain") && !under(f.pkg, "internal/store") && !under(f.pkg, "internal/when") {
			continue
		}
		timeName := ""
		for _, imp := range f.ast.Imports {
			if p, _ := strconv.Unquote(imp.Path.Value); p == "time" {
				timeName = "time"
				if imp.Name != nil {
					timeName = imp.Name.Name
				}
			}
		}
		if timeName == "" {
			continue
		}
		ast.Inspect(f.ast, func(n ast.Node) bool {
			sel, ok := n.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			if id, ok := sel.X.(*ast.Ident); ok && id.Name == timeName {
				switch sel.Sel.Name {
				case "Now", "Since", "Until", "Sleep", "After", "Tick", "NewTimer", "NewTicker", "AfterFunc":
					t.Errorf("%s: time.%s; read time through the injected clockwork.Clock", f.fset.Position(sel.Pos()), sel.Sel.Name)
				}
			}
			return true
		})
	}
}

// TestRulesNameRealPackages fails when a rule's directory has no production
// package and no later package is expected there, so a rename cannot quietly
// switch a rule off.
func TestRulesNameRealPackages(t *testing.T) {
	notYet := map[string]bool{}
	have := map[string]bool{}
	for _, f := range productionFiles(t) {
		have[f.pkg] = true
	}
	for _, r := range importRules {
		if !have[r.dir] && !notYet[r.dir] {
			t.Errorf("rule for %s: no production package there", r.dir)
		}
		if have[r.dir] && notYet[r.dir] {
			t.Errorf("%s exists now: drop it from notYet", r.dir)
		}
	}
}

// TestRulesCatchViolations checks the checker on made-up imports, since a
// rule that never fires looks exactly like one that holds.
func TestRulesCatchViolations(t *testing.T) {
	rule := func(dir string) importRule {
		for _, r := range importRules {
			if r.dir == dir {
				return r
			}
		}
		t.Fatalf("no rule for %s", dir)
		return importRule{}
	}
	for _, c := range []struct {
		dir, imp string
		bad      bool
	}{
		{"internal/domain", "net/http", true},
		{"internal/domain", "net/http/httptest", true},
		{"internal/domain", "github.com/danielgtaylor/huma/v2", true},
		{"internal/domain", "database/sql", true},
		{"internal/domain", "net/url", false},
		{"internal/domain", local("internal/store"), false},
		{"internal/api", local("internal/store"), true},
		{"internal/api", local("internal/domain"), false},
		{"internal/api/types", "github.com/google/uuid", true},
		{"internal/api/types", local("internal/domain"), true},
		{"internal/api/types", "time", false},
		{"internal/cli", local("internal/domain"), true},
		{"internal/cli", local("internal/store"), true},
		{"internal/cli", local("internal/api"), true},
		{"internal/cli", local("internal/api/types"), false},
		{"internal/cli", local("internal/cli/output"), false},
		{"internal/cli", "github.com/spf13/cobra", false},
		{"internal/store", local("internal/domain"), true},
	} {
		if got := rule(c.dir).check(c.imp) != ""; got != c.bad {
			t.Errorf("%s importing %s: forbidden=%v, want %v", c.dir, c.imp, got, c.bad)
		}
	}
	for s, isSQL := range map[string]bool{
		"\n\t\tSELECT id, slug\n\t\tFROM tasks WHERE id = ?": true,
		"INSERT INTO history (kind) VALUES (?)":              true,
		"UPDATE steps SET state = 'running'":                 true,
		"PRAGMA user_version":                                true,
		"select a step to claim":                             false,
		"update koll: this server needs a newer client":      false,
		"Delete from the board?":                             false,
	} {
		if sqlString.MatchString(s) != isSQL {
			t.Errorf("sqlString on %q: want %v", s, isSQL)
		}
	}
}
