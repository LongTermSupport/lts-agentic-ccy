package sshalias

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
)

const home = "/home/dev"

// config is what `ssh -G` prints for an alias: lower-cased keys, the identity files as written.
func config(hostname, port string, identities ...string) execx.Result {
	var out strings.Builder
	out.WriteString("user git\nhostname " + hostname + "\n")
	if port != "" {
		out.WriteString("port " + port + "\n")
	}
	for _, id := range identities {
		out.WriteString("identityfile " + id + "\n")
	}
	return execx.Result{Stdout: []byte(out.String())}
}

type rig struct {
	fake  *execx.Fake
	files map[string]bool
	// unreadable are the paths a look at fails for a reason that is not their absence.
	unreadable map[string]error
}

const (
	baseline   = "ccy-no-such-alias.invalid"
	defaultOne = "~/.ssh/dflt_one"
	defaultTwo = "~/.ssh/dflt_two"
)

func newRig() *rig {
	r := &rig{fake: &execx.Fake{}, files: map[string]bool{}, unreadable: map[string]error{}}
	r.fake.On([]string{"ssh", "-G", "--", baseline}, config(baseline, "22", defaultOne, defaultTwo))
	return r
}

func (r *rig) resolver() Resolver {
	return Resolver{Run: r.fake, Home: home, Exists: func(p string) (bool, error) { return r.files[p], r.unreadable[p] }}
}

// A key the resolver cannot look at is not a key that is absent (issue 212): the alias is
// refused naming the path, rather than resolving to a later key or to none.
func TestAKeyThatCannotBeLookedAtIsAnErrorNamingItNotAnAbsentKey(t *testing.T) {
	r := newRig()
	r.fake.On([]string{"ssh", "-G", "--", "deploy-c"}, config("github.com", "22", "~/.ssh/locked", "~/.ssh/later"))
	r.files[home+"/.ssh/later"] = true
	cause := errors.New("permission denied")
	r.unreadable[home+"/.ssh/locked"] = cause

	_, err := r.resolver().Resolve(context.Background(), "deploy-c")
	if !errors.Is(err, cause) || !strings.Contains(err.Error(), home+"/.ssh/locked") {
		t.Fatalf("want the look's error naming the key path, got %v", err)
	}
}

func TestAnAliasBoundToGitHubResolvesToItsFirstKeyThatExists(t *testing.T) {
	r := newRig()
	r.fake.On([]string{"ssh", "-G", "--", "deploy-a"}, config("github.com", "22", "~/.ssh/gone", "~/.ssh/deploy_a", "~/.ssh/later"))
	r.files[home+"/.ssh/deploy_a"] = true
	r.files[home+"/.ssh/later"] = true
	got, err := r.resolver().Resolve(context.Background(), "deploy-a")
	if err != nil {
		t.Fatal(err)
	}
	want := Resolved{Host: "deploy-a", Hostname: "github.com", Port: "22", Key: home + "/.ssh/deploy_a"}
	if got != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestAnAbsoluteIdentityFileIsTakenAsItIsAndAMissingPortIsTwentyTwo(t *testing.T) {
	r := newRig()
	r.fake.On([]string{"ssh", "-G", "--", "deploy-b"}, config("ssh.github.com", "", "/keys/b"))
	r.files["/keys/b"] = true
	got, err := r.resolver().Resolve(context.Background(), "deploy-b")
	if err != nil {
		t.Fatal(err)
	}
	if got.Key != "/keys/b" || got.Port != "22" || got.Hostname != "ssh.github.com" {
		t.Fatalf("%+v", got)
	}
}

// A host written literally, or empty, is not an alias: no ssh call is made for it.
func TestAHostWrittenLiterallyIsNotAnAlias(t *testing.T) {
	for _, host := range []string{"", "github.com", "ssh.github.com"} {
		r := newRig()
		_, err := r.resolver().Resolve(context.Background(), host)
		if !errors.Is(err, ErrNotAnAlias) {
			t.Fatalf("%q: %v", host, err)
		}
		if len(r.fake.Calls()) != 0 {
			t.Fatalf("%q: ssh was asked", host)
		}
	}
}

func TestAnAliasBoundToAnotherHostIsRefusedNamingIt(t *testing.T) {
	r := newRig()
	r.fake.On([]string{"ssh", "-G", "--", "elsewhere"}, config("git.example.org", "22", "/keys/x"))
	r.files["/keys/x"] = true
	_, err := r.resolver().Resolve(context.Background(), "elsewhere")
	if !errors.Is(err, ErrNotGitHub) || !strings.Contains(err.Error(), "elsewhere") || !strings.Contains(err.Error(), "git.example.org") {
		t.Fatalf("%v", err)
	}
}

func TestAnAliasWithNoKeyOnDiskIsRefusedNamingTheKeysItDeclared(t *testing.T) {
	r := newRig()
	r.fake.On([]string{"ssh", "-G", "--", "deploy-c"}, config("github.com", "22", "~/.ssh/c1", "/keys/c2"))
	_, err := r.resolver().Resolve(context.Background(), "deploy-c")
	if !errors.Is(err, ErrNoKey) {
		t.Fatalf("%v", err)
	}
	for _, want := range []string{"deploy-c", home + "/.ssh/c1", "/keys/c2"} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("%q not in %v", want, err)
		}
	}
}

