package netpolicy

import (
	"context"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/seatwall"
)

const modelName = "api.anthropic.com"

// readerWorld is a host that resolves the model service, with the owner's list off: a reader's
// network is closed all the same.
func readerWorld(t *testing.T) *world {
	t.Helper()
	w := newWorld(t)
	w.exit = 75
	w.env[AllowVar] = "off"
	w.names[modelName] = []netip.Addr{netip.MustParseAddr("2607:6bc0::10"), netip.MustParseAddr("160.79.104.10")}
	w.env[secretName()] = "stand-in"
	declareSocket(w, socketFolder+"\n")
	return w
}

const socketFolder = "/srv/reader-socket"

// secretName is the variable a reader's secret is passed by.
func secretName() string {
	_, name := seatwall.ReaderArgs(socketFolder)
	return name
}

// declareSocket writes the checkout's reader file on the host.
func declareSocket(w *world, text string) {
	w.t.Helper()
	file := readerFile(w.home, w.dir)
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		w.t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(text), 0o600); err != nil {
		w.t.Fatal(err)
	}
}

func TestAReaderGetsItsSocketFolderAndItsSecretByName(t *testing.T) {
	w := readerWorld(t)
	w.run(75, readerArgs("podman")...)
	create := w.call("podman create")
	for _, want := range []string{socketFolder + ":" + seatwall.SocketMount + ":ro", secretName()} {
		if !slices.Contains(create.Args, want) {
			t.Errorf("the reader's create lacks %s: %s", want, create.Line())
		}
	}
	if strings.Contains(create.Line(), "stand-in") {
		t.Errorf("the secret's value is in the argument list")
	}
}

func TestNoOtherLaunchMountsTheReadersSocketFolder(t *testing.T) {
	for _, volume := range [][]string{
		{"-v", socketFolder + ":/x"},
		{"--volume=" + socketFolder + "/sub:/x:ro"},
		{"-v", "/srv:/x"},
		{"--mount", "type=bind,source=" + socketFolder + ",destination=/x"},
		{"--mount=type=bind,src=" + socketFolder + ",destination=/x"},
		{"-v=" + socketFolder + ":/x"},
		{"-v" + socketFolder + ":/x"},
		{"-itv", socketFolder + ":/x"},
		{"--volumes-from", "container-A"},
		{"--volumes-from=container-A"},
	} {
		w := newWorld(t)
		declareSocket(w, socketFolder+"\n")
		refused(t, w, volume)
	}
}

func TestARelativeMountOfTheSocketFolderIsRefused(t *testing.T) {
	for _, volume := range []func(rel string) []string{
		func(rel string) []string { return []string{"-v", rel + ":/x"} },
		func(rel string) []string { return []string{"--mount", "type=bind,source=" + rel + ",destination=/x"} },
	} {
		w := newWorld(t)
		declareSocket(w, socketFolder+"\n")
		rel, err := filepath.Rel(w.dir, socketFolder)
		if err != nil {
			t.Fatal(err)
		}
		refused(t, w, volume(rel))
	}
}

func TestALinkToTheSocketFolderIsRefused(t *testing.T) {
	w := newWorld(t)
	folder := t.TempDir()
	declareSocket(w, folder+"\n")
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(folder, link); err != nil {
		t.Fatal(err)
	}
	refused(t, w, []string{"-v", link + ":/x"})
}

func TestTheSocketFolderOfAnotherCheckoutIsRefused(t *testing.T) {
	w := newWorld(t)
	file := readerFile(w.home, "/srv/project-B")
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(socketFolder+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	refused(t, w, []string{"-v", socketFolder + ":/x"})
}

func TestOtherMountsStillStartBesideAReader(t *testing.T) {
	w := newWorld(t)
	declareSocket(w, socketFolder+"\n")
	w.run(0, launchArgs("podman", []string{"-v", "named:/x", "-v", "/srv/other:/y", "-v", "/data"}, "claude")...)
}

// refused checks that a worker's launch with the options starts nothing.
func refused(t *testing.T, w *world, volume []string) {
	t.Helper()
	if got := w.app(launchArgs("podman", volume, "claude")...).Run(context.Background()); got == 0 {
		t.Errorf("a worker's launch with %q was started", volume)
	}
	if len(w.lines()) != 0 {
		t.Errorf("the engine was called for %q: %v", volume, w.lines())
	}
}

func readerArgs(engine string) []string {
	return launchArgs(engine, []string{"--label", seatwall.ReaderLabel, "--network", "podman", "-v", "/home/x/project-B:/workspace:z"}, "claude")
}

func TestAReaderStartsUnderTheClosedNetwork(t *testing.T) {
	w := readerWorld(t)
	w.run(75, readerArgs("podman")...)
	create := w.call("podman create")
	for _, want := range []string{modelName + ":160.79.104.10", "CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC=1", "label=type:ccy_reader_t"} {
		if !slices.Contains(create.Args, want) {
			t.Errorf("the reader's create lacks %s: %s", want, create.Line())
		}
	}
	if promptOf(create) != "" || strings.Contains(create.Line(), ContextPath) {
		t.Errorf("a reader is given the policy context: %s", create.Line())
	}
	if rules := w.call("podman unshare nsenter -t 4242 -n nft -f -"); rules.Stdin == nil {
		t.Error("no ruleset was applied")
	}
	w.call("FG podman start --attach")
}

func TestAReaderThatCannotBeHeldDoesNotStart(t *testing.T) {
	for name, set := range map[string]func(*world) []string{
		"no nft": func(w *world) []string {
			w.noNft = true
			return readerArgs("podman")
		},
		"docker": func(*world) []string { return readerArgs("docker") },
		"no socket folder declared": func(w *world) []string {
			declareSocket(w, "\n")
			return readerArgs("podman")
		},
		"a socket folder that is not a plain absolute path": func(w *world) []string {
			declareSocket(w, "relative/folder\n")
			return readerArgs("podman")
		},
		"no secret in the host shell": func(w *world) []string {
			delete(w.env, secretName())
			return readerArgs("podman")
		},
		"the model name does not resolve": func(w *world) []string {
			delete(w.names, modelName)
			return readerArgs("podman")
		},
		"the model name resolves outside the published ranges": func(w *world) []string {
			w.names[modelName] = []netip.Addr{netip.MustParseAddr("198.51.100.5")}
			return readerArgs("podman")
		},
		"the host's network": func(*world) []string {
			return launchArgs("podman", []string{"--label", seatwall.ReaderLabel, "--network", "host"}, "claude")
		},
	} {
		t.Run(name, func(t *testing.T) {
			w := readerWorld(t)
			args := set(w)
			if got := w.app(args...).Run(context.Background()); got == 0 || got == 75 {
				t.Fatalf("the reader started (exit %d)", got)
			}
			if len(w.fake.Foregrounds()) != 0 || slices.ContainsFunc(w.lines(), func(l string) bool { return strings.HasPrefix(l, "podman create") }) {
				t.Errorf("a container was made: %v", w.lines())
			}
			if strings.Contains(w.stderr.String(), AllowVar+"=off") {
				t.Errorf("the refusal offers a way round: %s", w.stderr.String())
			}
		})
	}
}
