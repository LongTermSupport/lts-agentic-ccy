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

	"github.com/LongTermSupport/lts-agentic-ccy/internal/testbound"
)

// The protocol functions of ccy's one-key agent (lib/ssh_agent_filter.py), called on their own as
// the unit tests of the original did, and the ends of its life the wire tests do not reach: every
// signal that stops it, a parent that was never there, no upstream, and an upstream that hangs up.

// Each check runs in its own python3 and fails by raising; the module is loaded by path.
const filterUnitChecks = `import base64, importlib.util, os, signal, socket, struct, subprocess, sys, threading, time, types

spec = importlib.util.spec_from_file_location("agent_filter", sys.argv[1])
f = importlib.util.module_from_spec(spec)
spec.loader.exec_module(f)
name, pub_a, pub_b, fp_a, fp_b = sys.argv[2:7]


def blob(path):
    return base64.b64decode(open(path).read().split()[1])


def string(data):
    return struct.pack(">I", len(data)) + data


def raises(error, call, *args):
    try:
        call(*args)
    except error:
        return
    raise AssertionError(f"{call.__name__}{args!r} did not raise {error.__name__}")


def check(condition, text):
    if not condition:
        raise AssertionError(text)


def identities(*pairs):
    body = bytes([f.SSH_AGENT_IDENTITIES_ANSWER]) + struct.pack(">I", len(pairs))
    for key, comment in pairs:
        body += string(key) + string(comment)
    return body


if name == "fingerprint":
    check(f.fingerprint(blob(pub_a)) == fp_a, "fingerprint of key a")
    check(f.fingerprint(blob(pub_b)) == fp_b, "fingerprint of key b")
elif name == "process-gone-either-answer":
    for error in (FileNotFoundError, ProcessLookupError):
        def opener(*args, **kwargs):
            raise error(error.__name__)
        f.open = opener
        check(f.process_start_time(1) is None, f"{error.__name__} is the process being gone")
elif name == "identities-keeps-allowed":
    answer = identities((blob(pub_a), b"comment-a"), (blob(pub_b), b"comment-b"))
    check(f.filter_identities(answer, {fp_a}) == identities((blob(pub_a), b"comment-a")), "only key a kept, with its comment")
    check(f.filter_identities(answer, {fp_a, fp_b}) == answer, "both kept when both are allowed")
    check(f.filter_identities(answer, {fp_b}) == identities((blob(pub_b), b"comment-b")), "only key b kept")
elif name == "identities-none-allowed":
    check(f.filter_identities(identities((blob(pub_b), b"comment-b")), {fp_a}) == identities(), "empty answer")
elif name == "identities-malformed":
    raises(f.ProtocolError, f.filter_identities, bytes([f.SSH_AGENT_IDENTITIES_ANSWER]) + struct.pack(">I", 2) + string(b"x"), {fp_a})
    raises(f.ProtocolError, f.filter_identities, identities() + b"extra", set())
    raises(f.ProtocolError, f.filter_identities, bytes([f.SSH_AGENT_FAILURE]) + struct.pack(">I", 0), set())
    raises(f.ProtocolError, f.filter_identities, bytes([f.SSH_AGENT_IDENTITIES_ANSWER]), set())
    raises(f.ProtocolError, f.filter_identities, b"", set())
elif name == "sign-request":
    key = blob(pub_a)
    request = bytes([f.SSH_AGENTC_SIGN_REQUEST]) + string(key) + string(b"data") + struct.pack(">I", 0)
    check(f.sign_request_key_blob(request) == key, "the key blob is read")
    raises(f.ProtocolError, f.sign_request_key_blob, bytes([f.SSH_AGENTC_SIGN_REQUEST]) + struct.pack(">I", 99) + b"short")
    raises(f.ProtocolError, f.sign_request_key_blob, request + b"x")
    raises(f.ProtocolError, f.sign_request_key_blob, request[:-4])
elif name == "classify":
    listed = {f.SSH_AGENTC_REQUEST_IDENTITIES, f.SSH_AGENTC_SIGN_REQUEST}
    for kind in range(256):
        if kind not in listed:
            check(f.classify(bytes([kind])) == "refuse", f"message type {kind} is refused")
    check(f.classify(b"") == "refuse", "an empty request is refused")
    check(f.classify(bytes([f.SSH_AGENTC_REQUEST_IDENTITIES])) == "identities", "identities")
    check(f.classify(bytes([f.SSH_AGENTC_SIGN_REQUEST])) == "sign", "sign")
    check(f.classify(bytes([f.SSH_AGENTC_REQUEST_IDENTITIES]) + b"extra") == "refuse", "identities with trailing bytes")
elif name == "constants":
    check(f.MESSAGE_SECONDS == 30.0, "a started message gets 30 seconds")
    check(f.MAX_MESSAGE == 256 * 1024, "the largest message")
    check(f.MAX_CLIENTS == 16, "the client cap")
elif name == "unfinished-message":
    left, right = socket.socketpair()
    f.MESSAGE_SECONDS = 0.2
    with left, right:
        left.sendall(b"\x00\x00")
        started = time.monotonic()
        raises(f.ProtocolError, f.read_message, right)
        check(time.monotonic() - started < 5, "gave up in time")
elif name == "message-ends":
    left, right = socket.socketpair()
    with left, right:
        left.sendall(struct.pack(">I", f.MAX_MESSAGE + 1))
        raises(f.ProtocolError, f.read_message, right)
    left, right = socket.socketpair()
    with left, right:
        left.sendall(struct.pack(">I", 0))
        raises(f.ProtocolError, f.read_message, right)
    left, right = socket.socketpair()
    with left, right:
        left.sendall(struct.pack(">I", f.MAX_MESSAGE) + b"x" * 10)
        left.shutdown(socket.SHUT_WR)
        raises(f.ProtocolError, f.read_message, right)
    left, right = socket.socketpair()
    with right:
        left.close()
        check(f.read_message(right) is None, "a clean end is None")
    left, right = socket.socketpair()
    with right:
        left.sendall(struct.pack(">I", 10) + b"abc")
        left.close()
        raises(f.ProtocolError, f.read_message, right)
    left, right = socket.socketpair()
    with right:
        left.sendall(b"\x00\x00")
        left.close()
        raises(f.ProtocolError, f.read_message, right)
    left, right = socket.socketpair()
    with left, right:
        left.sendall(struct.pack(">I", 3) + b"abc" + struct.pack(">I", 2) + b"de")
        check(f.read_message(right) == b"abc" and f.read_message(right) == b"de", "two messages in a row")
    left, right = socket.socketpair()
    with left, right:
        sender = threading.Thread(target=left.sendall, args=(struct.pack(">I", f.MAX_MESSAGE) + b"x" * f.MAX_MESSAGE,))
        sender.start()
        check(len(f.read_message(right)) == f.MAX_MESSAGE, "the largest message is read whole")
        sender.join()
elif name == "process-identity":
    started = f.process_start_time(os.getpid())
    check(started is not None, "own start time")
    check(f.process_alive(os.getpid(), started), "alive with its own start time")
    check(not f.process_alive(os.getpid(), started + "0"), "the same pid with another start time is another process")
    check(started == open("/proc/self/stat").read().rsplit(")", 1)[1].split()[19], "field 22 of /proc/<pid>/stat")
    child = subprocess.Popen(["true"])
    child.wait(timeout=10)
    check(f.process_start_time(child.pid) is None, "a reaped process has no start time")
elif name == "parse-fingerprint":
    check(f.parse_fingerprint(fp_a) == fp_a, "a SHA256 fingerprint is accepted")
    for bad in ("", "MD5:aa:bb", "SHA256:", "SHA256:not base64!", fp_a + "=", fp_a + "\n", fp_a + "A", fp_a[:-1], " " + fp_a):
        raises(ValueError, f.parse_fingerprint, bad)
elif name == "stop-as-the-socket-appears":
    listen = os.path.join(os.path.dirname(pub_a), "early.sock")
    link = os.link

    def link_then_stop(source, target):
        link(source, target)
        os.kill(os.getpid(), signal.SIGTERM)

    f.os.link = link_then_stop
    f.serve(listen, listen + ".upstream", set(), None)
    check(not os.path.lexists(listen), "the socket is left behind")
elif name == "stop-while-a-client-starts":
    listen = os.path.join(os.path.dirname(pub_a), "busy.sock")
    link = os.link
    client = socket.socket(socket.AF_UNIX, socket.SOCK_STREAM)
    went_on = []

    def link_then_connect(source, target):
        link(source, target)
        client.connect(target)

    class StoppedInStart(threading.Thread):
        def start(self):
            os.kill(os.getpid(), signal.SIGTERM)
            went_on.append(True)
            super().start()

    f.os.link = link_then_connect
    f.threading = types.SimpleNamespace(Thread=StoppedInStart, BoundedSemaphore=threading.BoundedSemaphore)
    f.serve(listen, listen + ".upstream", set(), None)
    check(went_on, "the stop signal raised into the middle of Thread.start")
    check(not os.path.lexists(listen), "the socket is left behind")
else:
    raise SystemExit(f"unknown check {name}")
`

