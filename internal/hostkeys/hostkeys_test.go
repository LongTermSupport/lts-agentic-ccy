package hostkeys

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// githubFingerprints are the SHA256 fingerprints GitHub publishes for its host keys.
var githubFingerprints = map[string]string{
	"ssh-ed25519":         "+DiY3wvvV6TuJJhbpZisF/zLDA0zPMSvHdkr4UvCOqU",
	"ecdsa-sha2-nistp256": "p2QAMXNIC1TJYWeIOttrVc98/R1BUFWu3/LiyKgUfQM",
	"ssh-rsa":             "uNiVztksCsDhcc0u9e8BujQXVUpKZIDTMczCvj3tD2s",
}

func fingerprint(t *testing.T, key string) string {
	t.Helper()
	blob, err := base64.StdEncoding.DecodeString(strings.Fields(key)[1])
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(blob)
	return base64.RawStdEncoding.EncodeToString(sum[:])
}

// readKnownHosts is the known_hosts file in dir, read inside dir.
func readKnownHosts(dir string) ([]byte, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	data, readErr := root.ReadFile("known_hosts")
	return data, errors.Join(readErr, root.Close())
}

func TestThePublishedKeysAreGitHubs(t *testing.T) {
	if len(Published) != len(githubFingerprints) {
		t.Fatalf("%d published keys, %d fingerprints", len(Published), len(githubFingerprints))
	}
	for _, key := range Published {
		kind := strings.Fields(key)[0]
		if got, want := fingerprint(t, key), githubFingerprints[kind]; got != want {
			t.Fatalf("%s key has fingerprint %s, GitHub publishes %s", kind, got, want)
		}
	}
}

func answer(keys ...string) Fetcher {
	body := `{"ssh_keys":["` + strings.Join(keys, `","`) + `"]}`
	return func(context.Context) ([]byte, error) { return []byte(body), nil }
}

type sleeps []time.Duration

func (s *sleeps) wait(d time.Duration) { *s = append(*s, d) }

func TestAnAnswerIsUsedAtOnce(t *testing.T) {
	var waited sleeps
	got := Fetch(context.Background(), answer(Published[0]), waited.wait)

	if got.Fallback != "" || len(got.Keys) != 1 || got.Keys[0] != Published[0] || len(waited) != 0 {
		t.Fatalf("keys %v, fallback %q, waited %v", got.Keys, got.Fallback, waited)
	}
}

func TestAColdNetworkIsWaitedOutWithGrowingPauses(t *testing.T) {
	calls := 0
	cold := func(ctx context.Context) ([]byte, error) {
		calls++
		if calls < 4 {
			return nil, errors.New("no route")
		}
		return answer(Published[1])(ctx)
	}
	var waited sleeps
	got := Fetch(context.Background(), cold, waited.wait)

	want := sleeps{time.Second, 2 * time.Second, 4 * time.Second}
	if got.Fallback != "" || got.Keys[0] != Published[1] || len(waited) != 3 || waited[0] != want[0] || waited[1] != want[1] || waited[2] != want[2] {
		t.Fatalf("keys %v, fallback %q, waited %v", got.Keys, got.Fallback, waited)
	}
}

func TestWhenNoAttemptAnswersThePublishedKeysAreUsedAndTheCauseIsKept(t *testing.T) {
	down := func(context.Context) ([]byte, error) {
		return nil, errors.New("dial tcp: lookup api.github.com: no such host")
	}
	var waited sleeps
	got := Fetch(context.Background(), down, waited.wait)

	if len(got.Keys) != len(Published) || got.Keys[0] != Published[0] {
		t.Fatalf("keys %v", got.Keys)
	}
	if !strings.Contains(got.Fallback, "no such host") || !strings.Contains(got.Fallback, "5 attempts") {
		t.Fatalf("fallback %q", got.Fallback)
	}
	if len(waited) != Attempts-1 || waited[len(waited)-1] != 8*time.Second {
		t.Fatalf("waited %v", waited)
	}
}

func TestABadAnswerIsRetriedAndNeverPinned(t *testing.T) {
	for name, body := range map[string]string{
		"not json":       "<html>rate limited</html>",
		"no keys":        `{"ssh_keys":[]}`,
		"a bad key":      `{"ssh_keys":["ssh-ed25519"]}`,
		"a bad encoding": `{"ssh_keys":["ssh-ed25519 !!!"]}`,
	} {
		t.Run(name, func(t *testing.T) {
			bad := func(context.Context) ([]byte, error) { return []byte(body), nil }
			var waited sleeps
			got := Fetch(context.Background(), bad, waited.wait)

			if got.Fallback == "" || !strings.Contains(got.Fallback, "malformed") || len(waited) != Attempts-1 {
				t.Fatalf("fallback %q, waited %v", got.Fallback, waited)
			}
		})
	}
}

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func reply(status int, body string) *http.Client {
	return &http.Client{Transport: roundTrip(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body)), Header: http.Header{}}, nil
	})}
}

