package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

type result struct {
	code       int
	permission string
	stdout     string
	stderr     string
}

func runHarness(t *testing.T, stdin string, args ...string) result {
	t.Helper()

	var stdout, stderr bytes.Buffer
	code := run(args, strings.NewReader(stdin), &stdout, &stderr)

	var response struct {
		Permission string `json:"permission"`
	}
	if stdout.Len() > 0 {
		if err := json.Unmarshal(stdout.Bytes(), &response); err != nil {
			t.Fatalf("stdout is not JSON: %q", stdout.String())
		}
	}
	return result{code, response.Permission, stdout.String(), stderr.String()}
}

func TestCheckAnswersInTheCursorFormat(t *testing.T) {
	tests := []struct {
		name  string
		check string
		stdin string
		want  string
	}{
		{"allowed command", "pnpm-only", `{"tool_input":{"command":"pnpm install"}}`, "allow"},
		{"denied command", "pnpm-only", `{"tool_input":{"command":"npm install"}}`, "deny"},
		{"empty input", "pnpm-only", "", "deny"},
		{"malformed input", "use-effect", "{broken", "deny"},
		{"unknown check", "no-such-check", `{"tool_input":{"command":"ls"}}`, "deny"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := runHarness(t, tt.stdin, "check", tt.check, "--from", "cursor")
			if got.code != 0 {
				t.Errorf("exit code = %d, want 0 (Cursor reads the decision from stdout)", got.code)
			}
			if got.permission != tt.want {
				t.Errorf("permission = %q, want %q\nstdout: %s", got.permission, tt.want, got.stdout)
			}
		})
	}
}

// Claude Code blocks on exit code 2 and reads the reason from stderr. An
// allowed action answers nothing, so Claude Code's own permission flow decides.
func TestCheckAnswersInTheClaudeCodeFormat(t *testing.T) {
	tests := []struct {
		name     string
		check    string
		stdin    string
		wantCode int
	}{
		{"allowed command", "pnpm-only", `{"tool_name":"Bash","tool_input":{"command":"pnpm install"}}`, 0},
		{"denied command", "pnpm-only", `{"tool_name":"Bash","tool_input":{"command":"npm install"}}`, 2},
		{"denied write", "use-effect", `{"tool_name":"Write","tool_input":{"file_path":"src/App.tsx","content":"useEffect(() => {})"}}`, 2},
		// Claude Code sends absolute paths.
		{"denied write, absolute path", "use-effect", `{"tool_name":"Write","cwd":"/Users/sarah/proj","tool_input":{"file_path":"/Users/sarah/proj/src/App.tsx","content":"useEffect(() => {})"}}`, 2},
		{"denied write, windows path", "use-effect", `{"tool_name":"Write","tool_input":{"file_path":"C:\\Users\\PC\\proj\\src\\App.tsx","content":"useEffect(() => {})"}}`, 2},
		{"allowed write, absolute path", "use-effect", `{"tool_name":"Write","tool_input":{"file_path":"/Users/sarah/proj/docs/notes.md","content":"useEffect(() => {})"}}`, 0},
		{"denied lint config, absolute path", "lint-config", `{"tool_name":"Edit","tool_input":{"file_path":"/Users/sarah/proj/eslint.config.js","old_string":"a","new_string":"b"}}`, 2},
		{"denied lockfile, windows path", "pnpm-only", `{"tool_name":"Write","tool_input":{"file_path":"C:\\proj\\yarn.lock","content":""}}`, 2},
		{"denied notebook edit", "lint-config", `{"tool_name":"NotebookEdit","tool_input":{"notebook_path":"eslint.config.js","new_source":"x"}}`, 2},
		{"empty input", "pnpm-only", "", 2},
		{"malformed input", "use-effect", "{broken", 2},
		{"tool input that is not an object", "pnpm-only", `{"tool_input":"x"}`, 2},
		{"unknown check", "no-such-check", `{"tool_input":{"command":"ls"}}`, 2},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := runHarness(t, tt.stdin, "check", tt.check, "--from", "claude-code")
			if got.code != tt.wantCode {
				t.Errorf("exit code = %d, want %d\nstderr: %s", got.code, tt.wantCode, got.stderr)
			}
			if got.stdout != "" {
				t.Errorf("stdout = %q, want nothing", got.stdout)
			}
			if denied := tt.wantCode == 2; denied != (strings.TrimSpace(got.stderr) != "") {
				t.Errorf("stderr = %q; a denial needs a reason and an allowed action none", got.stderr)
			}
		})
	}
}

