package ccylaunch

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/rootfs"
)

// unansweringEngine lists STUB_NETWORKS and the running containers STUB_RUNNING, unless
// STUB_FAIL is set, when it answers nothing. Its network inspect fails as podman 4's does for a
// template naming .Containers.
const unansweringEngine = `#!/usr/bin/env bash
if [ -n "${STUB_FAIL:-}" ]; then echo "engine: the storage is locked" >&2; exit 125; fi
case "$1 $2" in
    "network ls") printf '%s\n' "${STUB_NETWORKS:-}" ;;
    "network inspect") echo "engine: can't evaluate field Containers" >&2; exit 125 ;;
    "ps --quiet") [ -z "${STUB_RUNNING:-}" ] || echo "$STUB_RUNNING" ;;
    *) echo "engine: not stubbed: $*" >&2; exit 125 ;;
esac
`

const networkProbeSetup = `source "$1/lib/common-pure.bash" || exit 90
source "$1/lib/session-registry.bash" || exit 91
source "$1/lib/network-policy.bash" || exit 92
source "$1/lib/network-management.bash" || exit 93
container_cmd() { podman "$@"; }
CONTAINER_ENGINE=podman
load_network_preference() { echo net-A; }
offer_compose_start() { echo "offered compose"; return 1; }
check_and_start_compose_services() { echo "services checked"; }
ccy_launch_unattended() { return 0; }
`

func newNetworkProbeWorld(t *testing.T) *sshWorld {
	t.Helper()

	w := newSSHWorld(t)
	if err := rootfs.WriteFile(filepath.Join(w.bin, "podman"), []byte(unansweringEngine), 0o700); err != nil {
		t.Fatal(err)
	}

	return w
}

// An engine that cannot answer for a network once read as an engine with no such network, or
// with nothing running on it (issue 250).
func TestNetworkProbesOfAnEngineThatCannotAnswerStop(t *testing.T) {
	t.Parallel()

	named := launcherPart(t, "# Handle network flags\n", "\nelif [[ \"$NO_NETWORK_MODE\" = true ]]; then")
	named = strings.TrimSuffix(named, "\nelif [[ \"$NO_NETWORK_MODE\" = true ]]; then") + "\nfi\n"
	saved := launcherPart(t, "    if ! PERSISTED_NETWORK=$(load_network_preference); then",
		"\n    # If no persisted network found")

	for name, asks := range map[string]string{
		"the running containers of a network": "network_has_running_containers net-A\n",
		"a network the config names":          "SPECIFIED_NETWORK=net-A\nNETWORK_FROM_CONFIG=true\n" + named,
		"a saved network":                     saved + "\n",
	} {
		t.Run(name, func(t *testing.T) {
			w := newNetworkProbeWorld(t)

			res := w.run(networkProbeSetup+asks+"echo carried-on\n", []string{"STUB_FAIL=1"})

			if res.code == 0 {
				t.Errorf("exit 0: %s%s", res.stdout, res.stderr)
			}

			expectText(t, res.stdout+res.stderr, []string{"the storage is locked"},
				[]string{"carried-on", "no longer exists", "offered compose"})
		})
	}
}

// podman 4's network inspect has no .Containers, so the running containers of a network are
// asked of ps, filtered by the network.
func TestNetworkRunningContainersDoNotNeedInspect(t *testing.T) {
	t.Parallel()

	const asks = "network_has_running_containers net-A\nprintf 'rc=%s\\n' \"$?\"\n"

	for running, want := range map[string]string{"0123abcd": "rc=0\n", "": "rc=1\n"} {
		w := newNetworkProbeWorld(t)

		res := w.run(networkProbeSetup+asks, []string{"STUB_RUNNING=" + running})

		expectText(t, res.stdout+res.stderr, []string{want}, []string{"can't evaluate"})
	}
}

// The expected network name is judged against the list its caller already holds: asked again
// inside a command substitution, a failure to list had no way out but "not created yet".
func TestNetworkExpectedNameIsJudgedAgainstTheListGiven(t *testing.T) {
	t.Parallel()

	const asks = `mkdir -p "$2/parent-x/project-y" && cd "$2/parent-x/project-y" || exit 94
get_expected_network_name "$(printf 'bridge\nproject-y-network\n')"
printf '\nrc=%s\n' "$?"
`

	w := newNetworkProbeWorld(t)

	res := w.run(networkProbeSetup+asks, []string{"STUB_FAIL=1"}, w.scratch)

	expectText(t, res.stdout, []string{"project-y-network\n\nrc=0\n"}, []string{"parent-x"})
}
