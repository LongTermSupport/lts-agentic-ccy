package seatwall_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/seatwall"
)

const (
	readerType   = "label=type:ccy_reader_t"
	socketVolume = "/home/x/sock:" + seatwall.SocketMount + ":ro"
)

// readerLaunch is run options as the launcher builds them for a reader: no bus, no key, no
// forge token.
func readerLaunch(extra ...string) []string {
	base := []string{
		"--label", seatwall.ReaderLabel, "--rm", "-it", "-w", "/workspace", "--network", "podman",
		"--name", "container-A",
		"-v", "/home/x/project-B:/workspace:z",
		"-v", "/tmp/cfg:/tmp/claude-config-import:ro,Z",
		"-v", socketVolume,
		"-e", "CLAUDE_CODE_OAUTH_TOKEN", "-e", "MAIL_ADAPTER_READER_TOKEN", "-e", "TERM=xterm",
	}
	return append(base, extra...)
}

func TestAReaderIsWalled(t *testing.T) {
	got, err := seatwall.Apply(readerLaunch("--security-opt", "label=disable"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"/home/x/project-B:/workspace:z,ro", socketVolume, "MAIL_ADAPTER_READER_TOKEN", "CCY_READONLY_SEAT=1", readerType} {
		if !slices.Contains(got, want) {
			t.Errorf("the reader launch lacks %s: %q", want, got)
		}
	}
	if slices.Contains(got, "label=disable") {
		t.Errorf("label=disable is still there: %q", got)
	}
}

func TestAReaderRefusesWhatItDoesNotList(t *testing.T) {
	walled, err := seatwall.Apply(readerLaunch())
	if err != nil {
		t.Fatal(err)
	}
	if verifyErr := seatwall.Verify(walled); verifyErr != nil {
		t.Fatalf("the walled launch itself is refused: %v", verifyErr)
	}
	cases := map[string][]string{
		"a writable socket folder":   {"-v", "/home/x/sock:" + seatwall.SocketMount},
		"a relabelled socket folder": {"-v", socketVolume + ",z"},
		"a private socket folder":    {"-v", socketVolume + ",Z"},
		"a bus seat directory":       {"-v", "/tmp/s:/run/teamchat/seats:rw,Z"},
		"a bus membership":           {"-v", "/tmp/c:/run/teamchat/membership:ro,Z"},
		"the bus variable":           {"-e", "TEAMCHAT_MEMBERSHIP=/run/teamchat/membership"},
		"a forge user":               {"-e", "GITHUB_USERNAME=user-C"},
		"a forge token":              {"-e", "GH_TOKEN"},
		"the secret with a value":    {"-e", "MAIL_ADAPTER_READER_TOKEN=x"},
		"another container type":     {"--security-opt", "label=type:spc_t"},
		"no SELinux":                 {"--security-opt", "label=disable"},
		"the liaison label":          {"--label", seatwall.Label},
	}
	for name, back := range cases {
		t.Run(name, func(t *testing.T) {
			if seatwall.Verify(append(slices.Clone(walled), back...)) == nil {
				t.Fatalf("a reader launch with %s is accepted", name)
			}
		})
	}
}

func TestAReaderWithoutItsTypeIsRefused(t *testing.T) {
	walled, err := seatwall.Apply(readerLaunch())
	if err != nil {
		t.Fatal(err)
	}
	at := slices.Index(walled, readerType)
	without := slices.Delete(slices.Clone(walled), at-1, at+1)
	if err := seatwall.Verify(without); err == nil || !strings.Contains(err.Error(), "ccy_reader_t") {
		t.Fatalf("a reader launch with no container type: %v", err)
	}
}

func TestALiaisonDoesNotGetTheReadersMounts(t *testing.T) {
	for _, extra := range [][]string{{"-v", socketVolume}, {"-e", "MAIL_ADAPTER_READER_TOKEN"}, {"--security-opt", readerType}} {
		walled, err := seatwall.Apply(liaison(launch()))
		if err != nil {
			t.Fatal(err)
		}
		if seatwall.Verify(append(walled, extra...)) == nil {
			t.Errorf("a liaison launch with %q is accepted", extra)
		}
	}
}
