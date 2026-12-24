package main

import (
	"bytes"
	"encoding/json"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/modroot"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/releasemanifest"
)

func TestRunPrintsTheManifest(t *testing.T) {
	var out bytes.Buffer
	if err := run([]string{modroot.Dir(t), "v1.2.3", "abc"}, &out); err != nil {
		t.Fatal(err)
	}
	var m releasemanifest.Manifest
	if err := json.Unmarshal(out.Bytes(), &m); err != nil || m.Version != "1.2.3" || len(m.Commands) == 0 {
		t.Fatalf("%v: %s", err, out.String())
	}
	if err := run(nil, &out); err == nil {
		t.Fatal("no arguments were accepted")
	}
	if err := run([]string{t.TempDir(), "v1.2.3", "abc"}, &out); err == nil {
		t.Fatal("an empty checkout gave a manifest")
	}
}
