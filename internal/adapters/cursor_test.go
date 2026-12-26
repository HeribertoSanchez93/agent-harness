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
			want:  checks.Edit("const a = 1", "src/App.tsx"),
		},
		{
			name:  "arguments at the top level",
			input: `{"path":"src/App.tsx","new_string":"a","old_string":"b"}`,
			want:  checks.Edit("a\nb", "src/App.tsx"),
		},
		{
			name:  "multi edit collects nested paths and text",
			input: `{"tool_input":{"edits":[{"path":"a.ts","new_string":"x","old_string":"y"},{"target_file":"b.ts"}]}}`,
			want:  checks.Edit("x\ny", "a.ts", "b.ts"),
		},
		{
			name:  "files as strings and objects",
			input: `{"tool_input":{"files":["a.ts",{"filePath":"b.ts"},7]}}`,
			want:  checks.Edit("", "a.ts", "b.ts"),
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
			want:  checks.Edit("", "src/App.tsx"),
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
	if want := checks.Edit("useEffect()", "src/demo.ipynb"); !reflect.DeepEqual(got, want) {
		t.Errorf("action = %+v, want the notebook path and its new source", got)
	}
}

// An entry of "edits" or "files" may carry its own text. Text that is not
// read is text no rule can deny.
func TestDecodeReadsTheTextOfEveryEntry(t *testing.T) {
	const effect = "useEffect(() => {})"
	for name, input := range map[string]string{
		"files entry with content":  `{"tool_input":{"files":[{"path":"src/App.tsx","content":"` + effect + `"}]}}`,
		"files entry with contents": `{"files":[{"file_path":"src/App.tsx","contents":"` + effect + `"}]}`,
		"edits entry with content":  `{"tool_input":{"path":"src/App.tsx","edits":[{"content":"` + effect + `"}]}}`,
		"edits entry with source":   `{"path":"src/App.tsx","edits":[{"new_source":"` + effect + `"}]}`,
	} {
		got, err := decode([]byte(input))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if want := checks.Edit(effect, "src/App.tsx"); !reflect.DeepEqual(got, want) {
			t.Errorf("%s: action = %+v, want %+v", name, got, want)
		}
		if v := checks.UseEffect(got, checks.DefaultSettings()); !v.Deny {
			t.Errorf("%s: useEffect in product code was allowed", name)
		}
	}
}

// These tools send their texts for the paths they name without saying which
// text goes where, so every path is judged with all of it.
func TestDecodeGivesEveryPathTheTextOfTheCall(t *testing.T) {
	got, err := decode([]byte(`{"files":[{"path":"docs/a.md","content":"useEffect()"},{"path":"src/b.tsx","content":"x"}]}`))
	if err != nil {
		t.Fatal(err)
	}
	if want := checks.Edit("useEffect()\nx", "docs/a.md", "src/b.tsx"); !reflect.DeepEqual(got, want) {
		t.Errorf("action = %+v, want %+v", got, want)
	}
}
