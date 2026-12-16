package seatwall_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/seatwall"
)

// launch is run options as the launcher builds them for a worker: the checkout mount with the
// relabel option, a config import, the ssh key and agent mounts, the restore askpass, and the
// credentials passed by name or value.
func launch(extra ...string) []string {
	base := []string{
		"--rm", "--cgroup-parent", "agents.slice", "--pids-limit", "16384", "--memory", "8192m",
		"--memory-reservation", "6144m", "--pull=never", "-it", "-w", "/workspace", "--network", "podman",
		"--label", "ccy=true", "--stop-timeout", "20",
		"-v", "/run/user/1000/teamchat/s1:/run/teamchat/seats:rw,Z",
		"-v", "/run/user/1000/teamchat/c1:/run/teamchat/membership:ro,Z",
		"-e", "TEAMCHAT_MEMBERSHIP=/run/teamchat/membership", "-e", "CCY_CACHE_LIMIT_MIB=1024", "-e", "TERM=xterm",
		"--name", "container-A",
		"-v", "/home/x/project-B:/workspace:z",
		"-v", "/tmp/cfg:/tmp/claude-config-import:ro,Z",
		"-v", "/tmp/stage:/root/.ssh/ccy-keys:ro,Z",
		"-v", "/run/user/1000/agent.sock:/run/ccy/ssh-agent",
		"-v", "/tmp/ask:/run/ccy/restore-askpass:ro",
		"-e", "SSH_AUTH_SOCK=/run/ccy/ssh-agent",
		"-e", "GH_TOKEN",
		"-e", "CLAUDE_CODE_OAUTH_TOKEN",
		"-e", "GITHUB_USERNAME=user-C",
	}
	return append(base, extra...)
}

func liaison(opts []string) []string {
	return append([]string{"--label", seatwall.Label}, opts...)
}

func TestAWorkersLaunchIsLeftAlone(t *testing.T) {
	opts := launch()
	got, err := seatwall.Apply(opts)
	if err != nil {
		t.Fatalf("a launch with no liaison label is refused: %v", err)
	}
	if !slices.Equal(got, opts) {
		t.Fatalf("a worker's launch changed:\n got %q\nwant %q", got, opts)
	}
}

func TestALiaisonCheckoutIsMountedReadOnly(t *testing.T) {
	got, err := seatwall.Apply(liaison(launch()))
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(got, "/home/x/project-B:/workspace:z,ro") {
		t.Fatalf("the checkout mount is not read-only with its relabel kept: %q", got)
	}
}

func TestALiaisonHoldsNoCredentialNorKeyNorAgent(t *testing.T) {
	got, err := seatwall.Apply(liaison(launch()))
	if err != nil {
		t.Fatal(err)
	}
	text := strings.Join(got, " ")
	for _, gone := range []string{"GH_TOKEN", "SSH_AUTH_SOCK", "/root/.ssh", "/run/ccy/ssh-agent", "restore-askpass"} {
		if strings.Contains(text, gone) {
			t.Errorf("%s is still in a liaison launch: %q", gone, got)
		}
	}
	for _, kept := range []string{"CLAUDE_CODE_OAUTH_TOKEN", "GITHUB_USERNAME=user-C", "/tmp/claude-config-import"} {
		if !strings.Contains(text, kept) {
			t.Errorf("%s was removed from a liaison launch, which it needs: %q", kept, got)
		}
	}
}

func TestEachItemPutBackIsRefused(t *testing.T) {
	cases := map[string][]string{
		"a read-write checkout":       {"-v", "/home/x/project-B:/workspace"},
		"an explicit rw checkout":     {"-v", "/home/x/project-B:/workspace:rw"},
		"a joined volume":             {"--volume=/home/x/project-B:/workspace:z"},
		"a short joined volume":       {"-v/home/x/project-B:/workspace"},
		"a read-write bind mount":     {"--mount", "type=bind,source=/home/x/project-B,destination=/workspace"},
		"GH_TOKEN by name":            {"-e", "GH_TOKEN"},
		"GH_TOKEN with a value":       {"--env", "GH_TOKEN=x"},
		"a joined env":                {"-eGITHUB_TOKEN"},
		"GITHUB_TOKEN":                {"-e", "GITHUB_TOKEN"},
		"an enterprise token":         {"-e", "GH_ENTERPRISE_TOKEN"},
		"the ssh agent variable":      {"-e", "SSH_AUTH_SOCK=/run/ccy/ssh-agent"},
		"the key paths variable":      {"-e", "SSH_KEY_PATHS=/root/.ssh/id"},
		"an askpass variable":         {"-e", "GIT_ASKPASS=/x"},
		"the ssh key mount":           {"-v", "/tmp/stage:/root/.ssh/ccy-keys:ro,Z"},
		"the agent socket mount":      {"-v", "/run/user/1000/agent.sock:/run/ccy/ssh-agent"},
		"the restore askpass mount":   {"-v", "/tmp/ask:/run/ccy/restore-askpass:ro"},
		"the engine socket":           {"-v", "/run/user/1000/podman/podman.sock:/run/podman.sock"},
		"the docker socket":           {"-v", "/var/run/docker.sock:/var/run/docker.sock"},
		"an env file":                 {"--env-file", "/tmp/env"},
		"a privileged container":      {"--privileged"},
		"a second read-write mount":   {"--mount=type=bind,src=/a,dst=/workspace,rw"},
		"a read-write mount of a sub": {"-v", "/a:/workspace/sub"},
		// The review's findings: paths the engine cleans, the checkout under another name,
		// credentials under another destination, shapes the parser could misread, and options
		// the launcher never emits.
		"a doubled slash":              {"-v", "/a:/" + "/workspace/.git"},
		"a dot-dot path":               {"-v", "/a:/tmp/../workspace/x"},
		"a dot in the key path":        {"-v", "/a:/root/./.ssh/k:ro"},
		"the checkout read-write":      {"-v", "/home/x/project-B:/elsewhere"},
		"a key under another name":     {"-v", "/home/x/.ssh:/keys:ro"},
		"the git directory":            {"-v", "/home/x/project-B/.git:/g"},
		"an empty-named env":           {"-e=GH_TOKEN"},
		"a joined equals env":          {"--env=NPM_TOKEN=x"},
		"an unlisted token variable":   {"-e", "NPM_TOKEN"},
		"a provider key":               {"-e", "OPENROUTER_API_KEY"},
		"a short cluster hiding mount": {"-itv", "/a:/workspace"},
		"volumes from another":         {"--volumes-from", "container-X"},
		"the host environment":         {"--env-host"},
		"a secret":                     {"--secret", "k"},
		"the host pid namespace":       {"--pid=host"},
		"a capability":                 {"--cap-add", "SYS_ADMIN"},
		"a device":                     {"--device", "/dev/dri"},
		"a label-disabled selinux":     {"--security-opt", "label=disable"},
		"a user namespace":             {"--userns=host"},
		"a tmpfs":                      {"--tmpfs", "/workspace/.claude"},
		"a stray argument":             {"stray"},
		"a named volume":               {"-v", "vol:/run/teamchat/seats"},
		"a relative source":            {"-v", "./x:/run/teamchat/seats"},
		"another mode value":           {"-e", "CCY_READONLY_SEAT=0"},
	}
	walled, err := seatwall.Apply(liaison(launch()))
	if err != nil {
		t.Fatal(err)
	}
	if verifyErr := seatwall.Verify(walled); verifyErr != nil {
		t.Fatalf("the walled launch itself is refused: %v", verifyErr)
	}
	for name, back := range cases {
		t.Run(name, func(t *testing.T) {
			if refused := seatwall.Verify(append(slices.Clone(walled), back...)); refused == nil {
				t.Fatalf("a liaison launch with %s put back is accepted", name)
			}
		})
	}
}

