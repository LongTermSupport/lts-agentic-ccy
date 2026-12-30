package sessions

import "github.com/LongTermSupport/lts-agentic-go-kit/ui"

func fake(r ui.Runner) *ui.Picker { return &ui.Picker{Runner: r} }
