package releaseverify_test

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/releasemanifest"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/releaseverify"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/rootfs"
	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
)

func digest(data string) string {
	sum := sha256.Sum256([]byte(data))

	return hex.EncodeToString(sum[:])
}

func write(t *testing.T, path, data string) {
	t.Helper()

	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		t.Fatal(err)
	}

	if err := rootfs.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
}

func sshKeygen(t *testing.T, args ...string) {
	t.Helper()

	if out, err := exec.CommandContext(t.Context(), "ssh-keygen", args...).CombinedOutput(); err != nil {
		t.Fatalf("ssh-keygen %v: %v: %s", args, err, out)
	}
}

// newSigner makes a throwaway release key and the signers file that trusts it.
func newSigner(t *testing.T) (key, signers string) {
	t.Helper()
	dir := t.TempDir()
	key = filepath.Join(dir, "key")
	sshKeygen(t, "-q", "-t", "ed25519", "-N", "", "-f", key)

	public, err := rootfs.ReadFile(key + ".pub")
	if err != nil {
		t.Fatal(err)
	}

	signers = filepath.Join(dir, "signers")
	write(t, signers, "release "+string(public))

	return key, signers
}

func manifest() releasemanifest.Manifest {
	file := func(data string, class releasemanifest.Class, name string) releasemanifest.File {
		return releasemanifest.File{Path: "packed/" + name, SHA256: digest(data), Class: class, Name: name}
	}

	return releasemanifest.Manifest{
		Schema:  1,
		Version: "9.9.9",
		Commands: []releasemanifest.Command{
			{Asset: "tool", Name: "_tool", Class: releasemanifest.UserBin},
			{Asset: "extra", Name: "extra", Class: releasemanifest.UserBin, Optional: true},
			{Asset: "inside", Name: "inside", Class: releasemanifest.Image},
			{Asset: "gate", Name: "gate", Class: releasemanifest.Gate},
		},
		Files: []releasemanifest.File{
			file("launcher", releasemanifest.LauncherLib, "claude-yolo.bash"),
			file("library", releasemanifest.LauncherLib, "lib/a.bash"),
			file("cc", releasemanifest.CCLib, "cc"),
			file("docker", releasemanifest.ImageContext, "Dockerfile"),
			file("version", releasemanifest.None, "VERSION"),
		},
		Owned: []releasemanifest.Dir{{Class: releasemanifest.LauncherLib, Name: "lib"}},
	}
}

// release writes a signed release of m and a faithful install of it, and asks about both.
func release(t *testing.T, m releasemanifest.Manifest) releaseverify.Request {
	t.Helper()
	dir := t.TempDir()
	key, signers := newSigner(t)

	data, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}

	r := releaseverify.Request{
		Manifest: filepath.Join(dir, "ccy-manifest.json"),
		Sums:     filepath.Join(dir, "sha256sums.txt"),
		Signers:  signers,
		Arch:     "arm64",
		Dirs: map[releasemanifest.Class]string{
			releasemanifest.UserBin:      filepath.Join(dir, "bin"),
			releasemanifest.LauncherLib:  filepath.Join(dir, "launcher"),
			releasemanifest.CCLib:        filepath.Join(dir, "cc"),
			releasemanifest.ImageContext: filepath.Join(dir, "context"),
		},
	}
	r.Signature = r.Sums + ".sig"

	write(t, r.Manifest, string(data))

	sums := fmt.Sprintf("%s  ccy-manifest.json\n%s  tool-linux-arm64\n%s  tool-linux-amd64\n%s  extra-linux-arm64\n%s  extra-linux-amd64\n",
		digest(string(data)), digest("tool arm64"), digest("tool amd64"), digest("extra arm64"), digest("extra amd64"))
	write(t, r.Sums, sums)
	sshKeygen(t, "-q", "-Y", "sign", "-f", key, "-n", "file", r.Sums)

	write(t, installed(r, releasemanifest.UserBin, "_tool"), "tool arm64")
	write(t, installed(r, releasemanifest.UserBin, "extra"), "extra arm64")
	write(t, installed(r, releasemanifest.LauncherLib, "claude-yolo.bash"), "launcher")
	write(t, installed(r, releasemanifest.LauncherLib, "lib/a.bash"), "library")
	write(t, installed(r, releasemanifest.CCLib, "cc"), "cc")
	write(t, installed(r, releasemanifest.ImageContext, "Dockerfile"), "docker")

	return r
}

