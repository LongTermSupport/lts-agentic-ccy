package sshalias

import (
	"errors"
	"strings"
	"testing"
)

func placed(host, hostname, port, onHost, inContainer string) Placed {
	return Placed{Resolved: Resolved{Host: host, Hostname: hostname, Port: port, Key: onHost}, ContainerKey: inContainer}
}

func TestTwoAliasesRenderTwoStanzasEachNamingItsOwnKeyAndNothingElse(t *testing.T) {
	out := Render([]Placed{
		placed("deploy-a", "github.com", "22", "/keys/a", "/root/.ssh/key_1"),
		placed("deploy-b", "ssh.github.com", "443", "/keys/b", "/root/.ssh/key_2"),
	})
	want := "Host deploy-a\n    HostName github.com\n    Port 22\n    User git\n    IdentityFile /root/.ssh/key_1\n    IdentitiesOnly yes\n" +
		"Host deploy-b\n    HostName ssh.github.com\n    Port 443\n    User git\n    IdentityFile /root/.ssh/key_2\n    IdentitiesOnly yes\n"
	if out != want {
		t.Fatalf("got:\n%s\nwant:\n%s", out, want)
	}
	// Neither stanza names the other's key, and no host-side path reaches the container's config.
	if strings.Count(out, "IdentityFile") != 2 || strings.Contains(out, "/keys/") {
		t.Fatalf("%s", out)
	}
}

func TestNoAliasRendersNothing(t *testing.T) {
	if got := Render(nil); got != "" {
		t.Fatalf("%q", got)
	}
}

func TestThePinsAreEveryDistinctHostAndPortExceptPlainGitHub(t *testing.T) {
	got := Pins([]Placed{
		placed("a", "github.com", "22", "/k/a", "/c/a"),
		placed("b", "ssh.github.com", "443", "/k/b", "/c/b"),
		placed("c", "ssh.github.com", "443", "/k/c", "/c/c"),
		placed("d", "github.com", "2222", "/k/d", "/c/d"),
	})
	want := []string{"ssh.github.com:443", "github.com:2222"}
	if strings.Join(got, " ") != strings.Join(want, " ") {
		t.Fatalf("got %v, want %v", got, want)
	}
	if got := Pins([]Placed{placed("a", "github.com", "22", "/k/a", "/c/a")}); len(got) != 0 {
		t.Fatalf("plain github.com:22 is pinned already: %v", got)
	}
}

func TestADuplicateOrCollidingAliasIsRefused(t *testing.T) {
	a := Resolved{Host: "deploy-a", Hostname: "github.com", Port: "22", Key: "/keys/a"}
	b := Resolved{Host: "deploy-b", Hostname: "github.com", Port: "22", Key: "/keys/b"}
	cases := map[string]struct {
		project string
		extra   []Resolved
	}{
		"the same alias twice":           {"", []Resolved{a, a}},
		"the same alias in another case": {"", []Resolved{a, {Host: "DEPLOY-A", Hostname: "github.com", Port: "22", Key: "/keys/other"}}},
		"the project's own alias":        {"deploy-a", []Resolved{a}},
		"two aliases sharing one key":    {"", []Resolved{a, {Host: "deploy-b", Hostname: "github.com", Port: "22", Key: "/keys/a"}}},
	}
	for name, c := range cases {
		if err := Check(c.project, c.extra); !errors.Is(err, ErrCollision) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if err := Check("project-alias", []Resolved{a, b}); err != nil {
		t.Fatalf("two distinct aliases with their own keys were refused: %v", err)
	}
	if err := Check("", nil); err != nil {
		t.Fatalf("no extra alias was refused: %v", err)
	}
}

func TestACollisionNamesTheAlias(t *testing.T) {
	a := Resolved{Host: "deploy-a", Hostname: "github.com", Port: "22", Key: "/keys/a"}
	err := Check("", []Resolved{a, a})
	if err == nil || !strings.Contains(err.Error(), "deploy-a") {
		t.Fatalf("%v", err)
	}
}
