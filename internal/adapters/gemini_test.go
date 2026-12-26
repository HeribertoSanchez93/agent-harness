package adapters

import (
	"bytes"
	"reflect"
	"strings"
	"testing"

	"github.com/HeribertoSanchez93/agent-harness/internal/checks"
)

func TestGeminiDecode(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  checks.Action
	}{
		{
			"run_shell_command",
			`{"session_id":"s","cwd":"/repo","hook_event_name":"BeforeTool","tool_name":"run_shell_command","tool_input":{"command":"npm test","description":"run tests"}}`,
			checks.Action{Command: "npm test"},
		},
		{
			"write_file",
			`{"hook_event_name":"BeforeTool","tool_name":"write_file","tool_input":{"file_path":"/repo/src/App.tsx","content":"useEffect(() => {})"}}`,
			checks.Action{Paths: []string{"/repo/src/App.tsx"}, Content: "useEffect(() => {})"},
		},
		{
			"replace",
			`{"tool_name":"replace","tool_input":{"file_path":"src/App.tsx","old_string":"a","new_string":"b","allow_multiple":true}}`,
			checks.Action{Paths: []string{"src/App.tsx"}, Content: "b\na"},
		},
		{
			// The instruction describes the change; it is not text written to
			// the file, so a rule about file content must not read it.
			"replace does not read its instruction as content",
			`{"tool_name":"replace","tool_input":{"file_path":"src/App.tsx","instruction":"remove the useEffect","old_string":"a","new_string":"b"}}`,
			checks.Action{Paths: []string{"src/App.tsx"}, Content: "b\na"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := (Gemini{}).Decode([]byte(tt.input))
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("action = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestGeminiDecodeRejectsWhatItCannotRead(t *testing.T) {
	for _, input := range []string{
		"", "   \n", "{broken", "null", `"text"`, "[]", "42",
		`{"tool_name":"run_shell_command","tool_input":["npm i"]}`, `{"tool_name":"run_shell_command","tool_input":"npm i"}`,
		`{"tool_input":false}`, `{"tool_input":7}`,
	} {
		if _, err := (Gemini{}).Decode([]byte(input)); err == nil {
			t.Errorf("input %q was accepted", input)
		}
	}
}

// Gemini CLI blocks a tool when the hook exits with 2, and gives what the
// hook wrote to stderr to the agent as the reason.
func TestGeminiRespondDenies(t *testing.T) {
	var stdout, stderr bytes.Buffer
	verdict := checks.Verdict{Deny: true, UserMessage: "Bloqueado: no <npm>", AgentMessage: "usa pnpm & pnpm dlx"}

	if code := (Gemini{}).Respond(&stdout, &stderr, verdict); code != 2 {
		t.Errorf("exit code = %d, want 2", code)
	}
	// With exit code 0 Gemini CLI parses stdout as JSON; nothing may be
	// written there that is not that JSON.
	if stdout.Len() != 0 {
		t.Errorf("stdout = %q, want nothing", stdout.String())
	}
	for _, message := range []string{verdict.UserMessage, verdict.AgentMessage} {
		if !strings.Contains(stderr.String(), message) {
			t.Errorf("stderr = %q, want it to contain %q", stderr.String(), message)
		}
	}
}

func TestGeminiRespondMakesNoDecisionWhenAllowed(t *testing.T) {
	var stdout, stderr bytes.Buffer

	if code := (Gemini{}).Respond(&stdout, &stderr, checks.Verdict{}); code != 0 {
		t.Errorf("exit code = %d, want 0", code)
	}
	if stdout.Len() != 0 || stderr.Len() != 0 {
		t.Errorf("stdout = %q, stderr = %q, want no output", stdout.String(), stderr.String())
	}
}

func TestGeminiRespondDeniesWithoutMessages(t *testing.T) {
	var stdout, stderr bytes.Buffer

	if code := (Gemini{}).Respond(&stdout, &stderr, checks.Verdict{Deny: true}); code != 2 {
		t.Errorf("exit code = %d, want 2", code)
	}
	if strings.TrimSpace(stderr.String()) == "" {
		t.Error("stderr is empty, want a reason for the agent")
	}
}

func TestLookupGemini(t *testing.T) {
	if _, ok := Lookup("gemini"); !ok {
		t.Error(`no adapter registered as "gemini"`)
	}
}
