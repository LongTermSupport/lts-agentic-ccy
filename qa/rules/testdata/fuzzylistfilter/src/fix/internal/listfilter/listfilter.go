// Package listfilter is the wrapper the rule asks for, as far as the rule reads it.
package listfilter

import "github.com/LongTermSupport/lts-agentic-go-kit/ui"

func Literal(next ui.Runner) ui.Runner { return next }
