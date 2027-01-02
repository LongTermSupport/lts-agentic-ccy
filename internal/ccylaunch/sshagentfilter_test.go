package ccylaunch

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/rootfs"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/testbound"
)

// ccy's one-key agent (lib/ssh_agent_filter.py) run against a real ssh-agent holding keys a and b,
// with a allowed: what it lists, what it signs, what it refuses, how many clients it serves and how
// it ends. The protocol is spoken raw where ssh-add cannot send what is being tested.

const (
	agentRequestIdentities = 11
	agentIdentitiesAnswer  = 12
	agentExtension         = 27
	filterMaxClients       = 16
	filterMaxMessage       = 256 * 1024
)

type filterWorld struct {
	t                *testing.T
	dir, upstream    string
	keyA, keyB       string
	fpA, fpB         string
	base             []string
	filtered         string
	helper, publicsA string
}

// lockedBuffer is a filter's log: exec's copier goroutine writes it while a running test reads it.
type lockedBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()

	return b.buf.Write(p)
}

func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()

	return b.buf.String()
}

type runningFilter struct {
	cmd  *exec.Cmd
	log  *lockedBuffer
	sock string
}

func newFilterWorld(t *testing.T) *filterWorld {
	t.Helper()

	dir, err := os.MkdirTemp("", "sf")
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		if err := os.RemoveAll(dir); err != nil {
			t.Error(err)
		}
	})

	w := &filterWorld{t: t, dir: dir, upstream: startSigningAgent(t), helper: filepath.Join(launcherDir(t), "lib", "ssh_agent_filter.py")}
	w.base = []string{"HOME=" + dir}
	fileText(t, w.helper)

	w.keyA, w.keyB = filepath.Join(dir, "a"), filepath.Join(dir, "b")

	for _, key := range []string{w.keyA, w.keyB} {
		signingMust(t, nil, "ssh-keygen", "-q", "-t", "ed25519", "-N", "", "-C", "comment-"+filepath.Base(key), "-f", key)
		signingMust(t, w.agentEnv(w.upstream), "ssh-add", "-q", key)
	}

	w.fpA, w.fpB = w.fingerprint(w.keyA), w.fingerprint(w.keyB)
	w.publicsA = strings.TrimSpace(fileText(t, w.keyA+".pub"))
	w.filtered = filepath.Join(dir, "filtered.sock")
	w.start(w.filtered, []string{w.fpA}, w.upstream)

	return w
}

func (w *filterWorld) agentEnv(sock string) []string {
	return append(append([]string{}, w.base...), "SSH_AUTH_SOCK="+sock)
}

func (w *filterWorld) fingerprint(key string) string {
	w.t.Helper()

	return strings.Fields(signingMust(w.t, nil, "ssh-keygen", "-l", "-E", "sha256", "-f", key+".pub"))[1]
}

// launch starts the filter and returns it; the caller waits for its socket if it expects one.
func (w *filterWorld) launch(listen, upstream string, allowed []string, extra ...string) *runningFilter {
	w.t.Helper()

	argv := []string{"-I", w.helper, "--listen", listen, "--upstream", upstream}
	for _, fp := range allowed {
		argv = append(argv, "--allow", fp)
	}

	log := &lockedBuffer{}
	cmd := exec.CommandContext(context.WithoutCancel(w.t.Context()), "python3", append(append([]string{"-B"}, argv...), extra...)...)
	cmd.Env = append([]string{"PATH=" + os.Getenv("PATH")}, w.base...)
	cmd.Stderr = log

	if err := cmd.Start(); err != nil {
		w.t.Fatal(err)
	}

	f := &runningFilter{cmd: cmd, log: log, sock: listen}

	return f
}

func (w *filterWorld) start(listen string, allowed []string, upstream string, extra ...string) *runningFilter {
	w.t.Helper()

	f := w.launch(listen, upstream, allowed, extra...)
	waitForSigningSocket(w.t, listen)

	f.endOnCleanup(w.t)

	return f
}

