package teams

import (
	"testing"

	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

func TestRelabelOwnerArgs(t *testing.T) {
	h := newHarness(t)

	code := h.app.Run([]string{"internal", "relabel-owner-args", "0 1000 1", "0 2000 1"})
	if want := "(\n!\n(\n-uid\n1000\n)\n-o\n!\n-uid\n1000\n!\n(\n-gid\n2000\n)\n)\n"; code != term.ExitOK || h.Out.String() != want {
		t.Fatalf("code %d, stdout %q, stderr %q", code, h.Out.String(), h.ErrOut.String())
	}

	for name, args := range map[string][]string{
		"no gid map":              {"0 1000 1", ""},
		"an error for a map":      {"Error: no", "0 1000 1"},
		"one map only":            {"0 1000 1"},
		"nothing mapped to uid 0": {"1 100 5", "1 100 5"},
	} {
		h.Out.Reset()
		h.ErrOut.Reset()
		code := h.app.Run(append([]string{"internal", "relabel-owner-args"}, args...))
		if code == term.ExitOK || h.Out.Len() != 0 || h.ErrOut.Len() == 0 {
			t.Errorf("%s: code %d, stdout %q, stderr %q", name, code, h.Out.String(), h.ErrOut.String())
		}
	}
}