// A stop signal ends the filter cleanly wherever it lands: from the moment its socket can be
// seen, and in the middle of whatever the main thread is doing, which the signal never breaks
// off.
func TestAStopSignalEndsTheFilterCleanlyWhereverItLands(t *testing.T) {
	t.Parallel()

	u := newFilterUnit(t)

	for _, name := range []string{"stop-as-the-socket-appears", "stop-while-a-client-starts"} {
		t.Run(name, func(t *testing.T) {
			newFilterUnitOn(t, u).check(name)
		})
	}
}

// filterUnit is the keys of a fresh directory for the unit checks: a is allowed, b is not.
type filterUnit struct {
	t           *testing.T
	helper, dir string
	pubA, pubB  string
	fpA, fpB    string
	env         []string
}

func newFilterUnit(t *testing.T) *filterUnit {
	t.Helper()

	dir, err := os.MkdirTemp("", "sfu")
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		if err := os.RemoveAll(dir); err != nil {
			t.Error(err)
		}
	})

	u := &filterUnit{t: t, dir: dir, helper: filepath.Join(launcherDir(t), "lib", "ssh_agent_filter.py"), env: []string{"HOME=" + dir}}
	fileText(t, u.helper)

	for _, name := range []string{"a", "b"} {
		signingMust(t, nil, "ssh-keygen", "-q", "-t", "ed25519", "-N", "", "-C", "comment-"+name, "-f", filepath.Join(dir, name))
	}

	u.pubA, u.pubB = filepath.Join(dir, "a.pub"), filepath.Join(dir, "b.pub")
	u.fpA = strings.Fields(signingMust(t, nil, "ssh-keygen", "-l", "-E", "sha256", "-f", u.pubA))[1]
	u.fpB = strings.Fields(signingMust(t, nil, "ssh-keygen", "-l", "-E", "sha256", "-f", u.pubB))[1]

	return u
}

