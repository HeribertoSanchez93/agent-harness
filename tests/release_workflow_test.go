package conformance

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// The install script of a project downloads what the release workflow
// publishes: the two must agree on the names, the checksums file and how
// the binary learns its version.
func TestTheReleaseWorkflowPublishesWhatTheInstallScriptDownloads(t *testing.T) {
	workflow := readWorkflow(t, "release.yml")
	data, err := os.ReadFile(filepath.Join(repoRoot, "internal", "apply", "install-harness.sh"))
	if err != nil {
		t.Fatal(err)
	}
	script := strings.ReplaceAll(string(data), "\r\n", "\n")

	for _, want := range []string{
		`name="harness-$os-$arch"`,
		"linux/amd64", "linux/arm64", "darwin/amd64", "darwin/arm64",
		"sha256sum harness-* > checksums.txt",
		"-X main.version=$TAG",
		"set -euo pipefail",
		`if [ "$os" = windows ]; then name="$name.exe"; fi`,
		`gh release create "$TAG" dist/*`,
		"go test ./... -count=1",
	} {
		if !strings.Contains(workflow, want) {
			t.Errorf("release.yml lacks %q", want)
		}
	}
	for _, want := range []string{`asset="harness-$os-$arch"`, "$release/checksums.txt", "releases/download/$VERSION"} {
		if !strings.Contains(script, want) {
			t.Errorf("install-harness.sh lacks %q", want)
		}
	}
	// Only a tag vX.Y.Z releases, and only the release job may write.
	if !regexp.MustCompile(`(?m)^\s+- "v\[0-9\]\+\.\[0-9\]\+\.\[0-9\]\+"$`).MatchString(workflow) {
		t.Error("release.yml does not run on tags vX.Y.Z only")
	}
	// The tests run before anything is built or published.
	if test, build := strings.Index(workflow, "go test ./... -count=1"), strings.Index(workflow, "go build"); test < 0 || test > build {
		t.Error("release.yml builds before it tests")
	}
	if strings.Contains(workflow, "pull_request") || strings.Contains(workflow, "branches:") {
		t.Error("release.yml runs on something other than a tag")
	}
}
