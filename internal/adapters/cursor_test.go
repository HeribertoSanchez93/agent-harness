package adapters

import (
	"bytes"
	"io"
	"reflect"
	"testing"

	"github.com/HeribertoSanchez93/agent-harness/internal/checks"
)

func TestCursorDecode(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  checks.Action
	}{
		{
			name:  "write under tool_input",
			input: `{"tool_input":{"file_path":"src/App.tsx","content":"const a = 1"}}`,
			want:  checks.Action{Paths: []string{"src/App.tsx"}, Content: "const a = 1"},
		},
		{
			name:  "arguments at the top level",
			input: `{"path":"src/App.tsx","new_string":"a","old_string":"b"}`,
			want:  checks.Action{Paths: []string{"src/App.tsx"}, Content: "a\nb"},
		},
		{
			name:  "multi edit collects nested paths and text",
			input: `{"tool_input":{"edits":[{"path":"a.ts","new_string":"x","old_string":"y"},{"target_file":"b.ts"}]}}`,
			want:  checks.Action{Paths: []string{"a.ts", "b.ts"}, Content: "x\ny"},
		},
		{
			name:  "files as strings and objects",
			input: `{"tool_input":{"files":["a.ts",{"filePath":"b.ts"},7]}}`,
			want:  checks.Action{Paths: []string{"a.ts", "b.ts"}},
		},
		{
			name:  "shell command",
			input: `{"tool_input":{"command":"pnpm install"}}`,
			want:  checks.Action{Command: "pnpm install"},
		},
		{
			name:  "alternative command keys",
			input: `{"tool_input":{"shell_command":"ls"}}`,
			want:  checks.Action{Command: "ls"},
		},
		{
			name:  "command next to tool_input",
			input: `{"command":"ls","tool_input":{}}`,
			want:  checks.Action{Command: "ls"},
		},
		{
			name:  "null tool_input falls back to the top level",
			input: `{"tool_input":null,"path":"src/App.tsx"}`,
			want:  checks.Action{Paths: []string{"src/App.tsx"}},
		},
		{
			name:  "non-string values are ignored",
			input: `{"tool_input":{"path":7,"content":null,"command":false}}`,
			want:  checks.Action{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Cursor{}.Decode([]byte(tt.input))
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("got %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestCursorDecodeRejectsWhatItCannotRead(t *testing.T) {
	for _, input := range []string{
		"", "   \n", "{broken", "null", `"text"`, "[]", "42",
		`{"tool_input":["src/App.tsx"]}`, `{"tool_input":"src/App.tsx"}`,
		`{"tool_input":""}`, `{"tool_input":false}`, `{"tool_input":7}`,
	} {
		if _, err := (Cursor{}).Decode([]byte(input)); err == nil {
			t.Errorf("input %q was accepted", input)
		}
	}
}

func TestCursorRespond(t *testing.T) {
	tests := []struct {
		name    string
		verdict checks.Verdict
		want    string
	}{
		{"allow", checks.Verdict{}, `{"permission":"allow"}` + "\n"},
		{
			"deny keeps both messages and does not escape them",
			checks.Verdict{Deny: true, UserMessage: "no <npm>", AgentMessage: "usa pnpm & pnpm dlx"},
			`{"permission":"deny","user_message":"no <npm>","agent_message":"usa pnpm & pnpm dlx"}` + "\n",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var out bytes.Buffer
			if code := (Cursor{}).Respond(&out, io.Discard, tt.verdict); code != 0 {
				t.Errorf("exit code = %d, want 0", code)
			}
			if out.String() != tt.want {
				t.Errorf("output = %q, want %q", out.String(), tt.want)
			}
		})
	}
}

// The argument names of a notebook edit are read for every harness.
func TestCursorDecodeReadsNotebookEdits(t *testing.T) {
	got, err := (Cursor{}).Decode([]byte(`{"tool_input":{"notebook_path":"src/demo.ipynb","new_source":"useEffect()"}}`))
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Paths) != 1 || got.Paths[0] != "src/demo.ipynb" || got.Content != "useEffect()" {
		t.Errorf("action = %+v, want the notebook path and its new source", got)
	}
}
