// Package onesession is what keeps a team seat's Claude Code the only one in its run.
//
// teamchat serves one Claude Code per run: a second one is refused, the sends keep going to the
// first, and the seat goes deaf while it looks live.
package onesession

// Env is the environment a team seat's Claude Code starts with, over whatever the launch
// inherited. Agent view starts a second Claude Code by itself (/background, --bg, its daemon),
// and an update installed under a running seat makes that second one a newer version.
func Env() []string {
	return []string{"CLAUDE_CODE_DISABLE_AGENT_VIEW=1", "DISABLE_AUTOUPDATER=1"}
}
