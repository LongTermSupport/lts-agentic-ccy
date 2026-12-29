package rules

// tree is a package tree a rule judges or leaves out: the package and every package below it,
// matched by inTree. A package of pkgs used as a tree is converted where it is used.
type tree string

// The modules besides ccy's own whose packages the rules name.
const (
	kitModule      = "github.com/LongTermSupport/lts-agentic-go-kit"
	teamchatModule = "github.com/LongTermSupport/lts-agentic-teamchat"
)

// pkgs is every package and tree the rules name, the one table they read. A package of this
// repository is named by its path in its module (internal/..., cmd/..., qa/...), which ownedBy
// matches as a suffix on whole elements so a fixture tree shares the row; a package of another
// module is named by its import path. TestOwnersNameBuiltPackages holds every row to a package
// the checked modules build or import, so a row that names nothing fails the gate.
var pkgs = struct {
	rules, proc                                                    string
	agentbus, checkoutpin, conversation, declare, registry, screen string
	sessions, sessclose, ccylaunch, tmuxccy, onesession            string
	teams, teamsBoard, teamsShutdown, teamsTeamtest                string
	ccyTeamsCmd, ccySessionsCmd                                    string
	term, execx, fsx                                               string
	teamchatPaths, teamchatTranscript                              string
	internal, cmd, qa                                              tree
	teamchatMember, teamchatMemberInternal                         tree
}{
	rules: "qa/rules",
	proc:  kitModule + "/qakit/proc",

	agentbus:     "internal/agentbus",
	checkoutpin:  "internal/checkoutpin",
	conversation: "internal/conversation",
	declare:      "internal/declare",
	registry:     "internal/registry",
	screen:       "internal/screen",
	sessions:     "internal/sessions",
	sessclose:    "internal/sessclose",
	ccylaunch:    "internal/ccylaunch",
	tmuxccy:      "internal/tmuxccy",
	onesession:   "internal/onesession",

	teams:         "internal/teams",
	teamsBoard:    "internal/teams/board",
	teamsShutdown: "internal/teams/shutdown",
	teamsTeamtest: "internal/teams/teamtest",

	ccyTeamsCmd:    "cmd/ccy-teams",
	ccySessionsCmd: "cmd/ccy-sessions",

	term:  kitModule + "/term",
	execx: kitModule + "/execx",
	fsx:   kitModule + "/fsx",

	teamchatPaths:      teamchatModule + "/paths",
	teamchatTranscript: teamchatModule + "/transcript",

	internal:               "internal",
	cmd:                    "cmd",
	qa:                     "qa",
	teamchatMember:         teamchatModule + "/member",
	teamchatMemberInternal: teamchatModule + "/internal/member",
}

// execOwners are the only packages that may start a process: every external command goes
// through the runner of one of them so a fake sees it.
var execOwners = []string{pkgs.execx, pkgs.proc}
