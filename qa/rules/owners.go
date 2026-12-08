package rules

// tree is a package tree a rule judges or leaves out: the package and every package below it,
// matched by inTree. A package of pkgs used as a tree is converted where it is used.
type tree string

// pkgs is every package and tree the rules name, the one table they read. A package of this
// repository is named by its path in its module (internal/..., cmd/..., qa/...), which ownedBy
// matches as a suffix on whole elements so a fixture tree shares the row; a package of another
// module is named by its import path. TestOwnersNameBuiltPackages holds every row to a package
// the checked modules build or import, so a row that names nothing fails the gate.
var pkgs = struct {
	rules, proc                                                    string
	agentbus, checkoutpin, conversation, declare, registry, screen string
	sessions, sessclose, ccylaunch, tmuxccy                        string
	teams, teamsBoard, teamsShutdown, teamsTeamtest                string
	ccyTeamsCmd, ccySessionsCmd                                    string
	term, execx, fsx                                               string
	teamchatPaths, teamchatTranscript                              string
	teamchatAdmin, teamchatReissue, teamchatCarry, teamchatRestore string
	teamchatAdminCmd                                               string
	internal, cmd, qa                                              tree
	teamchatMember                                                 tree
}{
	rules: "qa/rules",
	proc:  "qa/internal/proc",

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

	teams:         "internal/teams",
	teamsBoard:    "internal/teams/board",
	teamsShutdown: "internal/teams/shutdown",
	teamsTeamtest: "internal/teams/teamtest",

	ccyTeamsCmd:    "cmd/ccy-teams",
	ccySessionsCmd: "cmd/ccy-sessions",

	term:  "internal/term",
	execx: "internal/execx",
	fsx:   "internal/fsx",

	teamchatPaths:      "internal/teamchat/paths",
	teamchatTranscript: "internal/teamchat/transcript",
	teamchatAdmin:      "internal/teamchat/admin",
	teamchatReissue:    "internal/teamchat/reissue",
	teamchatCarry:      "internal/teamchat/carry",
	teamchatRestore:    "internal/teamchat/restore",
	teamchatAdminCmd:   "cmd/teamchat-admin",

	internal:       "internal",
	cmd:            "cmd",
	qa:             "qa",
	teamchatMember: "internal/teamchat/member",
}

// execOwners are the only packages that may start a process: every external command goes
// through the runner of one of them so a fake sees it.
var execOwners = []string{pkgs.execx, pkgs.proc}