func (u *filterUnit) check(name string) {
	u.t.Helper()

	ctx, cancel := context.WithTimeout(u.t.Context(), testbound.Wait)
	defer cancel()

	cmd := exec.CommandContext(ctx, "python3", "-I", "-B", "-", u.helper, name, u.pubA, u.pubB, u.fpA, u.fpB)
	cmd.Env = append([]string{"PATH=" + os.Getenv("PATH")}, u.env...)
	cmd.Stdin = strings.NewReader(filterUnitChecks)

	if raw, err := cmd.CombinedOutput(); err != nil {
		u.t.Errorf("%s: %v\n%s", name, err, raw)
	}
}

func TestTheFilterProtocolFunctionsDoWhatTheAgentProtocolSays(t *testing.T) {
	t.Parallel()

	u := newFilterUnit(t)

	for _, name := range []string{
		"fingerprint", "identities-keeps-allowed", "identities-none-allowed", "identities-malformed", "sign-request",
		"classify", "constants", "unfinished-message", "message-ends", "process-identity", "parse-fingerprint",
		"process-gone-either-answer",
	} {
		t.Run(name, func(t *testing.T) {
			newFilterUnitOn(t, u).check(name)
		})
	}
}

// newFilterUnitOn reports a failure of one check under that check's own subtest.
func newFilterUnitOn(t *testing.T, u *filterUnit) *filterUnit {
	t.Helper()

	copyOf := *u
	copyOf.t = t

	return &copyOf
}

