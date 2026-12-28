package checks

import (
	"bufio"
	"encoding/json"
	"os"
	"sort"
	"strings"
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
	if err := lines.Err(); err != nil {
		t.Fatalf("reading the case table: %v", err)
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
// It follows from how a stateless Rule is run (see Rule); this pins it over
// the registered checks with the edits of the case table.
func TestEveryCheckJudgesEachFileOnItsOwn(t *testing.T) {
	corpus := editCorpus(t)
	var names []string
	for name := range registry {
		names = append(names, name)
	}
	sort.Strings(names)

	for _, name := range names {
		check := registry[name].Check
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

// A rule is handed one file at a time, and the command apart from the files.
// It has no way to look at a second file, which is what keeps a rule written
// later from judging the text of one file by the path of another.
func TestARuleSeesOneFileAtATime(t *testing.T) {
	var files []File
	var commands []string
	spy := Rule{
		File:    func(f File, _ Settings) Verdict { files = append(files, f); return allow() },
		Command: func(c string, _ Settings) Verdict { commands = append(commands, c); return allow() },
	}
	action := Action{Files: []File{{"src/a.tsx", "one"}, {"docs/b.md", "two"}, {"", "three"}}, Command: "ls"}

	if v := spy.Check(action, DefaultSettings()); v.Deny {
		t.Fatal("denied")
	}
	if len(files) != 3 || files[0] != action.Files[0] || files[1] != action.Files[1] || files[2] != action.Files[2] {
		t.Errorf("files seen = %v", files)
	}
	if len(commands) != 1 || commands[0] != "ls" {
		t.Errorf("commands seen = %v", commands)
	}
}

// Whatever a rule decides about single files, the action is denied exactly
// when one of its pieces is. The rules here are the kind that used to go
// wrong: they relate a path to a text.
func TestAnActionIsDeniedExactlyWhenAPieceIs(t *testing.T) {
	rules := map[string]Rule{
		"marker in product code": {File: func(f File, _ Settings) Verdict {
			if strings.Contains(f.Path, "src/") && strings.Contains(f.Content, "dangerouslySetInnerHTML") {
				return deny("x", "x")
			}
			return allow()
		}},
		"statement in migrations": {File: func(f File, _ Settings) Verdict {
			if strings.HasPrefix(f.Path, "migrations/") && strings.Contains(f.Content, "DROP TABLE") {
				return deny("x", "x")
			}
			return allow()
		}, Command: func(c string, _ Settings) Verdict {
			if strings.Contains(c, "psql") {
				return deny("x", "x")
			}
			return allow()
		}},
		"files only":   {File: func(f File, _ Settings) Verdict { return allow() }},
		"command only": {Command: func(string, Settings) Verdict { return deny("x", "x") }},
		"empty":        {},
	}
	files := []File{
		{"src/Html.tsx", "dangerouslySetInnerHTML"}, {"src/Ok.tsx", "<div/>"}, {"docs/html.md", "dangerouslySetInnerHTML"},
		{"migrations/001.sql", "DROP TABLE users"}, {"migrations/002.sql", "SELECT 1"}, {"notes.md", "DROP TABLE users"}, {"", "DROP TABLE"},
	}
	commands := []string{"", "ls", "psql -c 'select 1'"}

	for name, rule := range rules {
		pieceDenied := func(f File) bool { return rule.File != nil && rule.File(f, DefaultSettings()).Deny }
		for _, first := range files {
			for _, second := range files {
				for _, command := range commands {
					want := pieceDenied(first) || pieceDenied(second) ||
						(command != "" && rule.Command != nil && rule.Command(command, DefaultSettings()).Deny)
					got := rule.Check(Action{Files: []File{first, second}, Command: command}, DefaultSettings()).Deny
					if got != want {
						t.Errorf("%s: %v + %v + %q: denied = %v, want %v", name, first, second, command, got, want)
					}
				}
			}
		}
	}
}

// The commands of the case table, for the same property across files and
// command: a file never changes how a command is judged, nor the reverse.
func TestEveryCheckJudgesFilesAndCommandApart(t *testing.T) {
	table, err := os.ReadFile("../../tests/cases.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	var commands []string
	for _, line := range strings.Split(string(table), "\n") {
		var row struct {
			Input struct {
				Tool map[string]any `json:"tool_input"`
			} `json:"input"`
		}
		if json.Unmarshal([]byte(line), &row) == nil {
			if c := firstText(row.Input.Tool, "command"); c != "" && len(commands) < 60 {
				commands = append(commands, c)
			}
		}
	}
	if len(commands) < 30 {
		t.Fatalf("only %d commands found in the case table", len(commands))
	}
	files := editCorpus(t)

	for name, rule := range registry {
		for _, command := range commands {
			commandDenied := rule.Check(Action{Command: command}, DefaultSettings()).Deny
			for _, file := range files {
				fileDenied := rule.Check(Action{Files: []File{file}}, DefaultSettings()).Deny
				got := rule.Check(Action{Files: []File{file}, Command: command}, DefaultSettings()).Deny
				if got != (fileDenied || commandDenied) {
					t.Errorf("%s: %v + %q: denied = %v, want %v", name, file, command, got, fileDenied || commandDenied)
				}
			}
		}
	}
}

// A text with no path reaches every rule as a file with an empty path. No
// rule may take the empty path for a protected or a product file.
func TestATextWithNoPathIsAllowedByEveryCheck(t *testing.T) {
	for name, rule := range registry {
		if rule.Subagent != nil {
			// A rule about subagents denies whatever is not one.
			continue
		}
		for _, content := range []string{"", "useEffect(fn)", "npm install", "eslint.config.js", "package-lock.json"} {
			for _, action := range []Action{Edit(content), {Files: []File{{Content: content}}}} {
				if v := rule.Check(action, DefaultSettings()); v.Deny {
					t.Errorf("%s denies %q written to no file: %s", name, content, v.UserMessage)
				}
			}
		}
	}
}

// When two files are denied for different reasons, the first one in the
// action gives the reason.
func TestTheFirstDeniedFileGivesTheReason(t *testing.T) {
	effect := File{"src/App.tsx", "useEffect(fn)"}
	zone := File{".cursor/hooks.json", "{}"}
	alone := func(f File) string { return UseEffect(Action{Files: []File{f}}, DefaultSettings()).UserMessage }
	if alone(effect) == alone(zone) || alone(effect) == "" {
		t.Fatalf("the two files should be denied for different reasons: %q, %q", alone(effect), alone(zone))
	}
	for _, order := range [][]File{{effect, zone}, {zone, effect}} {
		v := UseEffect(Action{Files: order}, DefaultSettings())
		if !v.Deny || v.UserMessage != alone(order[0]) {
			t.Errorf("%v: message = %q, want the one of %q", order, v.UserMessage, order[0].Path)
		}
	}
}

func TestLookupGivesNoCheckForAnUnknownName(t *testing.T) {
	if check, ok := Lookup("no-such-check"); ok || check != nil {
		t.Errorf("Lookup = %v, %v; want nil, false", check != nil, ok)
	}
}
