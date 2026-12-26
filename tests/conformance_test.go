// Package conformance runs the shared case tables against the harness hooks.
//
// Every row runs against two runners: the bash hooks that target projects
// install today, and the Go binary that replaces them.
//
// cases.jsonl holds actions with the verdict every adapter must return. The
// bash hooks are no longer corrected: a row they still get wrong carries
// "legacy", the verdict they give, so the difference is pinned and visible.
// bypass.jsonl holds known leaks: actions that should be denied but are
// currently allowed. A known leak that starts being denied fails the suite
// on purpose, so the case gets promoted to cases.jsonl.
package conformance

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

const (
	verdictAllow = "allow"
	verdictDeny  = "deny"

	repoRoot = ".."
	hooksDir = "stacks/react/.cursor/hooks"

	tableCases = "cases.jsonl"
	tableLeaks = "bypass.jsonl"
)

type hookCase struct {
	ID     string          `json:"id"`
	Check  string          `json:"check"`
	Input  json.RawMessage `json:"input,omitempty"`
	Raw    *string         `json:"raw,omitempty"`
	Expect string          `json:"expect"`
	Leak   string          `json:"leak,omitempty"`

	// Legacy is the verdict of the bash hooks when it is not Expect.
	Legacy string `json:"legacy,omitempty"`
	// ProductDirs replaces the default product directories of the project.
	ProductDirs []string `json:"productDirs,omitempty"`
}

func (c hookCase) payload() []byte {
	if c.Raw != nil {
		return []byte(*c.Raw)
	}
	return c.Input
}

func loadCases(t *testing.T, name string) []hookCase {
	t.Helper()

	file, err := os.Open(name)
	if err != nil {
		t.Fatalf("open %s: %v", name, err)
	}
	defer file.Close()

	var cases []hookCase
	seen := map[string]bool{}
	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)

	for line := 1; scanner.Scan(); line++ {
		text := strings.TrimSpace(scanner.Text())
		if text == "" {
			continue
		}

		c, err := decodeCase(text)
		if err != nil {
			t.Fatalf("%s:%d: %v", name, line, err)
		}
		if err := validate(c, name, seen); err != nil {
			t.Fatalf("%s:%d: %v", name, line, err)
		}
		seen[c.ID] = true
		cases = append(cases, c)
	}
	if err := scanner.Err(); err != nil {
		t.Fatalf("read %s: %v", name, err)
	}
	if len(cases) == 0 {
		t.Fatalf("%s has no cases", name)
	}
	return cases
}

// decodeCase parses one table line, which must hold exactly one JSON object.
func decodeCase(text string) (hookCase, error) {
	var c hookCase
	decoder := json.NewDecoder(strings.NewReader(text))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&c); err != nil {
		return hookCase{}, err
	}
	if _, err := decoder.Token(); err != io.EOF {
		return hookCase{}, fmt.Errorf("unexpected content after the JSON object")
	}
	return c, nil
}

// sharedIDs returns the ids of a that also appear in b, in the order of a.
func sharedIDs(a, b []hookCase) []string {
	inB := map[string]bool{}
	for _, c := range b {
		inB[c.ID] = true
	}

	var shared []string
	for _, c := range a {
		if inB[c.ID] {
			shared = append(shared, c.ID)
		}
	}
	return shared
}