// endOnCleanup ends the filter when the test does, unless the test waited for it itself.
func (f *runningFilter) endOnCleanup(t *testing.T) {
	t.Helper()

	t.Cleanup(func() {
		if f.cmd.ProcessState != nil {
			return
		}

		if err := f.cmd.Process.Kill(); err != nil && !errors.Is(err, os.ErrProcessDone) {
			t.Error(err)
		}

		var exit *exec.ExitError
		if err := f.cmd.Wait(); err != nil && !errors.As(err, &exit) {
			t.Error(err)
		}
	})
}

// exitCode ends the filter with SIGTERM when stop is set and returns how it ended.
func (f *runningFilter) exitCode(t *testing.T, stop bool) int {
	t.Helper()

	if stop {
		if err := f.cmd.Process.Signal(syscall.SIGTERM); err != nil {
			t.Fatal(err)
		}
	}

	done := make(chan error, 1)

	go func() { done <- f.cmd.Wait() }()

	select {
	case err := <-done:
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			return exit.ExitCode()
		}

		if err != nil {
			t.Fatal(err)
		}

		return 0
	case <-time.After(testbound.Wait):
		if err := f.cmd.Process.Kill(); err != nil && !errors.Is(err, os.ErrProcessDone) {
			t.Error(err)
		}

		t.Fatalf("the filter did not end: %v", <-done)

		return -1
	}
}

func message(t *testing.T, body []byte) []byte {
	t.Helper()

	return append(agentLength(t, len(body)), body...)
}

// readAnswer reads one message; a nil result is a connection closed with nothing sent. A watchdog
// closes a connection that says nothing, so a hung filter fails the test instead of hanging it.
func readAnswer(t *testing.T, conn net.Conn) []byte {
	t.Helper()

	watchdog := time.AfterFunc(testbound.Wait, func() {
		if err := conn.Close(); err != nil && !errors.Is(err, net.ErrClosed) {
			t.Error(err)
		}
	})
	defer watchdog.Stop()

	var length [4]byte
	if _, err := io.ReadFull(conn, length[:]); err != nil {
		if errors.Is(err, io.EOF) || errors.Is(err, syscall.ECONNRESET) {
			return nil
		}

		t.Fatalf("no answer: %v", err)
	}

	body := make([]byte, binary.BigEndian.Uint32(length[:]))
	if _, err := io.ReadFull(conn, body); err != nil {
		t.Fatalf("a short answer: %v", err)
	}

	return body
}

func dialAgent(t *testing.T, sock string) net.Conn {
	t.Helper()

	var dialer net.Dialer

	conn, err := dialer.DialContext(t.Context(), "unix", sock)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		if err := conn.Close(); err != nil && !errors.Is(err, net.ErrClosed) {
			t.Error(err)
		}
	})

	return conn
}

func (w *filterWorld) exchange(body []byte) []byte {
	w.t.Helper()

	conn := dialAgent(w.t, w.filtered)
	if _, err := conn.Write(message(w.t, body)); err != nil {
		w.t.Fatal(err)
	}

	return readAnswer(w.t, conn)
}

func (w *filterWorld) listed() string {
	w.t.Helper()

	return signingMust(w.t, w.agentEnv(w.filtered), "ssh-add", "-l")
}

func (w *filterWorld) upstreamUnchanged() {
	w.t.Helper()

	out := signingMust(w.t, w.agentEnv(w.upstream), "ssh-add", "-l")
	if !strings.Contains(out, w.fpA) || !strings.Contains(out, w.fpB) {
		w.t.Errorf("the agent behind the filter lost a key:\n%s", out)
	}
}