func installed(r releaseverify.Request, class releasemanifest.Class, name string) string {
	return filepath.Join(r.Dirs[class], name)
}

func remove(t *testing.T, path string) {
	t.Helper()

	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
}

func verify(t *testing.T, r releaseverify.Request) (releaseverify.Report, error) {
	t.Helper()

	return releaseverify.Verify(t.Context(), execx.OS{}, r)
}

func TestAFaithfulInstallPasses(t *testing.T) {
	r := release(t, manifest())
	// A shared directory may hold other files.
	write(t, installed(r, releasemanifest.UserBin, "theirs"), "x")
	write(t, installed(r, releasemanifest.LauncherLib, "theirs"), "x")

	report, err := verify(t, r)
	if err != nil || len(report.Differences) != 0 {
		t.Fatalf("differences %q, error %v, want none", report.Differences, err)
	}

	if report.Version != "9.9.9" || report.Checked != 6 {
		t.Errorf("checked %d of %q, want 6 of 9.9.9", report.Checked, report.Version)
	}
}

func TestAnOptionalCommandMayBeAbsent(t *testing.T) {
	r := release(t, manifest())
	remove(t, installed(r, releasemanifest.UserBin, "extra"))

	report, err := verify(t, r)
	if err != nil || len(report.Differences) != 0 {
		t.Fatalf("differences %q, error %v, want none", report.Differences, err)
	}
}

func TestADifferenceIsReported(t *testing.T) {
	for name, tc := range map[string]struct {
		change func(*testing.T, releaseverify.Request)
		want   string
	}{
		"an altered file": {
			func(t *testing.T, r releaseverify.Request) {
				t.Helper()
				write(t, installed(r, releasemanifest.CCLib, "cc"), "other")
			}, "differs",
		},
		"an altered command": {
			func(t *testing.T, r releaseverify.Request) {
				t.Helper()
				write(t, installed(r, releasemanifest.UserBin, "_tool"), "tool amd64")
			}, "differs",
		},
		"an altered optional command": {
			func(t *testing.T, r releaseverify.Request) {
				t.Helper()
				write(t, installed(r, releasemanifest.UserBin, "extra"), "other")
			}, "differs",
		},
		"a missing file": {
			func(t *testing.T, r releaseverify.Request) {
				t.Helper()
				remove(t, installed(r, releasemanifest.ImageContext, "Dockerfile"))
			}, "missing",
		},
		"an extra file in an owned directory": {
			func(t *testing.T, r releaseverify.Request) {
				t.Helper()
				write(t, installed(r, releasemanifest.LauncherLib, "lib/more/b.bash"), "x")
			}, "not part of the release",
		},
		"a directory where a file belongs": {
			func(t *testing.T, r releaseverify.Request) {
				t.Helper()
				remove(t, installed(r, releasemanifest.CCLib, "cc"))
				write(t, installed(r, releasemanifest.CCLib, "cc/inner"), "cc")
			}, "not a regular file",
		},
		"an optional command that is a link to nothing": {
			func(t *testing.T, r releaseverify.Request) {
				t.Helper()
				remove(t, installed(r, releasemanifest.UserBin, "extra"))
				link(t, filepath.Join(t.TempDir(), "none"), installed(r, releasemanifest.UserBin, "extra"))
			}, "link to nothing",
		},
		"an owned directory that is a link to nothing": {
			func(t *testing.T, r releaseverify.Request) {
				t.Helper()
				remove(t, installed(r, releasemanifest.LauncherLib, "lib/a.bash"))
				remove(t, installed(r, releasemanifest.LauncherLib, "lib"))
				link(t, filepath.Join(t.TempDir(), "none"), installed(r, releasemanifest.LauncherLib, "lib"))
			}, "missing",
		},
		// A file's name cannot add a line to the report.
		"a name holding a newline": {
			func(t *testing.T, r releaseverify.Request) {
				t.Helper()
				write(t, installed(r, releasemanifest.LauncherLib, "lib/a\nb"), "x")
			}, `a\nb`,
		},
	} {
		t.Run(name, func(t *testing.T) {
			r := release(t, manifest())
			tc.change(t, r)

			report, err := verify(t, r)
			if err != nil {
				t.Fatal(err)
			}

			if len(report.Differences) != 1 || !strings.Contains(report.Differences[0], tc.want) ||
				strings.Contains(report.Differences[0], "\n") {
				t.Errorf("differences %q, want one saying %q", report.Differences, tc.want)
			}
		})
	}
}

