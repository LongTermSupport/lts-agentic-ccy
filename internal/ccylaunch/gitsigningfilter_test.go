package ccylaunch

import (
	"context"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"io"
	"math"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// The agent protocol's message types the filter answers with.
const (
	agentSignRequest  = 13
	agentFailure      = 5
	agentSignResponse = 14
)

// agentLength is a length as the protocol writes it, four bytes.
func agentLength(t *testing.T, n int) []byte {
	t.Helper()

	if n >= 0 && n <= math.MaxUint32 {
		return binary.BigEndian.AppendUint32(nil, uint32(n))
	}

	t.Fatalf("%d does not fit the protocol's four-byte length", n)

	return nil
}

// agentString is a protocol string: a length, then the bytes.
func agentString(t *testing.T, data []byte) []byte {
	t.Helper()

	return append(agentLength(t, len(data)), data...)
}

// agentSignMessage is the body of a SIGN_REQUEST for a key blob and some data, with no flags.
func agentSignMessage(t *testing.T, blob, data []byte) []byte {
	t.Helper()

	body := append([]byte{agentSignRequest}, agentString(t, blob)...)
	body = append(body, agentString(t, data)...)

	return binary.BigEndian.AppendUint32(body, 0)
}

// agentExchange sends one message to the agent at sock and returns the type of its answer.
func agentExchange(t *testing.T, sock string, body []byte) byte {
	t.Helper()

	var dialer net.Dialer

	conn, err := dialer.DialContext(t.Context(), "unix", sock)
	if err != nil {
		t.Fatal(err)
	}

	defer func() {
		if err := conn.Close(); err != nil {
			t.Error(err)
		}
	}()

	framed := append(agentLength(t, len(body)), body...)
	if _, err := conn.Write(framed); err != nil {
		t.Fatal(err)
	}

	var length [4]byte
	if _, err := io.ReadFull(conn, length[:]); err != nil {
		t.Fatalf("no answer from the agent: %v", err)
	}

	answer := make([]byte, binary.BigEndian.Uint32(length[:]))
	if _, err := io.ReadFull(conn, answer); err != nil {
		t.Fatalf("a short answer from the agent: %v", err)
	}

	if len(answer) == 0 {
		t.Fatal("an empty answer from the agent")
	}

	return answer[0]
}

// A key blob is the second field of a public key line, decoded.
func publicBlob(t *testing.T, pubFile string) []byte {
	t.Helper()

	fields := strings.Fields(fileText(t, pubFile))
	if len(fields) < 2 {
		t.Fatalf("%s is not a public key line", pubFile)
	}

	blob, err := base64.StdEncoding.DecodeString(fields[1])
	if err != nil {
		t.Fatal(err)
	}

	return blob
}

// ccy's one-key agent lists only its allowed key, but listing is not what guards the other keys of
// the agent behind it: a client can send a sign request for a key it was never shown, and only the
// filter's own refusal stops the agent behind it, which holds that key and would sign. Ssh-keygen
// cannot show this, because it looks the key up in the filtered list first and gives up there, so
// the request is sent as the protocol has it. Signing with the allowed key is the control: it shows
// the request is well formed, so a refusal for the other key is the filter's.
func TestTheOneKeyAgentRefusesToSignWithAKeyItDoesNotList(t *testing.T) {
	t.Parallel()

	agent := startSigningAgent(t)
	dir := t.TempDir()
	held, other := filepath.Join(dir, "held"), filepath.Join(dir, "other")

	for _, key := range []string{held, other} {
		signingMust(t, nil, "ssh-keygen", "-q", "-t", "ed25519", "-N", "", "-C", filepath.Base(key), "-f", key)
		signingMust(t, []string{"SSH_AUTH_SOCK=" + agent}, "ssh-add", "-q", key)
	}

	fingerprint := strings.Fields(signingMust(t, nil, "ssh-keygen", "-l", "-E", "sha256", "-f", held+".pub"))[1]

	signingLibs(t)

	helper := filepath.Join(launcherDir(t), "lib", "ssh_agent_filter.py")

	short, err := os.MkdirTemp("", "sf")
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		if err := os.RemoveAll(short); err != nil {
			t.Error(err)
		}
	})

	sock := filepath.Join(short, "agent.sock")
	cmd := exec.CommandContext(context.WithoutCancel(t.Context()), "python3", "-I", "-B", helper, "--listen", sock, "--upstream", agent,
		"--allow", fingerprint, "--parent-pid", strconv.Itoa(os.Getpid()))

	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		var exit *exec.ExitError

		if err := cmd.Process.Kill(); err != nil && !errors.Is(err, os.ErrProcessDone) {
			t.Error(err)
		}

		if err := cmd.Wait(); err != nil && !errors.As(err, &exit) {
			t.Error(err)
		}
	})

	waitForSigningSocket(t, sock)

	data := []byte("data to sign")

	if got := agentExchange(t, sock, agentSignMessage(t, publicBlob(t, held+".pub"), data)); got != agentSignResponse {
		t.Errorf("a sign request for the allowed key: the answer is type %d, want %d (a signature)", got, agentSignResponse)
	}

	if got := agentExchange(t, sock, agentSignMessage(t, publicBlob(t, other+".pub"), data)); got != agentFailure {
		t.Errorf("a sign request for a key the one-key agent does not list: the answer is type %d, want %d (a refusal), though the agent behind it holds that key", got, agentFailure)
	}
}