// Gemini CLI blocks on exit code 2 and reads the reason from stderr. With exit
// code 0 it parses stdout as JSON, so an allowed action answers nothing.
func TestCheckAnswersInTheGeminiFormat(t *testing.T) {
	tests := []struct {
		name     string
		check    string
		stdin    string
		wantCode int
	}{
		{"allowed command", "pnpm-only", `{"tool_name":"run_shell_command","tool_input":{"command":"pnpm install"}}`, 0},
		{"denied command", "pnpm-only", `{"tool_name":"run_shell_command","tool_input":{"command":"npm install"}}`, 2},
		{"denied write", "use-effect", `{"tool_name":"write_file","tool_input":{"file_path":"/repo/src/App.tsx","content":"useEffect(() => {})"}}`, 2},
		{"denied replace", "lint-config", `{"tool_name":"replace","tool_input":{"file_path":"eslint.config.js","instruction":"relax a rule","old_string":"error","new_string":"off"}}`, 2},
		{"allowed replace that only mentions the rule", "use-effect", `{"tool_name":"replace","tool_input":{"file_path":"src/App.tsx","instruction":"remove the useEffect","old_string":"a","new_string":"b"}}`, 0},
		{"empty input", "pnpm-only", "", 2},
		{"malformed input", "use-effect", "{broken", 2},
		{"tool input that is not an object", "pnpm-only", `{"tool_input":"x"}`, 2},
		{"unknown check", "no-such-check", `{"tool_input":{"command":"ls"}}`, 2},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := runHarness(t, tt.stdin, "check", tt.check, "--from", "gemini")
			if got.code != tt.wantCode {
				t.Errorf("exit code = %d, want %d\nstderr: %s", got.code, tt.wantCode, got.stderr)
			}
			if got.stdout != "" {
				t.Errorf("stdout = %q, want nothing", got.stdout)
			}
			if denied := tt.wantCode == 2; denied != (strings.TrimSpace(got.stderr) != "") {
				t.Errorf("stderr = %q; a denial needs a reason and an allowed action none", got.stderr)
			}
		})
	}
}

func TestCheckAnswersInTheCodexFormat(t *testing.T) {
	tests := []struct {
		name, check, stdin string
		wantCode           int
	}{
		{"allow", "pnpm-only", `{"tool_name":"Bash","tool_input":{"command":"pnpm install"}}`, 0},
		{"deny", "pnpm-only", `{"tool_name":"Bash","tool_input":{"command":"npm install"}}`, 2},
		{"patch", "use-effect", `{"tool_name":"apply_patch","tool_input":{"command":"*** Begin Patch\n*** Add File: src/App.tsx\n+useEffect(fn)\n*** End Patch"}}`, 2},
		{"valid patch", "use-effect", `{"tool_name":"apply_patch","tool_input":{"command":"*** Begin Patch\n*** Add File: src/App.tsx\n+render()\n*** End Patch"}}`, 0},
		{"truncated patch", "pnpm-only", `{"tool_name":"apply_patch","tool_input":{"command":"*** Begin Patch\n*** Delete File: a"}}`, 2},
		{"invalid tool name", "use-effect", `{"tool_name":7,"tool_input":{"command":"*** Begin Patch\n*** Add File: src/App.tsx\n+render()\n*** End Patch"}}`, 2},
		{"content without destination", "use-effect", `{"tool_input":{"content":"render()"}}`, 2},
		{"content with destination", "use-effect", `{"tool_input":{"file_path":"src/App.tsx","content":"render()"}}`, 0},
		{"command without tool name", "pnpm-only", `{"tool_input":{"command":"pnpm install"}}`, 0},
		{"empty", "pnpm-only", "", 2},
		{"malformed", "use-effect", "{broken", 2},
		{"unknown check", "no-such-check", `{"tool_input":{"command":"ls"}}`, 2},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := runHarness(t, tt.stdin, "check", tt.check, "--from", "codex")
			if got.code != tt.wantCode || got.stdout != "" || (tt.wantCode == 0 && got.stderr != "") || (tt.wantCode == 2 && strings.TrimSpace(got.stderr) == "") {
				t.Fatalf("exit=%d stdout=%q stderr=%q", got.code, got.stdout, got.stderr)
			}
		})
	}
}