func TestTheFilterListsAndSignsWithOnlyTheAllowedKey(t *testing.T) {
	t.Parallel()

	w := newFilterWorld(t)
	env := w.agentEnv(w.filtered)

	if out := w.listed(); len(strings.Split(strings.TrimSpace(out), "\n")) != 1 || !strings.Contains(out, w.fpA) || strings.Contains(out, w.fpB) {
		t.Errorf("only the allowed key is listed:\n%s", out)
	}

	if got := signingMust(t, env, "ssh-add", "-L"); strings.Fields(got)[1] != strings.Fields(w.publicsA)[1] || strings.Count(got, "\n") != 1 {
		t.Errorf("only the allowed public key is given out: %q", got)
	}

	if !strings.Contains(w.listed(), "comment-a") {
		t.Error("the allowed key keeps its comment")
	}

	signingMust(t, env, "ssh-add", "-T", w.keyA+".pub")

	// The public half alone, so a signature can only have come through the agent.
	only := filepath.Join(w.dir, "only")
	if err := os.MkdirAll(only, 0o750); err != nil {
		t.Fatal(err)
	}

	data := filepath.Join(w.dir, "data")
	if err := rootfs.WriteFile(data, []byte("ccy one-key agent\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := rootfs.WriteFile(filepath.Join(only, "a.pub"), []byte(w.publicsA+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	signingMust(t, env, "ssh-keygen", "-Y", "sign", "-f", filepath.Join(only, "a.pub"), "-n", "file", data)

	signers := filepath.Join(w.dir, "allowed_signers")
	if err := rootfs.WriteFile(signers, []byte("test-a "+w.publicsA+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	verify := exec.CommandContext(t.Context(), "ssh-keygen", "-Y", "verify", "-f", signers, "-I", "test-a", "-n", "file", "-s", data+".sig")
	verify.Env = append([]string{"PATH=" + os.Getenv("PATH")}, w.base...)

	signedText, err := rootfs.ReadFile(data)
	if err != nil {
		t.Fatal(err)
	}

	verify.Stdin = bytes.NewReader(signedText)

	if raw, err := verify.CombinedOutput(); err != nil {
		t.Errorf("a signature made through the filter does not verify: %v\n%s", err, raw)
	}
}

func TestTheFilterRefusesTheOtherKeyAndEveryChangeToTheAgent(t *testing.T) {
	t.Parallel()

	w := newFilterWorld(t)
	env := w.agentEnv(w.filtered)

	if _, err := signingExec(t, env, "ssh-add", "-T", w.keyB+".pub"); err == nil {
		t.Error("the other key signed")
	}

	only := filepath.Join(w.dir, "only-b")
	if err := os.MkdirAll(only, 0o750); err != nil {
		t.Fatal(err)
	}

	data := filepath.Join(w.dir, "unsigned")
	if err := rootfs.WriteFile(data, []byte("must not be signed\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	pub, err := rootfs.ReadFile(w.keyB + ".pub")
	if err != nil {
		t.Fatal(err)
	}

	if err := rootfs.WriteFile(filepath.Join(only, "b.pub"), pub, 0o600); err != nil {
		t.Fatal(err)
	}

	if _, err := signingExec(t, env, "ssh-keygen", "-Y", "sign", "-f", filepath.Join(only, "b.pub"), "-n", "file", data); err == nil {
		t.Error("ssh-keygen signed with the other key")
	}

	if _, err := os.Stat(data + ".sig"); err == nil {
		t.Error("a signature of the other key exists")
	}

	askpass := filepath.Join(w.dir, "askpass")
	if err := rootfs.WriteFile(askpass, []byte("#!/bin/sh\necho lock-password\n"), 0o700); err != nil {
		t.Fatal(err)
	}

	for _, c := range []struct {
		name string
		args []string
	}{
		{"adding a key", []string{w.keyB}}, {"removing a key", []string{"-d", w.keyA + ".pub"}}, {"removing every key", []string{"-D"}}, {"locking the agent", []string{"-x"}},
	} {
		callEnv := append(append([]string{}, env...), "SSH_ASKPASS="+askpass, "SSH_ASKPASS_REQUIRE=force", "DISPLAY=:0")
		if _, err := signingExec(t, callEnv, "ssh-add", c.args...); err == nil {
			t.Errorf("%s through the filter succeeded", c.name)
		}

		w.upstreamUnchanged()
	}
}

func TestTheFilterAnswersFailureToWhatItDoesNotRelay(t *testing.T) {
	t.Parallel()

	w := newFilterWorld(t)
	failure := []byte{agentFailure}

	for _, c := range []struct {
		name string
		body []byte
	}{
		{"session-bind", append(append([]byte{agentExtension}, agentString(t, []byte("session-bind@openssh.com"))...), make([]byte, 8)...)},
		{"query", append(append([]byte{agentExtension}, agentString(t, []byte("query"))...), make([]byte, 8)...)},
		{"unknown type", []byte{200}},
		{"a malformed sign request", append([]byte{agentSignRequest}, append(agentLength(t, 500), 'x')...)},
		{"an identities request with trailing bytes", []byte{agentRequestIdentities, 0}},
	} {
		if got := w.exchange(c.body); !bytes.Equal(got, failure) {
			t.Errorf("%s: the answer is %v, want a failure", c.name, got)
		}
	}

	if got := w.exchange([]byte{agentRequestIdentities}); len(got) < 5 || got[0] != agentIdentitiesAnswer || binary.BigEndian.Uint32(got[1:5]) != 1 {
		t.Errorf("a plain identities request lists one key: %v", got)
	}
}

func TestAnOversizedMessageClosesThatConnectionOnly(t *testing.T) {
	t.Parallel()

	w := newFilterWorld(t)
	conn := dialAgent(t, w.filtered)

	if _, err := conn.Write(agentLength(t, filterMaxMessage+1)); err != nil {
		t.Fatal(err)
	}

	if got := readAnswer(t, conn); got != nil {
		t.Errorf("an oversized message is answered instead of closed: %v", got)
	}

	if !strings.Contains(w.listed(), w.fpA) {
		t.Error("the filter stopped serving after one client's oversized message")
	}
}

func TestClientsAreServedTogetherUpToTheCapAndTheCapFreesUp(t *testing.T) {
	t.Parallel()

	w := newFilterWorld(t)

	var clients []net.Conn

	for range 3 {
		clients = append(clients, dialAgent(t, w.filtered))
	}

	for i := len(clients) - 1; i >= 0; i-- {
		if _, err := clients[i].Write(message(t, []byte{agentRequestIdentities})); err != nil {
			t.Fatal(err)
		}

		if got := readAnswer(t, clients[i]); len(got) < 5 || got[0] != agentIdentitiesAnswer {
			t.Errorf("concurrent client %d is not answered: %v", i, got)
		}
	}

	closeAll(t, clients)

	held := w.holdClients(filterMaxClients)

	if got := readAnswer(t, dialAgent(t, w.filtered)); got != nil {
		t.Errorf("a connection past the cap is served: %v", got)
	}

	closeAll(t, held)

	for polling := testbound.Polling(); polling(); {
		if _, err := signingExec(t, w.agentEnv(w.filtered), "ssh-add", "-l"); err == nil {
			return
		}

		time.Sleep(100 * time.Millisecond)
	}

	t.Error("the cap never freed up")
}

func closeAll(t *testing.T, conns []net.Conn) {
	t.Helper()

	for _, c := range conns {
		if err := c.Close(); err != nil {
			t.Fatal(err)
		}
	}
}

// holdClients opens n clients that have each been answered once and keeps them open.
func (w *filterWorld) holdClients(n int) []net.Conn {
	w.t.Helper()

	held := make([]net.Conn, 0, n)

	for range n {
		c := dialAgent(w.t, w.filtered)
		if _, err := c.Write(message(w.t, []byte{agentRequestIdentities})); err != nil {
			w.t.Fatal(err)
		}

		if readAnswer(w.t, c) == nil {
			w.t.Fatal("a client within the cap was closed")
		}

		held = append(held, c)
	}

	return held
}

func TestTheFilterSocketIsOwnerOnlyAndTheLogHoldsNoKeyMaterial(t *testing.T) {
	t.Parallel()

	w := newFilterWorld(t)

	info, err := os.Stat(w.filtered)
	if err != nil {
		t.Fatal(err)
	}

	if info.Mode().Perm()&0o077 != 0 {
		t.Errorf("the socket is not owner only: %v", info.Mode().Perm())
	}

	listen := filepath.Join(w.dir, "log-probe.sock")
	probe := w.start(listen, []string{w.fpA}, w.upstream)
	env := w.agentEnv(listen)

	signingMust(t, env, "ssh-add", "-L")
	signingMust(t, env, "ssh-add", "-T", w.keyA+".pub")

	if _, err := signingExec(t, env, "ssh-add", "-D"); err == nil {
		t.Error("remove-all through the probe succeeded")
	}

	probe.exitCode(t, true)

	for _, public := range []string{w.publicsA, strings.TrimSpace(fileText(t, w.keyB+".pub"))} {
		if blob := strings.Fields(public)[1]; strings.Contains(probe.log.String(), blob) {
			t.Errorf("the filter's log carries a key blob:\n%s", probe.log.String())
		}
	}
}

func TestTheFilterEndsWhenToldOrWhenItsParentIsGone(t *testing.T) {
	t.Parallel()

	w := newFilterWorld(t)

	term := filepath.Join(w.dir, "term.sock")
	if code := w.start(term, []string{w.fpA}, w.upstream).exitCode(t, true); code != 0 {
		t.Errorf("SIGTERM ends the filter with %d, want 0", code)
	}

	if _, err := os.Stat(term); err == nil {
		t.Error("the socket is left behind after SIGTERM")
	}

	parent := exec.CommandContext(t.Context(), "sleep", "60")
	if err := parent.Start(); err != nil {
		t.Fatal(err)
	}

	gone := filepath.Join(w.dir, "parent.sock")
	f := w.start(gone, []string{w.fpA}, w.upstream, "--parent-pid", strconv.Itoa(parent.Process.Pid))

	if err := parent.Process.Kill(); err != nil {
		t.Fatal(err)
	}

	var exit *exec.ExitError
	if err := parent.Wait(); err != nil && !errors.As(err, &exit) {
		t.Fatal(err)
	}

	if code := f.exitCode(t, false); code != 0 {
		t.Errorf("the filter ends with %d when its parent is gone, want 0", code)
	}

	if _, err := os.Stat(gone); err == nil {
		t.Error("the socket is left behind when the parent is gone")
	}
}

func TestTheFilterRefusesWhatItCannotServeSafely(t *testing.T) {
	t.Parallel()

	w := newFilterWorld(t)

	taken := filepath.Join(w.dir, "taken.sock")
	if err := rootfs.WriteFile(taken, []byte("someone else's\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	f := w.launch(taken, w.upstream, []string{w.fpA})
	if code := f.exitCode(t, false); code == 0 || !strings.Contains(f.log.String(), "exists") || fileText(t, taken) != "someone else's\n" {
		t.Errorf("an existing listen path is never replaced: exit %d, log %q", code, f.log.String())
	}

	for _, c := range []struct {
		name    string
		allowed []string
	}{{"no allowed key", nil}, {"a bad fingerprint", []string{"MD5:00:11"}}} {
		sock := filepath.Join(w.dir, strings.ReplaceAll(c.name, " ", "-")+".sock")

		f := w.launch(sock, w.upstream, c.allowed)
		if code := f.exitCode(t, false); code == 0 {
			t.Errorf("%s is a usage error, exit %d", c.name, code)
		}

		if _, err := os.Stat(sock); err == nil {
			t.Errorf("%s opened a socket", c.name)
		}
	}
}

func TestAnUnreachableUpstreamAnswersFailureAndIsLogged(t *testing.T) {
	t.Parallel()

	w := newFilterWorld(t)
	listen := filepath.Join(w.dir, "dead-upstream.sock")
	f := w.start(listen, []string{w.fpA}, filepath.Join(w.dir, "no-agent"))

	if _, err := signingExec(t, w.agentEnv(listen), "ssh-add", "-l"); err == nil {
		t.Error("a listing with no agent behind the filter succeeded")
	}

	f.exitCode(t, true)

	if !strings.Contains(f.log.String(), "upstream agent "+filepath.Join(w.dir, "no-agent")) {
		t.Errorf("the log does not name the upstream agent that could not be reached: %q", f.log.String())
	}
}
