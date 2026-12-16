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
