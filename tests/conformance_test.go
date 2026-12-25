// Package conformance runs the shared case tables against the harness hooks.
//
// cases.jsonl holds actions with the verdict every adapter must return.
// bypass.jsonl holds known leaks: actions that should be denied but are
// currently allowed. A known leak that starts being denied fails the suite
// on purpose, so the case gets promoted to cases.jsonl.
package conformance

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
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
		}
		return nil
	}
	if c.Leak != "" {
		return fmt.Errorf("%s: leak is only valid in %s", c.ID, tableLeaks)
	}
	return nil
}

// cursorVerdict runs a hook the way Cursor does: JSON on stdin, exit code 0,
// and a JSON object with a "permission" field on stdout.
func cursorVerdict(c hookCase) (string, error) {
	cmd := exec.Command("bash", path.Join(hooksDir, c.Check+".sh"))
	cmd.Dir = repoRoot
	cmd.Stdin = bytes.NewReader(c.payload())

	var stderr bytes.Buffer
	cmd.Stderr = &stderr

	stdout, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("hook failed: %v\nstderr: %s", err, stderr.String())
	}

	var response struct {
		Permission string `json:"permission"`
	}
	if err := json.Unmarshal(bytes.TrimSpace(stdout), &response); err != nil {
		return "", fmt.Errorf("hook output is not JSON: %q", stdout)
	}
	if response.Permission != verdictAllow && response.Permission != verdictDeny {
		return "", fmt.Errorf("unknown permission in hook output: %q", stdout)
	}
	return response.Permission, nil
}

func TestCases(t *testing.T) {
	for _, c := range loadCases(t, tableCases) {
		t.Run(c.ID, func(t *testing.T) {
			t.Parallel()

			got, err := cursorVerdict(c)
			if err != nil {
				t.Fatal(err)
			}
			if got != c.Expect {
				t.Errorf("got %s, want %s", got, c.Expect)
			}
		})
	}
}

func TestKnownLeaks(t *testing.T) {
	for _, c := range loadCases(t, tableLeaks) {
		t.Run(c.ID, func(t *testing.T) {
			t.Parallel()

			got, err := cursorVerdict(c)
			if err != nil {
				t.Fatal(err)
			}
			if got == c.Expect {
				t.Fatalf("leak is closed (got %s): move this case to cases.jsonl", got)
			}
			t.Logf("KNOWN LEAK: %s (got %s, want %s)", c.Leak, got, c.Expect)
		})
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