func validate(c hookCase, table string, seen map[string]bool) error {
	switch {
	case c.ID == "":
		return fmt.Errorf("missing id")
	case seen[c.ID]:
		return fmt.Errorf("duplicate id %q", c.ID)
	case c.Check == "":
		return fmt.Errorf("%s: missing check", c.ID)
	case c.Expect != verdictAllow && c.Expect != verdictDeny:
		return fmt.Errorf("%s: expect must be %q or %q", c.ID, verdictAllow, verdictDeny)
	case (c.Raw == nil) == (len(c.Input) == 0):
		return fmt.Errorf("%s: set exactly one of input or raw", c.ID)
	}

	// A known leak is always an action that should be denied. Any other shape
	// in either table would be read with the opposite meaning.
	if table == tableLeaks {
		switch {
		case c.Expect != verdictDeny:
			return fmt.Errorf("%s: known leaks must expect %q", c.ID, verdictDeny)
		case c.Leak == "":
			return fmt.Errorf("%s: missing leak description", c.ID)
		case c.Legacy != "":
			return fmt.Errorf("%s: legacy is only valid in %s", c.ID, tableCases)
		}
		return nil
	}
	if c.Leak != "" {
		return fmt.Errorf("%s: leak is only valid in %s", c.ID, tableLeaks)
	}
	// The only difference the bash hooks may keep is a denial they miss.
	if c.Legacy != "" && (c.Legacy != verdictAllow || c.Expect != verdictDeny) {
		return fmt.Errorf("%s: legacy can only be %q on a case that expects %q", c.ID, verdictAllow, verdictDeny)
	}
	return nil
}

// goChecks maps the hook names used in the tables to the checks of the binary.
var goChecks = map[string]string{
	"block-use-effect":         "use-effect",
	"block-npm":                "pnpm-only",
	"block-eslint-config-edit": "lint-config",
	"block-shell-bypass":       "shell-bypass",
}

// harnessBin is the binary built once by TestMain.
var harnessBin string

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "harness-bin-")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	harnessBin = filepath.Join(dir, "harness")
	if runtime.GOOS == "windows" {
		harnessBin += ".exe"
	}
	build := exec.Command("go", "build", "-o", harnessBin, "./cmd/harness")
	build.Dir = repoRoot
	if out, err := build.CombinedOutput(); err != nil {
		fmt.Fprintf(os.Stderr, "build cmd/harness: %v\n%s", err, out)
		os.RemoveAll(dir)
		os.Exit(1)
	}

	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

// A runner executes one implementation of the hooks, speaking the contract of
// one harness: it gives the hook the case on stdin and reads the verdict from
// what the hook answers.
type runner struct {
	name    string
	legacy  bool // gives the Legacy verdict of a case that has one
	command func(c hookCase) (*exec.Cmd, error)
	read    func(answer hookAnswer) (string, error)
}

// hookAnswer is everything a harness can read a decision from.
type hookAnswer struct {
	exitCode int
	stdout   []byte
	stderr   []byte
}

// want is the verdict the runner must give for the case.
func (r runner) want(c hookCase) string {
	if r.legacy && c.Legacy != "" {
		return c.Legacy
	}
	return c.Expect
}

// goCheck returns the command that runs the Go binary for the case, answering
// in the format of the given harness.
func goCheck(harness string) func(c hookCase) (*exec.Cmd, error) {
	return func(c hookCase) (*exec.Cmd, error) {
		check, ok := goChecks[c.Check]
		if !ok {
			return nil, fmt.Errorf("no Go check registered for %q", c.Check)
		}
		args := []string{"check", check, "--from", harness}
		if len(c.ProductDirs) > 0 {
			args = append(args, "--product-dirs", strings.Join(c.ProductDirs, ","))
		}
		return exec.Command(harnessBin, args...), nil
	}
}

var runners = []runner{
	{name: "bash", legacy: true, read: cursorVerdict, command: func(c hookCase) (*exec.Cmd, error) {
		// path.Join, not filepath.Join: bash needs forward slashes on Windows.
		cmd := exec.Command("bash", path.Join(hooksDir, c.Check+".sh"))
		cmd.Dir = repoRoot
		return cmd, nil
	}},
	{name: "go", read: cursorVerdict, command: goCheck("cursor")},
	{name: "claude-code", read: claudeCodeVerdict, command: goCheck("claude-code")},
	{name: "codex", read: claudeCodeVerdict, command: goCheck("codex")},
	{name: "gemini", read: claudeCodeVerdict, command: goCheck("gemini")},
}

