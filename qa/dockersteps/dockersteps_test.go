// Package dockersteps holds every RUN step of the repository's Dockerfiles, and every RUN example
// in its documentation, to two properties: a download fails the step when the server refuses it,
// and a pipeline fails the step when any of its commands does.
package dockersteps

import (
	"context"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"mvdan.cc/sh/v3/syntax"

	"github.com/LongTermSupport/lts-agentic-ccy/qa/bashlimits"
	"github.com/LongTermSupport/lts-agentic-ccy/qa/internal/reporoot"
)

const (
	unparsed    = "the step does not parse as bash, so it cannot be judged"
	noFail      = "curl without --fail takes an HTTP error page for the download"
	noPipefail  = "a pipeline without pipefail reports only its last command"
	instruction = "RUN "
)

type step struct {
	line   int
	script string
}

// steps reads the RUN instructions of a Dockerfile, or of the examples in a document, where they
// are indented. A comment line inside a continued instruction is dropped, as the builder drops it.
// A SHELL instruction counts for nothing: Podman ignores it in its default image format.
func steps(text string) []step {
	var (
		found   []step
		current *step
	)
	for number, raw := range strings.Split(text, "\n") {
		line := strings.TrimSpace(raw)
		if current != nil && strings.HasPrefix(line, "#") {
			continue
		}
		if current == nil {
			if !strings.HasPrefix(line, instruction) {
				continue
			}
			current = &step{line: number + 1}
			line = strings.TrimPrefix(line, instruction)
			for strings.HasPrefix(line, "--") {
				_, line, _ = strings.Cut(line, " ")
			}
		}
		body, continued := strings.CutSuffix(line, `\`)
		current.script += body
		if continued {
			current.script += "\\\n"
			continue
		}
		found = append(found, *current)
		current = nil
	}
	if current != nil {
		found = append(found, *current)
	}
	return found
}

func failsOnHTTPError(args []*syntax.Word) bool {
	return slices.ContainsFunc(args, func(word *syntax.Word) bool {
		flag := word.Lit()
		if flag == "--fail" || flag == "--fail-with-body" {
			return true
		}
		return strings.HasPrefix(flag, "-") && !strings.HasPrefix(flag, "--") && strings.Contains(flag, "f")
	})
}

func setsPipefail(call *syntax.CallExpr) bool {
	return len(call.Args) > 1 && call.Args[0].Lit() == "set" &&
		slices.ContainsFunc(call.Args[1:], func(word *syntax.Word) bool { return word.Lit() == "pipefail" })
}

func judge(s step) []string {
	file, err := syntax.NewParser(syntax.Variant(syntax.LangBash)).Parse(strings.NewReader(s.script), "")
	if err != nil {
		return []string{fmt.Sprintf("%s: %v", unparsed, err)}
	}
	var findings []string
	pipefail := false
	syntax.Walk(file, func(node syntax.Node) bool {
		switch n := node.(type) {
		case *syntax.CallExpr:
			pipefail = pipefail || setsPipefail(n)
			if len(n.Args) > 0 && n.Args[0].Lit() == "curl" && !failsOnHTTPError(n.Args[1:]) {
				findings = append(findings, noFail)
			}
		case *syntax.BinaryCmd:
			if (n.Op == syntax.Pipe || n.Op == syntax.PipeAll) && !pipefail {
				findings = append(findings, noPipefail)
			}
		}
		return true
	})
	return slices.Compact(findings)
}

func TestAStepIsJudged(t *testing.T) {
	for name, c := range map[string]struct {
		text string
		want []string
	}{
		"a download that fails":      {"RUN curl -fsSL -o /tmp/a https://host.example/a", nil},
		"the long flag":              {"RUN curl --fail -o a https://host.example/a", nil},
		"no fail":                    {"RUN curl -sSL -o a https://host.example/a", []string{noFail}},
		"no fail in a loop test":     {"RUN until curl -L https://host.example/a; do :; done", []string{noFail}},
		"a pipeline":                 {"RUN set -eu; a | b", []string{noPipefail}},
		"pipefail set first":         {"RUN set -euo pipefail; a | b", nil},
		"pipefail set afterwards":    {"RUN a | b && set -o pipefail", []string{noPipefail}},
		"a SHELL instruction":        {`SHELL ["/bin/bash", "-o", "pipefail", "-c"]` + "\nRUN a | b", []string{noPipefail}},
		"continued with a comment":   {"RUN true \\\n    # why\n    && a | b", []string{noPipefail}},
		"an indented example":        {"  RUN curl https://host.example/a | sh", []string{noPipefail, noFail}},
		"a mount flag":               {"RUN --mount=type=cache,target=/c curl -f https://host.example/a", nil},
		"curl as a package name":     {"RUN apt-get install -y curl", nil},
		"a long option holding an f": {"RUN curl --config x https://host.example/a", []string{noFail}},
	} {
		var got []string
		for _, s := range steps(c.text) {
			got = append(got, judge(s)...)
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("%s: got %q, want %q", name, got, c.want)
		}
	}
}

func judged(file string) bool {
	if strings.HasPrefix(file, "qa/") || strings.HasPrefix(file, "CLAUDE/") {
		return false
	}
	ext := path.Ext(file)
	return strings.Contains(path.Base(file), "Dockerfile") || ext == ".md" || ext == ".txt"
}

func TestEveryStepInTheRepositoryFailsWhenItsWorkDoes(t *testing.T) {
	root := reporoot.Dir(t)
	listed, err := bashlimits.OSGit{}.Run(context.Background(), root,
		"ls-files", "-z", "--cached", "--others", "--exclude-standard")
	if err != nil {
		t.Fatal(err)
	}
	judgedSteps := 0
	for _, file := range strings.Split(strings.TrimRight(listed, "\x00"), "\x00") {
		if !judged(file) {
			continue
		}
		text, err := os.ReadFile(filepath.Join(root, file))
		if err != nil {
			t.Fatal(err)
		}
		for _, s := range steps(string(text)) {
			judgedSteps++
			for _, finding := range judge(s) {
				t.Errorf("%s:%d: %s", file, s.line, finding)
			}
		}
	}
	if judgedSteps == 0 {
		t.Fatal("found no RUN step, so this test proves nothing")
	}
}
