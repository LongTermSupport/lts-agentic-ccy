package teamchatlaunch

import "testing"

// chatClientApps are the flatpak chat clients whose data a seat's session must never reach: the
// app id of each, whose data directory is ~/.var/app/<id>. The table is the one the fedora-desktop
// chatclientinfo test held, so that test's deny half can go once this one is green.
var chatClientApps = []string{
	"im.riot.Riot",
	"im.nheko.Nheko",
	"org.lightning_matrix.Lightning",
}

// chatClientInfoLines are the command lines of the chat-client-info command, which a session must
// be able to run: no deny rule may refuse them.
var chatClientInfoLines = []string{
	"/var/local/claude-code/chat-client-info",
	"chat-client-info",
}

// A client's rules are three: its app id anywhere in a Bash command, and its data directory for
// Read and Edit.
func chatClientRules(app string) []string {
	return []string{
		"Bash(*" + app + "*)",
		"Read(~/.var/app/" + app + "/**)",
		"Edit(~/.var/app/" + app + "/**)",
	}
}

// Each chat client has exactly its three rules, once.
func TestTheDenyFileHoldsTheThreeRulesOfEveryChatClient(t *testing.T) {
	rules := denyRulesOf(t, readDenySettings(t))

	for _, app := range chatClientApps {
		for _, want := range chatClientRules(app) {
			if n := countOf(rules, want); n != 1 {
				t.Errorf("%s: %q appears %d times in the deny list, want once", repoDenySettings, want, n)
			}
		}
	}
}

// A session cannot get into a chat client's data by running it, entering it, asking flatpak about
// it, or reading its directory: some rule refuses each of those command lines.
func TestTheDenyFileRefusesEveryWayIntoAChatClient(t *testing.T) {
	rules := denyRulesOf(t, readDenySettings(t))

	for _, app := range chatClientApps {
		for _, command := range []string{
			"flatpak run --command=sh " + app,
			"flatpak enter " + app + " sh",
			"flatpak info " + app,
			"cat ~/.var/app/" + app + "/config/x",
		} {
			if !denies(rules, command) {
				t.Errorf("no deny rule refuses %q", command)
			}
		}
	}
}

// The command that tells a session which chat client it has is not itself refused.
func TestNoDenyRuleRefusesTheChatClientInfoCommand(t *testing.T) {
	rules := denyRulesOf(t, readDenySettings(t))

	for _, command := range chatClientInfoLines {
		if denies(rules, command) {
			t.Errorf("a deny rule refuses %q, which a session must be able to run", command)
		}
	}
}

// waitOnATerminal are the tools that stop a seat for a person at a terminal. A host seat has the
// same ones taken away as a container seat has (issue 217): the deny file is read only by a team
// launch, so a person's own interactive session on the same user is never touched.
var waitOnATerminal = []string{"AskUserQuestion", "EnterPlanMode", "ExitPlanMode"}

func TestTheDenyFileTakesAwayEveryToolThatWaitsOnATerminal(t *testing.T) {
	rules := denyRulesOf(t, readDenySettings(t))

	for _, want := range waitOnATerminal {
		if n := countOf(rules, want); n != 1 {
			t.Errorf("%s: %q appears %d times in the deny list, want once", repoDenySettings, want, n)
		}
	}
}

func countOf(rules []string, want string) int {
	n := 0

	for _, r := range rules {
		if r == want {
			n++
		}
	}

	return n
}