func TestFlagSpellingsAndPositions(t *testing.T) {
	stdin := `{"tool_input":{"command":"npm install"}}`
	for _, args := range [][]string{
		{"check", "pnpm-only", "--from", "cursor"},
		{"check", "pnpm-only", "--from=cursor"},
		{"check", "--from", "cursor", "pnpm-only"},
	} {
		if got := runHarness(t, stdin, args...); got.permission != "deny" {
			t.Errorf("args %v: permission = %q, want deny", args, got.permission)
		}
	}
}

// The product directories are the ones the project names, and only those.
func TestProductDirsFlag(t *testing.T) {
	edit := func(path string) string {
		return `{"tool_input":{"path":"` + path + `","content":"useEffect(() => {})"}}`
	}
	tests := []struct {
		name string
		path string
		args []string
		want string
	}{
		{"default dirs", "src/A.tsx", nil, "deny"},
		{"outside the default dirs", "components/A.tsx", nil, "allow"},
		{"configured dir", "components/A.tsx", []string{"--product-dirs", "src,components"}, "deny"},
		{"equals spelling", "components/A.tsx", []string{"--product-dirs=components"}, "deny"},
		{"the list replaces the default", "src/A.tsx", []string{"--product-dirs", "components"}, "allow"},
		{"nested dir with spaces and slashes", "packages/web/src/A.tsx", []string{"--product-dirs", " packages/web/src/ , lib"}, "deny"},
		{"a dir is not a name prefix", "components-old/A.tsx", []string{"--product-dirs", "components"}, "allow"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			args := append([]string{"check", "use-effect", "--from", "cursor"}, tt.args...)
			if got := runHarness(t, edit(tt.path), args...); got.permission != tt.want {
				t.Errorf("permission = %q, want %q", got.permission, tt.want)
			}
		})
	}
}

// With no adapter to phrase the answer, the only safe signal is a failing
// exit code and nothing on stdout.
func TestUnusableInvocationIsDenied(t *testing.T) {
	for _, args := range [][]string{
		{},
		{"apply"},
		{"check"},
		{"check", "pnpm-only"},
		{"check", "pnpm-only", "--from"},
		{"check", "pnpm-only", "extra", "--from", "cursor"},
		{"check", "pnpm-only", "--from", "cursor", "--verbose"},
		{"check", "pnpm-only", "--from", "no-such-harness"},
		{"check", "use-effect", "--from", "cursor", "--product-dirs"},
		{"check", "use-effect", "--from", "cursor", "--product-dirs", ""},
		{"check", "use-effect", "--from", "cursor", "--product-dirs", "src,,app"},
		{"check", "use-effect", "--from", "cursor", "--product-dirs", "../outside"},
		{"check", "use-effect", "--from", "cursor", "--product-dirs=src|app"},
	} {
		got := runHarness(t, `{"tool_input":{"command":"pnpm install"}}`, args...)
		if got.code != exitDenied {
			t.Errorf("args %v: exit code = %d, want %d", args, got.code, exitDenied)
		}
		if got.stdout != "" {
			t.Errorf("args %v: unexpected stdout %q", args, got.stdout)
		}
		if got.stderr == "" {
			t.Errorf("args %v: no explanation on stderr", args)
		}
	}
}

type failingReader struct{}

func (failingReader) Read([]byte) (int, error) { return 0, errors.New("read failed") }

func TestUnreadableInputIsDenied(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := run([]string{"check", "pnpm-only", "--from", "cursor"}, failingReader{}, &stdout, &stderr)
	if code != 0 || !strings.Contains(stdout.String(), `"permission":"deny"`) {
		t.Errorf("code = %d, stdout = %q; want a Cursor denial", code, stdout.String())
	}
}

func applyHarness(t *testing.T, args ...string) (code int, stdout, stderr string) {
	t.Helper()
	var out, errs bytes.Buffer
	code = run(append([]string{"apply"}, args...), strings.NewReader(""), &out, &errs)
	return code, out.String(), errs.String()
}

