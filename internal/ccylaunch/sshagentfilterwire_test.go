package ccylaunch

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"path/filepath"
	"testing"
)

// The filter's reading of what an agent behind it sends, and of a sign request: the agent protocol
// is length-prefixed, so a message with bytes left over or short of what it says is refused, not
// guessed at. A real agent never sends such a message, so a scripted one stands behind the filter.

// scriptedAgent answers every request with the same message until the test ends.
func scriptedAgent(t *testing.T, sock string, answer []byte) {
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

	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}

			go answerEvery(t, conn, answer)
		}
	}()
}

// answerEvery reads each request on conn and answers it with the one scripted message.
func answerEvery(t *testing.T, conn net.Conn, answer []byte) {
	t.Helper()

	defer func() {
		if err := conn.Close(); err != nil && !errors.Is(err, net.ErrClosed) {
			t.Error(err)
		}
	}()

	for {
		var length [4]byte
		if _, err := io.ReadFull(conn, length[:]); err != nil {
			return
		}

		if _, err := io.CopyN(io.Discard, conn, int64(binary.BigEndian.Uint32(length[:]))); err != nil {
			return
		}

		if _, err := conn.Write(message(t, answer)); err != nil {
			return
		}
	}
}

func TestAnIdentitiesAnswerThatIsNotWellFormedIsRefused(t *testing.T) {
	t.Parallel()

	w := newFilterWorld(t)
	blob := publicBlob(t, w.keyA+".pub")

	good := append([]byte{agentIdentitiesAnswer}, agentLength(t, 1)...)
	good = append(good, agentString(t, blob)...)
	good = append(good, agentString(t, []byte("a comment"))...)

	for i, c := range []struct {
		name   string
		answer []byte
	}{
		{"trailing bytes", append(append([]byte{}, good...), 0)},
		{"a truncated answer", good[:len(good)-2]},
		{"not an identities answer", []byte{agentFailure}},
	} {
		name := c.name
		upstream := filepath.Join(w.dir, "scripted-"+string(rune('a'+i))+".sock")
		scriptedAgent(t, upstream, c.answer)

		listen := filepath.Join(w.dir, "front-"+string(rune('a'+i))+".sock")
		w.start(listen, []string{w.fpA}, upstream)

		conn := dialAgent(t, listen)
		if _, err := conn.Write(message(t, []byte{agentRequestIdentities})); err != nil {
			t.Fatal(err)
		}

		if got := readAnswer(t, conn); !bytes.Equal(got, []byte{agentFailure}) {
			t.Errorf("%s: the filter passes it on or hangs up instead of refusing: %v", name, got)
		}
	}

	upstream, listen := filepath.Join(w.dir, "scripted-good.sock"), filepath.Join(w.dir, "front-good.sock")
	scriptedAgent(t, upstream, good)
	w.start(listen, []string{w.fpA}, upstream)

	conn := dialAgent(t, listen)
	if _, err := conn.Write(message(t, []byte{agentRequestIdentities})); err != nil {
		t.Fatal(err)
	}

	if got := readAnswer(t, conn); !bytes.Equal(got, good) {
		t.Errorf("a well-formed answer with the allowed key is passed on whole: %v", got)
	}
}

func TestASignRequestThatIsNotKeyDataAndFlagsIsRefused(t *testing.T) {
	t.Parallel()

	w := newFilterWorld(t)
	blob := publicBlob(t, w.keyA+".pub")
	request := agentSignMessage(t, blob, []byte("data"))

	if got := w.exchange(request); len(got) == 0 || got[0] != agentSignResponse {
		t.Fatalf("a well-formed sign request for the allowed key is not signed: %v", got)
	}

	for _, c := range []struct {
		name string
		bad  []byte
	}{
		{"trailing bytes", append(append([]byte{}, request...), 0)},
		{"no flags", request[:len(request)-4]},
	} {
		if got := w.exchange(c.bad); !bytes.Equal(got, []byte{agentFailure}) {
			t.Errorf("a sign request with %s is relayed: %v", c.name, got)
		}
	}
}
