// Package hostkeys pins GitHub's SSH host keys in a container's known_hosts at start-up.
//
// The keys come from GitHub's meta endpoint, fetched with a retry because a cold start (a
// machine just back from a power cut) can have no network for longer than one short attempt. If
// every attempt fails the keys GitHub publishes, shipped in this package, are pinned instead, so
// a start with no network still leaves a known_hosts that git over ssh can use, for the github.com
// name and for every host:port an ssh alias points at.
package hostkeys

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// MetaURL is GitHub's published description of its services, which lists the host keys.
const MetaURL = "https://api.github.com/meta"

// Published are the host keys GitHub documents for github.com and ssh.github.com, in the form of
// a known_hosts line after the host name. They are the fallback when the meta endpoint cannot be
// reached; a rotation is picked up by the fetch whenever the network is there.
var Published = []string{
	"ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIOMqqnkVzrm0SdG6UOoqKLsabgH5C9okWi0dh2l9GKJl",
	"ecdsa-sha2-nistp256 AAAAE2VjZHNhLXNoYTItbmlzdHAyNTYAAAAIbmlzdHAyNTYAAABBBEmKSENjQEezOmxkZMy7opKgwFB9nkt5YRrYMjNuG5N87uRgg6CLrbo5wAdT/y6v0mKV0U2w0WZ2YB/++Tpockg=",
	"ssh-rsa AAAAB3NzaC1yc2EAAAADAQABAAABgQCj7ndNxQowgcQnjshcLrqPEiiphnt+VTTvDP6mHBL9j1aNUkY4Ue1gvwnGLVlOhGeYrnZaMgRK6+PKCUXaDbC7qtbW8gIkhL7aGCsOr/C56SJMy/BCZfxd1nWzAOxSDPgVsmerOBYfNqltV9/hWCqBywINIR+5dIg6JTJ72pcEpEjcYgXkE2YEFXV1JHnsKgbLWNlhScqb2UmyRkQyytRLtL+38TGxkxCflmO+5Z8CSSNY7GidjMIZ7Q4zMjA2n1nGrlTDkzwDCsw+wqFPGQA179cnfGWOWRVruj16z6XyvxvjJwbz0wQZ75XK5tKSb7FNyeIEs4TT4jk+S4dhPeAUC5y+bDYirYgM4GC7uEnztnZyaVWQ7B381AK4Qdrwt51ZqExKbQpTUNn+EjqoTwvqNj4kqx5QUCI0ThS/YkOxJCXmPUWZbhjpCg56i+2aB6CmK2JGhn57K5mj0MNdBXA4/WnwH6XoPWJzK5Nyu2zB3nAZp+S5hpQs+p1vN1/wsjk=",
}

// Attempts is how many times the meta endpoint is asked: the waits between the tries are one,
// two, four and eight seconds, so a network that comes up within about a minute is still used.
const Attempts = 5

const (
	firstWait     = time.Second
	attemptBudget = 5 * time.Second
	maxPort       = 65535
)

// Options say which host names get the keys.
type Options struct {
	// Github443 also pins [ssh.github.com]:443, the name ssh looks up once the endpoint is rewritten.
	Github443 bool
	// Pins are the host:port pairs an ssh alias points at; GitHub serves the same keys on all.
	Pins []string
}

// Fetcher gets the body of the meta endpoint.
type Fetcher func(ctx context.Context) ([]byte, error)

// Sleeper waits between attempts.
type Sleeper func(time.Duration)

// HTTPFetcher is the Fetcher that asks MetaURL over client.
func HTTPFetcher(client *http.Client) Fetcher {
	return func(ctx context.Context) (body []byte, err error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, MetaURL, nil)
		if err != nil {
			return nil, fmt.Errorf("build the request: %w", err)
		}
		resp, err := client.Do(req)
		if err != nil {
			return nil, fmt.Errorf("fetch %s: %w", MetaURL, err)
		}
		defer func() {
			if closeErr := resp.Body.Close(); closeErr != nil && err == nil {
				body, err = nil, fmt.Errorf("close %s: %w", MetaURL, closeErr)
			}
		}()
		if resp.StatusCode != http.StatusOK {
			return nil, fmt.Errorf("fetch %s: status %d", MetaURL, resp.StatusCode)
		}
		body, err = io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", MetaURL, err)
		}
		return body, nil
	}
}

// Keys are the keys to pin and where they came from.
type Keys struct {
	Keys []string
	// Fallback is the reason the published keys are used, empty when the fetch succeeded.
	Fallback string
}

// Fetch asks for the keys up to Attempts times, waiting longer after each failure, and falls back
// to Published when none answers with keys.
func Fetch(ctx context.Context, fetch Fetcher, sleep Sleeper) Keys {
	var last error
	wait := firstWait
	for attempt := 1; attempt <= Attempts; attempt++ {
		keys, err := attemptOnce(ctx, fetch)
		if err == nil {
			return Keys{Keys: keys}
		}
		last = err
		if attempt < Attempts {
			sleep(wait)
			wait *= 2
		}
	}
	return Keys{Keys: Published, Fallback: fmt.Sprintf("%d attempts failed, the last: %v", Attempts, last)}
}

func attemptOnce(ctx context.Context, fetch Fetcher) ([]string, error) {
	ctx, cancel := context.WithTimeout(ctx, attemptBudget)
	defer cancel()
	body, err := fetch(ctx)
	if err != nil {
		return nil, err
	}
	return parseMeta(body)
}