func TestAnSSHThatFailsIsNotReadAsNotAnAlias(t *testing.T) {
	r := newRig()
	r.fake.On([]string{"ssh", "-G", "--", "deploy-d"}, execx.Result{ExitCode: 255, Stderr: []byte("bad config\n")})
	_, err := r.resolver().Resolve(context.Background(), "deploy-d")
	if err == nil || errors.Is(err, ErrNotAnAlias) || errors.Is(err, ErrNotGitHub) || !strings.Contains(err.Error(), "deploy-d") {
		t.Fatalf("%v", err)
	}
}

// An alias whose stanza names no IdentityFile gets ssh's default ones, which are the user's own
// account keys (the baseline is what ssh offers any host): they are not the alias's key and are
// never mounted for it.
func TestTheDefaultIdentityFilesAreNeverAnAliasKey(t *testing.T) {
	r := newRig()
	r.fake.On([]string{"ssh", "-G", "--", "bare"}, config("github.com", "22", defaultOne, defaultTwo))
	r.files[home+"/.ssh/dflt_two"] = true
	if _, err := r.resolver().Resolve(context.Background(), "bare"); !errors.Is(err, ErrNoKey) {
		t.Fatalf("%v", err)
	}
}

func TestAKeyTheAliasNamesItselfIsUsedBesideTheDefaults(t *testing.T) {
	r := newRig()
	r.fake.On([]string{"ssh", "-G", "--", "named"}, config("github.com", "22", "~/.ssh/deploy_n", defaultOne, defaultTwo))
	r.files[home+"/.ssh/deploy_n"], r.files[home+"/.ssh/dflt_two"] = true, true
	got, err := r.resolver().Resolve(context.Background(), "named")
	if err != nil || got.Key != home+"/.ssh/deploy_n" {
		t.Fatalf("%+v %v", got, err)
	}
}

func TestAHostWrittenInAnotherCaseIsNotAnAliasEither(t *testing.T) {
	for _, host := range []string{"GITHUB.COM", "Github.Com", "SSH.GITHUB.COM"} {
		if _, err := newRig().resolver().Resolve(context.Background(), host); !errors.Is(err, ErrNotAnAlias) {
			t.Fatalf("%q: %v", host, err)
		}
	}
}

func TestAPortThatIsNotANumberFromOneToSixtyFiveThousandIsRefused(t *testing.T) {
	for _, port := range []string{"22 evil", "0", "65536", "abc", "-1", "4 43", "0443"} {
		r := newRig()
		r.fake.On([]string{"ssh", "-G", "--", "deploy-p"}, config("github.com", port, "/keys/p"))
		r.files["/keys/p"] = true
		if _, err := r.resolver().Resolve(context.Background(), "deploy-p"); !errors.Is(err, ErrBadPort) {
			t.Errorf("port %q: %v", port, err)
		}
	}
}

// The alias becomes an argument to ssh and a line of the container's ssh config, so anything that
// could be read as an option or could start another config line is refused before ssh is asked.
func TestAnAliasThatCouldInjectAnOptionOrAConfigLineIsRefusedBeforeSSHIsAsked(t *testing.T) {
	for _, alias := range []string{
		"-oProxyCommand=touch /x", "-G", "a b", "a\nHost *", "a\r", "a\tb", "a;b", "a*", "a?", "!a", "a,b", "#a", "a/b", "a\x00b",
	} {
		r := newRig()
		_, err := r.resolver().Resolve(context.Background(), alias)
		if !errors.Is(err, ErrBadName) {
			t.Fatalf("%q: %v", alias, err)
		}
		if len(r.fake.Calls()) != 0 {
			t.Fatalf("%q: ssh was asked", alias)
		}
	}
}
