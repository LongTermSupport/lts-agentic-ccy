## 03:52 · action · — — the rewrite program and its refusals

The `t.Parallel` lines were added by a program, under the team's bulk-edit conditions: proved on
a fixture and on a copy of the package, run once, the whole diff read, the changed files probed
with the hooks daemon (one Edit-shaped payload per file) before the real run.

Probe result: 156 files, 153 allowed, 3 refused by R-COMMENT-SIZE. The three
(`networkdisconnect_test.go`, `quicksummaryfold_test.go`, `teamssummary_test.go`) were not
changed by any route; their 18 tests are named in `qa/rules/serialtest.go` with that reason. The
comment the guard counted appears to start at a comment opener inside a shell string (read, not
proved); reported to the daemon's owner.

Result: 857 tests gained the call. The diff holds only those lines, their blank lines and one
comment on the test that changes directory.

The program, not committed as a tool:

```go
// Command parallelise adds t.Parallel() to every top-level test of one package directory that
// reaches no process-wide state, directly or through the package's own functions. It reports the
// tests it leaves serial and every write to a package variable. With -write it changes the files.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// payloads, when set, receives the Edit payload of each file in place of the change.
var payloads = flag.String("payloads", "", "write each file's Edit payload here instead of the file")

// payload writes the Edit that would turn file into changed, for the hooks daemon's probe.
func payload(file string, changed []byte) error {
	before, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	absolute, err := filepath.Abs(file)
	if err != nil {
		return err
	}
	body, err := json.Marshal(map[string]any{"tool_name": "Edit", "tool_input": map[string]string{
		"file_path": absolute, "old_string": string(before), "new_string": string(changed),
	}})
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(*payloads, filepath.Base(file)+".json"), body, 0o600)
}

// processWide are the calls that change state every test in the process shares.
var processWide = map[string]bool{
	"Setenv": true, "Unsetenv": true, "Clearenv": true, "Chdir": true, "Umask": true, "Notify": true,
}

type function struct {
	calls  []string
	reason string
}

type test struct {
	file, name, param string
	offset            int
}

func main() {
	write := flag.Bool("write", false, "change the files")
	flag.Parse()
	if flag.NArg() != 1 {
		fail(fmt.Errorf("want one package directory"))
	}
	if err := run(flag.Arg(0), *write); err != nil {
		fail(err)
	}
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "parallelise:", err)
	os.Exit(1)
}

func run(dir string, write bool) error {
	names, err := filepath.Glob(filepath.Join(dir, "*.go"))
	if err != nil {
		return err
	}
	set := token.NewFileSet()
	files := map[string]*ast.File{}
	variables := map[string]bool{}
	for _, name := range names {
		file, parseErr := parser.ParseFile(set, name, nil, parser.ParseComments)
		if parseErr != nil {
			return parseErr
		}
		files[name] = file
		for _, decl := range file.Decls {
			gen, ok := decl.(*ast.GenDecl)
			if !ok || gen.Tok != token.VAR {
				continue
			}
			for _, spec := range gen.Specs {
				if value, isValue := spec.(*ast.ValueSpec); isValue {
					for _, ident := range value.Names {
						variables[ident.Name] = true
					}
				}
			}
		}
	}

	functions := map[string]*function{}
	var tests []test
	for _, name := range names {
		for _, decl := range files[name].Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}
			key := fn.Name.Name
			if functions[key] == nil {
				functions[key] = &function{}
			}
			inspect(set, fn, variables, functions[key])
			if param, isTest := testParam(fn); isTest && strings.HasSuffix(name, "_test.go") {
				tests = append(tests, test{name, key, param, set.Position(fn.Body.Lbrace).Offset})
			}
		}
	}

	insert := map[string][]test{}
	added := 0
	for _, t := range tests {
		switch why := reaches(functions, t.name, map[string]bool{}); {
		case why != "":
			fmt.Printf("SERIAL %s %s: %s\n", filepath.Base(t.file), t.name, why)
		case slices.Contains(functions[t.name].calls, "Parallel"):
			fmt.Printf("ALREADY %s %s\n", filepath.Base(t.file), t.name)
		case t.param == "_" || t.param == "":
			fmt.Printf("UNNAMED %s %s\n", filepath.Base(t.file), t.name)
		default:
			insert[t.file] = append(insert[t.file], t)
			added++
		}
	}
	fmt.Printf("tests %d, to add %d, files %d\n", len(tests), added, len(insert))
	if !write {
		return nil
	}
	refused := map[string]bool{
		"networkdisconnect_test.go": true, "quicksummaryfold_test.go": true, "teamssummary_test.go": true,
	}
	for file, found := range insert {
		if refused[filepath.Base(file)] {
			fmt.Printf("REFUSED-LEFT %s %d\n", filepath.Base(file), len(found))
			continue
		}
		if err := rewrite(file, found); err != nil {
			return fmt.Errorf("%s: %w", file, err)
		}
		fmt.Printf("WROTE %s %d\n", filepath.Base(file), len(found))
	}
	return nil
}

// rewrite inserts the call after each test's opening brace, last offset first so the others hold.
func rewrite(file string, found []test) error {
	source, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	slices.SortFunc(found, func(a, b test) int { return b.offset - a.offset })
	for _, t := range found {
		line := []byte("\n\t" + t.param + ".Parallel()\n")
		source = slices.Concat(source[:t.offset+1], line, source[t.offset+1:])
	}
	formatted, err := format.Source(source)
	if err != nil {
		return err
	}
	if *payloads != "" {
		return payload(file, formatted)
	}
	info, err := os.Stat(file)
	if err != nil {
		return err
	}
	return os.WriteFile(file, formatted, info.Mode().Perm())
}

func testParam(fn *ast.FuncDecl) (string, bool) {
	name := fn.Name.Name
	if fn.Recv != nil || !strings.HasPrefix(name, "Test") || name == "TestMain" {
		return "", false
	}
	params := fn.Type.Params.List
	if len(params) != 1 {
		return "", false
	}
	star, ok := params[0].Type.(*ast.StarExpr)
	if !ok {
		return "", false
	}
	sel, ok := star.X.(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != "T" {
		return "", false
	}
	if len(params[0].Names) == 0 {
		return "", true
	}
	return params[0].Names[0].Name, true
}

// inspect records what fn calls and why it cannot run beside another test.
func inspect(set *token.FileSet, fn *ast.FuncDecl, variables map[string]bool, out *function) {
	written := func(expr ast.Expr) {
		for {
			switch e := expr.(type) {
			case *ast.IndexExpr:
				expr = e.X
			case *ast.SelectorExpr:
				expr = e.X
			case *ast.StarExpr:
				expr = e.X
			case *ast.Ident:
				local := e.Obj != nil && e.Obj.Pos() >= fn.Pos() && e.Obj.Pos() <= fn.End()
				if variables[e.Name] && !local {
					fmt.Printf("PACKAGE-WRITE %s %s writes %s\n", set.Position(e.Pos()), fn.Name.Name, e.Name)
					out.reason = "writes package variable " + e.Name
				}
				return
			default:
				return
			}
		}
	}
	ast.Inspect(fn.Body, func(node ast.Node) bool {
		switch n := node.(type) {
		case *ast.AssignStmt:
			if n.Tok != token.DEFINE {
				for _, lhs := range n.Lhs {
					written(lhs)
				}
			}
		case *ast.IncDecStmt:
			written(n.X)
		case *ast.CallExpr:
			switch callee := n.Fun.(type) {
			case *ast.Ident:
				out.calls = append(out.calls, callee.Name)
				if callee.Name == "delete" && len(n.Args) > 0 {
					written(n.Args[0])
				}
			case *ast.SelectorExpr:
				out.calls = append(out.calls, callee.Sel.Name)
				if processWide[callee.Sel.Name] {
					out.reason = "calls " + callee.Sel.Name
				}
			}
		}
		return true
	})
}

// reaches is the reason name, or anything it calls in this package, is not safe beside others.
func reaches(functions map[string]*function, name string, seen map[string]bool) string {
	fn := functions[name]
	if fn == nil || seen[name] {
		return ""
	}
	seen[name] = true
	if fn.reason != "" {
		return fn.reason
	}
	for _, call := range fn.calls {
		if why := reaches(functions, call, seen); why != "" {
			return why + " (via " + call + ")"
		}
	}
	return ""
}
```

Shared state read before the run: the helper packages' non-test code sets no environment variable,
directory, umask or signal handler; the package's tests write no package variable (the program
reports each one); the real-terminal-multiplexer tests give each world a private server
directory. One test changes the working directory and stays serial.
