package releasetag

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/modroot"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/rootfs"
	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
)

const tagName = "v1.0.0"

// command runs one program in dir and returns its trimmed output; a failure ends the test.
func command(t *testing.T, dir, name string, args ...string) string {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), name, args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%s %v: %v: %s", name, args, err, out)
	}
	return strings.TrimSpace(string(out))
}

// newKey makes a throwaway signing key and returns its file.
func newKey(t *testing.T) string {
	t.Helper()
	key := filepath.Join(t.TempDir(), "key")
	command(t, "", "ssh-keygen", "-q", "-t", "ed25519", "-N", "", "-f", key)
	return key
}

// publicLine is the "<type> <blob>" of a key's public half.
func publicLine(t *testing.T, key string) string {
	t.Helper()
	pub, err := rootfs.ReadFile(key + ".pub")
	if err != nil {
		t.Fatal(err)
	}
	fields := strings.Fields(string(pub))
	return fields[0] + " " + fields[1]
}

type release struct {
	origin, checkout, commit, key string
}

// newRelease is an origin with one commit, a checkout of it, and a signers file trusting one
// throwaway key. No git setting of the machine's reaches it.
func newRelease(t *testing.T) release {
	t.Helper()
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	for _, name := range []string{"GIT_AUTHOR_NAME", "GIT_COMMITTER_NAME"} {
		t.Setenv(name, "test")
	}
	for _, name := range []string{"GIT_AUTHOR_EMAIL", "GIT_COMMITTER_EMAIL"} {
		t.Setenv(name, "test@example.invalid")
	}
	r := release{origin: t.TempDir(), checkout: filepath.Join(t.TempDir(), "checkout"), key: newKey(t)}
	command(t, r.origin, "git", "init", "-q", "-b", "main")
	r.trust(t, publicLine(t, r.key))
	r.commit = command(t, r.origin, "git", "rev-parse", "HEAD")
	command(t, "", "git", "clone", "-q", r.origin, r.checkout)
	return r
}

// trust commits to origin's main a signers file listing the keys, each a "<type> <blob>".
func (r release) trust(t *testing.T, keys ...string) {
	t.Helper()
	var text strings.Builder
	for _, key := range keys {
		text.WriteString("release-tag namespaces=\"git\" " + key + "\n")
	}
	if err := os.WriteFile(filepath.Join(r.origin, "release-tag-signers"), []byte(text.String()), 0o600); err != nil {
		t.Fatal(err)
	}
	command(t, r.origin, "git", "add", "release-tag-signers")
	command(t, r.origin, "git", "commit", "-q", "-m", "signers")
}

// The signers that count are those main holds now, not those of the older commit a tag is on.
func TestAKeyRemovedOnMainFailsATagOfAnOlderCommit(t *testing.T) {
	r := newRelease(t)
	r.signedTag(t, r.key, tagName)
	r.trust(t, publicLine(t, newKey(t)))
	err := r.verify(t, r.commit)
	if err == nil || !strings.Contains(err.Error(), "No principal matched") {
		t.Fatalf("want a refusal of the removed key, got %v", err)
	}
}

func (r release) signedTag(t *testing.T, key, name string) {
	t.Helper()
	command(t, r.origin, "git", "-c", "gpg.format=ssh", "-c", "user.signingkey="+key, "tag", "-s", "-m", "release", name)
}

// verify runs Verify on the tag tagName, as of commit.
func (r release) verify(t *testing.T, commit string) error {
	t.Helper()
	return Verify(t.Context(), execx.OS{}, r.checkout, tagName, commit, "main")
}

func TestATagSignedByAListedKeyPasses(t *testing.T) {
	r := newRelease(t)
	r.signedTag(t, r.key, tagName)
	if err := r.verify(t, r.commit); err != nil {
		t.Fatal(err)
	}
}

// actions/checkout may leave the tag's ref pointing straight at the commit, without the signed
// tag object: what is verified is the tag origin holds.
func TestTheTagIsReadFromOriginNotFromTheCheckout(t *testing.T) {
	r := newRelease(t)
	r.signedTag(t, r.key, tagName)
	command(t, r.checkout, "git", "tag", tagName, r.commit)
	if err := r.verify(t, r.commit); err != nil {
		t.Fatal(err)
	}
}

func TestATagThatDoesNotVerifyFails(t *testing.T) {
	for _, c := range []struct {
		name string
		make func(t *testing.T, r release)
		want string
	}{
		{"signed by another key", func(t *testing.T, r release) {
			t.Helper()
			r.signedTag(t, newKey(t), tagName)
		}, "No principal matched"},
		{"not signed", func(t *testing.T, r release) {
			t.Helper()
			command(t, r.origin, "git", "tag", "-a", "-m", "release", tagName)
		}, "no SSH signature"},
		{"lightweight", func(t *testing.T, r release) {
			t.Helper()
			command(t, r.origin, "git", "tag", tagName)
		}, "not an annotated tag"},
		{"a signed tag pushed again under another name", func(t *testing.T, r release) {
			t.Helper()
			r.signedTag(t, r.key, "v0.9.0")
			command(t, r.origin, "git", "update-ref", "refs/tags/"+tagName, "refs/tags/v0.9.0")
		}, "names itself"},
		{"no such tag", func(*testing.T, release) {}, "fetch"},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := newRelease(t)
			c.make(t, r)
			err := r.verify(t, r.commit)
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("want %q, got %v", c.want, err)
			}
		})
	}
}

func TestATagOfAnotherCommitThanTheReleasedOneFails(t *testing.T) {
	r := newRelease(t)
	r.signedTag(t, r.key, tagName)
	err := r.verify(t, strings.Repeat("0", len(r.commit)))
	if err == nil || !strings.Contains(err.Error(), "not of the released commit") {
		t.Fatalf("want a refusal of another commit, got %v", err)
	}
}

func TestAMainWithoutASignersFileFails(t *testing.T) {
	r := newRelease(t)
	r.signedTag(t, r.key, tagName)
	command(t, r.origin, "git", "rm", "-q", "release-tag-signers")
	command(t, r.origin, "git", "commit", "-q", "-m", "no signers")
	err := r.verify(t, r.commit)
	if err == nil || !strings.Contains(err.Error(), "read release-tag-signers") {
		t.Fatalf("want a refusal for the missing signers file, got %v", err)
	}
}

// The committed signers file trusts one key for release tags, with no comment, and it is not the
// key that signs checksums. A new key is a reviewed change to the file and to this count.
func TestTheRepositoryTrustsOneTagKeyApartFromTheChecksumKey(t *testing.T) {
	root := modroot.Dir(t)
	read := func(name string) []string {
		text, err := rootfs.ReadFile(filepath.Join(root, name))
		if err != nil {
			t.Fatal(err)
		}
		return strings.Split(strings.TrimRight(string(text), "\n"), "\n")
	}
	lines := read("release-tag-signers")
	if len(lines) != 1 {
		t.Fatalf("release-tag-signers holds %d lines, want 1", len(lines))
	}
	fields := strings.Fields(lines[0])
	if len(fields) != 4 || fields[0] != "release-tag" || fields[1] != `namespaces="git"` || fields[2] != "ssh-ed25519" {
		t.Fatalf("want `release-tag namespaces=\"git\" ssh-ed25519 <key>`, got %q", lines[0])
	}
	for _, line := range read("release-signers") {
		if strings.Contains(line, fields[3]) {
			t.Error("the tag key is also trusted for checksums")
		}
	}
}
