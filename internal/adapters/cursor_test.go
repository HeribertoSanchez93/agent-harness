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
			name:  "multi edit keeps the text of an entry with its own path",
			input: `{"tool_input":{"edits":[{"path":"a.ts","new_string":"x","old_string":"y"},{"target_file":"b.ts"}]}}`,
			want:  checks.Action{Files: []checks.File{{Path: "a.ts", Content: "x\ny"}, {Path: "b.ts"}}},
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

// When an entry says which text goes to which path, each file is judged with
// its own text, in either order. This is the shape that was denied by mistake.
func TestDecodeKeepsTheTextOfAnEntryWithItsPath(t *testing.T) {
	safe := `{"path":"src/App.tsx","content":"render()"}`
	docs := `{"path":"docs/example.md","content":"useEffect(fn)"}`
	for _, list := range []string{"files", "edits"} {
		for _, entries := range []string{safe + "," + docs, docs + "," + safe} {
			got, err := decode([]byte(`{"tool_input":{"` + list + `":[` + entries + `]}}`))
			if err != nil {
				t.Fatal(err)
			}
			if len(got.Files) != 2 || got.Files[0].Content == got.Files[1].Content {
				t.Fatalf("%s [%s]: files = %+v", list, entries, got.Files)
			}
			if v := checks.UseEffect(got, checks.DefaultSettings()); v.Deny {
				t.Errorf("%s [%s]: a mention in documentation blocked safe product code", list, entries)
			}
		}
	}

	got, err := decode([]byte(`{"files":[` + safe + `,{"path":"src/Other.tsx","content":"useEffect(fn)"}]}`))
	if err != nil {
		t.Fatal(err)
	}
	if v := checks.UseEffect(got, checks.DefaultSettings()); !v.Deny {
		t.Error("useEffect written to product code was allowed")
	}
}

// A text with no stated owner is given to every path the call names.
func TestDecodeGivesUnownedTextToEveryPath(t *testing.T) {
	for name, input := range map[string]string{
		"text of the call":         `{"content":"useEffect()","files":[{"path":"src/b.tsx","content":"x"},"docs/a.md"]}`,
		"entry that names no path": `{"files":[{"content":"useEffect()"},{"path":"src/b.tsx","content":"x"}]}`,
		"path named as a string":   `{"new_string":"useEffect()","files":["src/b.tsx"]}`,
		"code_edit":                `{"target_file":"src/b.tsx","code_edit":"useEffect()"}`,
	} {
		got, err := decode([]byte(input))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if v := checks.UseEffect(got, checks.DefaultSettings()); !v.Deny {
			t.Errorf("%s: useEffect reached product code: %+v", name, got.Files)
		}
	}
}

// A path the call names outside any entry is judged with every text of the
// call, the entries' included: nothing says they are not written to it.
func TestDecodeGivesThePathOfTheCallEveryText(t *testing.T) {
	got, err := decode([]byte(`{"path":"src/App.tsx","edits":[{"path":"docs/e.md","new_string":"useEffect(fn)"}]}`))
	if err != nil {
		t.Fatal(err)
	}
	want := checks.Action{Files: []checks.File{{Path: "src/App.tsx", Content: "useEffect(fn)"}, {Path: "docs/e.md", Content: "useEffect(fn)"}}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("action = %+v, want %+v", got, want)
	}
	if v := checks.UseEffect(got, checks.DefaultSettings()); !v.Deny {
		t.Error("the text of an entry did not reach the product file the call names")
	}
}

func TestCursorDecodeReadsTheSubagentOfASubagentStart(t *testing.T) {
	action, err := Cursor{}.Decode([]byte(`{"hook_event_name":"subagentStart","subagent_id":"a1","subagent_type":"computerUseV2","subagent_model":"claude-sonnet-5-5-high","task":"open the page","is_parallel_worker":false}`))
	if err != nil {
		t.Fatal(err)
	}
	if action.Subagent == nil || action.Subagent.Type != "computerUseV2" || action.Subagent.Model != "claude-sonnet-5-5-high" {
		t.Fatalf("subagent = %+v", action.Subagent)
	}
	if len(action.Files) != 0 || action.Command != "" {
		t.Errorf("a subagent carries no file or command: %+v", action)
	}
}

func TestCursorDecodeTellsASubagentFromAnyOtherEvent(t *testing.T) {
	tests := []struct {
		name, input string
		subagent    bool
		model       string
	}{
		{"a shell command", `{"hook_event_name":"beforeShellExecution","command":"pnpm install"}`, false, ""},
		{"an edit", `{"tool_input":{"file_path":"a.md","content":"x"}}`, false, ""},
		{"the event alone", `{"hook_event_name":"subagentStart"}`, true, ""},
		{"a model that is a number", `{"subagent_model":5}`, true, ""},
		{"the event with no model", `{"hook_event_name":"subagentStart","subagent_type":"explore"}`, true, ""},
		{"a model with no event name", `{"subagent_model":"grok-4.7"}`, true, "grok-4.7"},
		{"a type with no event name", `{"subagent_type":"explore"}`, true, ""},
		{"a model that is not text", `{"hook_event_name":"subagentStart","subagent_model":["grok-4.7"]}`, true, ""},
		{"a null model", `{"hook_event_name":"subagentStart","subagent_model":null}`, true, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			action, err := Cursor{}.Decode([]byte(tt.input))
			if err != nil {
				t.Fatal(err)
			}
			if (action.Subagent != nil) != tt.subagent {
				t.Fatalf("subagent = %+v, want one: %v", action.Subagent, tt.subagent)
			}
			if tt.subagent && action.Subagent.Model != tt.model {
				t.Errorf("model = %q, want %q", action.Subagent.Model, tt.model)
			}
		})
	}
}

// Only Cursor and Grok Build send this event; the adapters that share the
// decoding read no subagent from it.
func TestOtherAdaptersReadNoSubagent(t *testing.T) {
	input := []byte(`{"hook_event_name":"subagentStart","subagent_type":"explore","subagent_model":"grok-4.7"}`)
	for name, adapter := range map[string]Adapter{"claude-code": ClaudeCode{}, "gemini": Gemini{}} {
		if action, err := adapter.Decode(input); err == nil && action.Subagent != nil {
			t.Errorf("%s read a subagent: %+v", name, action.Subagent)
		}
	}
}
