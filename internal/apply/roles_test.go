package apply

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/HeribertoSanchez93/agent-harness/internal/review"
)

var roleNames = []string{"harness-orchestrator", "harness-tester", "harness-reviewer"}

var agentDirs = map[string]string{"cursor": ".cursor/agents", "claude-code": ".claude/agents", "gemini": ".gemini/agents"}

func TestApplyInstallsTheRolesForEveryHarness(t *testing.T) {
	target := t.TempDir()
	mustRun(t, target, Options{Stacks: []string{"node"}})

	for harness, dir := range agentDirs {
		for _, name := range roleNames {
			got := read(t, target, filepath.FromSlash(dir), name+".md")
			want := strings.ReplaceAll(read(t, "../../base/roles", name+".md"), "\r\n", "\n")
			if harness == "cursor" {
				// Cursor and Grok Build get the model and the rules too.
				header, body, _ := strings.Cut(strings.TrimPrefix(want, "---\n"), "---\n")
				want = "---\n" + header + "model: inherit\n---\n" + body + cursorRoleRules
			}
			if got != want {
				t.Errorf("%s: %s differs from base/roles", harness, name)
			}
			if !strings.HasPrefix(got, "---\nname: "+name+"\ndescription: ") {
				t.Errorf("%s: %s does not start with its name and description", harness, name)
			}
		}
	}
}

// Every role says what it is for, what it reads, what it does, when it
// approves and what it reports.
func TestEveryRoleHasItsFiveParts(t *testing.T) {
	for _, name := range roleNames {
		role := read(t, "../../base/roles", name+".md")
		for _, part := range []string{"## Propósito", "## Entradas", "## Pasos", "## Criterio de aprobación", "## Formato del "} {
			if !strings.Contains(role, part) {
				t.Errorf("%s has no %q", name, part)
			}
		}
	}
}

// The main agent orchestrates: it launches the tester and, only after that
// pass, the reviewer. Nesting another orchestrator is out. The tester runs
// browser checks from the terminal and does not approve a UI change it could
// not run.
func TestRolesDescribeSequentialPassesAndBrowserChecks(t *testing.T) {
	orchestrator := read(t, "../../base/roles", "harness-orchestrator.md")
	for _, want := range []string{"agente principal", "harness-tester", "harness-reviewer", "No lances este rol como subagente", "uno tras otro", "repórtalo"} {
		if !strings.Contains(orchestrator, want) {
			t.Errorf("harness-orchestrator lacks %q", want)
		}
	}
	tester := read(t, "../../base/roles", "harness-tester.md")
	for _, want := range []string{"navegador real", "No uses subagentes de navegador", "no aprobado", "No editas código de producto"} {
		if !strings.Contains(tester, want) {
			t.Errorf("harness-tester lacks %q", want)
		}
	}
	reviewer := read(t, "../../base/roles", "harness-reviewer.md")
	for _, want := range []string{"nivel 2", "API, autenticación o datos", "Gate 1"} {
		if !strings.Contains(reviewer, want) {
			t.Errorf("harness-reviewer lacks %q", want)
		}
	}
}

func TestApplyInstallsRolesOnlyForTheChosenHarnesses(t *testing.T) {
	target := t.TempDir()
	mustRun(t, target, Options{Stacks: []string{"node"}, Harnesses: []string{"gemini"}})
	if !exists(target, ".gemini", "agents", "harness-reviewer.md") {
		t.Error("the role is missing for gemini")
	}
	for _, dir := range []string{".cursor", ".claude"} {
		if exists(target, dir) {
			t.Errorf("%s was written", dir)
		}
	}
}

func TestApplyWritesTheReviewRulesOfTheStacks(t *testing.T) {
	target := t.TempDir()
	mustRun(t, target, Options{Stacks: []string{"react", "node"}})
	rules, err := review.ParseRules([]byte(read(t, target, ".harness", "review-rules.json")))
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, rule := range rules {
		ids = append(ids, rule.ID)
	}
	listed := " " + strings.Join(ids, " ") + " "
	for _, id := range []string{"base/delivery-gate", "supply-chain/pnpm", "node/rate-limiting"} {
		if strings.Count(listed, " "+id+" ") != 1 {
			t.Errorf("%s is listed %d times in %v", id, strings.Count(listed, " "+id+" "), ids)
		}
	}
	if strings.Contains(listed, "postgres/") {
		t.Errorf("rules of a stack that was not applied: %v", ids)
	}
}

