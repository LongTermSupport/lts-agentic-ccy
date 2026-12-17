package sshalias

import (
	"context"
	"encoding/base64"
	"errors"
	"strings"
	"testing"
)

func composeRig() *rig {
	r := newRig()
	r.fake.On([]string{"ssh", "-G", "--", "deploy-a"}, config("github.com", "22", "/keys/a"))
	r.fake.On([]string{"ssh", "-G", "--", "deploy-b"}, config("ssh.github.com", "443", "/keys/b"))
	r.files["/keys/a"], r.files["/keys/b"] = true, true
	return r
}

func decode(t *testing.T, b64 string) string {
	t.Helper()
	raw, err := base64.StdEncoding.DecodeString(b64)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func TestComposeAddsEachAliasAfterTheProjectStanzaWithItsMountedKeyPath(t *testing.T) {
	r := composeRig()
	project := base64.StdEncoding.EncodeToString([]byte("Host project\n    HostName github.com\n"))
	out, err := r.resolver().Compose(context.Background(), Input{
		Aliases: []string{"deploy-a", "deploy-b"}, Keys: []string{"/keys/main", "/keys/a", "/keys/b"},
		Project: "project", ExistingB64: project, ExistingPins: []string{"ssh.github.com:443"},
	})
	if err != nil {
		t.Fatal(err)
	}
	got := decode(t, out.B64)
	if !strings.HasPrefix(got, "Host project\n    HostName github.com\n") {
		t.Fatalf("the project stanza is not first and whole:\n%s", got)
	}
	for _, want := range []string{"Host deploy-a\n", "IdentityFile /root/.ssh/key_1\n", "Host deploy-b\n", "IdentityFile /root/.ssh/key_2\n"} {
		if !strings.Contains(got, want) {
			t.Fatalf("%q missing:\n%s", want, got)
		}
	}
	if strings.Join(out.Pins, " ") != "ssh.github.com:443" {
		t.Fatalf("a pin already held is not repeated: %v", out.Pins)
	}
}

func TestComposeNamesTheStagedPathWhenSELinuxStagesTheKeys(t *testing.T) {
	r := composeRig()
	out, err := r.resolver().Compose(context.Background(), Input{Aliases: []string{"deploy-a"}, Keys: []string{"/keys/a"}, SELinux: true})
	if err != nil {
		t.Fatal(err)
	}
	if got := decode(t, out.B64); !strings.Contains(got, "IdentityFile /root/.ssh/ccy-keys/key_0\n") {
		t.Fatalf("%s", got)
	}
}

func TestComposeWithNoAliasChangesNothing(t *testing.T) {
	out, err := newRig().resolver().Compose(context.Background(), Input{ExistingB64: "abc", ExistingPins: []string{"x:1"}})
	if err != nil || out.B64 != "abc" || strings.Join(out.Pins, " ") != "x:1" {
		t.Fatalf("%+v %v", out, err)
	}
}

// Each pin an alias adds is its own host and port: one alias's pin never stands for another's.
func TestComposePinsEachAliasOwnHostAndPortOnly(t *testing.T) {
	r := composeRig()
	out, err := r.resolver().Compose(context.Background(), Input{Aliases: []string{"deploy-a", "deploy-b"}, Keys: []string{"/keys/a", "/keys/b"}})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(out.Pins, " ") != "ssh.github.com:443" {
		t.Fatalf("%v", out.Pins)
	}
}

func TestComposeRefusesAKeyThatIsNotAmongTheLaunchKeys(t *testing.T) {
	_, err := composeRig().resolver().Compose(context.Background(), Input{Aliases: []string{"deploy-a"}, Keys: []string{"/keys/other"}})
	if !errors.Is(err, ErrNotMounted) || !strings.Contains(err.Error(), "deploy-a") {
		t.Fatalf("%v", err)
	}
}

// A key given both as --ssh-key and behind an alias would be the account's identity and a deploy
// key at once: the launch holds alias keys out of the container's agent, which would drop it.
func TestComposeRefusesAnAliasKeyThatIsAlsoGivenAsAKey(t *testing.T) {
	_, err := composeRig().resolver().Compose(context.Background(), Input{Aliases: []string{"deploy-a"}, Keys: []string{"/keys/a", "/keys/a"}})
	if !errors.Is(err, ErrCollision) || !strings.Contains(err.Error(), "deploy-a") {
		t.Fatalf("%v", err)
	}
}

func TestComposeRefusesWhatCheckAndResolveRefuse(t *testing.T) {
	r := composeRig()
	keys := []string{"/keys/a", "/keys/b"}
	cases := map[string]Input{
		"a duplicate":       {Aliases: []string{"deploy-a", "deploy-a"}, Keys: keys},
		"the project alias": {Aliases: []string{"deploy-a"}, Keys: keys, Project: "deploy-a"},
		"an injected name":  {Aliases: []string{"-oProxyCommand=x"}, Keys: keys},
	}
	for name, in := range cases {
		if _, err := r.resolver().Compose(context.Background(), in); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
}
