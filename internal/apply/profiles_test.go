package apply

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// The rules every project receives name no provider of models or of
// deployment. The base, which is the core, names no harness either.
func TestTheRulesNameNoProvider(t *testing.T) {
	providers := regexp.MustCompile(`(?i)\b(grok|xai|vercel|composer|neon|supabase|anthropic|claude|openai|gemini|codex)\b`)
	harnesses := regexp.MustCompile(`(?i)\bcursor\b`)
	files, _ := filepath.Glob("../../stacks/*/AGENTS.md")
	core, _ := filepath.Glob("../../base/roles/*.md")
	core = append(core, "../../base/AGENTS.md", "../../base/review.json")
	if len(files) < 3 || len(core) < 5 {
		t.Fatalf("found %d stack rule files and %d core files", len(files), len(core))
	}
	for _, file := range append(files, core...) {
		text := read(t, file)
		if found := providers.FindAllString(text, -1); found != nil {
			t.Errorf("%s names a provider: %v", file, found)
		}
	}
	for _, file := range core {
		if found := harnesses.FindAllString(read(t, file), -1); found != nil {
			t.Errorf("%s names a harness: %v", file, found)
		}
	}
}

// Each harness receives the models of its own provider, where that harness
// reads always-on instructions, and the shared rules receive none.
func TestApplyGivesEachHarnessItsModelProfile(t *testing.T) {
	target := t.TempDir()
	mustRun(t, target, Options{Stacks: []string{"node"}})

	rule := read(t, target, ".cursor", "rules", "harness-models.mdc")
	if !strings.HasPrefix(rule, "---\ndescription: ") || !strings.Contains(rule, "\nalwaysApply: true\n---\n") {
		t.Errorf("the Cursor rule is not always applied:\n%.120s", rule)
	}
	claude := read(t, target, "CLAUDE.md")
	for name, check := range map[string]bool{
		"cursor gets xai":            strings.Contains(rule, "grok-4.7"),
		"cursor gets no anthropic":   !strings.Contains(rule, "claude-"),
		"claude gets anthropic":      strings.Contains(claude, "claude-sonnet-5-6"),
		"claude gets no xai":         !strings.Contains(claude, "grok"),
		"claude imports the rules":   strings.Contains(claude, "@AGENTS.md"),
		"shared rules name no model": !regexp.MustCompile(`grok-|claude-`).MatchString(read(t, target, "AGENTS.md")),
	} {
		if !check {
			t.Error(name)
		}
	}
}

// Applying again replaces the profile instead of adding it once more, and
// leaves what the project wrote around it.
func TestApplyKeepsOneModelProfileInClaudeMd(t *testing.T) {
	target := t.TempDir()
	if err := os.WriteFile(filepath.Join(target, "CLAUDE.md"), []byte("# Mine\n\nKeep this.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	mustRun(t, target, Options{Stacks: []string{"node"}})
	first := read(t, target, "CLAUDE.md")
	mustRun(t, target, Options{Stacks: []string{"node"}})
	second := read(t, target, "CLAUDE.md")

	if first != second {
		t.Errorf("the second run changed CLAUDE.md:\n%s\n---\n%s", first, second)
	}
	if strings.Count(second, "perfil Anthropic") != 1 || !strings.HasPrefix(second, "# Mine\n\nKeep this.\n") {
		t.Errorf("CLAUDE.md = %q", second)
	}
}

// When CLAUDE.md is AGENTS.md itself, a provider's models must not be written
// into the rules every harness reads.
func TestApplyWritesNoModelProfileIntoSharedRules(t *testing.T) {
	target := t.TempDir()
	mustRun(t, target, Options{Stacks: []string{"node"}, Harnesses: []string{"cursor"}})
	if err := os.Link(filepath.Join(target, "AGENTS.md"), filepath.Join(target, "CLAUDE.md")); err != nil {
		t.Skipf("hard links are not available here: %v", err)
	}
	mustRun(t, target, Options{Stacks: []string{"node"}})
	if strings.Contains(read(t, target, "AGENTS.md"), "claude-") {
		t.Error("the Anthropic models were written into AGENTS.md")
	}
}

func TestApplyAddsTheDeployProfileThatIsAsked(t *testing.T) {
	plain, vercel := t.TempDir(), t.TempDir()
	mustRun(t, plain, Options{Stacks: []string{"node"}})
	mustRun(t, vercel, Options{Stacks: []string{"node"}, Deploy: "vercel"})

	if strings.Contains(read(t, plain, "AGENTS.md"), "Vercel") {
		t.Error("a deploy provider is named without --deploy")
	}
	rules := read(t, vercel, "AGENTS.md")
	if !strings.Contains(rules, "# Despliegue: Vercel") || !strings.HasPrefix(rules, strings.TrimSuffix(read(t, plain, "AGENTS.md"), endMark+"\n")) {
		t.Error("the Vercel profile does not follow the neutral rules")
	}

	for _, name := range []string{"heroku", "../models/xai", "Vercel", ""} {
		target := filepath.Join(t.TempDir(), "project")
		err := run(t, target, Options{Stacks: []string{"node"}, Deploy: name})
		if name == "" {
			if err != nil {
				t.Errorf("no deploy profile: %v", err)
			}
			continue
		}
		if err == nil || exists(target) {
			t.Errorf("deploy %q: err = %v, written = %v", name, err, exists(target))
		}
	}
}

// The rule a subagent must follow reaches the project with the profile.
func TestCursorProfileCarriesTheRuleOfSubagents(t *testing.T) {
	target := t.TempDir()
	mustRun(t, target, Options{Stacks: []string{"node"}, Harnesses: []string{"cursor"}})
	rule := read(t, target, filepath.FromSlash(cursorModelsFile))
	for _, want := range []string{"### Subagentes", "grok-*", "composer-*", "model: inherit", "subagent-models", "grok-4.7[reasoning_effort=medium]"} {
		if !strings.Contains(rule, want) {
			t.Errorf("%s does not carry %q", cursorModelsFile, want)
		}
	}
}
