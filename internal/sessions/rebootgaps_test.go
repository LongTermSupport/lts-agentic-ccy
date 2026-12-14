package sessions

import (
	"regexp"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
)

// Ports the cases of scripts/test-ccy-sessions-reboot.bash that the notify, reboot and verify tests
// reached only in part: the refusals run through the commands themselves, the dry runs, a
// container's withdrawal, and the second session of a shared conversation.

func TestGoingDownNeedsMinutesButAnExplicitShutdownWarningIsDelivered(t *testing.T) {
	h := newHarness(t)
	twoProjects(h)
	exitCodeIs(t, h.run("notify", "going-down"), 64, h)

	if h.stderr() != "ccy-sessions: 'notify going-down' needs --minutes N. See ccy-sessions --help.\n" || len(h.ran()) != 0 {
		t.Fatalf("stderr %q, ran %v", h.stderr(), h.ran())
	}

	h = newHarness(t)
	p := twoProjects(h)
	exitCodeIs(t, h.run("notify", "shutdown-warning", "--minutes", "4"), 0, h)

	for _, dir := range []string{p.a, p.b} {
		if h.count(cli(dir)+" signal shutdown-warning --minutes 4 --all-sessions --project-root "+dir) != 1 {
			t.Fatalf("%s is warned once: %v", dir, h.ran())
		}
	}
}

func TestADryRunNamesTheCcSessionsNotShownTheWarningToo(t *testing.T) {
	h := newHarness(t)
	p := twoProjects(h)
	exitCodeIs(t, h.run("notify", "reboot-warning", "--minutes", "5", "--dry-run"), 0, h)
	contains(t, "notify dry run", h.stderr(), "  not shown: cc-a  in "+p.a, "  not shown: cc-b  in "+p.b)

	h = rebootReady(t)
	exitCodeIs(t, h.run("reboot", "--in", "3", "--dry-run"), 0, h)
	contains(t, "reboot dry run", h.stderr(), "  not shown: cc-a  in "+h.p.a)
}

func TestACcyOnlyListNamesNoCcSessionAndAWithdrawalNamesNone(t *testing.T) {
	for _, args := range [][]string{
		{"notify", "reboot-warning", "--minutes", "2"},
		{"notify", "reboot-cancelled"},
	} {
		h := newHarness(t)
		ccyOnly := h.project("ccy-only", true)
		h.sessions("ccy-c 0 " + ccyOnly)
		containerRoute(h)
		h.fake.On([]string{"podman", "exec"}, execx.Result{})
		exitCodeIs(t, h.run(args...), 0, h)
		lacks(t, strings.Join(args, " "), h.stderr(), "not shown", "Not shown the warning")

		// Naming nothing is only meaningful if the container was told: a command that warned
		// nobody would also name nothing.
		if signalled := h.count("podman exec c_yolo /workspace/.claude/hooks-daemon/bin/hooks-daemon signal " + args[1]); signalled != 1 {
			t.Fatalf("%s: the container is signalled once, got %d: %v", strings.Join(args, " "), signalled, h.ran())
		}
	}
}

func TestARebootWithAProjectThatCannotBeWarnedRebootsNothingAndSignalsNothing(t *testing.T) {
	cases := []struct {
		name    string
		hasCLI  bool
		breakIt func(h *harness, bad string)
		want    []string
	}{
		{"no daemon CLI", false, func(*harness, string) {}, []string{"  cc-x  in <bad>", "Nothing was signalled"}},
		{"a CLI that cannot run", true, func(h *harness, bad string) {
			h.onCLI(bad, func(execx.Cmd) execx.Result {
				return execx.Result{ExitCode: 1, Stderr: []byte("resolve_venv: no usable venv found\n")}
			})
		}, []string{"  cc-x  in <bad>: its hooks-daemon CLI cannot run:", "resolve_venv: no usable venv found", "Nothing was signalled"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t)
			a, bad := h.project("a", true), h.project("bad", tc.hasCLI)
			h.okCLI(a)
			tc.breakIt(h, bad)
			h.sessions("cc-a 1 "+a, "cc-x 0 "+bad)
			h.tmuxOut("list-panes", "")
			h.fake.On([]string{"ps"}, execx.Result{})
			logindSays(h, "yes")
			systemctlRC(h, 0)
			restoreOn(h, true)

			exitCodeIs(t, h.run("reboot", "--in", "2"), 1, h)

			for _, want := range tc.want {
				contains(t, tc.name, h.stderr(), strings.ReplaceAll(want, "<bad>", bad))
			}

			if h.count("systemctl") != 0 || h.count(cli(a)+" signal reboot") != 0 {
				t.Fatalf("nothing is rebooted or signalled: %v", h.ran())
			}
		})
	}
}

