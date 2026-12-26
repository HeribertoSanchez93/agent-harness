package review

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

var rules = []Rule{{ID: "node/rate-limiting", Rule: "x"}, {ID: "postgres/transactions", Rule: "y"}}

func finding(id, verdict, evidence string) Finding {
	return Finding{ID: id, Verdict: verdict, Evidence: evidence}
}

func TestCheckAcceptsACompleteReport(t *testing.T) {
	report := Report{Commit: "0123abc", Findings: []Finding{
		finding("postgres/transactions", "not-applicable", "no writes"),
		finding("node/rate-limiting", "pass", "api/limit.ts:3"),
	}}
	if problems := Check(rules, report); len(problems) != 0 {
		t.Errorf("problems = %q", problems)
	}
}

func TestCheckNamesEveryProblem(t *testing.T) {
	complete := []Finding{finding("node/rate-limiting", "pass", "a:1"), finding("postgres/transactions", "pass", "b:2")}
	for name, tc := range map[string]struct {
		report Report
		want   string
	}{
		"rule with no verdict": {Report{"0123abc", complete[:1]}, "postgres/transactions: no verdict"},
		"unknown rule":         {Report{"0123abc", append(append([]Finding{}, complete...), finding("node/made-up", "pass", "a:1"))}, "node/made-up: not a rule of this project"},
		"rule judged twice":    {Report{"0123abc", append(append([]Finding{}, complete...), complete[0])}, "node/rate-limiting: more than one verdict"},
		"unknown verdict":      {Report{"0123abc", []Finding{complete[0], finding("postgres/transactions", "ok", "b:2")}}, `postgres/transactions: verdict "ok"`},
		"no evidence":          {Report{"0123abc", []Finding{complete[0], finding("postgres/transactions", "pass", "  ")}}, "postgres/transactions: no evidence"},
		"failed, no evidence":  {Report{"0123abc", []Finding{complete[0], finding("postgres/transactions", "fail", "")}}, "postgres/transactions: fail, with no evidence"},
		"not hexadecimal":      {Report{strings.Repeat("g", 64), complete}, "commit"},
		"failed rule":          {Report{"0123abc", []Finding{complete[0], finding("postgres/transactions", "fail", "db.ts:9")}}, "postgres/transactions: fail (db.ts:9)"},
		"no commit":            {Report{"", complete}, "commit"},
		"commit is not an id":  {Report{"--output=x", complete}, "commit"},
	} {
		problems := Check(rules, tc.report)
		if len(problems) != 1 || !strings.Contains(problems[0], tc.want) {
			t.Errorf("%s: problems = %q, want one with %q", name, problems, tc.want)
		}
	}
}

func TestParseRejectsWhatItDoesNotKnow(t *testing.T) {
	if _, err := ParseReport([]byte(`{"commit":"0123abc","rules":[],"approved":true}`)); err == nil {
		t.Error("a report with an unknown field was accepted")
	}
	if _, err := ParseReport([]byte(`{"commit":"0123abc","rules":[]} {}`)); err == nil {
		t.Error("a report followed by more text was accepted")
	}
	for name, data := range map[string]string{
		"unknown field": `[{"id":"a/b","rule":"x","severity":"high"}]`,
		"bad id":        `[{"id":"Rate Limiting","rule":"x"}]`,
		"no text":       `[{"id":"a/b","rule":" "}]`,
		"repeated id":   `[{"id":"a/b","rule":"x"},{"id":"a/b","rule":"x"}]`,
	} {
		if _, err := ParseRules([]byte(data)); err == nil {
			t.Errorf("rules with %s were accepted", name)
		}
	}
}

func git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	out, err := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=t", "-c", "user.email=t@example.com", "-c", "commit.gpgsign=false"}, args...)...).CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func write(t *testing.T, dir, name, content string) {
	t.Helper()
	file := filepath.Join(dir, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// The report vouches for one commit: nothing but the report itself may have
// changed since.
func TestTreeAcceptsOnlyTheReviewedCommit(t *testing.T) {
	const report = ".harness/review-report.json"
	dir := t.TempDir()
	git(t, dir, "init", "-q")
	write(t, dir, "src/app.ts", "one\n")
	git(t, dir, "add", "-A")
	git(t, dir, "commit", "-q", "-m", "first")
	reviewed := git(t, dir, "rev-parse", "HEAD")

	write(t, dir, report, "{}")
	if problems := Tree(dir, reviewed, report); len(problems) != 0 {
		t.Errorf("only the report is new: problems = %q", problems)
	}
	git(t, dir, "add", "-A")
	git(t, dir, "commit", "-q", "-m", "report")
	if problems := Tree(dir, reviewed, report); len(problems) != 0 {
		t.Errorf("only the report was committed: problems = %q", problems)
	}

	for name, change := range map[string]func(){
		"edited file":    func() { write(t, dir, "src/app.ts", "two\n") },
		"untracked file": func() { write(t, dir, "src/new.ts", "x\n") },
		"committed file": func() { write(t, dir, "src/app.ts", "three\n"); git(t, dir, "commit", "-q", "-am", "later") },
	} {
		change()
		problems := Tree(dir, reviewed, report)
		if len(problems) != 1 || !strings.Contains(problems[0], "src/") {
			t.Errorf("%s: problems = %q, want one naming the file", name, problems)
		}
		git(t, dir, "reset", "-q", "--hard", reviewed)
		git(t, dir, "clean", "-q", "-fd")
	}

	if problems := Tree(dir, "0000000000000000000000000000000000000000", report); len(problems) != 1 {
		t.Errorf("unknown commit: problems = %q", problems)
	}
}

// A project may be a folder of a larger repository: only what is inside it
// counts, and the report is named from the project.
func TestTreeLooksOnlyInsideTheProject(t *testing.T) {
	const report = ".harness/review-report.json"
	repo := t.TempDir()
	git(t, repo, "init", "-q")
	write(t, repo, "web/src/app.ts", "one\n")
	write(t, repo, "docs/notes.md", "one\n")
	git(t, repo, "add", "-A")
	git(t, repo, "commit", "-q", "-m", "first")
	reviewed := git(t, repo, "rev-parse", "HEAD")
	project := filepath.Join(repo, "web")

	write(t, project, report, "{}")
	write(t, repo, "docs/notes.md", "two\n")
	if problems := Tree(project, reviewed, report); len(problems) != 0 {
		t.Errorf("only the report changed inside the project: problems = %q", problems)
	}
	for i := 0; i < 7; i++ {
		write(t, project, "src/new"+string(rune('a'+i))+".ts", "x\n")
	}
	problems := Tree(project, reviewed, report)
	if len(problems) != 1 || !strings.HasPrefix(problems[0], "7 file(s) changed") || strings.Count(problems[0], "src/new") != 5 {
		t.Errorf("problems = %q, want 7 files counted and 5 named", problems)
	}
}
