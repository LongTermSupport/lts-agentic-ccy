package imagebump

import (
	"context"
	"fmt"
	"path"
	"strings"

	"github.com/LongTermSupport/lts-agentic-ccy/qa/bashlimits"
)

// copiedPaths are the repository paths of the files HEAD's Dockerfile copies from its build
// context, which is the directory it is in.
func copiedPaths(ctx context.Context, git bashlimits.Git, dir string) ([]string, error) {
	text, err := git.Run(ctx, dir, "show", "HEAD:"+DockerfilePath)
	if err != nil {
		return nil, fmt.Errorf("%s at HEAD: %w", DockerfilePath, err)
	}

	var paths []string

	for _, line := range instructions(text) {
		sources, err := contextSources(line)
		if err != nil {
			return nil, fmt.Errorf("%s at HEAD: %q: %w", DockerfilePath, line, err)
		}

		for _, source := range sources {
			paths = append(paths, path.Join(path.Dir(DockerfilePath), source))
		}
	}

	return paths, nil
}

// instructions are a Dockerfile's instructions, each on one line: continuations are joined, and
// comment lines are dropped, as the builder drops them.
func instructions(text string) []string {
	var (
		lines   []string
		pending string
	)

	for line := range strings.Lines(text) {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "#") {
			continue
		}

		if head, continued := strings.CutSuffix(line, `\`); continued {
			pending += head

			continue
		}

		lines = append(lines, pending+line)
		pending = ""
	}

	return append(lines, pending)
}

// contextSources are the build-context paths one instruction copies. A form this cannot read is an
// error, never a source left unwatched.
func contextSources(line string) ([]string, error) {
	words := strings.Fields(line)
	if len(words) == 0 {
		return nil, nil
	}

	switch strings.ToUpper(words[0]) {
	case "ADD":
		return nil, fmt.Errorf("the rule reads COPY, not ADD")
	case "COPY":
	default:
		return nil, nil
	}

	args := words[1:]

	for len(args) > 0 && strings.HasPrefix(args[0], "--") {
		switch flag, _, _ := strings.Cut(args[0], "="); flag {
		case "--from":
			return nil, nil
		case "--chown", "--chmod":
			args = args[1:]
		default:
			return nil, fmt.Errorf("the rule does not know %s", flag)
		}
	}

	if len(args) < 2 {
		return nil, fmt.Errorf("no source and destination")
	}

	sources := args[:len(args)-1]

	for _, source := range sources {
		if strings.HasPrefix(source, "[") || strings.HasPrefix(source, "<<") || strings.Contains(source, "$") {
			return nil, fmt.Errorf("the rule cannot tell which file %s names", source)
		}

		if clean := path.Clean(source); clean == ".." || strings.HasPrefix(clean, "../") {
			return nil, fmt.Errorf("%s is outside the build context", source)
		}
	}

	return sources, nil
}
