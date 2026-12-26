// Package review checks the report the Reviewer leaves: one verdict, with
// its evidence, for every review rule of the project, on a named commit.
package review

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"regexp"
	"strings"
)

// Rule is one review rule of a project.
type Rule struct {
	ID   string `json:"id"`
	Rule string `json:"rule"`
}

// Report is what the Reviewer writes.
type Report struct {
	Commit   string    `json:"commit"`
	Findings []Finding `json:"rules"`
}

// Finding is the verdict on one rule.
type Finding struct {
	ID       string `json:"id"`
	Verdict  string `json:"verdict"`
	Evidence string `json:"evidence"`
}

// The verdicts a finding may carry.
const (
	Pass          = "pass"
	Fail          = "fail"
	NotApplicable = "not-applicable"
)

var (
	ruleID   = regexp.MustCompile(`^[a-z0-9-]+/[a-z0-9-]+$`)
	commitID = regexp.MustCompile(`^[0-9a-f]{7,64}$`)
)

// ParseRules reads a list of rules. Ids are unique and every rule has text.
func ParseRules(data []byte) ([]Rule, error) {
	var rules []Rule
	if err := strict(data, &rules); err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	for _, rule := range rules {
		switch {
		case !ruleID.MatchString(rule.ID):
			return nil, fmt.Errorf("rule id %q: want <group>/<name> in lowercase", rule.ID)
		case strings.TrimSpace(rule.Rule) == "":
			return nil, fmt.Errorf("rule %s has no text", rule.ID)
		case seen[rule.ID]:
			return nil, fmt.Errorf("rule %s is listed twice", rule.ID)
		}
		seen[rule.ID] = true
	}
	return rules, nil
}

// ParseReport reads a report. A field it does not know is an error.
func ParseReport(data []byte) (Report, error) {
	var report Report
	err := strict(data, &report)
	return report, err
}

func strict(data []byte, v any) error {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(v); err != nil {
		return err
	}
	if _, err := decoder.Token(); err != io.EOF {
		return errors.New("text after the JSON value")
	}
	return nil
}

// Check returns what keeps the report from approving the rules: a commit
// that is not a commit id; a rule with no verdict, with more than one, with a
// verdict that is not one of the three or with no evidence; a rule that is
// not of this project; a rule that fails. A rule judged more than once is
// reported for that alone.
func Check(rules []Rule, report Report) []string {
	var problems []string
	if !commitID.MatchString(report.Commit) {
		problems = append(problems, fmt.Sprintf("commit %q is not a commit id", report.Commit))
	}
	known := map[string]bool{}
	for _, rule := range rules {
		known[rule.ID] = true
	}
	judged := map[string]int{}
	for _, finding := range report.Findings {
		judged[finding.ID]++
	}
	for _, rule := range rules {
		switch n := judged[rule.ID]; {
		case n == 0:
			problems = append(problems, rule.ID+": no verdict")
		case n > 1:
			problems = append(problems, rule.ID+": more than one verdict")
		}
	}
	reported := map[string]bool{}
	for _, finding := range report.Findings {
		if !known[finding.ID] {
			if !reported[finding.ID] {
				problems = append(problems, fmt.Sprintf("%s: not a rule of this project", finding.ID))
			}
			reported[finding.ID] = true
			continue
		}
		if judged[finding.ID] > 1 {
			continue // already reported, and no single verdict to read
		}
		switch finding.Verdict {
		case Pass, Fail, NotApplicable:
		default:
			problems = append(problems, fmt.Sprintf("%s: verdict %q is not pass, fail or not-applicable", finding.ID, finding.Verdict))
			continue
		}
		evidence := strings.TrimSpace(finding.Evidence)
		switch {
		case finding.Verdict == Fail && evidence == "":
			problems = append(problems, finding.ID+": fail, with no evidence")
		case evidence == "":
			problems = append(problems, finding.ID+": no evidence")
		case finding.Verdict == Fail:
			problems = append(problems, fmt.Sprintf("%s: fail (%s)", finding.ID, evidence))
		}
	}
	return problems
}

// Tree returns what changed in the project since the reviewed commit, other
// than the report itself: committed, edited or new files. The report vouches
// for one commit only. report is the report's path inside dir, with forward
// slashes.
func Tree(dir, commit, report string) []string {
	if !commitID.MatchString(commit) {
		return nil // Check reports it
	}
	changed, err := gitLines(dir, "diff", "--name-only", "--relative", commit, "--")
	if err != nil {
		return []string{fmt.Sprintf("commit %s cannot be compared with the project: %v", commit, err)}
	}
	untracked, err := gitLines(dir, "ls-files", "--others", "--exclude-standard")
	if err != nil {
		return []string{fmt.Sprintf("the project's new files cannot be listed: %v", err)}
	}
	var other []string
	for _, file := range append(changed, untracked...) {
		if file != report {
			other = append(other, file)
		}
	}
	if len(other) == 0 {
		return nil
	}
	shown := other
	if len(shown) > 5 {
		shown = shown[:5]
	}
	return []string{fmt.Sprintf("%d file(s) changed since the reviewed commit %s: %s", len(other), commit, strings.Join(shown, ", "))}
}

func gitLines(dir string, args ...string) ([]string, error) {
	cmd := exec.Command("git", append([]string{"-C", dir, "-c", "core.quotepath=false"}, args...)...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		if text := strings.TrimSpace(stderr.String()); text != "" {
			return nil, errors.New(strings.SplitN(text, "\n", 2)[0])
		}
		return nil, err
	}
	var lines []string
	for _, line := range strings.Split(strings.ReplaceAll(string(out), "\r\n", "\n"), "\n") {
		if line != "" {
			lines = append(lines, line)
		}
	}
	return lines, nil
}
