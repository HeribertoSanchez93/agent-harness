package conformance

import (
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strconv"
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
	if len(pinnedVersions) == 0 {
		t.Fatal("no version is pinned")
	}
	for name, version := range pinnedVersions {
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
	// A checkout on Windows may have CRLF line endings.
	return strings.ReplaceAll(string(data), "\r\n", "\n")
}

// The scheduled workflow counts the tests that passed, because go test
// passes when -run matches nothing. The pattern and the count it carries
// must be the tests that exist: renaming or adding one fails here, in the
// pull request, and not silently on a Monday.
func TestTheScheduledWorkflowCountsTheTestsItRuns(t *testing.T) {
	scheduled := readWorkflow(t, "eslint-latest.yml")

	run := regexp.MustCompile(`-run '([^']+)'`).FindStringSubmatch(scheduled)
	if run == nil {
		t.Fatal("eslint-latest.yml does not select its tests with -run '<pattern>'")
	}
	pattern, err := regexp.Compile(run[1])
	if err != nil {
		t.Fatal(err)
	}
	expected := regexp.MustCompile(`EXPECTED_TESTS: "(\d+)"`).FindStringSubmatch(scheduled)
	if expected == nil {
		t.Fatal("eslint-latest.yml does not say how many tests it expects")
	}
	want, _ := strconv.Atoi(expected[1])

	source, err := os.ReadFile("eslint_template_test.go")
	if err != nil {
		t.Fatal(err)
	}
	var endToEnd, selected int
	for _, body := range strings.Split(string(source), "\nfunc ")[1:] {
		name := body[:strings.Index(body, "(")]
		if !strings.HasPrefix(name, "Test") || !strings.Contains(body, "eslintProject(t") {
			continue
		}
		endToEnd++
		if pattern.MatchString(name) {
			selected++
		} else {
			t.Errorf("%s installs ESLint and the scheduled workflow does not run it", name)
		}
	}
	if endToEnd == 0 {
		t.Fatal("found no test that installs ESLint")
	}
	if selected != want {
		t.Errorf("eslint-latest.yml expects %d tests, and its pattern selects %d", want, selected)
	}
	for _, guard := range []string{"set -o pipefail", "--- PASS: " + strings.TrimPrefix(run[1], "^"), `"$passed" != "$EXPECTED_TESTS"`, "exit 1"} {
		if !strings.Contains(scheduled, guard) {
			t.Errorf("eslint-latest.yml lost %q, which makes an empty run fail", guard)
		}
	}
}