// The hooks apply declares are fed back to the command exactly as a harness
// would run them: what gets installed is what blocks.
func TestAppliedHooksBlockThroughTheCommand(t *testing.T) {
	target := t.TempDir()
	if code, _, stderr := applyHarness(t, "react", target); code != 0 {
		t.Fatalf("apply exit code = %d: %s", code, stderr)
	}

	declared := regexp.MustCompile(`"(harness check [^"]+)"`)
	for file, want := range map[string]int{".cursor/hooks.json": 9, ".claude/settings.json": 8, ".gemini/settings.json": 8} {
		data, err := os.ReadFile(filepath.Join(target, filepath.FromSlash(file)))
		if err != nil {
			t.Fatal(err)
		}
		commands := declared.FindAllStringSubmatch(string(data), -1)
		if len(commands) != want {
			t.Fatalf("%s declares %d hooks, want %d", file, len(commands), want)
		}
		for _, command := range commands {
			args := strings.Fields(command[1])[1:]
			denied := runHarness(t, `{"tool_input":{"command":"npm install","file_path":"src/App.tsx","content":"useEffect(() => {})"}}`, args...)
			allowed := runHarness(t, `{"tool_input":{"command":"pnpm install","file_path":"docs/notes.md","content":"hello"}}`, args...)
			isCursor := strings.HasSuffix(command[1], "--from cursor")
			if strings.Contains(command[1], "lint-config") || strings.Contains(command[1], "shell-bypass") {
				denied = runHarness(t, `{"tool_input":{"command":"git commit --no-verify -m x && rm eslint.config.js","file_path":"eslint.config.js","content":"x"}}`, args...)
			}
			if strings.Contains(command[1], "pnpm-version") {
				denied = runHarness(t, `{"tool_input":{"command":"corepack use pnpm@9.15.0","file_path":"package.json","content":"{\"packageManager\":\"pnpm@9.15.0\"}"}}`, args...)
			}
			if strings.Contains(command[1], "subagent-models") {
				// This check judges the subagent an agent starts, not a tool call.
				denied = runHarness(t, `{"hook_event_name":"subagentStart","subagent_type":"computerUseV2","subagent_model":"claude-sonnet-5-5-high"}`, args...)
				allowed = runHarness(t, `{"hook_event_name":"subagentStart","subagent_type":"generalPurpose","subagent_model":"grok-4.7"}`, args...)
				// An input the adapter cannot read is denied, whatever the model.
				if unread := runHarness(t, `{"subagent_model":"grok-4.7","tool_input":5}`, args...); unread.permission != "deny" {
					t.Errorf("%s: an unreadable input got %q", command[1], unread.permission)
				}
			}
			if isCursor && (denied.permission != "deny" || allowed.permission != "allow") {
				t.Errorf("%s: denied=%q allowed=%q", command[1], denied.permission, allowed.permission)
			}
			if !isCursor && (denied.code != 2 || allowed.code != 0) {
				t.Errorf("%s: denied exit=%d allowed exit=%d (%s)", command[1], denied.code, allowed.code, allowed.stderr)
			}
		}
	}
}

