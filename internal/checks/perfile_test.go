package checks

import (
	"bufio"
	"encoding/json"
	"os"
	"sort"
	"testing"
)

// editCorpus is every single-file edit of the shared case table, plus a few
// fixed ones. A new rule that adds its cases to the table is covered here
// without touching this test.
func editCorpus(t *testing.T) []File {
	t.Helper()
	corpus := []File{
		{"src/App.tsx", "render()"},
		{"src/App.tsx", "useEffect(fn)"},
		{"docs/example.md", "useEffect(fn)"},
		{"docs/notes.md", "npm install"},
		{"README.md", ""},
		{"package-lock.json", "{}"},
		{"eslint.config.js", "export default []"},
		{".githooks/pre-commit", "exit 0"},
	}

	table, err := os.Open("../../tests/cases.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	defer table.Close()
	seen := map[File]bool{}
	for _, file := range corpus {
		seen[file] = true
	}
	lines := bufio.NewScanner(table)
	lines.Buffer(nil, 1<<20)
	for lines.Scan() {
		var row struct {
			Input struct {
				Tool map[string]any `json:"tool_input"`
			} `json:"input"`
		}
		if json.Unmarshal(lines.Bytes(), &row) != nil {
			continue
		}
		path := firstText(row.Input.Tool, "path", "file_path", "filePath", "target_file", "targetFile", "notebook_path")
		content := firstText(row.Input.Tool, "content", "contents", "new_string", "old_string", "new_source")
		if file := (File{path, content}); path != "" && !seen[file] {
			seen[file] = true
			corpus = append(corpus, file)
		}
	}
	if len(corpus) < 20 {
		t.Fatalf("only %d edits found in the case table", len(corpus))
	}
	return corpus
}

func firstText(o map[string]any, keys ...string) string {
	for _, key := range keys {
		if text, ok := o[key].(string); ok && text != "" {
			return text
		}
	}
	return ""
}

// One action may change several files, each with its own text. No rule may
// judge the text of one file by the path of another: the action is denied
// exactly when one of its files, taken alone, is denied.
//
// This runs over every registered check, so a rule added later is held to it.
func TestEveryCheckJudgesEachFileOnItsOwn(t *testing.T) {
	corpus := editCorpus(t)
	var names []string
	for name := range registry {
		names = append(names, name)
	}
	sort.Strings(names)

	for _, name := range names {
		check := registry[name]
		alone := make([]bool, len(corpus))
		denied := 0
		for i, file := range corpus {
			alone[i] = check(Action{Files: []File{file}}, DefaultSettings()).Deny
			if alone[i] {
				denied++
			}
		}
		t.Logf("%s: %d of %d edits denied alone", name, denied, len(corpus))

		failures := 0
		for i, first := range corpus {
			for j, second := range corpus {
				got := check(Action{Files: []File{first, second}}, DefaultSettings()).Deny
				if want := alone[i] || alone[j]; got != want && failures < 5 {
					failures++
					t.Errorf("%s: {%q %q} + {%q %q}: denied = %v, want %v", name, first.Path, first.Content, second.Path, second.Content, got, want)
				}
			}
		}
	}
}

// The case Codex reported: a safe change to product code in the same action
// as documentation that only mentions the hook.
func TestMentionInAnotherFileDoesNotBlockProductCode(t *testing.T) {
	safe := File{"src/App.tsx", "render()"}
	mention := File{"docs/example.md", "useEffect(fn)"}
	real := File{"src/Other.tsx", "useEffect(fn)"}

	for _, files := range [][]File{{safe, mention}, {mention, safe}} {
		if v := UseEffect(Action{Files: files}, DefaultSettings()); v.Deny {
			t.Errorf("%v was denied", files)
		}
	}
	for _, files := range [][]File{{safe, mention, real}, {real, mention, safe}} {
		if v := UseEffect(Action{Files: files}, DefaultSettings()); !v.Deny {
			t.Errorf("%v was allowed", files)
		}
	}
}

// A tool call that names several paths and one text writes that text to all
// of them, so each path is judged with it.
func TestEditGivesTheTextToEveryPath(t *testing.T) {
	a := Edit("useEffect()", "README.md", "src/App.tsx")
	if got := a.Paths(); len(got) != 2 || got[0] != "README.md" || got[1] != "src/App.tsx" {
		t.Errorf("paths = %v", got)
	}
	if v := UseEffect(a, DefaultSettings()); !v.Deny {
		t.Error("the product file listed second was allowed")
	}
	if got := Edit("text only").Files; len(got) != 1 || got[0] != (File{"", "text only"}) {
		t.Errorf("text without a path was lost: %v", got)
	}
	if got := Edit(""); len(got.Files) != 0 {
		t.Errorf("an empty edit has files: %v", got.Files)
	}
}