func roleFS(extra map[string]string) fstest.MapFS {
	files := fstest.MapFS{
		"base/AGENTS.md":        {Data: []byte("# base\n")},
		"stacks/demo/AGENTS.md": {Data: []byte("# demo\n")},
	}
	for name, data := range extra {
		files[name] = &fstest.MapFile{Data: []byte(data)}
	}
	return files
}

// A role or a rule list the harnesses would not load must stop the
// installation before anything is written.
func TestApplyRejectsABadRoleOrRuleListBeforeWriting(t *testing.T) {
	for name, extra := range map[string]map[string]string{
		"role with an unknown key":   {"base/roles/harness-x.md": "---\nname: harness-x\ndescription: d\ntools: Read\n---\nbody\n"},
		"role named unlike its file": {"base/roles/harness-x.md": "---\nname: other\ndescription: d\n---\nbody\n"},
		"role with no header":        {"base/roles/harness-x.md": "body\n"},
		"rule list with a bad id":    {"stacks/demo/review.json": `[{"id":"Bad Id","rule":"x"}]`},
		"same id, different rule":    {"base/review.json": `[{"id":"a/b","rule":"x"}]`, "stacks/demo/review.json": `[{"id":"a/b","rule":"y"}]`},
	} {
		target := filepath.Join(t.TempDir(), "project")
		if err := Run(roleFS(extra), Options{Stacks: []string{"demo"}, Target: target}, &strings.Builder{}); err == nil {
			t.Errorf("%s: installed", name)
		}
		if _, err := os.Stat(target); err == nil {
			t.Errorf("%s: something was written", name)
		}
	}
}

// A rule two stacks share is written in both lists; the lists of every stack
// must still combine, so a wording fix in one of them cannot break apply.
func TestTheReviewRulesOfEveryStackCombine(t *testing.T) {
	entries, err := os.ReadDir("../../stacks")
	if err != nil {
		t.Fatal(err)
	}
	var stacks []string
	for _, entry := range entries {
		if entry.IsDir() {
			stacks = append(stacks, entry.Name())
		}
	}
	rules, err := readReviewRules(repo, stacks)
	if err != nil {
		t.Fatal(err)
	}
	if len(stacks) < 3 || len(rules) < 10 {
		t.Errorf("%d stacks, %d rules", len(stacks), len(rules))
	}
}

// The real files bring the three roles.
func TestTheRepositoryBringsTheRoles(t *testing.T) {
	roles, err := readRoles(repo)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, role := range roles {
		names = append(names, role.name)
	}
	if strings.Join(names, " ") != "harness-orchestrator harness-reviewer harness-tester" {
		t.Errorf("roles = %v", names)
	}
}

// The CI a stack installs checks the Reviewer's report on the proposed
// commit, with the project and the harness in separate folders so the
// harness's own files do not count as changes of the project.
func TestTheInstalledCIChecksTheReviewersReport(t *testing.T) {
	target := t.TempDir()
	mustRun(t, target, Options{Stacks: []string{"react"}})
	ci := read(t, target, ".github", "workflows", "ci.yml")
	for _, want := range []string{
		"if: github.event_name == 'pull_request'",
		"ref: ${{ github.event.pull_request.head.sha }}",
		"fetch-depth: 0",
		"path: project",
		"path: agent-harness",
		"ref: ${{ vars.AGENT_HARNESS_REF || 'main' }}",
		`harness" review project`,
	} {
		if !strings.Contains(ci, want) {
			t.Errorf("the installed CI lacks %q", want)
		}
	}
	if n := strings.Count(ci, "persist-credentials: false"); n != 2 {
		t.Errorf("%d checkouts drop their credentials, want both", n)
	}
	// agent-harness is public: its checkout needs no secret, so the job also
	// runs on pull requests that receive none (forks, Dependabot).
	if strings.Contains(ci, "secrets.") {
		t.Error("the installed CI must not need a secret")
	}
	// The parser the ESLint template loads for TypeScript needs Node 22.
	if !strings.Contains(ci, `node-version: "22"`) {
		t.Error("the installed CI must run on Node 22, which the ESLint parser of the stack needs")
	}
	if strings.Contains(ci, "\t") {
		t.Error("the workflow has a tab, which YAML does not accept for indentation")
	}
}

// A subagent starts with its own context: the role of Cursor and Grok Build
// names the rules to read and the models it may start another subagent on.
func TestCursorRolesNameTheRulesAndTheModels(t *testing.T) {
	for _, want := range []string{"AGENTS.md", cursorModelsFile, "grok-*", "composer-*", "subagent-models"} {
		if !strings.Contains(cursorRoleRules, want) {
			t.Errorf("the rules of a Cursor role do not name %q", want)
		}
	}
}