// What apply installs for Codex is fed back in the two shapes Codex sends: a
// shell command as Bash and an edit as a patch of apply_patch.
func TestAppliedCodexHooksBlockThroughTheCommand(t *testing.T) {
	var enabled struct{ Shell, Edit []string }
	data, err := os.ReadFile("../../stacks/react/checks.json")
	if err != nil || json.Unmarshal(data, &enabled) != nil {
		t.Fatalf("stacks/react/checks.json: %v", err)
	}
	target := t.TempDir()
	if code, _, stderr := applyHarness(t, "--harness", "codex", "react", target); code != 0 {
		t.Fatalf("apply exit code = %d: %s", code, stderr)
	}
	if _, err := os.Stat(filepath.Join(target, ".claude")); err == nil {
		t.Error("the Claude Code files were written")
	}

	var config struct {
		Hooks map[string][]struct {
			Matcher string
			Hooks   []struct{ Command string }
		}
	}
	if data, err = os.ReadFile(filepath.Join(target, ".codex", "hooks.json")); err != nil || json.Unmarshal(data, &config) != nil {
		t.Fatalf(".codex/hooks.json: %v", err)
	}
	bash := func(command string) string {
		input, _ := json.Marshal(map[string]any{"hook_event_name": "PreToolUse", "tool_name": "Bash", "tool_input": map[string]string{"command": command}})
		return string(input)
	}
	patch := func(file, line string) string {
		input, _ := json.Marshal(map[string]any{"hook_event_name": "PreToolUse", "tool_name": "apply_patch", "tool_input": map[string]string{
			"command": "*** Begin Patch\n*** Add File: " + file + "\n+" + line + "\n*** End Patch"}})
		return string(input)
	}
	inputs := map[string]struct{ denied, allowed string }{
		"^Bash$":        {bash("npm install && git commit --no-verify -m x && rm eslint.config.js"), bash("pnpm install")},
		"^apply_patch$": {patch("src/App.tsx", "useEffect(() => {})"), patch("docs/notes.md", "hello")},
	}
	declared := 0
	for _, group := range config.Hooks["PreToolUse"] {
		input, ok := inputs[group.Matcher]
		if !ok {
			t.Fatalf("unexpected matcher %q", group.Matcher)
		}
		for _, hook := range group.Hooks {
			declared++
			args := strings.Fields(hook.Command)[1:]
			denied := input.denied
			if group.Matcher == "^apply_patch$" && !strings.Contains(hook.Command, "use-effect") {
				// The other edit checks guard files, not what is written in src/.
				denied = patch("package-lock.json", "{}")
				if strings.Contains(hook.Command, "lint-config") {
					denied = patch("eslint.config.js", "export default []")
				}
			}
			if strings.Contains(hook.Command, "pnpm-version") {
				// This check guards the version of pnpm, not the other rules.
				denied = bash("pnpm self-update 9")
				if group.Matcher == "^apply_patch$" {
					denied = patch("package.json", `{"packageManager": "pnpm@9.0.0"}`)
				}
			}
			if got := runHarness(t, denied, args...); got.code != 2 || got.stdout != "" || strings.TrimSpace(got.stderr) == "" {
				t.Errorf("%s: a forbidden action got exit=%d stdout=%q stderr=%q", hook.Command, got.code, got.stdout, got.stderr)
			}
			if got := runHarness(t, input.allowed, args...); got.code != 0 || got.stdout != "" || got.stderr != "" {
				t.Errorf("%s: an allowed action got exit=%d stdout=%q stderr=%q", hook.Command, got.code, got.stdout, got.stderr)
			}
		}
	}
	if want := len(enabled.Shell) + len(enabled.Edit); declared != want || want == 0 {
		t.Errorf(".codex/hooks.json declares %d hooks, the stack turns on %d checks", declared, want)
	}
}

func TestApplyNarrowsWithTheHarnessFlag(t *testing.T) {
	for _, flag := range [][]string{{"--harness", "claude-code,gemini"}, {"--harness=claude-code, gemini"}} {
		target := t.TempDir()
		if code, _, stderr := applyHarness(t, append(flag, "node", target)...); code != 0 {
			t.Fatalf("exit code = %d: %s", code, stderr)
		}
		if _, err := os.Stat(filepath.Join(target, ".cursor")); err == nil {
			t.Errorf("%v: the Cursor files were written", flag)
		}
		for _, file := range []string{".claude/settings.json", ".gemini/settings.json"} {
			if _, err := os.Stat(filepath.Join(target, filepath.FromSlash(file))); err != nil {
				t.Errorf("%v: %s is missing", flag, file)
			}
		}
	}
}

