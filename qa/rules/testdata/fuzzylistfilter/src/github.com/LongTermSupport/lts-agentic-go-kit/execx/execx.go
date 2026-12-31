// Package execx is the fixture's stand-in for the kit's command runner.
package execx

// Cmd is one command to run.
type Cmd struct {
	Name string
	Args []string
}
