package conformance

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// The packages a pull request installs carry the version that was tested,
// so a release published upstream cannot fail the run.
func TestTheESLintTestsInstallPinnedVersions(t *testing.T) {
	got, err := eslintPackages(eslintPinned, []string{"eslint", "@babel/core"})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"eslint@" + pinnedVersions["eslint"], "@babel/core@" + pinnedVersions["@babel/core"]}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("packages: got %v, want %v", got, want)
	}
}

// The scheduled run asks for whatever is latest, to learn early that a new
// release breaks the template.
func TestTheESLintTestsCanInstallTheLatestVersions(t *testing.T) {
	got, err := eslintPackages(eslintLatest, []string{"eslint", "typescript"})
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"eslint@latest", "typescript@latest"}; !reflect.DeepEqual(got, want) {
		t.Errorf("packages: got %v, want %v", got, want)
	}
}

// A package without a tested version is refused, not installed unpinned.
func TestTheESLintTestsRefuseAPackageWithoutAPinnedVersion(t *testing.T) {
	if got, err := eslintPackages(eslintPinned, []string{"left-pad"}); err == nil {
		t.Errorf("an unknown package was accepted: %v", got)
	}
}

// A value that is neither mode is refused: a typing mistake must not choose
// one silently.
func TestTheESLintTestsRefuseAnUnknownMode(t *testing.T) {
	for _, mode := range []string{"true", "0", "LATEST", " latest", "yes"} {
		if got, err := eslintPackages(mode, []string{"eslint"}); err == nil {
			t.Errorf("mode %q was accepted: %v", mode, got)
		}
	}
}

// Every package the tests install has a pinned version that is exact: no
// range, tag or empty value.
func TestThePinnedVersionsAreExact(t *testing.T) {
	for _, name := range []string{"eslint", "typescript", "@babel/core", "@babel/eslint-parser"} {
		version := pinnedVersions[name]
		if !exactVersion.MatchString(version) {
			t.Errorf("%s is pinned to %q, which is not an exact version", name, version)
		}
	}
}

// The CI of a pull request runs with the pinned versions; only the scheduled
// workflow asks for the latest ones, and nothing but the calendar or a
// person starts it.
func TestOnlyTheScheduledWorkflowInstallsTheLatestVersions(t *testing.T) {
	ci := readWorkflow(t, "ci.yml")
	if !strings.Contains(ci, eslintE2E+`: "`+eslintPinned+`"`) {
		t.Error("ci.yml does not run the ESLint tests with the pinned versions")
	}
	scheduled := readWorkflow(t, "eslint-latest.yml")
	if !strings.Contains(scheduled, eslintE2E+": "+eslintLatest) {
		t.Error("eslint-latest.yml does not ask for the latest versions")
	}
	for _, trigger := range []string{"pull_request", "push:"} {
		if strings.Contains(scheduled, trigger) {
			t.Errorf("eslint-latest.yml runs on %q: an upstream release could fail a pull request", trigger)
		}
	}
	if !strings.Contains(scheduled, "schedule:") {
		t.Error("eslint-latest.yml has no schedule")
	}
}

func readWorkflow(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(repoRoot, ".github", "workflows", name))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}