// The image's read-only-seat mode (no token, state beside the checkout) is named by a variable the
// wall adds; a launch of a liaison without it would fail to start, so it is refused.
func TestTheWallNamesTheReadOnlyModeToTheImage(t *testing.T) {
	got, err := seatwall.Apply(liaison(launch()))
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(got, "CCY_READONLY_SEAT=1") {
		t.Fatalf("the mode variable is not in the liaison launch: %q", got)
	}
	at := slices.Index(got, "CCY_READONLY_SEAT=1")
	without := slices.Delete(slices.Clone(got), at-1, at+1)
	if err := seatwall.Verify(without); err == nil || !strings.Contains(err.Error(), "CCY_READONLY_SEAT") {
		t.Fatalf("a launch with no mode variable is refused for another reason: %v", err)
	}
	if seatwall.Verify(without) == nil {
		t.Fatal("a liaison launch with no mode variable is accepted")
	}
}

// A liaison needs no display, no GPU and no project env copy, and the launcher adds all of them
// on a desktop host, so a launch must not be refused for them: they are removed (issue 203's
// second review).
func TestTheDesktopItemsAreRemovedFromALiaisonLaunch(t *testing.T) {
	desktop := launch(
		"-v", "/run/user/1000/wayland-0:/run/user/1000/wayland-0:ro",
		"-e", "WAYLAND_DISPLAY=wayland-0", "-e", "XDG_RUNTIME_DIR=/run/user/1000", "-e", "DISPLAY=:0",
		"-v", "/tmp/.X11-unix:/tmp/.X11-unix:ro", "--device", "/dev/dri:/dev/dri",
		"-v", "/tmp/copy:/workspace/.claude/ccy/ccy.env.local:ro,Z",
		"--security-opt", "label=disable",
	)
	got, err := seatwall.Apply(liaison(desktop))
	if err != nil {
		t.Fatalf("a desktop host's liaison launch is refused: %v", err)
	}
	text := strings.Join(got, " ")
	for _, gone := range []string{"wayland", "X11", "XDG_RUNTIME_DIR", "DISPLAY", "/dev/dri", "ccy.env.local", "label=disable"} {
		if strings.Contains(text, gone) {
			t.Errorf("%s is still in a liaison launch: %q", gone, got)
		}
	}
}

func TestAnotherSecurityOptionStillRefusesTheLaunch(t *testing.T) {
	if _, err := seatwall.Apply(liaison(launch("--security-opt", "seccomp=unconfined"))); err == nil {
		t.Fatal("a security option the launcher does not emit for a seat is accepted")
	}
}

func TestABindMountOfTheCheckoutTheWallCannotRewriteRefusesTheLaunch(t *testing.T) {
	bind := launch("--mount", "type=bind,source=/a,destination=/workspace")
	if _, err := seatwall.Apply(liaison(bind)); err == nil {
		t.Fatal("a launch with a bind mount of the checkout the wall cannot make read-only starts")
	}
}

func TestTheLabelIsFoundInBothForms(t *testing.T) {
	for _, form := range [][]string{{"--label", seatwall.Label}, {"--label=" + seatwall.Label}} {
		got, err := seatwall.Apply(append(slices.Clone(form), launch()...))
		if err != nil {
			t.Fatalf("%q: %v", form, err)
		}
		if slices.Contains(got, "GH_TOKEN") {
			t.Errorf("the label %q did not make the launch a liaison's", form)
		}
	}
}