// startedFilter runs the filter by path, with the parent and the upstream given, and returns it with
// its log.
func (u *filterUnit) run(args ...string) (code int, log string) {
	u.t.Helper()

	ctx, cancel := context.WithTimeout(u.t.Context(), testbound.Wait)
	defer cancel()

	var out bytes.Buffer

	cmd := exec.CommandContext(ctx, "python3", append([]string{"-I", "-B", u.helper}, args...)...)
	cmd.Env = append([]string{"PATH=" + os.Getenv("PATH")}, u.env...)
	cmd.Stderr = &out

	if err := cmd.Run(); err != nil {
		var exit *exec.ExitError
		if !errors.As(err, &exit) {
			u.t.Fatalf("python3 did not run: %v", err)
		}

		if ctx.Err() != nil {
			u.t.Fatalf("the filter did not end: %s", out.String())
		}

		return exit.ExitCode(), out.String()
	}

	return 0, out.String()
}

func TestTheFilterRefusesToStartWithoutAnUpstreamOrWithAParentThatIsNotThere(t *testing.T) {
	t.Parallel()

	u := newFilterUnit(t)
	listen := filepath.Join(u.dir, "front.sock")

	code, log := u.run("--listen", listen, "--allow", u.fpA)
	if code != 2 || !strings.Contains(log, "no upstream agent: pass --upstream or set SSH_AUTH_SOCK") {
		t.Errorf("no upstream: exit %d, want the usage error 2 saying so:\n%s", code, log)
	}

	gone := exec.CommandContext(t.Context(), "true")
	if err := gone.Run(); err != nil {
		t.Fatal(err)
	}

	pid := gone.Process.Pid

	code, log = u.run("--listen", listen, "--upstream", filepath.Join(u.dir, "no.sock"), "--allow", u.fpA, "--parent-pid", itoa(pid))
	if code != 1 || !strings.Contains(log, "process "+itoa(pid)+" (--parent-pid) is not running") {
		t.Errorf("a parent that is not running: exit %d, want 1 naming it:\n%s", code, log)
	}

	if _, err := os.Lstat(listen); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("a filter that refused to start left %s behind: %v", listen, err)
	}
}

// servingNotice is a stderr tee that closes seen when the filter logs "serving": it logs that only
// after its signal handlers are installed, whereas the socket path exists a moment earlier, and a
// signal in that gap kills it with a traceback.
type servingNotice struct {
	mu   sync.Mutex
	text strings.Builder
	done bool
	seen chan struct{}
}

func (s *servingNotice) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	n, err := s.text.Write(p)
	if err != nil {
		return n, err
	}

	if !s.done && strings.Contains(s.text.String(), "serving ") {
		s.done = true

		close(s.seen)
	}

	return n, nil
}

func (s *servingNotice) waitFor(t *testing.T) {
	t.Helper()

	select {
	case <-s.seen:
	case <-time.After(testbound.Wait):
		t.Fatal("the filter never logged that it was serving")
	}
}

func TestTheFilterStopsOnEverySignalAndWhenItsParentGoesWithNobodyConnected(t *testing.T) {
	t.Parallel()

	u := newFilterUnit(t)
	upstream := filepath.Join(u.dir, "agent.sock")
	scriptedAgent(t, upstream, []byte{agentFailure})

	for _, sig := range []syscall.Signal{syscall.SIGTERM, syscall.SIGINT, syscall.SIGHUP} {
		listen := filepath.Join(u.dir, "sig-"+itoa(int(sig))+".sock")
		cmd := exec.CommandContext(context.WithoutCancel(t.Context()), "python3", "-I", "-B", u.helper, "--listen", listen, "--upstream", upstream, "--allow", u.fpA)
		cmd.Env = append([]string{"PATH=" + os.Getenv("PATH")}, u.env...)

		log := &lockedBuffer{}

		serving := &servingNotice{seen: make(chan struct{})}
		cmd.Stderr = io.MultiWriter(log, serving)

		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}

		running := &runningFilter{cmd: cmd, log: log, sock: listen}
		running.endOnCleanup(t)
		serving.waitFor(t)

		if err := cmd.Process.Signal(sig); err != nil {
			t.Fatal(err)
		}

		running.expectClean(t, sig.String())

		if _, err := os.Lstat(listen); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("%s: the socket is left behind: %v", sig, err)
		}

		if !strings.Contains(log.String(), "stopping on a signal") {
			t.Errorf("%s: the stop is not logged:\n%s", sig, log.String())
		}
	}

	parent := exec.CommandContext(t.Context(), "sleep", "60")
	if err := parent.Start(); err != nil {
		t.Fatal(err)
	}

	listen := filepath.Join(u.dir, "parent.sock")
	cmd := exec.CommandContext(context.WithoutCancel(t.Context()), "python3", "-I", "-B", u.helper, "--listen", listen, "--upstream", upstream, "--allow", u.fpA, "--parent-pid", itoa(parent.Process.Pid))
	cmd.Env = append([]string{"PATH=" + os.Getenv("PATH")}, u.env...)

	log := &lockedBuffer{}

	cmd.Stderr = log

	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}

	running := &runningFilter{cmd: cmd, log: log, sock: listen}
	running.endOnCleanup(t)
	waitForSigningSocket(t, listen)

	if err := parent.Process.Kill(); err != nil {
		t.Fatal(err)
	}

	if err := parent.Wait(); err != nil {
		var exit *exec.ExitError
		if !errors.As(err, &exit) {
			t.Fatal(err)
		}
	}

	running.expectClean(t, "parent gone")

	if !strings.Contains(log.String(), "process "+itoa(parent.Process.Pid)+" is gone; stopping") {
		t.Errorf("the parent's going is not logged:\n%s", log.String())
	}
}

