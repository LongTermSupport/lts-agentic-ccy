package ccylaunch

import (
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/rootfs"
)

func (w *sshWorld) stub(name, body string) {
	w.t.Helper()

	if err := rootfs.WriteFile(filepath.Join(w.bin, name), []byte("#!/usr/bin/env bash\n"+body), 0o700); err != nil {
		w.t.Fatal(err)
	}
}

// A compose or engine that cannot say what is running once read as "not running", and the
// launch went on to offer a start (issue 250).
func TestComposeThatCannotSayWhatIsRunningEndsTheLaunch(t *testing.T) {
	t.Parallel()

	const asks = `cd "$2" || exit 94
_compose_already_running
printf 'rc=%s net=[%s]\n' "$?" "${COMPOSE_NETWORK:-}"
`

	const fails = `echo "engine: the storage is locked" >&2; exit 125`

	cases := map[string]struct{ compose, engine string }{
		"compose cannot list":       {fails, "echo true"},
		"a container not inspected": {"echo 0123abcd", fails},
		"a network not read":        {"echo 0123abcd", `case "$*" in *State.Running*) echo true ;; *) ` + fails + ` ;; esac`},
	}

	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			w := newSSHWorld(t)
			w.stub("podman-compose", c.compose+"\n")
			w.stub("podman", c.engine+"\n")

			res := w.run(networkProbeSetup+asks, nil, w.scratch)

			if res.code == 0 {
				t.Errorf("exit 0: %s%s", res.stdout, res.stderr)
			}

			expectText(t, res.stdout+res.stderr, []string{"the storage is locked"}, []string{"rc="})
		})
	}
}

// The single-attach hook counted a list-clients that failed as no client at all, and let the
// arriving terminal stay. It detaches, as attaching refuses when tmux cannot be asked.
func TestTheSingleAttachHookDetachesWhenItCannotCountTheTerminals(t *testing.T) {
	t.Parallel()

	const asks = `source "$1/lib/common-pure.bash" || exit 90
source "$1/lib/tmux-session.bash" || exit 91
hook=$(ccy_tmux_single_attach_hook)
condition=${hook#"if-shell '"}
condition=${condition%"' 'detach-client'"}
sh -c "${condition//'#{q:session_name}'/session-1}"
printf 'detaches=%s\n' "$?"
`

	for tmux, want := range map[string]string{
		"exit 1":                "detaches=0\n",
		"printf 'one\\n'":       "detaches=1\n",
		"printf 'one\\ntwo\\n'": "detaches=0\n",
		"exit 0":                "detaches=1\n",
	} {
		w := newSSHWorld(t)
		w.stub("tmux", tmux+"\n")

		res := w.run(asks, nil)

		if res.stdout != want {
			t.Errorf("tmux doing %q: got %q, want %q (stderr %q)", tmux, res.stdout, want, res.stderr)
		}
	}
}

// ccy-claude over an environment file that passes -r and cannot be opened said PID 1 holds no
// token. A socket is such a file; it stands in for /proc/1/environ.
func TestCcyClaudeSaysItCouldNotReadNotThatThereIsNoToken(t *testing.T) {
	t.Parallel()

	script := fileText(t, filepath.Join(launcherDir(t), "..", "..", "..", "opt", "claude-yolo", "optional",
		"child-claude", "bin", "ccy-claude"))

	dir, err := os.MkdirTemp("", "cc")
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		if err := os.RemoveAll(dir); err != nil {
			t.Error(err)
		}
	})

	socket := filepath.Join(dir, "s")

	var listen net.ListenConfig

	listener, err := listen.Listen(t.Context(), "unix", socket)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		if err := listener.Close(); err != nil {
			t.Error(err)
		}
	})

	held := filepath.Join(dir, "environ")
	if err := rootfs.WriteFile(held, []byte("A=1\x00CLAUDE_CODE_OAUTH_TOKEN=stand-in\x00"), 0o600); err != nil {
		t.Fatal(err)
	}

	for name, c := range map[string]struct {
		environ, want, wantNot string
	}{
		"an environment that cannot be opened": {socket, "cannot read", "holds no"},
		"a token that is there":                {held, "child got stand-in", "holds no"},
	} {
		t.Run(name, func(t *testing.T) {
			w := newSSHWorld(t)
			w.stub("claude", `echo "child got ${CLAUDE_CODE_OAUTH_TOKEN:-nothing}"`+"\n")

			res := w.run(strings.ReplaceAll(script, "/proc/1/environ", c.environ),
				[]string{"CLAUDE_CODE_OAUTH_TOKEN=", "CCY_CHILD_CLAUDE_DEPTH=0", "CCY_CHILD_CLAUDE_MAX_DEPTH=1"})

			expectText(t, res.stdout+res.stderr, []string{c.want}, []string{c.wantNot})
		})
	}
}

// The DNS summary said "Added" whatever the adds answered.
func TestTheDNSSummaryNamesOnlyTheServersAdded(t *testing.T) {
	t.Parallel()

	const asks = `ensure_network_dns net-A
printf 'rc=%s\n' "$?"
`

	for name, c := range map[string]struct {
		update  string
		want    []string
		wantNot []string
	}{
		"every add fails": {"exit 125", []string{"Failed to add DNS server", "rc=0"}, []string{"Added DNS servers"}},
		"every add works": {"exit 0", []string{"Added DNS servers: ", "rc=0"}, []string{"Failed"}},
	} {
		t.Run(name, func(t *testing.T) {
			w := newSSHWorld(t)
			w.stub("podman", `case "$*" in
    *DNSEnabled*) echo true ;;
    *NetworkDNSServers*) echo null ;;
    "network update"*) `+c.update+` ;;
esac
`)

			res := w.run(networkProbeSetup+asks, nil)

			expectText(t, res.stdout+res.stderr, c.want, c.wantNot)
		})
	}
}
