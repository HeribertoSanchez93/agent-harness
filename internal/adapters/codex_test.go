package adapters

import (
	"bytes"
	"encoding/json"
	"reflect"
	"testing"

	"github.com/HeribertoSanchez93/agent-harness/internal/checks"
)

func codexAdapter(t *testing.T) Adapter {
	t.Helper()
	a, ok := Lookup("codex")
	if !ok {
		t.Fatal("codex adapter not registered")
	}
	return a
}

func codexInput(t *testing.T, tool, command string) []byte {
	t.Helper()
	data, err := json.Marshal(map[string]any{
		"tool_name": tool, "tool_input": map[string]string{"command": command},
	})
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestCodexDecode(t *testing.T) {
	const (
		app   = "*** Add File: src/App.tsx\n+render()"
		doc   = "*** Add File: docs/example.md\n+useEffect(fn)"
		other = "*** Add File: src/Other.tsx\n+useEffect(fn)"
	)
	appFile := checks.File{Path: "src/App.tsx", Content: "render()"}
	docFile := checks.File{Path: "docs/example.md", Content: "useEffect(fn)"}
	tests := []struct {
		name, patch string
		files       []checks.File
		rule        string
		deny        bool
	}{
		{
			"product code", "*** Add File: src/App.tsx\n+useEffect(fn)",
			[]checks.File{{Path: "src/App.tsx", Content: "useEffect(fn)"}}, "use-effect", true,
		},
		{
			"lockfile", "*** Add File: package-lock.json\n+{}",
			[]checks.File{{Path: "package-lock.json", Content: "{}"}}, "pnpm-only", true,
		},
		{
			"config", "*** Update File: eslint.config.js\n@@\n-old\n+new",
			[]checks.File{{Path: "eslint.config.js", Content: "old\nnew"}}, "lint-config", true,
		},
		{
			"rename into product", "*** Update File: docs/a.md\n*** Move to: src/a.tsx\n@@\n+useEffect(fn)",
			[]checks.File{
				{Path: "docs/a.md", Content: "useEffect(fn)"},
				{Path: "src/a.tsx", Content: "useEffect(fn)"},
			}, "use-effect", true,
		},
		{
			"absolute path", "*** Update File: /repo/src/App.tsx\n@@ function App\n context\n-useEffect(fn)\n+safe()",
			[]checks.File{{Path: "/repo/src/App.tsx", Content: "useEffect(fn)\nsafe()"}}, "use-effect", true,
		},
		{
			"windows", "*** Delete File: C:\\repo\\package-lock.json",
			[]checks.File{{Path: `C:\repo\package-lock.json`}}, "pnpm-only", true,
		},
		{
			"multiple files and hunks", "*** Add File: a b\n+first\n*** Delete File: b\n*** Update File: c\n@@\n-previous\n+next\n@@ public\n last\n+final\n*** End of File\n*** Delete File: eslint.config.js",
			[]checks.File{
				{Path: "a b", Content: "first"},
				{Path: "b"},
				{Path: "c", Content: "previous\nnext\nfinal"},
				{Path: "eslint.config.js"},
			}, "lint-config", true,
		},
		{
			"context is not an edit", "*** Update File: src/App.tsx\r\n@@\r\n useEffect(fn)\r\n+ok",
			[]checks.File{{Path: "src/App.tsx", Content: "ok"}}, "use-effect", false,
		},
		{
			"product then docs", app + "\n" + doc,
			[]checks.File{appFile, docFile}, "use-effect", false,
		},
		{
			"docs then product", doc + "\n" + app,
			[]checks.File{docFile, appFile}, "use-effect", false,
		},
		{
			"product violation after docs", app + "\n" + doc + "\n" + other,
			[]checks.File{appFile, docFile, {Path: "src/Other.tsx", Content: "useEffect(fn)"}}, "use-effect", true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			input := codexInput(t, "apply_patch", "*** Begin Patch\n"+tt.patch+"\n*** End Patch\n")
			got, err := codexAdapter(t).Decode(input)
			want := checks.Action{Files: tt.files}
			if err != nil || !reflect.DeepEqual(got, want) {
				t.Fatalf("Decode = %#v, %v; want %#v", got, err, want)
			}
			check, ok := checks.Lookup(tt.rule)
			if !ok {
				t.Fatalf("unknown rule %q", tt.rule)
			}
			if deny := check(got, checks.DefaultSettings()).Deny; deny != tt.deny {
				t.Errorf("%s: deny = %v, want %v", tt.rule, deny, tt.deny)
			}
		})
	}
}

