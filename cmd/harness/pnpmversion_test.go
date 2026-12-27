package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/HeribertoSanchez93/agent-harness/internal/checks"
)

// runPlain runs the command and returns its output as text: pnpm-version
// does not answer in the format of a harness.
func runPlain(args ...string) result {
	var stdout, stderr bytes.Buffer
	code := run(args, strings.NewReader(""), &stdout, &stderr)
	return result{code: code, stdout: stdout.String(), stderr: stderr.String()}
}

func projectWith(t *testing.T, packageJSON string) string {
	t.Helper()
	dir := t.TempDir()
	if packageJSON != "" {
		if err := os.WriteFile(filepath.Join(dir, "package.json"), []byte(packageJSON), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// Without arguments the command prints the version and nothing else, so a
// script can read it.
func TestPnpmVersionPrintsThePinnedVersion(t *testing.T) {
	r := runPlain("pnpm-version")
	if r.code != 0 || r.stdout != checks.PnpmVersion+"\n" || r.stderr != "" {
		t.Errorf("got code %d, stdout %q, stderr %q", r.code, r.stdout, r.stderr)
	}
}

func TestPnpmVersionCheckAcceptsAProjectOnThePinnedVersion(t *testing.T) {
	dir := projectWith(t, `{"name":"x","packageManager":"pnpm@`+checks.PnpmVersion+`"}`)
	if r := runPlain("pnpm-version", "--check", dir); r.code != 0 {
		t.Errorf("code %d, stderr %q", r.code, r.stderr)
	}
}

// A project that is not a Node project yet has nothing to check.
func TestPnpmVersionCheckAcceptsAProjectWithoutPackageJSON(t *testing.T) {
	if r := runPlain("pnpm-version", "--check", projectWith(t, "")); r.code != 0 {
		t.Errorf("code %d, stderr %q", r.code, r.stderr)
	}
}

func TestPnpmVersionCheckRejectsAnyOtherPackageManager(t *testing.T) {
	for name, file := range map[string]string{
		"another version": `{"packageManager":"pnpm@10.28.2"}`,
		"no field":        `{"name":"x"}`,
		"not JSON":        `{"packageManager":`,
	} {
		t.Run(name, func(t *testing.T) {
			r := runPlain("pnpm-version", "--check", projectWith(t, file))
			if r.code != exitDenied {
				t.Fatalf("code %d, want %d", r.code, exitDenied)
			}
			if !strings.Contains(r.stderr, "pnpm@"+checks.PnpmVersion) {
				t.Errorf("stderr does not name the version to use: %q", r.stderr)
			}
		})
	}
}

// The project defaults to the current directory, as in a git hook.
func TestPnpmVersionCheckDefaultsToTheCurrentDirectory(t *testing.T) {
	previous, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(projectWith(t, `{"packageManager":"pnpm@9.0.0"}`)); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(previous) })
	if r := runPlain("pnpm-version", "--check"); r.code != exitDenied {
		t.Errorf("code %d, want %d", r.code, exitDenied)
	}
}

func TestPnpmVersionRejectsAnUnusableInvocation(t *testing.T) {
	for _, args := range [][]string{
		{"pnpm-version", "--chek"},
		{"pnpm-version", "somewhere"},
		{"pnpm-version", "--check", "a", "b"},
	} {
		if r := runPlain(args...); r.code != exitDenied || !strings.Contains(r.stderr, "usage: harness pnpm-version") {
			t.Errorf("%v: code %d, stderr %q", args, r.code, r.stderr)
		}
	}
}
