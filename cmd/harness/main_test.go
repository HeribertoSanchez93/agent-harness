package main

import (
	"bytes"
	"encoding/json"
	"errors"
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
