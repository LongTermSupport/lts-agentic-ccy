package ccylaunch

import (
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// verify-restore recognises a waiting session only by ccy_known_prompts, so a prompt missing from
// it reads as running (cc) or starting (ccy). Every prompting read in the launcher and its
// libraries must print a registered CCY_PROMPT_* constant or be listed here with the reason a
// restored launch cannot reach it; a read with no prompt at all is unlabelled and fails.
type unreachablePrompt struct{ file, text, why string }

var unreachablePrompts = []unreachablePrompt{
	{"claude-yolo", "Enter layer numbers (or press Enter for all): ", "--debug, dropped on replay"},
	{"claude-yolo", "Continue with this configuration? [Y/n]: ", "--debug, dropped on replay"},
	{"claude-yolo", "Press Enter to continue...", "--debug, dropped on replay"},
	{"docker-health.bash", "> ", "a sub-prompt of the listed zombie and existing-container menus"},
	{"docker-health.bash", "Action: ", "ccy --top, dropped on replay"},
	{"dockerfile-custom.bash", "Select [1-4]: ", "--custom, dropped on replay"},
	{"dockerfile-custom.bash", "Select template [1-${#templates[@]}]: ", "--custom, dropped on replay"},
	{"dockerfile-custom.bash", "Select [1-3]: ", "--custom and --custom-docker, dropped on replay"},
	{"dockerfile-custom.bash", "Press Enter to continue...", "--custom-docker, dropped on replay"},
	{"token-management.bash", "Enter a name for this token (e.g., 'personal', 'work', 'default'): ", "token creation, reached only past a listed token prompt or a dropped flag"},
	{"token-management.bash", "Overwrite? (y/N): ", "token creation, reached only past a listed token prompt or a dropped flag"},
	{"token-management.bash", "Token: ", "token creation, reached only past a listed token prompt or a dropped flag"},
	{"token-management.bash", "Try again? (Y/n): ", "token creation, reached only past a listed token prompt or a dropped flag"},
	{"token-management.bash", "Select tokens to export [1-${#valid_tokens[@]}, space-separated, or a]: ", "--export-token, dropped on replay"},
	{"token-management.bash", "Remove them? [y/N] ", "text of the import script --export-token prints; it runs on the target machine, never in a launch"},
	{"network-management.bash", "Select network to disconnect [1-${#candidates[@]}]: ", "--disconnect, dropped on replay"},
	{"network-management.bash", "Clear the saved default network $1? [y/N] ", "--disconnect, dropped on replay"},
	{"ssh-handling.bash", "$prompt_text", "built from CCY_PROMPT_SSH_KEY"},
	{"network-management.bash", "$prompt", "ccy_compose_answer, given CCY_PROMPT_COMPOSE_START or CCY_PROMPT_COMPOSE_START_SAVED by its callers"},
	{"ssh-handling.bash", "Use it anyway? [y/N] ", "a sub-prompt of the listed SSH key menu, reached only after a person picks a key"},
}

var (
	promptSite    = regexp.MustCompile(`(^|[;&|![:space:]])(read [^<]*-r?p +|ccy_read [A-Za-z_][A-Za-z0-9_]* +)"`)
	promptComment = regexp.MustCompile(`^\s*#`)
	callerText    = regexp.MustCompile(`ccy_read [A-Za-z_][A-Za-z0-9_]* +"(.*)$`)
	unlabelled    = regexp.MustCompile(`(^\s*|[;&!] *|then +)read( -r)?\s*($|[a-z_]+\s*$)`)
	promptConst   = regexp.MustCompile(`^\$\{?(CCY_PROMPT_[A-Z0-9_]+)`)
	constName     = regexp.MustCompile(`CCY_PROMPT_[A-Z0-9_]+`)
)

// promptText is the literal prompt a read site prints: what follows `-p "` or `-rp "`, or the
// quoted text after ccy_read's variable, up to the closing quote.
func promptText(site string) string {
	text := ""

	for _, open := range []string{`-p "`, `-rp "`} {
		if i := strings.Index(site, open); i >= 0 {
			text = site[i+len(open):]
		}
	}

	if m := callerText.FindStringSubmatch(site); m != nil {
		text = m[1]
	}

	if end := strings.Index(text, `"`); end >= 0 {
		text = text[:end]
	}

	return text
}

func registeredPromptConstants(t *testing.T, lib string) map[string]bool {
	t.Helper()

	res := runBash(t, `source "$1"; declare -f ccy_known_prompts`, lib)
	if res.code != 0 {
		t.Fatalf("declare -f ccy_known_prompts: exit %d\n%s", res.code, res.stderr)
	}

	registered := map[string]bool{}
	for _, name := range constName.FindAllString(res.stdout, -1) {
		registered[name] = true
	}

	if len(registered) == 0 {
		t.Fatal("ccy_known_prompts registers no CCY_PROMPT_ constant")
	}

	return registered
}

// promptScan is what one source file's reads came to.
type promptScan struct {
	sites                    int
	unregistered, unlabelled []string
}

// reasoned says whether the prompt is listed as unreachable, and marks the entry used.
func reasoned(base, text string, used map[string]bool) bool {
	found := false

	for _, u := range unreachablePrompts {
		if u.file == base && u.text == text {
			found = true
			used[u.file+"|"+u.text] = true
		}
	}

	return found
}

// scanPrompts sorts each prompting read of one file into registered, reasoned or neither.
func scanPrompts(base, source string, registered, used map[string]bool) promptScan {
	var scan promptScan

	for _, line := range strings.Split(source, "\n") {
		if promptComment.MatchString(line) {
			continue
		}

		if unlabelled.MatchString(line) {
			scan.unlabelled = append(scan.unlabelled, base+":'"+strings.TrimSpace(line)+"'")
		}

		if !promptSite.MatchString(line) {
			continue
		}

		text := promptText(line)
		// ccy_read's own read prompts with its caller's text, counted at each caller.
		if base == "prompt-read.bash" && text == "$2" {
			continue
		}

		scan.sites++

		if m := promptConst.FindStringSubmatch(text); m != nil {
			if !registered[m[1]] {
				scan.unregistered = append(scan.unregistered, base+":"+m[1])
			}

			continue
		}

		if !reasoned(base, text, used) {
			scan.unregistered = append(scan.unregistered, base+":'"+text+"'")
		}
	}

	return scan
}

func TestEveryPromptALaunchCanWaitAtIsOneVerifyRestoreKnows(t *testing.T) {
	t.Parallel()

	dir := launcherDir(t)

	libs, err := filepath.Glob(filepath.Join(dir, "lib", "*.bash"))
	if err != nil {
		t.Fatal(err)
	}

	sources := append([]string{filepath.Join(dir, "claude-yolo")}, libs...)
	registered := registeredPromptConstants(t, filepath.Join(dir, "lib", "common-pure.bash"))
	used := map[string]bool{}

	var total promptScan

	for _, src := range sources {
		scan := scanPrompts(filepath.Base(src), fileText(t, src), registered, used)
		total.sites += scan.sites
		total.unregistered = append(total.unregistered, scan.unregistered...)
		total.unlabelled = append(total.unlabelled, scan.unlabelled...)
	}

	if total.sites < 40 {
		t.Errorf("only %d prompting reads found across %d files: the scan is broken, not the code clean", total.sites, len(sources))
	}

	if len(total.unregistered) > 0 {
		t.Errorf("a prompt that is neither registered nor reasoned unreachable: %s", strings.Join(total.unregistered, "  "))
	}

	if len(total.unlabelled) > 0 {
		t.Errorf("an interactive read with no prompt: %s", strings.Join(total.unlabelled, "  "))
	}

	for _, u := range unreachablePrompts {
		if !used[u.file+"|"+u.text] {
			t.Errorf("the unreachable-prompt entry %s:%q (%s) names no prompt the code still has", u.file, u.text, u.why)
		}
	}
}

// ccy_registry_wants_restore says whether a launch is recorded for restore after a reboot.
func TestOnlyTheLaunchersOwnWordsOptASessionOutOfRestore(t *testing.T) {
	t.Parallel()

	lib := filepath.Join(launcherDir(t), "lib")
	for _, f := range []string{"common-pure", "session-registry"} {
		fileText(t, filepath.Join(lib, f+".bash"))
	}

	for name, tc := range map[string]struct {
		args []string
		want string
	}{
		"no flag means restore":                           {[]string{"--token", "work"}, "yes"},
		"--no-restore means no restore":                   {[]string{"--token", "work", "--no-restore"}, "no"},
		"--no-restore after -- is claude's, not ours":     {[]string{"--token", "work", "--", "--no-restore"}, "yes"},
		"--opencode has no conversation to resume":        {[]string{"--token", "work", "--opencode"}, "no"},
		"-oc has no conversation to resume":               {[]string{"--token", "work", "-oc"}, "no"},
		"-oc after -- is claude's word":                   {[]string{"--", "-oc"}, "yes"},
		"--opencode after -- is claude's word":            {[]string{"--", "--opencode"}, "yes"},
		"nothing at all means restore":                    {nil, "yes"},
		"the flag before -- wins over one after it":       {[]string{"--no-restore", "--", "x"}, "no"},
		"the opt-out is not matched as a prefix":          {[]string{"--no-restore-x"}, "yes"},
		"a value that happens to read --no-restore skips": {[]string{"--token", "--no-restore"}, "no"},
	} {
		res := runBash(t, `source "$1/common-pure.bash"; source "$1/session-registry.bash"; shift
if ccy_registry_wants_restore "$@"; then echo yes; else echo no; fi`, append([]string{lib}, tc.args...)...)
		if res.code != 0 || strings.TrimSpace(res.stdout) != tc.want {
			t.Errorf("%s: got %q (exit %d), want %q\n%s", name, res.stdout, res.code, tc.want, res.stderr)
		}
	}
}

// Where the registry lives is decided the same three ways in the launcher as in Go, and a relative
// state home is refused: restore would otherwise read an empty directory and report success.
func TestTheBashRegistryDirectoryFollowsTheStateHomes(t *testing.T) {
	t.Parallel()

	lib := filepath.Join(launcherDir(t), "lib")
	for _, f := range []string{"common-pure", "session-registry"} {
		fileText(t, filepath.Join(lib, f+".bash"))
	}

	where := func(env ...string) bashResult {
		return runBash(t, `source "$1/common-pure.bash"; source "$1/session-registry.bash"
env -u CCY_STATE_DIR -u XDG_STATE_HOME "${@:2}" bash -c 'source "$0/common-pure.bash"; source "$0/session-registry.bash"; ccy_registry_dir' "$1"`,
			append([]string{lib}, env...)...)
	}

	for name, tc := range map[string]struct{ env, want string }{
		"CCY_STATE_DIR wins": {"CCY_STATE_DIR=/c", "/c/sessions"},
		"XDG_STATE_HOME":     {"XDG_STATE_HOME=/x/state", "/x/state/ccy/sessions"},
		"the HOME fallback":  {"HOME=/h", "/h/.local/state/ccy/sessions"},
	} {
		if res := where(tc.env); res.code != 0 || strings.TrimSpace(res.stdout) != tc.want {
			t.Errorf("%s: got %q (exit %d), want %q\n%s", name, res.stdout, res.code, tc.want, res.stderr)
		}
	}

	if res := where("XDG_STATE_HOME=relative/state"); res.code == 0 || !strings.Contains(res.stderr+res.stdout, "not absolute") {
		t.Errorf("a relative XDG_STATE_HOME: exit %d, %q%q, want it refused as not absolute", res.code, res.stdout, res.stderr)
	}

	if res := where("CCY_STATE_DIR=relative"); res.code == 0 {
		t.Errorf("a relative CCY_STATE_DIR was accepted: %q", res.stdout)
	}
}

// verify-restore reports a waiting session by the name of its prompt, so the names are a contract:
// each is registered once, with a text, and none vanishes or is renamed without this list saying so.
var knownPromptNames = []string{
	"migration", "quick-launch", "ssh-key", "ssh-no-key", "ssh-passphrase", "ssh-passphrase-retry", "github-443",
	"token-expired", "token-none", "token-replace", "token-select", "token-recovery", "zombie-containers",
	"existing-containers", "network-continue", "network-connect", "network-pick", "network-select",
	"network-container", "network-engine-conflict", "relabel-fix", "network-prune", "compose-start",
	"compose-start-saved", "compose-stop", "token-setup",
}

func TestEveryKnownPromptIsRegisteredOnceByNameWithAText(t *testing.T) {
	t.Parallel()

	lib := filepath.Join(launcherDir(t), "lib", "common-pure.bash")

	res := runBash(t, `source "$1"; ccy_known_prompts`, lib)
	if res.code != 0 {
		t.Fatalf("ccy_known_prompts: exit %d\n%s", res.code, res.stderr)
	}

	var names []string

	seen := map[string]bool{}

	for _, line := range strings.Split(strings.TrimSuffix(res.stdout, "\n"), "\n") {
		name, text, found := strings.Cut(line, "\t")
		if !found || text == "" {
			t.Errorf("a prompt with no text: %q", line)
		}

		if seen[name] {
			t.Errorf("the prompt name %q is registered twice", name)
		}

		seen[name] = true
		names = append(names, name)
	}

	if strings.Join(names, " ") != strings.Join(knownPromptNames, " ") {
		t.Errorf("the registered prompt names changed:\n got %v\nwant %v", names, knownPromptNames)
	}
}
