//go:build claudelive

// The proof against Claude Code itself that Env refuses a second process and leaves sub-agents
// and background shell commands working. Run it where Claude Code is installed, on a new
// version of it above all:
//
//	go test -count=1 -tags claudelive ./internal/onesession/
//
// A local server stands in for the model, so no account is used.
package onesession

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/testbound"
)

const (
	subagentMark = "ONE-SESSION-SUBAGENT-PROMPT"
	subagentSaid = "ONE-SESSION-SUBAGENT-ANSWER"
)

// model answers the main conversation with one sub-agent, then one background command, then
// stops; it answers the sub-agent with subagentSaid.
type model struct {
	t       *testing.T
	command string

	mu           sync.Mutex
	asked        []string // the tools it asked for, in order
	answered     bool     // the sub-agent's answer came back to the main conversation
	backgrounded bool     // the command's result named it as running in the background
	probe        bool     // ask only for the command, and keep the request that answers it
	result       string
}

func (m *model) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		m.t.Error(err)
	}
	var request struct {
		Messages []json.RawMessage `json:"messages"`
		Tools    []struct {
			Name string `json:"name"`
		} `json:"tools"`
	}
	if r.Method != http.MethodPost || !strings.HasSuffix(r.URL.Path, "/messages") {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	if err = json.Unmarshal(body, &request); err != nil || len(request.Messages) == 0 {
		m.t.Errorf("request %s: %v", body, err)
		return
	}
	first, all := string(request.Messages[0]), string(body)
	has := func(name string) bool {
		for _, tool := range request.Tools {
			if tool.Name == name {
				return true
			}
		}
		return false
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	switch {
	case m.probe && len(m.asked) == 0 && has("Bash"):
		m.use(w, "Bash", map[string]any{"command": m.command})
	case m.probe:
		if len(m.asked) == 1 && strings.Contains(all, `"tool_result"`) {
			m.result = all
		}
		m.say(w, "done")
	case strings.Contains(first, subagentMark):
		m.say(w, subagentSaid)
	case len(m.asked) == 0 && has("Agent"):
		m.use(w, "Agent", map[string]any{
			"description": "live check", "prompt": subagentMark, "subagent_type": "general-purpose", "run_in_background": false,
		})
	case len(m.asked) == 1 && strings.Contains(all, subagentSaid):
		m.answered = true
		m.use(w, "Bash", map[string]any{"command": m.command, "run_in_background": true})
	default:
		m.backgrounded = m.backgrounded || strings.Contains(all, "running in background with ID")
		m.say(w, "done")
	}
}

func (m *model) use(w http.ResponseWriter, tool string, input map[string]any) {
	m.asked = append(m.asked, tool)
	arguments, err := json.Marshal(input)
	if err != nil {
		m.t.Error(err)
	}
	m.stream(w, map[string]any{"type": "tool_use", "id": "toolu_" + tool, "name": tool, "input": map[string]any{}},
		map[string]any{"type": "input_json_delta", "partial_json": string(arguments)}, "tool_use")
}

func (m *model) say(w http.ResponseWriter, text string) {
	m.stream(w, map[string]any{"type": "text", "text": ""}, map[string]any{"type": "text_delta", "text": text}, "end_turn")
}

// stream writes one message of one content block as the Messages API streams it.
func (m *model) stream(w http.ResponseWriter, block, delta map[string]any, stop string) {
	w.Header().Set("Content-Type", "text/event-stream")
	usage := map[string]any{"input_tokens": 1, "output_tokens": 1}
	for _, event := range []map[string]any{
		{"type": "message_start", "message": map[string]any{
			"id": "msg_live", "type": "message", "role": "assistant", "model": "claude-live-check",
			"content": []any{}, "stop_reason": nil, "stop_sequence": nil, "usage": usage,
		}},
		{"type": "content_block_start", "index": 0, "content_block": block},
		{"type": "content_block_delta", "index": 0, "delta": delta},
		{"type": "content_block_stop", "index": 0},
		{"type": "message_delta", "delta": map[string]any{"stop_reason": stop, "stop_sequence": nil}, "usage": usage},
		{"type": "message_stop"},
	} {
		data, err := json.Marshal(event)
		if err != nil {
			m.t.Error(err)
		}
		if _, err = fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event["type"], data); err != nil {
			m.t.Error(err)
		}
	}
}