func link(t *testing.T, target, path string) {
	t.Helper()

	if err := os.Symlink(target, path); err != nil {
		t.Fatal(err)
	}
}

func passes(t *testing.T, r releaseverify.Request) {
	t.Helper()

	report, err := verify(t, r)
	if err != nil || len(report.Differences) != 0 {
		t.Fatalf("differences %q, error %v, want none", report.Differences, err)
	}
}

// Content is what is compared, so a link to a matching file is a faithful entry.
func TestALinkToAMatchingFilePasses(t *testing.T) {
	r := release(t, manifest())
	elsewhere := filepath.Join(t.TempDir(), "cc")
	write(t, elsewhere, "cc")
	remove(t, installed(r, releasemanifest.CCLib, "cc"))
	link(t, elsewhere, installed(r, releasemanifest.CCLib, "cc"))

	passes(t, r)
}

func TestAnOwnedDirectoryThatIsALinkIsReadThrough(t *testing.T) {
	r := release(t, manifest())
	elsewhere := t.TempDir()
	write(t, filepath.Join(elsewhere, "a.bash"), "library")
	write(t, filepath.Join(elsewhere, "more.bash"), "x")
	remove(t, installed(r, releasemanifest.LauncherLib, "lib/a.bash"))
	remove(t, installed(r, releasemanifest.LauncherLib, "lib"))
	link(t, elsewhere, installed(r, releasemanifest.LauncherLib, "lib"))

	report, err := verify(t, r)
	if err != nil || len(report.Differences) != 1 || !strings.Contains(report.Differences[0], "more.bash") {
		t.Fatalf("differences %q, error %v, want the extra file", report.Differences, err)
	}
}

func TestTheArchitectureChoosesTheAsset(t *testing.T) {
	r := release(t, manifest())
	r.Arch = "amd64"
	write(t, installed(r, releasemanifest.UserBin, "_tool"), "tool amd64")
	write(t, installed(r, releasemanifest.UserBin, "extra"), "extra amd64")

	passes(t, r)
}

// A command class a host does not install is compared only when its directory is given.
func TestAGateCommandIsComparedWhenItsDirectoryIsGiven(t *testing.T) {
	r := release(t, manifest())
	r.Dirs[releasemanifest.Gate] = t.TempDir()

	if _, err := verify(t, r); err == nil || !strings.Contains(err.Error(), "gate-linux-arm64") {
		t.Errorf("error %v, want the asset the checksums do not list", err)
	}
}

