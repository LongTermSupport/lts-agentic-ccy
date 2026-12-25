// Package gitenv clears the repository variables a caller's git hands on. Git answers from them
// whatever directory it is asked about, so a command that asks about a directory of its own
// choosing runs without them.
package gitenv

import (
	"fmt"
	"os"
)

// Vars is the variables `git rev-parse --local-env-vars` lists.
func Vars() []string {
	return []string{
		"GIT_ALTERNATE_OBJECT_DIRECTORIES",
		"GIT_COMMON_DIR",
		"GIT_CONFIG",
		"GIT_CONFIG_COUNT",
		"GIT_CONFIG_PARAMETERS",
		"GIT_DIR",
		"GIT_GRAFT_FILE",
		"GIT_IMPLICIT_WORK_TREE",
		"GIT_INDEX_FILE",
		"GIT_NO_REPLACE_OBJECTS",
		"GIT_OBJECT_DIRECTORY",
		"GIT_PREFIX",
		"GIT_REPLACE_REF_BASE",
		"GIT_SHALLOW_FILE",
		"GIT_WORK_TREE",
	}
}

// Clear removes Vars from this process's environment, and so from every child's.
func Clear() error {
	for _, name := range Vars() {
		if err := os.Unsetenv(name); err != nil {
			return fmt.Errorf("clear %s: %w", name, err)
		}
	}
	return nil
}
