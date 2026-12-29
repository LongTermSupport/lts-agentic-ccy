package ccyguards

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/LongTermSupport/lts-agentic-teamchat/transcript"
)

// fixedMtime is the modification time the fixture is written with: a fixed instant, so no test
// depends on the hour it runs in.
var fixedMtime = time.Date(2026, 10, 8, 12, 0, 0, 0, time.UTC)

const sample = `{"type":"user","timestamp":"2026-10-08T10:00:00.000Z","message":{"content":"hi"}}
{"type":"assistant","message":{"model":"claude-opus-5-5","usage":{"input_tokens":2,"cache_creation_input_tokens":4543,"cache_read_input_tokens":203980,"output_tokens":866}}}
{"type":"assistant","isSidechain":true,"message":{"model":"claude-opus-5-5","usage":{"input_tokens":9,"cache_creation_input_tokens":0,"cache_read_input_tokens":40000}}}
{"type":"assistant","message":{"model":"<synthetic>","usage":{"input_tokens":0,"cache_creation_input_tokens":0,"cache_read_input_tokens":0}}}
{"type":"assistant","message":{"usa`

func write(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, fixedMtime, fixedMtime); err != nil {
		t.Fatal(err)
	}
}

// The transcript package's answers on a transcript with a compaction, a sidechain, a synthetic
// message and a line cut short.
func TestTranscriptAnswers(t *testing.T) {
	f := filepath.Join(t.TempDir(), "t.jsonl")
	write(t, f, sample+"\n"+
		`{"type":"user","timestamp":"2026-10-08T10:05:00.120Z","message":{"content":"continue"}}`+"\n"+
		`{"type":"system","subtype":"compact_boundary","timestamp":"2026-10-08T10:06:30.500Z","compactMetadata":{"postTokens":9000}}`+"\n")
	if got, err := transcript.ContextTokens(f); err != nil || got != 9000 {
		t.Fatalf("got %d, %v", got, err)
	}
	for _, c := range []struct {
		fn    func(string, int64) (bool, error)
		since int64
		want  bool
	}{{transcript.TookInputSince, 1791453900, true}, {transcript.CompactedSince, 1791453990, true}, {transcript.TookInputSince, 1791453901, false}, {transcript.CompactedSince, 1791453991, false}} {
		if got, err := c.fn(f, c.since); err != nil || got != c.want {
			t.Fatalf("since %d: got %v, %v", c.since, got, err)
		}
	}
	if got, err := transcript.Dir("cc", "/p/my proj/v1.2", "/h"); err != nil || got != "/h/projects/-p-my-proj-v1-2" {
		t.Fatalf("Dir: got %q, %v", got, err)
	}
}