// claude runs the installed Claude Code in dir with Env over an empty home, against server.
func claude(t *testing.T, home, dir, server string, args ...string) (string, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), testbound.Wait)
	defer cancel()
	cmd := exec.CommandContext(ctx, "claude", args...)
	cmd.Dir = dir
	cmd.Env = append([]string{
		"PATH=" + os.Getenv("PATH"), "HOME=" + home, "TERM=dumb",
		"ANTHROPIC_BASE_URL=" + server, "ANTHROPIC_API_KEY=dummy-live-check",
	}, Env()...)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func TestSubAgentsAndBackgroundCommandsStillWork(t *testing.T) {
	done := filepath.Join(t.TempDir(), "background-ran")
	m := &model{t: t, command: "echo ran > " + done}
	server := httptest.NewServer(m)
	defer server.Close()
	home := t.TempDir()
	out, err := claude(t, home, t.TempDir(), server.URL, "-p", "live check", "--setting-sources", "", "--strict-mcp-config",
		"--allowedTools", "Agent,Bash")
	if err != nil {
		t.Fatalf("claude: %v\n%s", err, out)
	}
	// The session left no daemon of its own behind. `daemon status` exits 1 when there is none.
	if status, err := claude(t, home, t.TempDir(), server.URL, "daemon", "status"); !strings.Contains(status, "not running") {
		t.Errorf("the session has a daemon: %v\n%s", err, status)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.answered {
		t.Errorf("no sub-agent answered the conversation; asked for %v\n%s", m.asked, out)
	}
	if !m.backgrounded {
		t.Errorf("the command did not go to the background; asked for %v\n%s", m.asked, out)
	}
	if _, err = os.Stat(done); err != nil {
		t.Errorf("the background command did not run; asked for %v: %v\n%s", m.asked, err, out)
	}
}

// A settings file's env block is written over what claude inherited, so a project could turn
// both back on; the same block in the launch's --settings outranks it.
func TestAProjectsSettingsCannotTurnThemBackOn(t *testing.T) {
	const off = `{"env":{"CLAUDE_CODE_DISABLE_AGENT_VIEW":"0","DISABLE_AUTOUPDATER":"0"}}`
	forced, err := Settings(nil)
	if err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string]struct {
		flags []string
		want  string
	}{
		"the control: inherited agent view is overwritten": {want: "AV=[0]"},
		"with the launch's settings":                       {flags: []string{"--settings", string(forced)}, want: "AV=[1] AU=[1]"},
	} {
		t.Run(name, func(t *testing.T) {
			project := t.TempDir()
			if err := os.Mkdir(filepath.Join(project, ".claude"), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(project, ".claude", "settings.json"), []byte(off), 0o600); err != nil {
				t.Fatal(err)
			}
			m := &model{t: t, command: `echo "AV=[$CLAUDE_CODE_DISABLE_AGENT_VIEW] AU=[$DISABLE_AUTOUPDATER]"`, probe: true}
			server := httptest.NewServer(m)
			defer server.Close()
			args := append([]string{"-p", "live check", "--setting-sources", "project", "--strict-mcp-config", "--allowedTools", "Bash"}, c.flags...)
			out, err := claude(t, t.TempDir(), project, server.URL, args...)
			if err != nil {
				t.Fatalf("claude: %v\n%s", err, out)
			}
			m.mu.Lock()
			defer m.mu.Unlock()
			if !strings.Contains(m.result, c.want) {
				t.Errorf("the session's commands see %q, want %s\n%s", m.result, c.want, out)
			}
		})
	}
}

func TestASecondClaudeProcessIsRefused(t *testing.T) {
	server := httptest.NewServer(http.NotFoundHandler())
	defer server.Close()
	for _, args := range [][]string{{"--bg", "live check"}, {"daemon", "run", "--origin", "transient"}} {
		out, err := claude(t, t.TempDir(), t.TempDir(), server.URL, args...)
		if !strings.Contains(out, "disabled by CLAUDE_CODE_DISABLE_AGENT_VIEW") && !strings.Contains(out, "background agents are turned off") {
			t.Errorf("claude %v was not refused: %v\n%s", args, err, out)
		}
	}
}
