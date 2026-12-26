package apply

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/HeribertoSanchez93/agent-harness/internal/adapters"
	"github.com/HeribertoSanchez93/agent-harness/internal/checks"
)

var repo = os.DirFS("../..")

func run(t *testing.T, target string, opts Options) error {
	t.Helper()
	opts.Target = target
	return Run(repo, opts, &bytes.Buffer{})
}

func mustRun(t *testing.T, target string, opts Options) {
	t.Helper()
	if err := run(t, target, opts); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, path ...string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(path...))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func exists(path ...string) bool {
	_, err := os.Stat(filepath.Join(path...))
	return err == nil
}

func write(t *testing.T, content string, path ...string) {
	t.Helper()
	file := filepath.Join(path...)
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

var declaredHook = regexp.MustCompile(`harness check ([a-z-]+) --from ([a-z-]+)`)

// commands returns the "check harness" pairs a configuration file declares.
func commands(t *testing.T, path ...string) []string {
	t.Helper()
	var found []string
	for _, m := range declaredHook.FindAllStringSubmatch(read(t, path...), -1) {
		found = append(found, m[1]+" "+m[2])
	}
	return found
}

func TestApplyInstallsTheRulesForEveryHarness(t *testing.T) {
	target := t.TempDir()
	mustRun(t, target, Options{Stacks: []string{"react"}})

	agents := read(t, target, "AGENTS.md")
	for _, want := range []string{"Reglas del stack React", "Tope de subagentes"} {
		if !strings.Contains(agents, want) {
			t.Errorf("AGENTS.md lacks %q", want)
		}
	}
	if got := read(t, target, "CLAUDE.md"); !strings.Contains(got, "@AGENTS.md") {
		t.Errorf("CLAUDE.md = %q, want it to import AGENTS.md", got)
	}

	var gemini struct {
		Context struct {
			FileName []string `json:"fileName"`
		} `json:"context"`
	}
	if err := json.Unmarshal([]byte(read(t, target, ".gemini", "settings.json")), &gemini); err != nil {
		t.Fatal(err)
	}
	if !contains(gemini.Context.FileName, "AGENTS.md") {
		t.Errorf("Gemini CLI context files = %v, want AGENTS.md among them", gemini.Context.FileName)
	}
}

func TestApplyDeclaresEveryCheckOfTheStackInEveryHarness(t *testing.T) {
	target := t.TempDir()
	mustRun(t, target, Options{Stacks: []string{"react"}})

	files := map[string][]string{
		"cursor":      {".cursor", "hooks.json"},
		"claude-code": {".claude", "settings.json"},
		"gemini":      {".gemini", "settings.json"},
	}
	for harness, file := range files {
		got := commands(t, append([]string{target}, file...)...)
		// Three checks guard the shell and three guard the edits.
		for _, check := range []string{"shell-bypass", "pnpm-only", "lint-config", "use-effect"} {
			if !contains(got, check+" "+harness) {
				t.Errorf("%s: %s is not declared; got %v", harness, check, got)
			}
		}
		if len(got) != 6 {
			t.Errorf("%s declares %d hooks, want 6: %v", harness, len(got), got)
		}
	}
}

// A hook that names a check or a harness the binary does not know would deny
// every action, or block nothing where the harness ignores the failure.
func TestEveryInstalledHookNamesARealCheckAndAdapter(t *testing.T) {
	target := t.TempDir()
	mustRun(t, target, Options{Stacks: []string{"react", "node", "postgres"}})

	for _, file := range [][]string{{".cursor", "hooks.json"}, {".claude", "settings.json"}, {".gemini", "settings.json"}} {
		for _, pair := range commands(t, append([]string{target}, file...)...) {
			check, harness, _ := strings.Cut(pair, " ")
			if _, ok := checks.Lookup(check); !ok {
				t.Errorf("%s declares the unknown check %q", file[0], check)
			}
			if _, ok := adapters.Lookup(harness); !ok {
				t.Errorf("%s declares the unknown harness %q", file[0], harness)
			}
		}
	}
}

func TestApplyShapesEachHarnessConfiguration(t *testing.T) {
	target := t.TempDir()
	mustRun(t, target, Options{Stacks: []string{"node"}})

	var cursor struct {
		Hooks map[string][]struct{ Command, Matcher string } `json:"hooks"`
	}
	mustUnmarshal(t, read(t, target, ".cursor", "hooks.json"), &cursor)
	if got := cursor.Hooks["beforeShellExecution"]; len(got) != 2 || got[0].Command != "harness check pnpm-only --from cursor" {
		t.Errorf("cursor beforeShellExecution = %+v", got)
	}
	if got := cursor.Hooks["preToolUse"]; len(got) != 2 || got[0].Matcher != "Write|Edit|StrReplace|MultiEdit" {
		t.Errorf("cursor preToolUse = %+v", got)
	}

	type group struct {
		Matcher string
		Hooks   []struct{ Name, Type, Command string }
	}
	var claude struct {
		Hooks map[string][]group `json:"hooks"`
	}
	mustUnmarshal(t, read(t, target, ".claude", "settings.json"), &claude)
	groups := claude.Hooks["PreToolUse"]
	if len(groups) != 2 || groups[0].Matcher != "Bash|PowerShell" || groups[1].Matcher != "Write|Edit|MultiEdit|NotebookEdit" {
		t.Fatalf("claude PreToolUse = %+v", groups)
	}
	if h := groups[0].Hooks; len(h) != 2 || h[0].Type != "command" || h[0].Command != "harness check pnpm-only --from claude-code" {
		t.Errorf("claude shell hooks = %+v", h)
	}

	var gemini struct {
		Hooks map[string][]group `json:"hooks"`
	}
	mustUnmarshal(t, read(t, target, ".gemini", "settings.json"), &gemini)
	groups = gemini.Hooks["BeforeTool"]
	if len(groups) != 2 || groups[0].Matcher != "run_shell_command" || groups[1].Matcher != "write_file|replace" {
		t.Fatalf("gemini BeforeTool = %+v", groups)
	}
	if h := groups[1].Hooks; len(h) != 2 || h[1].Name != "lint-config" || h[1].Type != "command" || h[1].Command != "harness check lint-config --from gemini" {
		t.Errorf("gemini edit hooks = %+v", h)
	}
}

func TestApplyOnlyDeclaresTheChecksOfTheChosenStacks(t *testing.T) {
	target := t.TempDir()
	mustRun(t, target, Options{Stacks: []string{"node"}})

	for _, file := range [][]string{{".cursor", "hooks.json"}, {".claude", "settings.json"}, {".gemini", "settings.json"}} {
		if got := read(t, append([]string{target}, file...)...); strings.Contains(got, "use-effect") || strings.Contains(got, "shell-bypass") {
			t.Errorf("%s declares a check of the react stack", file[0])
		}
	}
}

func TestApplyTwiceChangesNothing(t *testing.T) {
	target := t.TempDir()
	opts := Options{Stacks: []string{"react", "node"}}
	mustRun(t, target, opts)

	files := [][]string{{"AGENTS.md"}, {"CLAUDE.md"}, {".cursor", "hooks.json"}, {".claude", "settings.json"}, {".gemini", "settings.json"}}
	before := map[string]string{}
	for _, file := range files {
		before[filepath.Join(file...)] = read(t, append([]string{target}, file...)...)
	}
	mustRun(t, target, opts)
	for _, file := range files {
		if got := read(t, append([]string{target}, file...)...); got != before[filepath.Join(file...)] {
			t.Errorf("%s changed on the second run", filepath.Join(file...))
		}
	}
}

func TestApplyKeepsWhatTheProjectAlreadyDeclares(t *testing.T) {
	target := t.TempDir()
	write(t, `{"permissions":{"deny":["Read(.env)"]},"hooks":{"PreToolUse":[{"matcher":"Bash","hooks":[{"type":"command","command":"my-own-hook"}]}],"Stop":[{"hooks":[{"type":"command","command":"notify"}]}]}}`, target, ".claude", "settings.json")
	write(t, `{"theme":"dark","context":{"fileName":"NOTES.md"},"hooks":{"BeforeTool":[{"matcher":"write_file","hooks":[{"name":"mine","type":"command","command":"mine.sh"}]}]}}`, target, ".gemini", "settings.json")
	write(t, `{"version":1,"hooks":{"beforeShellExecution":[{"command":"./.cursor/hooks/mine.sh"}],"stop":[{"command":"bye"}]}}`, target, ".cursor", "hooks.json")
	write(t, "# My project\n", target, "CLAUDE.md")

	mustRun(t, target, Options{Stacks: []string{"node"}})

	for file, wants := range map[string][]string{
		filepath.Join(".claude", "settings.json"): {"Read(.env)", "my-own-hook", "notify", "harness check pnpm-only --from claude-code"},
		filepath.Join(".gemini", "settings.json"): {`"dark"`, "NOTES.md", "AGENTS.md", "mine.sh", "harness check pnpm-only --from gemini"},
		filepath.Join(".cursor", "hooks.json"):    {"mine.sh", "bye", "harness check pnpm-only --from cursor"},
		"CLAUDE.md":                               {"# My project", "@AGENTS.md"},
	} {
		got := read(t, target, file)
		for _, want := range wants {
			if !strings.Contains(got, want) {
				t.Errorf("%s lost or lacks %q:\n%s", file, want, got)
			}
		}
	}

	mustRun(t, target, Options{Stacks: []string{"node"}})
	if n := strings.Count(read(t, target, "CLAUDE.md"), "@AGENTS.md"); n != 1 {
		t.Errorf("CLAUDE.md imports AGENTS.md %d times, want 1", n)
	}
}

func TestApplyRefusesAConfigurationItCannotRead(t *testing.T) {
	for _, file := range [][]string{{".claude", "settings.json"}, {".gemini", "settings.json"}, {".cursor", "hooks.json"}} {
		for name, broken := range map[string]string{
			"not JSON":               "{ // a comment\n \"hooks\": {} }",
			"not an object":          `["hooks"]`,
			"hooks is not an object": `{"hooks":"none"}`,
			"an event is not a list": `{"hooks":{"PreToolUse":{},"BeforeTool":{},"preToolUse":{},"beforeShellExecution":{}}}`,
		} {
			t.Run(file[0]+" "+name, func(t *testing.T) {
				target := t.TempDir()
				write(t, broken, append([]string{target}, file...)...)

				err := run(t, target, Options{Stacks: []string{"node"}})
				if err == nil {
					t.Fatal("apply succeeded")
				}
				if !strings.Contains(err.Error(), file[1]) {
					t.Errorf("error %q does not name the file", err)
				}
				if got := read(t, append([]string{target}, file...)...); got != broken {
					t.Errorf("the file was rewritten: %q", got)
				}
			})
		}
	}
}

func TestApplyNarrowsToTheNamedHarnesses(t *testing.T) {
	target := t.TempDir()
	mustRun(t, target, Options{Stacks: []string{"react"}, Harnesses: []string{"claude-code"}})

	if !exists(target, ".claude", "settings.json") || !exists(target, "CLAUDE.md") || !exists(target, "AGENTS.md") {
		t.Error("the Claude Code files are missing")
	}
	if exists(target, ".cursor") || exists(target, ".gemini") {
		t.Error("files of a harness that was not named were written")
	}
}

func TestApplyRejectsWhatItDoesNotKnowBeforeWriting(t *testing.T) {
	tests := map[string]Options{
		"unknown stack":           {Stacks: []string{"react", "cobol"}},
		"no stack":                {},
		"unknown harness":         {Stacks: []string{"react"}, Harnesses: []string{"emacs"}},
		"harness without adapter": {Stacks: []string{"react"}, Harnesses: []string{"codex"}},
		"stack name with a path":  {Stacks: []string{"../base"}},
	}
	for name, opts := range tests {
		t.Run(name, func(t *testing.T) {
			target := filepath.Join(t.TempDir(), "project")
			if err := run(t, target, opts); err == nil {
				t.Fatal("apply succeeded")
			}
			if exists(target) {
				t.Error("the project directory was created")
			}
		})
	}
}

func TestApplyCopiesTheStackTemplates(t *testing.T) {
	target := t.TempDir()
	mustRun(t, target, Options{Stacks: []string{"react"}})

	for _, file := range [][]string{{"eslint.config.js"}, {"pnpm-workspace.yaml"}, {".npmrc"}, {".githooks", "pre-push"}, {".github", "workflows", "ci.yml"}, {".cursor", "hooks", "post-edit-lint.sh"}} {
		if !exists(append([]string{target}, file...)...) {
			t.Errorf("%s was not installed", filepath.Join(file...))
		}
	}
	if exists(target, "checks.json") || exists(target, "README.md") {
		t.Error("a file that describes the stack was copied into the project")
	}
	if got := read(t, target, ".githooks", "pre-push"); strings.Contains(got, "\r") {
		t.Error("the git hook has CRLF line endings and would not run")
	}
	if got := read(t, target, ".cursor", "hooks.json"); !strings.Contains(got, "post-edit-lint.sh") {
		t.Error("the lint feedback hook is not declared for Cursor")
	}
}

func TestApplyKeepsTheProjectsOwnTemplates(t *testing.T) {
	target := t.TempDir()
	write(t, "export default [];\n", target, "eslint.config.mjs")
	write(t, "mine=true\n", target, ".npmrc")

	mustRun(t, target, Options{Stacks: []string{"react"}})
	if exists(target, "eslint.config.js") {
		t.Error("a second ESLint configuration was added")
	}
	if got := read(t, target, ".npmrc"); got != "mine=true\n" {
		t.Errorf(".npmrc was replaced: %q", got)
	}

	mustRun(t, target, Options{Stacks: []string{"react"}, ForceESLintConfig: true})
	if !exists(target, "eslint.config.js") {
		t.Error("--force-eslint-config did not install the template")
	}
}

func mustUnmarshal(t *testing.T, data string, v any) {
	t.Helper()
	if err := json.Unmarshal([]byte(data), v); err != nil {
		t.Fatal(err)
	}
}

func contains(list []string, want string) bool {
	for _, item := range list {
		if item == want {
			return true
		}
	}
	return false
}