func parseMeta(body []byte) ([]string, error) {
	var meta struct {
		SSHKeys []string `json:"ssh_keys"`
	}
	if err := json.Unmarshal(body, &meta); err != nil {
		return nil, fmt.Errorf("malformed answer from %s: %w", MetaURL, err)
	}
	if len(meta.SSHKeys) == 0 {
		return nil, fmt.Errorf("malformed answer from %s: no ssh_keys", MetaURL)
	}
	for _, key := range meta.SSHKeys {
		if err := checkKey(key); err != nil {
			return nil, err
		}
	}
	return meta.SSHKeys, nil
}

// checkKey refuses a key that is not "<type> <base64>", so a bad answer is retried and never pinned.
func checkKey(key string) error {
	fields := strings.Fields(key)
	if len(fields) != 2 {
		return fmt.Errorf("malformed answer from %s: ssh key %q", MetaURL, key)
	}
	if _, err := base64.StdEncoding.DecodeString(fields[1]); err != nil {
		return fmt.Errorf("malformed answer from %s: ssh key %q: %w", MetaURL, key, err)
	}
	return nil
}

// Lines are the known_hosts lines pinning keys under every name the options ask for.
func Lines(keys []string, opts Options) []string {
	var lines []string
	for _, key := range keys {
		lines = append(lines, "github.com "+key)
		if opts.Github443 {
			lines = append(lines, "[ssh.github.com]:443 "+key)
		}
		for _, pin := range opts.Pins {
			lines = append(lines, pinName(pin)+" "+key)
		}
	}
	return lines
}

// PinsVariable is the setting the launcher passes the pins in.
const PinsVariable = "SSH_KNOWN_HOSTS_PINS"

// CheckPins refuses a pin that is not a host, or a host:port with a port from 1 to 65535, and says
// which: an empty host would pin the name "[]:443", which no connection looks up, so the pin would
// do nothing and say nothing.
func CheckPins(pins []string) error {
	for _, pin := range pins {
		if err := checkPin(pin); err != nil {
			return fmt.Errorf("%s: %q: %w", PinsVariable, pin, err)
		}
	}
	return nil
}

func checkPin(pin string) error {
	cut := strings.LastIndex(pin, ":")
	if cut < 0 {
		return nil
	}
	host, port := pin[:cut], pin[cut+1:]
	if host == "" {
		return errors.New("empty host")
	}
	if port == "" {
		return errors.New("empty port")
	}
	if strings.Trim(port, "0123456789") != "" {
		return errors.New("the port is not a number")
	}
	// Only a run of digits too long for an int fails here, and it is out of range all the same.
	if n, err := strconv.Atoi(port); err != nil || n < 1 || n > maxPort {
		return errors.New("the port is not from 1 to 65535")
	}
	return nil
}

// pinName is the known_hosts name of a host:port: bare for port 22, bracketed otherwise.
func pinName(pin string) string {
	cut := strings.LastIndex(pin, ":")
	if cut < 0 {
		return pin
	}
	host, port := pin[:cut], pin[cut+1:]
	if port == "22" {
		return host
	}
	return "[" + host + "]:" + port
}

// Pin adds to the known_hosts file in dir the lines it does not already hold, so a second run
// changes nothing. The file and its directory are private to the owner.
func Pin(dir string, lines []string) (err error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("create %s: %w", dir, err)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return fmt.Errorf("open %s: %w", dir, err)
	}
	defer func() {
		if closeErr := root.Close(); closeErr != nil && err == nil {
			err = fmt.Errorf("close %s: %w", dir, closeErr)
		}
	}()
	const name = "known_hosts"
	existing, err := root.ReadFile(name)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("read %s: %w", filepath.Join(dir, name), err)
	}
	have := map[string]bool{}
	for _, line := range strings.Split(string(existing), "\n") {
		have[line] = true
	}
	var added strings.Builder
	for _, line := range lines {
		if !have[line] {
			added.WriteString(line + "\n")
			have[line] = true
		}
	}
	text := string(existing)
	if text != "" && !strings.HasSuffix(text, "\n") {
		text += "\n"
	}
	if err := replaceFile(root, name, []byte(text+added.String())); err != nil {
		return fmt.Errorf("write %s: %w", filepath.Join(dir, name), err)
	}
	return nil
}

// replaceFile makes name hold data, mode 0600 whatever it was, by writing a file of its own beside
// it and renaming that over name: a reader sees the whole old file or the whole new one, never part
// of either. The temporary file is made with O_EXCL, so one already at that name is somebody
// else's and the write fails; one this made and could not finish is removed. There is no fsync
// before the rename: the replacement is atomic for readers, not durable across a crash, which is
// enough for a file the next start writes again.
func replaceFile(root *os.Root, name string, data []byte) (err error) {
	temp := fmt.Sprintf("%s.%d.tmp", name, os.Getpid())
	file, err := root.OpenFile(temp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return fmt.Errorf("create %s: %w", temp, err)
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, root.Remove(temp))
		}
	}()
	if _, err = file.Write(data); err != nil {
		return errors.Join(fmt.Errorf("write %s: %w", temp, err), file.Close())
	}
	if err = file.Close(); err != nil {
		return fmt.Errorf("close %s: %w", temp, err)
	}
	if err = root.Rename(temp, name); err != nil {
		return fmt.Errorf("replace %s: %w", name, err)
	}
	return nil
}
