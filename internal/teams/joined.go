package teams

import (
	"path/filepath"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/conversation"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/registry"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/teams/hot"
)

// agentBusJoined is when an agent-bus session joined its seats, as the shared lookup reads its
// membership; found is false for a session with none. A teamchat session's time is conversation's
// own to read, so the lookup is given no teamchat opener.
func agentBusJoined(getenv func(string) string) func(registry.Record) (int64, bool, error) {
	return func(rec registry.Record) (int64, bool, error) {
		runtimeDir := getenv("XDG_RUNTIME_DIR")
		if !filepath.IsAbs(runtimeDir) {
			return 0, false, nil
		}
		run, err := hot.Lookup{}.Running(runtimeDir, rec.Prefix, rec)
		if err != nil || run.Bus != hot.BusV1 {
			return 0, false, err
		}
		return run.V1.WrittenMS, true, nil
	}
}

// endWhere is where a session's end looks for what it carries into its seats' records.
func endWhere(getenv func(string) string) conversation.Where {
	where := conversation.Here(getenv)
	where.Joined = agentBusJoined(getenv)
	return where
}
