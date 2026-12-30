// Package ui is the kit's list, as far as the rule reads it.
package ui

type Runner interface{ Run() }

type Picker struct {
	Runner Runner
	Plain  bool
}
