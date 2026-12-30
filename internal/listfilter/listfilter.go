// Package listfilter makes a list's typed filter keep only the rows that contain every typed
// word, whatever its case. The kit's list takes no option for it.
package listfilter

import (
	"context"
	"slices"

	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
)

type literal struct{ next execx.Runner }

// Literal is the runner a ui.Picker is given in place of next.
func Literal(next execx.Runner) execx.Runner { return literal{next} }

func (l literal) Run(ctx context.Context, c execx.Cmd) (execx.Result, error) {
	if c.Name == "fzf" {
		c.Args = append(slices.Clip(c.Args), "--exact", "--ignore-case")
	}
	return l.next.Run(ctx, c)
}