func TestARefusal(t *testing.T) {
	for name, tc := range map[string]struct {
		manifest func(*releasemanifest.Manifest)
		change   func(*testing.T, *releaseverify.Request)
		want     string
	}{
		"checksums altered after signing": {
			change: func(t *testing.T, r *releaseverify.Request) {
				t.Helper()
				write(t, r.Sums, digest("x")+"  ccy-manifest.json\n")
			}, want: "signature",
		},
		"a signer the caller does not hold": {
			change: func(t *testing.T, r *releaseverify.Request) {
				t.Helper()
				_, r.Signers = newSigner(t)
			}, want: "signature",
		},
		"an altered manifest": {
			change: func(t *testing.T, r *releaseverify.Request) {
				t.Helper()
				write(t, r.Manifest, "{}")
			}, want: "ccy-manifest.json",
		},
		"a manifest that is not the signed one": {
			change: func(t *testing.T, r *releaseverify.Request) {
				t.Helper()
				m := manifest()
				m.Files[2].SHA256 = digest("other")

				data, err := json.Marshal(m)
				if err != nil {
					t.Fatal(err)
				}

				write(t, r.Manifest, string(data))
				write(t, installed(*r, releasemanifest.CCLib, "cc"), "other")
			}, want: "is not the",
		},
		"a file of an unknown class": {
			manifest: func(m *releasemanifest.Manifest) { m.Files[4].Class = "new-class" }, want: "new-class",
		},
		"a command of an unknown class": {
			manifest: func(m *releasemanifest.Manifest) { m.Commands[2].Class = "new-class" }, want: "new-class",
		},
		"an owned directory of an unknown class": {
			manifest: func(m *releasemanifest.Manifest) {
				m.Owned = append(m.Owned, releasemanifest.Dir{Class: "new-class", Name: "x"})
			}, want: "new-class",
		},
		// Every entry compared may be absent, and none is there.
		"nothing present": {
			manifest: func(m *releasemanifest.Manifest) {
				m.Commands, m.Files = m.Commands[1:3], m.Files[4:]
			},
			change: func(t *testing.T, r *releaseverify.Request) {
				t.Helper()
				remove(t, installed(*r, releasemanifest.UserBin, "extra"))
				r.Dirs = map[releasemanifest.Class]string{releasemanifest.UserBin: r.Dirs[releasemanifest.UserBin]}
			}, want: "nothing was compared",
		},
		"a manifest that lists no commands": {
			manifest: func(m *releasemanifest.Manifest) { m.Commands = nil }, want: "no commands",
		},
		"a manifest that names no owned directory": {
			manifest: func(m *releasemanifest.Manifest) { m.Owned = nil }, want: "no owned",
		},
		"an owned directory that leaves its class": {
			manifest: func(m *releasemanifest.Manifest) { m.Owned[0].Name = "../x" }, want: "../x",
		},
		"a directory the release installs nothing in": {
			manifest: func(m *releasemanifest.Manifest) { m.Commands = m.Commands[:3] },
			change: func(t *testing.T, r *releaseverify.Request) {
				t.Helper()
				r.Dirs[releasemanifest.Gate] = t.TempDir()
			}, want: "nothing of class gate",
		},
		"nothing to compare": {
			manifest: func(m *releasemanifest.Manifest) {
				m.Commands, m.Files = m.Commands[2:3], m.Files[4:]
			},
			change: func(_ *testing.T, r *releaseverify.Request) {
				r.Dirs = map[releasemanifest.Class]string{}
			}, want: "nothing to compare",
		},
		"a format this does not know": {
			manifest: func(m *releasemanifest.Manifest) { m.Schema = 2 }, want: "schema",
		},
		"a manifest that lists no files": {
			manifest: func(m *releasemanifest.Manifest) { m.Files = nil }, want: "no files",
		},
		"a name that leaves its directory": {
			manifest: func(m *releasemanifest.Manifest) { m.Files[0].Name = "../x" }, want: "../x",
		},
		"a class with no directory": {
			change: func(_ *testing.T, r *releaseverify.Request) {
				delete(r.Dirs, releasemanifest.CCLib)
			}, want: "cc-lib",
		},
		"a directory for a class never compared": {
			change: func(_ *testing.T, r *releaseverify.Request) {
				r.Dirs[releasemanifest.Image] = "x"
			}, want: "image",
		},
		"an unknown architecture": {
			change: func(_ *testing.T, r *releaseverify.Request) { r.Arch = "mips" }, want: "mips",
		},
	} {
		t.Run(name, func(t *testing.T) {
			m := manifest()
			if tc.manifest != nil {
				tc.manifest(&m)
			}

			r := release(t, m)
			if tc.change != nil {
				tc.change(t, &r)
			}

			if _, err := verify(t, r); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("error %v, want one saying %q", err, tc.want)
			}
		})
	}
}