func TestADryRunFindsAProjectWithNoDaemonCLIToo(t *testing.T) {
	h := newHarness(t)
	a, none := h.project("a", true), h.project("none", false)
	h.okCLI(a)
	h.sessions("cc-a 1 "+a, "cc-x 0 "+none)
	h.tmuxOut("list-panes", "")
	h.fake.On([]string{"ps"}, execx.Result{})
	exitCodeIs(t, h.run("notify", "reboot-warning", "--minutes", "5", "--dry-run"), 1, h)
	contains(t, "dry run", h.stderr(), "  cc-x  in "+none)

	if h.count(cli(a)+" signal reboot-warning") != 0 {
		t.Fatalf("a dry run signals nothing: %v", h.ran())
	}
}

func TestAWarningThatFailsInAContainerWithdrawsFromTheWarnedHostProjectAndTheContainer(t *testing.T) {
	h := newHarness(t)
	a, ccyOnly := h.project("a", true), h.project("ccy-only", true)
	h.okCLI(a)
	h.sessions("cc-a 1 "+a, "ccy-c 0 "+ccyOnly)
	containerRoute(h)
	h.fake.OnFunc([]string{"podman", "exec"}, func(c execx.Cmd) (execx.Result, error) {
		if strings.Contains(strings.Join(c.Args, " "), "reboot-warning --minutes 3") {
			return execx.Result{ExitCode: 1}, nil
		}

		return execx.Result{}, nil
	})
	logindSays(h, "yes")
	systemctlRC(h, 0)
	restoreOn(h, true)

	exitCodeIs(t, h.run("reboot", "--in", "3"), 1, h)

	inCt := "podman exec c_yolo /workspace/.claude/hooks-daemon/bin/hooks-daemon"
	if h.count(cli(a)+" signal reboot-cancelled --all-sessions --project-root "+a) != 1 ||
		h.count(inCt+" signal reboot-cancelled --all-sessions --project-root /workspace") != 1 || h.count("systemctl") != 0 {
		t.Fatalf("the host project and the container are told it is off, and nothing reboots: %v", h.ran())
	}
}

func TestVerifyRestoreNamesTheSecondSessionOfASharedConversationAndWhy(t *testing.T) {
	h := goingHost(t)
	a := realDir(t, h, "a")
	writeTranscript(t, ccyTranscript(a), 5000)
	writeEntries(t, h, pending("ccy-a", "ccy", a), pending("ccy-a-2", "ccy", a))
	h.sessions("ccy-a 0 "+a, "ccy-a-2 0 "+a)
	showScreen(h, "ccy-a", promptScreen)
	showScreen(h, "ccy-a-2", promptScreen)
	exitCodeIs(t, h.run("set-going"), 0, h)

	// verify-restore also reads the panes, the engine and the LXC boot unit, which set-going does not.
	h.env["CCY_SESSIONS_POLL_SECONDS"] = "0"
	h.tmuxOut("list-panes", "ccy-a 100\nccy-a-2 200\n")
	h.fake.On([]string{"ps"}, execx.Result{Stdout: []byte(strings.Join([]string{
		"100 1 bash -c trampoline", "101 100 podman run --rm -it --name a_yolo_1 claude-yolo:latest",
		"200 1 bash -c trampoline", "201 200 podman run --rm -it --name a_yolo_2 claude-yolo:latest",
	}, "\n") + "\n")})
	h.fake.On([]string{"podman", "ps"}, execx.Result{Stdout: []byte("a_yolo_1\na_yolo_2\n")})
	h.fake.On([]string{"systemctl", "is-enabled", "teamchat-lxc-boot.service"}, execx.Result{Stdout: []byte("disabled\n"), ExitCode: 1})

	report, code := verifyReport(h)
	if code != 1 || !strings.Contains(report, "ccy-a-2 NOT-SET-GOING shares-conversation-with-ccy-a") {
		t.Fatalf("verify-restore says %d %q (stderr %q)", code, report, h.stderr())
	}
}

func TestListShowsACpuPercentForTheCcyRowAndDashesForTheCcRowsTokenAndKey(t *testing.T) {
	h := newHarness(t)
	probeTables(h, h.env["HOME"])
	exitCodeIs(t, h.run("--list"), 0, h)

	lines := strings.Split(strings.TrimSuffix(h.stdout(), "\n"), "\n")
	if len(lines) != 3 {
		t.Fatalf("heading and two rows, got %q", h.stdout())
	}

	// A cell is read by the heading's own column starts, so a state of two words or a directory
	// with a space cannot shift the others.
	cell := func(row, from, to string) string {
		start := strings.Index(lines[0], from)
		end := strings.Index(lines[0], to)

		return strings.TrimSpace(row[start:end])
	}

	if cpu := cell(lines[1], "CPU", "NETWORK"); !regexp.MustCompile(`^[0-9]+%$`).MatchString(cpu) {
		t.Fatalf("the ccy row's CPU cell is %q, want N%%: %q", cpu, lines[1])
	}

	if token, key := cell(lines[2], "TOKEN", "SSH KEY"), cell(lines[2], "SSH KEY", "DIRECTORY"); token != "-" || key != "-" {
		t.Fatalf("the cc row's token and key cells are %q and %q, want -: %q", token, key, lines[2])
	}
}