func TestCodexShell(t *testing.T) {
	cmd := "  Write-Output '*** Begin Patch'  "
	got, err := codexAdapter(t).Decode(codexInput(t, "Bash", cmd))
	if err != nil || !reflect.DeepEqual(got, checks.Action{Command: cmd}) {
		t.Fatalf("%#v, %v", got, err)
	}
}

func TestCodexToolName(t *testing.T) {
	const args = `"tool_input":{"command":"*** Begin Patch\n*** Add File: src/App.tsx\n+render()\n*** End Patch"}`
	for _, name := range []string{`7`, `{}`, `[]`, `false`, `null`, `""`, `"  "`} {
		t.Run(name, func(t *testing.T) {
			input := []byte(`{"tool_name":` + name + `,` + args + `}`)
			if _, err := codexAdapter(t).Decode(input); err == nil {
				t.Fatalf("accepted invalid tool_name %s", name)
			}
		})
	}

	t.Run("omitted", func(t *testing.T) {
		got, err := codexAdapter(t).Decode([]byte(`{` + args + `}`))
		want := checks.Action{Files: []checks.File{{Path: "src/App.tsx", Content: "render()"}}}
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Fatalf("Decode = %#v, %v; want %#v", got, err, want)
		}
	})
}

func TestCodexRejectsPathlessEdits(t *testing.T) {
	for _, input := range []string{
		`{"tool_input":{"content":"render()"}}`,
		`{"tool_input":{"edits":[{"new_string":"render()"}]}}`,
		`{"tool_input":{"file_path":"","content":"render()","command":"  "}}`,
	} {
		if _, err := codexAdapter(t).Decode([]byte(input)); err == nil {
			t.Errorf("accepted edit without a path or command: %s", input)
		}
	}
}

func TestCodexRejectsUnreadableInput(t *testing.T) {
	for _, input := range []string{"", "{", "null", "{}", `{"tool_input":[]}`, `{"tool_input":{"command":false}}`, `{"tool_name":"apply_patch","tool_input":{"file_path":"a"}}`, `{"tool_name":"Bash","tool_input":{"command":""}}`} {
		if _, err := codexAdapter(t).Decode([]byte(input)); err == nil {
			t.Errorf("accepted %q", input)
		}
	}
	for _, patch := range []string{
		"echo test", "*** Begin Patch\n*** Delete File: a", "*** Begin Patch\n*** End Patch",
		"*** Begin Patch\n*** Add File:  \n+text\n*** End Patch",
		"*** Begin Patch\n*** Delete File: a\n*** Unknown: b\n*** End Patch",
		"*** Begin Patch\n*** Add File: a\n-not added\n*** End Patch",
		"*** Begin Patch\n*** Update File: a\n@@\n context\n*** End Patch",
		"*** Begin Patch\n*** Update File: a\n*** Move to: \n+x\n*** End Patch",
		"*** Begin Patch\n*** Update File: a\n@@\n+x\n@@\n*** End Patch",
		"*** Begin Patch\n*** Update File: a\n+x\n*** End of File\n+y\n*** End Patch",
	} {
		if _, err := codexAdapter(t).Decode(codexInput(t, "apply_patch", patch)); err == nil {
			t.Errorf("accepted %q", patch)
		}
	}
}

func TestCodexRespond(t *testing.T) {
	for _, tt := range []struct {
		name    string
		verdict checks.Verdict
		code    int
		reason  string
	}{
		{"allow", checks.Verdict{}, 0, ""},
		{"deny", checks.Verdict{Deny: true, UserMessage: "blocked", AgentMessage: "fix"}, 2, "blocked\nfix\n"},
		{"default reason", checks.Verdict{Deny: true}, 2, "Bloqueado por una regla del harness.\n"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var out, errOut bytes.Buffer
			code := codexAdapter(t).Respond(&out, &errOut, tt.verdict)
			if code != tt.code || out.Len() != 0 || errOut.String() != tt.reason {
				t.Fatalf("exit=%d stdout=%q stderr=%q", code, out.String(), errOut.String())
			}
		})
	}
}
