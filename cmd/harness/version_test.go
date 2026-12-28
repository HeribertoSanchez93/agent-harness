package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func plain(args ...string) result {
	var stdout, stderr bytes.Buffer
	code := run(args, strings.NewReader(""), &stdout, &stderr)
	return result{code: code, stdout: stdout.String(), stderr: stderr.String()}
}

func withVersion(t *testing.T, v string) {
	t.Helper()
	previous := version
	version = v
	t.Cleanup(func() { version = previous })
}

// The install script compares this output with the release it installs.
func TestVersionPrintsTheRelease(t *testing.T) {
	withVersion(t, "v1.2.3")
	if r := plain("version"); r.code != 0 || r.stdout != "v1.2.3\n" || r.stderr != "" {
		t.Errorf("got code %d, stdout %q, stderr %q", r.code, r.stdout, r.stderr)
	}
}

func TestVersionOfABuildFromSourceIsDev(t *testing.T) {
	for _, v := range []string{"dev", "", "v1.2", "v1.2.3-4-gabc", "1.2.3"} {
		withVersion(t, v)
		if r := plain("version"); r.code != 0 || r.stdout != "dev\n" {
			t.Errorf("version %q: code %d, stdout %q", v, r.code, r.stdout)
		}
	}
}

func TestVersionTakesNoArguments(t *testing.T) {
	if r := plain("version", "--json"); r.code != exitDenied || !strings.Contains(r.stderr, "usage: harness version") {
		t.Errorf("code %d, stderr %q", r.code, r.stderr)
	}
}

func TestApplyFromAReleaseWritesTheEnvironmentOfThatRelease(t *testing.T) {
	withVersion(t, "v1.2.3")
	target := t.TempDir()
	if r := plain("apply", "--harness", "cursor", "node", target); r.code != 0 {
		t.Fatalf("code %d: %s", r.code, r.stderr)
	}
	script, err := os.ReadFile(filepath.Join(target, ".cursor", "install-harness.sh"))
	if err != nil || !strings.Contains(string(script), `VERSION="v1.2.3"`) {
		t.Errorf("script: %v", err)
	}
}

func TestApplyFromSourceWritesNoEnvironmentUnlessAVersionIsGiven(t *testing.T) {
	withVersion(t, "dev")
	target := t.TempDir()
	r := plain("apply", "--harness", "cursor", "node", target)
	if r.code != 0 || !strings.Contains(r.stdout, "environment.json not written") {
		t.Fatalf("code %d, stdout %q", r.code, r.stdout)
	}
	if _, err := os.Stat(filepath.Join(target, ".cursor", "environment.json")); err == nil {
		t.Error("an environment was written without a release")
	}

	for _, args := range [][]string{{"--harness-version", "v2.0.1"}, {"--harness-version=v2.0.1"}} {
		target := t.TempDir()
		if r := plain(append(append([]string{"apply", "--harness", "cursor"}, args...), "node", target)...); r.code != 0 {
			t.Fatalf("%v: code %d: %s", args, r.code, r.stderr)
		}
		script, _ := os.ReadFile(filepath.Join(target, ".cursor", "install-harness.sh"))
		if !strings.Contains(string(script), `VERSION="v2.0.1"`) {
			t.Errorf("%v: the script does not install v2.0.1", args)
		}
	}
}

// The checksums the project pins arrive in a file, in either spelling of the
// flag, and a flag with no file is refused before anything is written.
func TestApplyPinsTheChecksumsItIsGiven(t *testing.T) {
	var release strings.Builder
	for _, binary := range []string{"harness-darwin-amd64", "harness-darwin-arm64", "harness-linux-amd64", "harness-linux-arm64", "harness-windows-amd64.exe"} {
		release.WriteString(strings.Repeat("a", 64) + "  " + binary + "\n")
	}
	given := filepath.Join(t.TempDir(), "checksums.txt")
	if err := os.WriteFile(given, []byte(release.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"--harness-checksums", given}, {"--harness-checksums=" + given}} {
		target := t.TempDir()
		r := plain(append(append([]string{"apply", "--harness", "cursor", "--harness-version", "v2.0.1"}, args...), "node", target)...)
		if r.code != 0 || !strings.Contains(r.stdout, "pins the binaries of harness v2.0.1") {
			t.Fatalf("%v: code %d, stdout %q, stderr %q", args, r.code, r.stdout, r.stderr)
		}
		pinned, _ := os.ReadFile(filepath.Join(target, ".cursor", "harness-checksums.txt"))
		if string(pinned) != release.String() {
			t.Errorf("%v: pinned checksums = %q", args, pinned)
		}
	}
	for _, args := range [][]string{{"--harness-checksums"}, {"--harness-checksums="}, {"--harness-checksums", filepath.Join(t.TempDir(), "none.txt")}} {
		target := t.TempDir()
		r := plain(append(append([]string{"apply", "--harness", "cursor", "--harness-version", "v2.0.1"}, args...), "node", target)...)
		if r.code != exitDenied {
			t.Errorf("%v: code %d", args, r.code)
		}
		if _, err := os.Stat(filepath.Join(target, "AGENTS.md")); err == nil {
			t.Errorf("%v: apply wrote before refusing", args)
		}
	}
}

func TestApplyRejectsAHarnessVersionItCannotUse(t *testing.T) {
	for _, args := range [][]string{{"--harness-version"}, {"--harness-version="}, {"--harness-version", "latest"}, {"--harness-version=1.2.3"}} {
		target := t.TempDir()
		r := plain(append(append([]string{"apply"}, args...), "node", target)...)
		if r.code != exitDenied {
			t.Errorf("%v: code %d", args, r.code)
		}
		if _, err := os.Stat(filepath.Join(target, "AGENTS.md")); err == nil {
			t.Errorf("%v: apply wrote before refusing", args)
		}
	}
}
