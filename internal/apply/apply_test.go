package apply

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"testing/fstest"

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
	for _, want := range []string{"Reglas del stack React", "Tope de subagentes", "harness-tester", "Playwright", "pnpm run typecheck"} {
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
		// Four checks guard the shell and four guard the edits.
		for _, check := range []string{"shell-bypass", "pnpm-only", "pnpm-version", "lint-config", "use-effect"} {
			if !contains(got, check+" "+harness) {
				t.Errorf("%s: %s is not declared; got %v", harness, check, got)
			}
		}
		// Cursor and Grok Build get one more, which no stack turns on.
		want := 8
		if harness == "cursor" {
			want = 9
		}
		if contains(got, "subagent-models "+harness) != (harness == "cursor") {
			t.Errorf("%s: the check of subagents is only for cursor; got %v", harness, got)
		}
		if len(got) != want {
			t.Errorf("%s declares %d hooks, want %d: %v", harness, len(got), want, got)
		}
	}
}

// A hook that names a check or a harness the binary does not know would deny
// every action, or block nothing where the harness ignores the failure.
func TestEveryInstalledHookNamesARealCheckAndAdapter(t *testing.T) {
	target := t.TempDir()
	mustRun(t, target, Options{Stacks: []string{"react", "node", "postgres"}})

	for _, file := range [][]string{{".cursor", "hooks.json"}, {".claude", "settings.json"}, {".gemini", "settings.json"}, {".codex", "hooks.json"}} {
		installed := commands(t, append([]string{target}, file...)...)
		if len(installed) == 0 {
			t.Errorf("%s declares no hook", file[0])
		}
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
	if got := cursor.Hooks["beforeShellExecution"]; len(got) != 3 || got[0].Command != "harness check pnpm-only --from cursor" {
		t.Errorf("cursor beforeShellExecution = %+v", got)
	}
	if got := cursor.Hooks["preToolUse"]; len(got) != 3 || got[0].Matcher != "Write|Edit|StrReplace|MultiEdit" {
		t.Errorf("cursor preToolUse = %+v", got)
	}
	// Every kind of subagent is judged, so the entry has no matcher.
	if got := cursor.Hooks["subagentStart"]; len(got) != 1 || got[0].Command != "harness check subagent-models --from cursor" || got[0].Matcher != "" {
		t.Errorf("cursor subagentStart = %+v", got)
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
	if len(groups) != 2 || groups[0].Matcher != "Bash|PowerShell|Monitor" || groups[1].Matcher != "Write|Edit|MultiEdit|NotebookEdit" {
		t.Fatalf("claude PreToolUse = %+v", groups)
	}
	if h := groups[0].Hooks; len(h) != 3 || h[0].Type != "command" || h[0].Command != "harness check pnpm-only --from claude-code" {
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
	if h := groups[1].Hooks; len(h) != 3 || h[1].Name != "pnpm-version" || h[2].Name != "lint-config" || h[2].Type != "command" || h[2].Command != "harness check lint-config --from gemini" {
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
		"unknown stack":          {Stacks: []string{"react", "cobol"}},
		"no stack":               {},
		"unknown harness":        {Stacks: []string{"react"}, Harnesses: []string{"emacs"}},
		"stack name with a path": {Stacks: []string{"../base"}},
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

// Cursor lets the action through when a hook is missing, crashes or times
// out, unless the entry says failClosed.
func TestCursorHooksFailClosed(t *testing.T) {
	target := t.TempDir()
	// An entry from an earlier install that lacks the option is corrected.
	write(t, `{"version":1,"hooks":{"beforeShellExecution":[{"command":"harness check pnpm-only --from cursor"},{"command":"./mine.sh"}]}}`, target, ".cursor", "hooks.json")
	mustRun(t, target, Options{Stacks: []string{"react"}})

	var cursor struct {
		Hooks map[string][]struct {
			Command    string
			FailClosed bool
		} `json:"hooks"`
	}
	mustUnmarshal(t, read(t, target, ".cursor", "hooks.json"), &cursor)
	checked := 0
	for event, entries := range cursor.Hooks {
		for _, entry := range entries {
			isCheck := strings.HasPrefix(entry.Command, "harness check ")
			if isCheck {
				checked++
			}
			if entry.FailClosed != isCheck {
				t.Errorf("%s %q: failClosed = %v", event, entry.Command, entry.FailClosed)
			}
		}
	}
	// Eight of the stack and the one of subagents.
	if checked != 9 {
		t.Errorf("%d checks declared, want 9", checked)
	}
}

func TestClaudeMemoryLinkedToTheRulesKeepsTheRules(t *testing.T) {
	target := t.TempDir()
	write(t, "# project rules\n", target, "AGENTS.md")
	if err := os.Link(filepath.Join(target, "AGENTS.md"), filepath.Join(target, "CLAUDE.md")); err != nil {
		t.Skipf("cannot link files here: %v", err)
	}
	mustRun(t, target, Options{Stacks: []string{"react"}})

	for _, file := range []string{"AGENTS.md", "CLAUDE.md"} {
		if got := read(t, target, file); !strings.Contains(got, "Reglas del stack React") {
			t.Errorf("%s lost the rules:\n%.200s", file, got)
		}
	}
}

func TestClaudeMemoryNeedsARealImportLine(t *testing.T) {
	for name, before := range map[string]string{
		"a mention is not an import": "No uses `@AGENTS.md` aqui.\n",
		"an import line is kept":     "# Mine\n\n  @AGENTS.md  \n",
		"a relative import is kept":  "@./AGENTS.md\r\nmore\r\n",
		"no final newline":           "# Mine",
	} {
		t.Run(name, func(t *testing.T) {
			target := t.TempDir()
			write(t, before, target, "CLAUDE.md")
			mustRun(t, target, Options{Stacks: []string{"node"}})
			mustRun(t, target, Options{Stacks: []string{"node"}})

			got := read(t, target, "CLAUDE.md")
			if !strings.HasPrefix(got, before) {
				t.Errorf("the existing text changed: %q", got)
			}
			if n := len(importsRules.FindAllString(strings.ReplaceAll(got, "\r\n", "\n"), -1)); n != 1 {
				t.Errorf("%d import lines, want 1: %q", n, got)
			}
		})
	}
}

func TestApplyWritesBackTheValuesItDoesNotTouch(t *testing.T) {
	target := t.TempDir()
	write(t, `{"big":12345678901234567890,"ratio":1.50,"env":{"A":"<b>&"},"hooks":{}}`, target, ".claude", "settings.json")
	mustRun(t, target, Options{Stacks: []string{"node"}})

	got := read(t, target, ".claude", "settings.json")
	for _, want := range []string{"12345678901234567890", "1.50", `"<b>&"`} {
		if !strings.Contains(got, want) {
			t.Errorf("%s was rewritten:\n%s", want, got)
		}
	}
}

func TestApplyExtendsHooksItDoesNotUnderstand(t *testing.T) {
	for _, file := range [][]string{{".claude", "settings.json"}, {".gemini", "settings.json"}, {".cursor", "hooks.json"}} {
		target := t.TempDir()
		odd := `{"hooks":{"PreToolUse":[{"matcher":"Bash|PowerShell|Monitor","hooks":[{"command":{"a":1}},7]},"x"],"BeforeTool":[{"matcher":"run_shell_command","hooks":[{"command":["a"]}]}],"beforeShellExecution":[{"command":{"a":1}},{"command":["harness"],"matcher":{}}]}}`
		write(t, odd, append([]string{target}, file...)...)

		mustRun(t, target, Options{Stacks: []string{"node"}})
		want := 6
		if file[0] == ".cursor" {
			want = 7 // the check of subagents
		}
		if got := commands(t, append([]string{target}, file...)...); len(got) != want {
			t.Errorf("%s declares %d hooks, want %d: %v", file[0], len(got), want, got)
		}
	}
}

func TestAStackNamedTwiceCountsOnce(t *testing.T) {
	once, twice := t.TempDir(), t.TempDir()
	mustRun(t, once, Options{Stacks: []string{"react", "node"}})
	mustRun(t, twice, Options{Stacks: []string{"react", "node", "react"}})

	for _, file := range [][]string{{"AGENTS.md"}, {".claude", "settings.json"}} {
		if read(t, append([]string{once}, file...)...) != read(t, append([]string{twice}, file...)...) {
			t.Errorf("%s differs when a stack is repeated", filepath.Join(file...))
		}
	}
}

func TestApplyKeepsTheGitHooksTheProjectAlreadyUses(t *testing.T) {
	git := func(dir string, args ...string) string {
		out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}

	fresh, husky := t.TempDir(), t.TempDir()
	git(fresh, "init", "-q")
	git(husky, "init", "-q")
	git(husky, "config", "core.hooksPath", ".husky")

	mustRun(t, fresh, Options{Stacks: []string{"react"}})
	if got := git(fresh, "config", "--get", "core.hooksPath"); got != ".githooks" {
		t.Errorf("core.hooksPath = %q, want .githooks", got)
	}

	var out bytes.Buffer
	if err := Run(repo, Options{Stacks: []string{"react"}, Target: husky}, &out); err != nil {
		t.Fatal(err)
	}
	if got := git(husky, "config", "--get", "core.hooksPath"); got != ".husky" {
		t.Errorf("core.hooksPath = %q, want .husky, which the project already used", got)
	}
	if !strings.Contains(out.String(), ".husky") {
		t.Errorf("the output does not say the hooks path was kept: %s", out.String())
	}
}

// A misspelled key in a stack's checks file would install no hooks and still
// report success.
func TestApplyRejectsAStackChecksFileItDoesNotUnderstand(t *testing.T) {
	for name, checksFile := range map[string]string{
		"misspelled key": `{"shel":["pnpm-only"]}`,
		"unknown check":  `{"shell":["no-such-check"]}`,
		"not an object":  `["pnpm-only"]`,
		"trailing text":  `{"shell":[]} {}`,
	} {
		t.Run(name, func(t *testing.T) {
			files := fstest.MapFS{
				"base/AGENTS.md":          {Data: []byte("# base\n")},
				"stacks/demo/AGENTS.md":   {Data: []byte("# demo\n")},
				"stacks/demo/checks.json": {Data: []byte(checksFile)},
			}
			target := filepath.Join(t.TempDir(), "project")
			err := Run(files, Options{Stacks: []string{"demo"}, Target: target}, &bytes.Buffer{})
			if err == nil || !strings.Contains(err.Error(), "checks.json") {
				t.Errorf("error = %v, want one that names checks.json", err)
			}
			if exists(target) {
				t.Error("the project directory was created")
			}
		})
	}
}

// Git hooks the project already had are not switched on by a stack that
// installs none.
func TestApplyOnlyActivatesTheGitHooksItInstalled(t *testing.T) {
	target := t.TempDir()
	if out, err := exec.Command("git", "-C", target, "init", "-q").CombinedOutput(); err != nil {
		t.Skipf("git is not usable here: %v: %s", err, out)
	}
	write(t, "#!/bin/sh\nexit 1\n", target, ".githooks", "pre-commit")

	mustRun(t, target, Options{Stacks: []string{"node"}})
	if out, _ := exec.Command("git", "-C", target, "config", "--local", "--get", "core.hooksPath").Output(); strings.TrimSpace(string(out)) != "" {
		t.Errorf("core.hooksPath = %q, want it unset", strings.TrimSpace(string(out)))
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

// The ESLint template must load with node, as ESLint loads it, parse JSX and
// keep the rule against effects on the product files. It runs no ESLint: the
// tests in tests/eslint_template_test.go install it and lint real files.
// Without node the test is skipped; tests/run.sh, which CI runs, needs node.
func TestTheESLintTemplateLoads(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not installed")
	}
	target := t.TempDir()
	mustRun(t, target, Options{Stacks: []string{"react"}})
	template := read(t, target, "eslint.config.js")
	if !strings.Contains(template, "import('@babel/eslint-parser')") {
		t.Error("the template does not look for the TypeScript parser")
	}
	// .mjs so node reads it as a module, as it would in a project whose
	// package.json says "type": "module".
	write(t, template, target, "eslint.config.mjs")
	write(t, `import config from './eslint.config.mjs';
const out = config.map((block) => ({
  files: block.files,
  jsx: Boolean(block.languageOptions?.parserOptions?.ecmaFeatures?.jsx),
  rules: Object.keys(block.rules ?? {}),
}));
console.log(JSON.stringify(out));
`, target, "load.mjs")

	cmd := exec.Command(node, "load.mjs")
	cmd.Dir = target
	stdout, err := cmd.Output()
	if err != nil {
		t.Fatalf("the template does not load: %v\n%s", err, stdout)
	}
	var blocks []struct {
		Files []string `json:"files"`
		JSX   bool     `json:"jsx"`
		Rules []string `json:"rules"`
	}
	if err := json.Unmarshal(stdout, &blocks); err != nil {
		t.Fatalf("%v: %s", err, stdout)
	}
	jsx, effects := false, false
	for _, block := range blocks {
		files := strings.Join(block.Files, " ")
		jsx = jsx || (block.JSX && strings.Contains(files, "jsx"))
		if strings.Contains(files, "src/") && strings.Contains(files, "tsx") {
			effects = contains(block.Rules, "no-restricted-imports") && contains(block.Rules, "no-restricted-syntax")
		}
	}
	if !jsx {
		t.Errorf("no block parses JSX: %s", stdout)
	}
	if !effects {
		t.Errorf("the rule against effects is not on the product files: %s", stdout)
	}
}

// The pnpm version is one for every project, so the Node and React stacks
// both turn the check on, for commands and for edits.
func TestTheNodeAndReactStacksPinThePnpmVersion(t *testing.T) {
	for _, stack := range []string{"node", "react"} {
		enabled, err := readStackChecks(repo, []string{stack})
		if err != nil {
			t.Fatal(err)
		}
		if !contains(enabled.Shell, "pnpm-version") || !contains(enabled.Edit, "pnpm-version") {
			t.Errorf("stack %s: shell %v, edit %v", stack, enabled.Shell, enabled.Edit)
		}
	}
}

// The installed CI takes the pnpm version from package.json. With a version
// of its own the setup action fails unless both match letter for letter.
func TestTheInstalledCITakesThePnpmVersionFromTheProject(t *testing.T) {
	target := t.TempDir()
	mustRun(t, target, Options{Stacks: []string{"react"}})
	ci := read(t, target, ".github", "workflows", "ci.yml")

	setup := strings.Index(ci, "uses: pnpm/action-setup@")
	if setup < 0 {
		t.Fatal("the CI does not set pnpm up")
	}
	step := ci[setup:]
	if next := strings.Index(step, "- name:"); next >= 0 {
		step = step[:next]
	}
	if strings.Contains(step, "version:") {
		t.Errorf("the pnpm setup step names a version of its own:\n%s", step)
	}
	if !strings.Contains(ci, "pnpm-version --check project") {
		t.Error("the review job does not check the pnpm version of the project")
	}
}

// The commit hook checks the whole package.json, which an agent hook cannot:
// an edit shows it only the text that changes.
func TestTheInstalledCommitHookChecksThePnpmVersion(t *testing.T) {
	target := t.TempDir()
	mustRun(t, target, Options{Stacks: []string{"react"}})
	hook := read(t, target, ".githooks", "pre-commit")
	check := strings.Index(hook, "harness pnpm-version --check")
	if check < 0 {
		t.Fatal("pre-commit does not check the pnpm version")
	}
	if lint := strings.Index(hook, "pnpm run lint"); lint < check {
		t.Error("pre-commit runs pnpm before checking its version")
	}
}

// A hook that crashes or is missing lets the action through in Cursor unless
// its entry says failClosed; the check of subagents says so, once, and only
// Cursor and Grok Build get it.
func TestApplyBlocksSubagentsOnlyInCursorAndFailsClosed(t *testing.T) {
	target := t.TempDir()
	mustRun(t, target, Options{Stacks: []string{"node"}})
	mustRun(t, target, Options{Stacks: []string{"node"}})

	var cursor struct {
		Hooks map[string][]struct {
			Command    string
			FailClosed bool
		} `json:"hooks"`
	}
	mustUnmarshal(t, read(t, target, ".cursor", "hooks.json"), &cursor)
	if got := cursor.Hooks["subagentStart"]; len(got) != 1 || !got[0].FailClosed {
		t.Errorf("cursor subagentStart = %+v, want one entry that fails closed", got)
	}
	for _, file := range [][]string{{".claude", "settings.json"}, {".gemini", "settings.json"}, {".codex", "hooks.json"}} {
		if strings.Contains(read(t, append([]string{target}, file...)...), "subagent-models") {
			t.Errorf("%s declares the check of subagents", filepath.Join(file...))
		}
	}
}