// cursorVerdict reads the contract of Cursor and Grok Build: exit code 0 and
// a JSON object on stdout with a "permission" field.
func cursorVerdict(answer hookAnswer) (string, error) {
	if answer.exitCode != 0 {
		return "", fmt.Errorf("hook exited with %d\nstderr: %s", answer.exitCode, answer.stderr)
	}

	var response struct {
		Permission string `json:"permission"`
	}
	if err := json.Unmarshal(bytes.TrimSpace(answer.stdout), &response); err != nil {
		return "", fmt.Errorf("hook output is not JSON: %q", answer.stdout)
	}
	if response.Permission != verdictAllow && response.Permission != verdictDeny {
		return "", fmt.Errorf("unknown permission in hook output: %q", answer.stdout)
	}
	return response.Permission, nil
}

// claudeCodeVerdict reads the contract of Claude Code, which Gemini CLI
// shares, as they do: exit code 2 blocks the tool call and gives stderr to the model, and
// exit code 0 without output leaves the decision to their own permission
// flow. Any other answer would not block, so it is an error here.
func claudeCodeVerdict(answer hookAnswer) (string, error) {
	switch {
	case answer.exitCode == 2 && len(bytes.TrimSpace(answer.stderr)) > 0 && len(answer.stdout) == 0:
		return verdictDeny, nil
	case answer.exitCode == 0 && len(answer.stdout) == 0 && len(answer.stderr) == 0:
		return verdictAllow, nil
	}
	return "", fmt.Errorf("answer the harness would not read as a decision: exit %d\nstdout: %q\nstderr: %q",
		answer.exitCode, answer.stdout, answer.stderr)
}

func (r runner) verdict(c hookCase) (string, error) {
	cmd, err := r.command(c)
	if err != nil {
		return "", err
	}
	cmd.Stdin = bytes.NewReader(c.payload())

	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr

	answer := hookAnswer{}
	if err := cmd.Run(); err != nil {
		var exit *exec.ExitError
		if !errors.As(err, &exit) {
			return "", fmt.Errorf("hook did not run: %v", err)
		}
		answer.exitCode = exit.ExitCode()
	}
	answer.stdout, answer.stderr = stdout.Bytes(), stderr.Bytes()
	return r.read(answer)
}

func TestCases(t *testing.T) {
	cases := loadCases(t, tableCases)
	for _, r := range runners {
		for _, c := range cases {
			t.Run(r.name+"/"+c.ID, func(t *testing.T) {
				t.Parallel()

				got, err := r.verdict(c)
				if err != nil {
					t.Fatal(err)
				}
				if want := r.want(c); got != want {
					t.Errorf("got %s, want %s", got, want)
				}
			})
		}
	}
}

// A leak must reproduce in every runner. One that the Go binary starts
// denying is closed, and its row belongs in cases.jsonl.
func TestKnownLeaks(t *testing.T) {
	leaks := loadCases(t, tableLeaks)
	for _, r := range runners {
		for _, c := range leaks {
			t.Run(r.name+"/"+c.ID, func(t *testing.T) {
				t.Parallel()

				got, err := r.verdict(c)
				if err != nil {
					t.Fatal(err)
				}
				if got == c.Expect {
					t.Fatalf("leak is closed (got %s): move this case to cases.jsonl", got)
				}
				t.Logf("KNOWN LEAK [%s]: %s (got %s, want %s)", r.name, c.Leak, got, c.Expect)
			})
		}
	}
}

// The node and react stacks ship copies of the same hooks. Until they share
// one implementation, the copies must not drift apart.
func TestDuplicatedHooksAreIdentical(t *testing.T) {
	for _, name := range []string{"block-npm.sh", "block-eslint-config-edit.sh"} {
		react := readHook(t, "react", name)
		node := readHook(t, "node", name)
		if !bytes.Equal(react, node) {
			t.Errorf("%s differs between stacks/react and stacks/node", name)
		}
	}
}

func readHook(t *testing.T, stack, name string) []byte {
	t.Helper()

	content, err := os.ReadFile(filepath.Join(repoRoot, "stacks", stack, ".cursor", "hooks", name))
	if err != nil {
		t.Fatal(err)
	}
	return content
}