func TestApplyRejectsAnUnusableInvocation(t *testing.T) {
	for name, args := range map[string][]string{
		"nothing":            {},
		"only a project":     {"project"},
		"unknown flag":       {"--yolo", "react", "project"},
		"flag without value": {"react", "project", "--harness"},
		"empty harness list": {"--harness=,", "react", "project"},
		"unknown harness":    {"--harness", "emacs", "react", "project"},
		"unknown stack":      {"cobol", "project"},
		"deploy without one": {"react", "project", "--deploy"},
		"empty deploy":       {"--deploy=", "react", "project"},
		"unknown deploy":     {"--deploy", "heroku", "react", "project"},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			for i, arg := range args {
				if arg == "project" {
					args[i] = filepath.Join(dir, "project")
				}
			}
			code, _, stderr := applyHarness(t, args...)
			if code == 0 || !strings.Contains(stderr, "usage: harness apply") {
				t.Errorf("exit code = %d, stderr = %q", code, stderr)
			}
			if _, err := os.Stat(filepath.Join(dir, "project")); err == nil {
				t.Error("the project directory was created")
			}
		})
	}
}

func reviewRepo(t *testing.T) (dir, commit string) {
	t.Helper()
	dir = t.TempDir()
	git := func(args ...string) string {
		out, err := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=t", "-c", "user.email=t@example.com", "-c", "commit.gpgsign=false"}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	git("init", "-q")
	var stdout, stderr bytes.Buffer
	if code := run([]string{"apply", "--harness", "claude-code", "postgres", dir}, strings.NewReader(""), &stdout, &stderr); code != 0 {
		t.Fatalf("apply: %d %s", code, stderr.String())
	}
	git("add", "-A")
	git("commit", "-q", "-m", "first")
	return dir, git("rev-parse", "HEAD")
}

func writeReport(t *testing.T, dir, commit, failing string) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, ".harness", "review-rules.json"))
	if err != nil {
		t.Fatal(err)
	}
	var rules []struct{ ID string }
	if err := json.Unmarshal(data, &rules); err != nil || len(rules) < 3 {
		t.Fatalf("rules: %v %v", rules, err)
	}
	var findings []string
	for _, rule := range rules {
		verdict := "pass"
		if rule.ID == failing {
			verdict = "fail"
		}
		findings = append(findings, fmt.Sprintf(`{"id":%q,"verdict":%q,"evidence":"src/db.ts:1"}`, rule.ID, verdict))
	}
	report := fmt.Sprintf(`{"commit":%q,"rules":[%s]}`, commit, strings.Join(findings, ","))
	if err := os.WriteFile(filepath.Join(dir, ".harness", "review-report.json"), []byte(report), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestReviewApprovesACompleteReportOnTheReviewedCommit(t *testing.T) {
	dir, commit := reviewRepo(t)
	writeReport(t, dir, commit, "")
	var stdout, stderr bytes.Buffer
	if code := run([]string{"review", dir}, strings.NewReader(""), &stdout, &stderr); code != 0 {
		t.Fatalf("exit code = %d: %s", code, stderr.String())
	}
	// The binary carries the roles: apply installed them from its own files.
	if _, err := os.Stat(filepath.Join(dir, ".claude", "agents", "harness-reviewer.md")); err != nil {
		t.Errorf("the Reviewer role was not installed: %v", err)
	}
	if !strings.Contains(stdout.String(), "none failed") || !strings.Contains(stdout.String(), commit) {
		t.Errorf("stdout = %q", stdout.String())
	}
}

func mustWrite(t *testing.T, file, content string) {
	t.Helper()
	if err := os.WriteFile(file, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestReviewDeniesWhatTheReportDoesNotCover(t *testing.T) {
	for name, tc := range map[string]struct {
		prepare func(dir, commit string)
		want    string
	}{
		"no report":   {func(string, string) {}, "no report"},
		"failed rule": {func(dir, commit string) { writeReport(t, dir, commit, "postgres/transactions") }, "postgres/transactions: fail"},
		"code changed": {func(dir, commit string) {
			writeReport(t, dir, commit, "")
			mustWrite(t, filepath.Join(dir, "db.ts"), "x")
		}, "changed since the reviewed commit"},
		"report is not JSON": {func(dir, commit string) {
			mustWrite(t, filepath.Join(dir, ".harness", "review-report.json"), "approved")
		}, "review-report.json"},
	} {
		t.Run(name, func(t *testing.T) {
			dir, commit := reviewRepo(t)
			tc.prepare(dir, commit)
			var stdout, stderr bytes.Buffer
			code := run([]string{"review", dir}, strings.NewReader(""), &stdout, &stderr)
			if code != exitDenied || !strings.Contains(stderr.String(), tc.want) || stdout.Len() != 0 {
				t.Errorf("code = %d, stdout = %q, stderr = %q; want %d and %q", code, stdout.String(), stderr.String(), exitDenied, tc.want)
			}
		})
	}
}

// The invocation is refused for what is wrong with it, on a project whose
// report would otherwise be approved.
func TestReviewRejectsAnUnusableInvocation(t *testing.T) {
	dir, commit := reviewRepo(t)
	writeReport(t, dir, commit, "")
	for name, tc := range map[string]struct {
		args []string
		want string
	}{
		"unknown flag":        {[]string{"review", "--yes", dir}, "unknown flag --yes"},
		"flag with no value":  {[]string{"review", dir, "--report"}, "--report needs a file"},
		"empty report name":   {[]string{"review", "--report=", dir}, "--report needs a file"},
		"empty rules name":    {[]string{"review", "--rules", "", dir}, "--rules needs a file"},
		"more than a project": {[]string{"review", dir, dir}, "more than one project"},
	} {
		var stdout, stderr bytes.Buffer
		if code := run(tc.args, strings.NewReader(""), &stdout, &stderr); code != exitDenied || !strings.Contains(stderr.String(), tc.want) {
			t.Errorf("%s: code = %d, stderr = %q; want %d and %q", name, code, stderr.String(), exitDenied, tc.want)
		}
	}
}

// --rules and --report name the files that are read, in both spellings.
func TestReviewReadsTheFilesItIsGiven(t *testing.T) {
	dir, commit := reviewRepo(t)
	elsewhere := t.TempDir()
	rules, report := filepath.Join(elsewhere, "rules.json"), filepath.Join(elsewhere, "report.json")
	data, err := os.ReadFile(filepath.Join(dir, ".harness", "review-rules.json"))
	if err != nil {
		t.Fatal(err)
	}
	mustWrite(t, rules, string(data))
	move := func(failing string) {
		writeReport(t, dir, commit, failing)
		if err := os.Rename(filepath.Join(dir, ".harness", "review-report.json"), report); err != nil {
			t.Fatal(err)
		}
	}

	move("")
	for _, args := range [][]string{{"review", "--rules", rules, "--report", report, dir}, {"review", "--rules=" + rules, "--report=" + report, dir}} {
		var stdout, stderr bytes.Buffer
		if code := run(args, strings.NewReader(""), &stdout, &stderr); code != 0 {
			t.Errorf("%v: code = %d: %s", args[1:3], code, stderr.String())
		}
	}

	move("postgres/transactions")
	var stdout, stderr bytes.Buffer
	if code := run([]string{"review", "--report", report, dir}, strings.NewReader(""), &stdout, &stderr); code != exitDenied || !strings.Contains(stderr.String(), "postgres/transactions: fail") {
		t.Errorf("the named report was not the one read: code = %d, stderr = %q", code, stderr.String())
	}

	mustWrite(t, rules, `[{"id":"only/this","rule":"x"}]`)
	stderr.Reset()
	if code := run([]string{"review", "--rules", rules, "--report", report, dir}, strings.NewReader(""), &stdout, &stderr); code != exitDenied || !strings.Contains(stderr.String(), "only/this: no verdict") {
		t.Errorf("the named rules were not the ones read: code = %d, stderr = %q", code, stderr.String())
	}
}

func TestApplyAddsTheDeployProfileItIsGiven(t *testing.T) {
	for _, flag := range [][]string{{"--deploy", "vps"}, {"--deploy=vps"}} {
		target := t.TempDir()
		code, stdout, stderr := applyHarness(t, append(flag, "node", target)...)
		if code != 0 {
			t.Fatalf("%v: exit code = %d: %s", flag, code, stderr)
		}
		rules, err := os.ReadFile(filepath.Join(target, "AGENTS.md"))
		if err != nil || !strings.Contains(string(rules), "# Despliegue: VPS") {
			t.Errorf("%v: the rules lack the profile (%v)", flag, err)
		}
		for _, line := range []string{"models: xai -> .cursor/rules/harness-models.mdc", "models: anthropic -> CLAUDE.md"} {
			if !strings.Contains(stdout, line) {
				t.Errorf("%v: the output lacks %q:\n%s", flag, line, stdout)
			}
		}
	}
}
