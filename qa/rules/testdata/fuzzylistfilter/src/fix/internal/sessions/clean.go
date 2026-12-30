package sessions

import (
	"fix/internal/listfilter"

	"github.com/LongTermSupport/lts-agentic-go-kit/ui"
)

func literal(r ui.Runner) *ui.Picker {
	return &ui.Picker{Runner: listfilter.Literal(r), Plain: true}
}
