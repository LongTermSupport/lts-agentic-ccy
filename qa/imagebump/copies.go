package imagebump

import (
	"context"
	"fmt"
	"path"
	"strings"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/imagecontext"
	"github.com/LongTermSupport/lts-agentic-ccy/qa/bashlimits"
)

// contextRoots are the repository directories an install assembles the build context from.
var contextRoots = []string{"files/var/local/claude-yolo", "files/opt/claude-yolo"}

// CopiedPaths are the repository paths, in either context tree, of what HEAD's Dockerfile copies
// from its build context. A source that names no tracked file is an error.
func CopiedPaths(ctx context.Context, git bashlimits.Git, dir string) ([]string, error) {
	text, err := git.Run(ctx, dir, "show", "HEAD:"+DockerfilePath)
	if err != nil {
		return nil, fmt.Errorf("%s at HEAD: %w", DockerfilePath, err)
	}

	sources, err := imagecontext.Sources(text)
	if err != nil {
		return nil, fmt.Errorf("%s at HEAD: %w", DockerfilePath, err)
	}

	var paths []string

	for _, source := range sources {
		found, err := inContext(ctx, git, dir, source)
		if err != nil {
			return nil, fmt.Errorf("%s at HEAD: %w", DockerfilePath, err)
		}

		paths = append(paths, found...)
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
