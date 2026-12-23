package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTheCommandAnswersItsVersionAndItsHelp(t *testing.T) {
	for _, flag := range []string{"--version", "--help"} {
		var stdout, stderr strings.Builder
		if code := start([]string{flag}, &stdout, &stderr); code != 0 || stdout.Len() == 0 {
			t.Errorf("%s: exit %d, stdout %q, stderr %q", flag, code, stdout.String(), stderr.String())
		}
	}
}

// `ccy` is a shell alias, so a unit finds none on its PATH: the reader runs in this process. Its
// cache time is the writer's, whatever the environment says.
func TestTheReaderNeedsNoCcyOnThePathAndKeepsItsOwnCacheTime(t *testing.T) {
	// The PATH holds a curl, which the reader asks for, and nothing named ccy. No token means
	// it is never run.
	bin := t.TempDir()

	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}

	if err := os.Symlink(self, filepath.Join(bin, "curl")); err != nil {
		t.Fatal(err)
	}

	t.Setenv("PATH", bin)

	environ := []string{"HOME=" + t.TempDir(), "CCY_USAGE_TTL=not-a-number"}

	out, err := reader(environ)(context.Background())
	if err == nil {
		t.Error("a pool with no token read as a success")
	}

	var doc struct {
		Schema int    `json:"schema"`
		Error  string `json:"error"`
	}
	if jsonErr := json.Unmarshal(out, &doc); jsonErr != nil {
		t.Fatalf("not JSON: %v\n%s", jsonErr, out)
	}

	if doc.Schema != 1 || !strings.Contains(doc.Error, "no token directory") {
		t.Fatalf("schema %d, error %q", doc.Schema, doc.Error)
	}
}