func TestTheHTTPFetcherReturnsTheBodyOfAnAnswer(t *testing.T) {
	body, err := HTTPFetcher(reply(http.StatusOK, `{"ssh_keys":[]}`))(context.Background())

	if err != nil || string(body) != `{"ssh_keys":[]}` {
		t.Fatalf("body %q, err %v", body, err)
	}
}

func TestTheHTTPFetcherRefusesAnErrorStatus(t *testing.T) {
	_, err := HTTPFetcher(reply(http.StatusForbidden, "rate limited"))(context.Background())

	if err == nil || !strings.Contains(err.Error(), "status 403") {
		t.Fatalf("err %v", err)
	}
}

func TestTheHTTPFetcherNamesATransportFailure(t *testing.T) {
	client := &http.Client{Transport: roundTrip(func(*http.Request) (*http.Response, error) {
		return nil, errors.New("connection refused")
	})}

	_, err := HTTPFetcher(client)(context.Background())

	if err == nil || !strings.Contains(err.Error(), "connection refused") {
		t.Fatalf("err %v", err)
	}
}

type brokenBody struct{}

func (brokenBody) Read([]byte) (int, error) { return 0, errors.New("connection reset") }
func (brokenBody) Close() error             { return nil }

func TestTheHTTPFetcherNamesABodyThatBreaks(t *testing.T) {
	client := &http.Client{Transport: roundTrip(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusOK, Body: brokenBody{}, Header: http.Header{}}, nil
	})}

	_, err := HTTPFetcher(client)(context.Background())

	if err == nil || !strings.Contains(err.Error(), "connection reset") {
		t.Fatalf("err %v", err)
	}
}

func TestEveryNameAnAliasPointsAtIsPinned(t *testing.T) {
	keys := []string{"ssh-ed25519 AAAA"}

	got := Lines(keys, Options{Github443: true, Pins: []string{"github.com:22", "ssh.github.com:443", "alias-host:2222"}})

	want := []string{
		"github.com ssh-ed25519 AAAA",
		"[ssh.github.com]:443 ssh-ed25519 AAAA",
		"github.com ssh-ed25519 AAAA",
		"[ssh.github.com]:443 ssh-ed25519 AAAA",
		"[alias-host]:2222 ssh-ed25519 AAAA",
	}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestAPinWithNoPortIsTheBareName(t *testing.T) {
	got := Lines([]string{"ssh-ed25519 AAAA"}, Options{Pins: []string{"plain-host"}})

	if len(got) != 2 || got[1] != "plain-host ssh-ed25519 AAAA" {
		t.Fatalf("got %q", got)
	}
}

func TestPinCreatesAPrivateKnownHostsAndIsIdempotent(t *testing.T) {
	dir := filepath.Join(t.TempDir(), ".ssh")
	lines := Lines(Published, Options{})

	if err := Pin(dir, lines); err != nil {
		t.Fatal(err)
	}
	first, err := readKnownHosts(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := Pin(dir, lines); err != nil {
		t.Fatal(err)
	}
	second, err := readKnownHosts(dir)
	if err != nil {
		t.Fatal(err)
	}

	if string(first) != string(second) || strings.Count(string(first), "\n") != len(Published) {
		t.Fatalf("first %q, second %q", first, second)
	}
	info, err := os.Stat(filepath.Join(dir, "known_hosts"))
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("mode %v, err %v", info.Mode(), err)
	}
	dirInfo, err := os.Stat(dir)
	if err != nil || dirInfo.Mode().Perm() != 0o700 {
		t.Fatalf("dir mode %v, err %v", dirInfo.Mode(), err)
	}
}

func TestPinKeepsWhatIsThereAndAddsOnlyWhatIsMissing(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "known_hosts")
	if err := os.WriteFile(path, []byte("other-host ssh-ed25519 BBBB"), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := Pin(dir, []string{"github.com ssh-ed25519 AAAA", "other-host ssh-ed25519 BBBB"}); err != nil {
		t.Fatal(err)
	}

	got, err := readKnownHosts(dir)
	if err != nil || string(got) != "other-host ssh-ed25519 BBBB\ngithub.com ssh-ed25519 AAAA\n" {
		t.Fatalf("got %q, err %v", got, err)
	}
}

func TestPinFailsWhereItCannotWrite(t *testing.T) {
	dir := t.TempDir()
	blocker := filepath.Join(dir, "file")
	if err := os.WriteFile(blocker, nil, 0o600); err != nil {
		t.Fatal(err)
	}

	if err := Pin(filepath.Join(blocker, ".ssh"), []string{"x"}); err == nil {
		t.Fatal("a known_hosts under a file was written")
	}
	if err := os.Mkdir(filepath.Join(dir, "known_hosts"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := Pin(dir, []string{"x"}); err == nil {
		t.Fatal("a known_hosts that is a directory was read")
	}
}
