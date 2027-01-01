package imagebump

import (
	"context"
	"errors"
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/LongTermSupport/lts-agentic-ccy/qa/bashlimits"
)

// contextRoots are the repository directories an install assembles the build context from.
var contextRoots = []string{"files/var/local/claude-yolo", "files/opt/claude-yolo"}

var escapeDirective = regexp.MustCompile(`(?im)^#\s*escape\s*=`)

// CopiedPaths are the repository paths, in either context tree, of what HEAD's Dockerfile copies
// from its build context. A source that names no tracked file is an error.
func CopiedPaths(ctx context.Context, git bashlimits.Git, dir string) ([]string, error) {
	text, err := git.Run(ctx, dir, "show", "HEAD:"+DockerfilePath)
	if err != nil {
		return nil, fmt.Errorf("%s at HEAD: %w", DockerfilePath, err)
	}

	if escapeDirective.MatchString(text) {
		return nil, errors.New(DockerfilePath + " at HEAD: the rule does not read an escape directive")
	}

	var paths []string

	for _, line := range instructions(text) {
		sources, err := contextSources(line)
		if err != nil {
			return nil, fmt.Errorf("%s at HEAD: %q: %w", DockerfilePath, line, err)
		}

		for _, source := range sources {
			found, err := inContext(ctx, git, dir, source)
			if err != nil {
				return nil, fmt.Errorf("%s at HEAD: %q: %w", DockerfilePath, line, err)
			}

			paths = append(paths, found...)
		}
	}

	return paths, nil
}

// inContext are the places source may name in the repository. Both are returned, so that a file
// added to or removed from either tree is seen.
func inContext(ctx context.Context, git bashlimits.Git, dir, source string) ([]string, error) {
	paths := make([]string, 0, len(contextRoots))
	args := []string{"ls-files", "--full-name", "--"}

	for _, root := range contextRoots {
		candidate := path.Join(root, source)
		paths = append(paths, candidate)
		args = append(args, ":(top)"+candidate)
	}

	tracked, err := git.Run(ctx, dir, args...)
	if err != nil {
		return nil, fmt.Errorf("the tracked files %s names: %w", source, err)
	}

	if strings.TrimSpace(tracked) == "" {
		return nil, fmt.Errorf("%s names no tracked file under %s", source, strings.Join(contextRoots, " or "))
	}

	return paths, nil
}

// instructions are a Dockerfile's instructions, each on one line: continuations are joined, and
// comment and blank lines are dropped, as the builder drops them.
func instructions(text string) []string {
	var (
		lines   []string
		pending string
	)

	for line := range strings.Lines(text) {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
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

// contextSources are the build-context paths one instruction reads. A form this cannot read is an
// error, never a source left unwatched.
func contextSources(line string) ([]string, error) {
	words := strings.Fields(line)
	if len(words) == 0 {
		return nil, nil
	}

	switch strings.ToUpper(words[0]) {
	case "ADD":
		return nil, errors.New("the rule reads COPY, not ADD")
	case "RUN":
		return nil, contextMount(words[1:])
	case "COPY":
		return copySources(words[1:])
	default:
		return nil, nil
	}
}

// contextMount refuses a RUN flag that mounts the build context, which the rule does not read.
func contextMount(args []string) error {
	for _, arg := range args {
		if !strings.HasPrefix(arg, "--") {
			return nil
		}

		options, isMount := strings.CutPrefix(arg, "--mount=")
		if !isMount {
			continue
		}

		fields := strings.Split(options, ",")
		elsewhere := slices.ContainsFunc(fields, func(field string) bool {
			switch field {
			case "type=cache", "type=secret", "type=ssh", "type=tmpfs":
				return true
			default:
				return strings.HasPrefix(field, "from=")
			}
		})

		if !elsewhere {
			return fmt.Errorf("the rule does not read what %s takes from the context", arg)
		}
	}

	return nil
}

func copySources(args []string) ([]string, error) {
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
		return nil, errors.New("no source and destination")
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