func itoa(n int) string { return strconv.Itoa(n) }

// expectClean waits for the filter to end by itself with status 0.
func (f *runningFilter) expectClean(t *testing.T, why string) {
	t.Helper()

	if code := f.exitCode(t, false); code != 0 {
		t.Errorf("%s: the filter ended with %d:\n%s", why, code, f.log.String())
	}
}

// hangUpAgent listens on sock, reads one request on each connection, closes it without an answer,
// and counts the connections it accepted.
func hangUpAgent(t *testing.T, sock string) chan struct{} {
	t.Helper()

	var lc net.ListenConfig

	listener, err := lc.Listen(t.Context(), "unix", sock)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		if err := listener.Close(); err != nil && !errors.Is(err, net.ErrClosed) {
			t.Error(err)
		}
	})

	accepted := make(chan struct{}, 8)

	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}

			accepted <- struct{}{}

			var length [4]byte
			if _, err := io.ReadFull(conn, length[:]); err == nil {
				if _, err = io.CopyN(io.Discard, conn, int64(binary.BigEndian.Uint32(length[:]))); err != nil {
					return
				}
			}

			if err := conn.Close(); err != nil {
				return
			}
		}
	}()

	return accepted
}

// An upstream that hangs up without answering is a failure answered to the client, never a hang or
// a closed client; the next request opens a new upstream connection.
func TestAnUpstreamThatHangsUpIsAnsweredWithFailureAndReconnected(t *testing.T) {
	t.Parallel()

	w := newFilterWorld(t)
	upstream, listen := filepath.Join(w.dir, "hangup.sock"), filepath.Join(w.dir, "front-hangup.sock")
	accepted := hangUpAgent(t, upstream)

	filter := w.start(listen, []string{w.fpA}, upstream)
	conn := dialAgent(t, listen)

	for round := range 2 {
		if _, err := conn.Write(message(t, []byte{agentRequestIdentities})); err != nil {
			t.Fatal(err)
		}

		if got := readAnswer(t, conn); !bytes.Equal(got, []byte{agentFailure}) {
			t.Fatalf("round %d: an upstream that hangs up is not answered with failure: %v", round, got)
		}
	}

	if len(accepted) != 2 {
		t.Errorf("the filter opened %d upstream connections for two requests, want a fresh one for each", len(accepted))
	}

	if !strings.Contains(waitLog(t, filter, "upstream agent closed the connection"), "upstream agent "+upstream) {
		t.Errorf("the hang-up is not logged with the upstream's path:\n%s", filter.log.String())
	}

	filter.expectStopped(t)
}

// waitLog waits until the filter's log holds text and returns the log.
func waitLog(t *testing.T, f *runningFilter, text string) string {
	t.Helper()

	for polling := testbound.Polling(); polling(); {
		if strings.Contains(f.log.String(), text) {
			return f.log.String()
		}

		time.Sleep(50 * time.Millisecond)
	}

	t.Fatalf("the filter never logged %q:\n%s", text, f.log.String())

	return ""
}

// expectStopped ends a running filter with SIGTERM and fails on a bad status.
func (f *runningFilter) expectStopped(t *testing.T) {
	t.Helper()

	if code := f.exitCode(t, true); code != 0 {
		t.Errorf("the filter ended with %d on SIGTERM:\n%s", code, f.log.String())
	}
}
