package adapters

import (
	"bytes"
	"reflect"
	"strings"
	"testing"

	"github.com/HeribertoSanchez93/agent-harness/internal/checks"
)

func TestClaudeCodeDecode(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  checks.Action
	}{
		{
			"Bash",
			`{"session_id":"s","cwd":"/repo","hook_event_name":"PreToolUse","tool_name":"Bash","tool_input":{"command":"npm test","description":"run tests"}}`,
			checks.Action{Command: "npm test"},
		},
		{
			"Write",
			`{"hook_event_name":"PreToolUse","tool_name":"Write","tool_input":{"file_path":"src/App.tsx","content":"useEffect(() => {})"}}`,
			checks.Action{Paths: []string{"src/App.tsx"}, Content: "useEffect(() => {})"},
		},
		{
			"Edit",
			`{"tool_name":"Edit","tool_input":{"file_path":"src/App.tsx","old_string":"a","new_string":"b"}}`,
			checks.Action{Paths: []string{"src/App.tsx"}, Content: "b\na"},
		},
		{
			"MultiEdit",
			`{"tool_name":"MultiEdit","tool_input":{"file_path":"src/App.tsx","edits":[{"old_string":"a","new_string":"b"},{"old_string":"c","new_string":"d"}]}}`,
			checks.Action{Paths: []string{"src/App.tsx"}, Content: "b\na\nd\nc"},
		},
		{
			"NotebookEdit",
			`{"tool_name":"NotebookEdit","tool_input":{"notebook_path":"src/demo.ipynb","new_source":"useEffect()"}}`,
			checks.Action{Paths: []string{"src/demo.ipynb"}, Content: "useEffect()"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := (ClaudeCode{}).Decode([]byte(tt.input))
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("action = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestClaudeCodeDecodeRejectsWhatItCannotRead(t *testing.T) {
	for _, input := range []string{
		"", "   \n", "{broken", "null", `"text"`, "[]", "42",
		`{"tool_name":"Bash","tool_input":["npm i"]}`, `{"tool_name":"Bash","tool_input":"npm i"}`,
		`{"tool_input":false}`, `{"tool_input":7}`,
	} {
		if _, err := (ClaudeCode{}).Decode([]byte(input)); err == nil {
			t.Errorf("input %q was accepted", input)
		}
	}
}

// Claude Code blocks a tool call when the hook exits with 2, and gives what
// the hook wrote to stderr back to the model.
func TestClaudeCodeRespondDenies(t *testing.T) {
	var stdout, stderr bytes.Buffer
	verdict := checks.Verdict{Deny: true, UserMessage: "Bloqueado: no <npm>", AgentMessage: "usa pnpm & pnpm dlx"}

	if code := (ClaudeCode{}).Respond(&stdout, &stderr, verdict); code != 2 {
		t.Errorf("exit code = %d, want 2", code)
	}
	if stdout.Len() != 0 {
		t.Errorf("stdout = %q, want nothing: output there could be read as a decision", stdout.String())
	}
	for _, message := range []string{verdict.UserMessage, verdict.AgentMessage} {
		if !strings.Contains(stderr.String(), message) {
			t.Errorf("stderr = %q, want it to contain %q", stderr.String(), message)
		}
	}
}

// An allowed action must leave the decision to Claude Code's own permission
// flow. Answering "allow" would skip the prompts the user configured.
func TestClaudeCodeRespondMakesNoDecisionWhenAllowed(t *testing.T) {
	var stdout, stderr bytes.Buffer

	if code := (ClaudeCode{}).Respond(&stdout, &stderr, checks.Verdict{}); code != 0 {
		t.Errorf("exit code = %d, want 0", code)
	}
	if stdout.Len() != 0 || stderr.Len() != 0 {
		t.Errorf("stdout = %q, stderr = %q, want no output", stdout.String(), stderr.String())
	}
}

func TestClaudeCodeRespondDeniesWithoutMessages(t *testing.T) {
	var stdout, stderr bytes.Buffer

	if code := (ClaudeCode{}).Respond(&stdout, &stderr, checks.Verdict{Deny: true}); code != 2 {
		t.Errorf("exit code = %d, want 2", code)
	}
	if strings.TrimSpace(stderr.String()) == "" {
		t.Error("stderr is empty, want a reason for the model")
	}
}

func TestLookup(t *testing.T) {
	for _, name := range []string{"cursor", "claude-code"} {
		if _, ok := Lookup(name); !ok {
			t.Errorf("no adapter registered as %q", name)
		}
	}
	if _, ok := Lookup("claude"); ok {
		t.Error(`"claude" is registered; the name is "claude-code"`)
	}
}
