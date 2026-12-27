package apply

import (
	"bytes"
	"encoding/json"
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"testing/fstest"
)

var codexOnly = []string{"codex"}

type codexHooks struct {
	Hooks map[string][]struct {
		Matcher string
		Hooks   []struct{ Type, Command string }
	} `json:"hooks"`
}

// enabledChecks reads the checks a stack of the repository turns on, so a
// test follows the stack instead of repeating its list.
func enabledChecks(t *testing.T, stack string) stackChecks {
	t.Helper()
	var enabled stackChecks
	mustUnmarshal(t, read(t, "../../stacks", stack, "checks.json"), &enabled)
	if len(enabled.Shell) == 0 || len(enabled.Edit) == 0 {
		t.Fatalf("stack %s turns on no checks", stack)
	}
	return enabled
}

// Codex runs a PreToolUse hook when the name of the tool matches: shell
// commands are Bash and every edit is apply_patch.
func TestApplyDeclaresTheChecksForCodex(t *testing.T) {
	for _, stack := range []string{"node", "react"} {
		target := t.TempDir()
		mustRun(t, target, Options{Stacks: []string{stack}, Harnesses: codexOnly})

		var config codexHooks
		mustUnmarshal(t, read(t, target, ".codex", "hooks.json"), &config)
		groups := config.Hooks["PreToolUse"]
		if len(config.Hooks) != 1 || len(groups) != 2 || groups[0].Matcher != "^Bash$" || groups[1].Matcher != "^apply_patch$" {
			t.Fatalf("%s: hooks = %+v", stack, config.Hooks)
		}
		enabled := enabledChecks(t, stack)
		for i, want := range [][]string{enabled.Shell, enabled.Edit} {
			var got []string
			for _, hook := range groups[i].Hooks {
				if hook.Type != "command" {
					t.Errorf("%s: hook type = %q", stack, hook.Type)
				}
				got = append(got, hook.Command)
			}
			for j, check := range want {
				want[j] = "harness check " + check + " --from codex"
			}
			if strings.Join(got, "\n") != strings.Join(want, "\n") {
				t.Errorf("%s %s: hooks = %v, want %v", stack, groups[i].Matcher, got, want)
			}
		}
		if !exists(target, "AGENTS.md") {
			t.Error("AGENTS.md, which Codex reads by itself, is missing")
		}
		for _, other := range []string{".cursor", ".claude", ".gemini", "CLAUDE.md"} {
			if exists(target, other) {
				t.Errorf("%s: %s was written for a harness that was not named", stack, other)
			}
		}
	}
}

// Codex does not run a hook of a project until the user trusts the project
// and reviews the hook. Nothing apply writes can do that for the user, so it
// says so where the installation is reported.
func TestApplySaysWhatCodexStillNeeds(t *testing.T) {
	for harness, want := range map[string]bool{"codex": true, "claude-code": false} {
		var out bytes.Buffer
		if err := Run(repo, Options{Stacks: []string{"node"}, Harnesses: []string{harness}, Target: t.TempDir()}, &out); err != nil {
			t.Fatal(err)
		}
		if got := strings.Contains(out.String(), "/hooks"); got != want {
			t.Errorf("%s: the report names /hooks = %v, want %v:\n%s", harness, got, want, out.String())
		}
	}
}

func TestCodexIsInstalledWithEveryHarness(t *testing.T) {
	if !contains(Harnesses(), "codex") {
		t.Fatalf("harnesses = %v", Harnesses())
	}
	target := t.TempDir()
	mustRun(t, target, Options{Stacks: []string{"node"}})
	if !exists(target, ".codex", "hooks.json") || !exists(target, ".codex", "agents", "harness-reviewer.toml") {
		t.Error("the Codex files are missing")
	}
}

func TestApplyKeepsTheCodexHooksTheProjectHas(t *testing.T) {
	target := t.TempDir()
	own := `{"hooks":{"SessionStart":[{"hooks":[{"type":"command","command":"echo hi","timeout":5}]}],` +
		`"PreToolUse":[{"matcher":"^Bash$","hooks":[{"type":"command","command":"./mine.sh"}]},{"matcher":"mcp__.*","hooks":[{"type":"command","command":"./mcp.sh"}]}]},"note":1.50}`
	write(t, own, target, ".codex", "hooks.json")
	opts := Options{Stacks: []string{"node"}, Harnesses: codexOnly}
	mustRun(t, target, opts)

	first := read(t, target, ".codex", "hooks.json")
	var config codexHooks
	mustUnmarshal(t, first, &config)
	groups := config.Hooks["PreToolUse"]
	shell := len(enabledChecks(t, "node").Shell)
	if len(groups) != 3 || len(groups[0].Hooks) != 1+shell || groups[0].Hooks[0].Command != "./mine.sh" || groups[1].Matcher != "mcp__.*" || groups[2].Matcher != "^apply_patch$" {
		t.Errorf("PreToolUse = %+v", groups)
	}
	for _, kept := range []string{`"echo hi"`, `"timeout": 5`, `"note": 1.50`} {
		if !strings.Contains(first, kept) {
			t.Errorf("%s was lost:\n%s", kept, first)
		}
	}

	mustRun(t, target, opts)
	if again := read(t, target, ".codex", "hooks.json"); again != first {
		t.Errorf("a second apply changed the file:\n%s", again)
	}
}

func TestApplyRefusesCodexHooksItCannotRead(t *testing.T) {
	for name, broken := range map[string]string{
		"not JSON":               "{ // a comment\n \"hooks\": {} }",
		"empty":                  " \n",
		"hooks is not an object": `{"hooks":[]}`,
		"an event is not a list": `{"hooks":{"PreToolUse":{}}}`,
		"hooks are not a list":   `{"hooks":{"PreToolUse":[{"matcher":"^Bash$","hooks":{}}]}}`,
	} {
		t.Run(name, func(t *testing.T) {
			target := t.TempDir()
			write(t, broken, target, ".codex", "hooks.json")
			err := run(t, target, Options{Stacks: []string{"node"}, Harnesses: codexOnly})
			if err == nil || !strings.Contains(err.Error(), "hooks.json") {
				t.Fatalf("error = %v, want one that names hooks.json", err)
			}
			if got := read(t, target, ".codex", "hooks.json"); got != broken {
				t.Errorf("the file was rewritten: %q", got)
			}
			if exists(target, "AGENTS.md") || exists(target, ".codex", "agents") {
				t.Error("something was written")
			}
		})
	}
}

var (
	tomlString = regexp.MustCompile(`(?m)^(\w+) = ("(?:[^"\\\n]|\\.)*")$`)
	agentText  = regexp.MustCompile(`(?s)\ndeveloper_instructions = """\n(.*)"""\n$`)
)

// codexAgent reads back the keys of an agent file. It knows only the two
// forms the installer writes: a string on one line and one text at the end.
func codexAgent(t *testing.T, path ...string) map[string]string {
	t.Helper()
	text := read(t, path...)
	keys := map[string]string{}
	for _, m := range tomlString.FindAllStringSubmatch(text, -1) {
		// A TOML string on one line with these escapes is a JSON string too.
		var value string
		if err := json.Unmarshal([]byte(m[2]), &value); err != nil {
			t.Fatalf("%s: %s = %s: %v", path[len(path)-1], m[1], m[2], err)
		}
		keys[m[1]] = value
	}
	body := agentText.FindStringSubmatch(text)
	if body == nil {
		t.Fatalf("%s has no developer_instructions at its end:\n%s", path[len(path)-1], text)
	}
	if strings.Contains(body[1], `"""`) {
		t.Fatalf("%s: the instructions close before their end", path[len(path)-1])
	}
	keys["developer_instructions"] = tomlUnescape(t, body[1])
	return keys
}

// tomlUnescape reads the inside of a multi-line basic string as TOML does:
// a backslash always starts an escape, and one TOML does not know is an error.
func tomlUnescape(t *testing.T, text string) string {
	t.Helper()
	var out strings.Builder
	for i := 0; i < len(text); i++ {
		if text[i] != '\\' {
			out.WriteByte(text[i])
			continue
		}
		i++
		if i == len(text) {
			t.Fatal("the text ends in a backslash")
		}
		switch text[i] {
		case '\\', '"':
			out.WriteByte(text[i])
		case 'n':
			out.WriteByte('\n')
		case 't':
			out.WriteByte('\t')
		case 'r':
			out.WriteByte('\r')
		case 'b':
			out.WriteByte('\b')
		case 'f':
			out.WriteByte('\f')
		case 'u':
			var r rune
			if i+4 >= len(text) {
				t.Fatal("a \\u escape is cut short")
			}
			if _, err := fmt.Sscanf(text[i+1:i+5], "%04X", &r); err != nil {
				t.Fatalf("escape \\u%s: %v", text[i+1:i+5], err)
			}
			out.WriteRune(r)
			i += 4
		default:
			t.Fatalf("TOML does not know the escape \\%c", text[i])
		}
	}
	return out.String()
}

// Codex loads a custom agent from one TOML file with its name, when to use
// it and its instructions. The Markdown of the other harnesses is not read.
func TestApplyInstallsTheRolesAsCodexAgents(t *testing.T) {
	target := t.TempDir()
	mustRun(t, target, Options{Stacks: []string{"node"}, Harnesses: codexOnly})

	for _, name := range roleNames {
		role := strings.ReplaceAll(read(t, "../../base/roles", name+".md"), "\r\n", "\n")
		header, body, _ := strings.Cut(strings.TrimPrefix(role, "---\n"), "\n---\n")
		description := strings.TrimPrefix(strings.SplitN(header, "\n", 2)[1], "description: ")

		agent := codexAgent(t, target, ".codex", "agents", name+".toml")
		if agent["name"] != name || agent["description"] != description {
			t.Errorf("%s: name=%q description=%q", name, agent["name"], agent["description"])
		}
		if got := agent["developer_instructions"]; !strings.HasPrefix(got, strings.TrimLeft(body, "\n")) {
			t.Errorf("%s: the instructions do not start with the role:\n%.200s", name, got)
		}
		if exists(target, ".codex", "agents", name+".md") {
			t.Errorf("%s was also written as Markdown, which Codex does not load", name)
		}
	}
}

// Each agent file names its own model and effort, which Codex applies when
// it starts that agent. They come from the profile of the provider.
func TestCodexAgentsTakeTheirModelFromTheProfile(t *testing.T) {
	target := t.TempDir()
	mustRun(t, target, Options{Stacks: []string{"node"}, Harnesses: codexOnly})

	profile := read(t, "../../profiles/models/openai.md")
	for _, name := range roleNames {
		agent := codexAgent(t, target, ".codex", "agents", name+".toml")
		row := "| `" + name + "` | `" + agent["model"] + "` | `" + agent["model_reasoning_effort"] + "` |"
		if agent["model"] == "" || agent["model_reasoning_effort"] == "" || !strings.Contains(profile, row) {
			t.Errorf("%s: model=%q effort=%q is not a row of the profile", name, agent["model"], agent["model_reasoning_effort"])
		}
	}
	orchestrator := codexAgent(t, target, ".codex", "agents", "harness-orchestrator.toml")
	if !strings.Contains(orchestrator["developer_instructions"], "Modelos por nivel") {
		t.Error("the role that delegates does not receive the levels of the profile")
	}
	if tester := codexAgent(t, target, ".codex", "agents", "harness-tester.toml"); strings.Contains(tester["developer_instructions"], "Modelos por nivel") {
		t.Error("a role that does not delegate received the profile")
	}
	if regexp.MustCompile(`gpt-`).MatchString(read(t, target, "AGENTS.md")) {
		t.Error("the shared rules name a model")
	}
}

func codexFS(profile, role string) fstest.MapFS {
	return roleFS(map[string]string{
		"profiles/models/openai.md":    profile,
		"base/roles/harness-tester.md": "---\nname: harness-tester\ndescription: Corre \"todo\" \\ reporta\n---\n" + role,
	})
}

// Text that TOML would read as an escape or as the end of the string is
// written so that Codex reads back what the role says.
func TestACodexAgentKeepsTheTextOfTheRole(t *testing.T) {
	body := "# Tester\n\nUsa `C:\\tmp`, `D:\\x` y una campana\a y \"\"\"comillas\"\"\" y una\ttabulación.\nTermina en comilla\""
	target := t.TempDir()
	files := codexFS("| `harness-tester` | `gpt-x` | `low` |\n", body)
	if err := Run(files, Options{Stacks: []string{"demo"}, Harnesses: codexOnly, Target: target}, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	agent := codexAgent(t, target, ".codex", "agents", "harness-tester.toml")
	if agent["developer_instructions"] != body+"\n" {
		t.Errorf("instructions = %q", agent["developer_instructions"])
	}
	if agent["description"] != `Corre "todo" \ reporta` || agent["model"] != "gpt-x" || agent["model_reasoning_effort"] != "low" {
		t.Errorf("agent = %+v", agent)
	}
}

func TestApplyRefusesAModelProfileThatLeavesACodexRoleOut(t *testing.T) {
	for name, profile := range map[string]string{
		"no row for the role":  "| `harness-other` | `gpt-x` | `low` |\n",
		"two rows for a role":  "| `harness-tester` | `gpt-x` | `low` |\n| `harness-tester` | `gpt-y` | `high` |\n",
		"effort is not a word": "| `harness-tester` | `gpt-x` | `very high` |\n",
	} {
		target := filepath.Join(t.TempDir(), "project")
		err := Run(codexFS(profile, "body\n"), Options{Stacks: []string{"demo"}, Harnesses: codexOnly, Target: target}, &bytes.Buffer{})
		if err == nil || !strings.Contains(err.Error(), "profiles/models/openai.md") {
			t.Errorf("%s: error = %v, want one that names the profile", name, err)
		}
		if exists(target) {
			t.Errorf("%s: something was written", name)
		}
	}
}

func TestApplyTwiceChangesNoCodexFile(t *testing.T) {
	target := t.TempDir()
	opts := Options{Stacks: []string{"react", "node"}, Harnesses: codexOnly}
	mustRun(t, target, opts)
	files := [][]string{{".codex", "hooks.json"}, {".codex", "agents", "harness-orchestrator.toml"}, {".codex", "agents", "harness-tester.toml"}}
	var before []string
	for _, file := range files {
		before = append(before, read(t, append([]string{target}, file...)...))
	}
	mustRun(t, target, opts)
	for i, file := range files {
		if read(t, append([]string{target}, file...)...) != before[i] {
			t.Errorf("%s changed on the second apply", file[len(file)-1])
		}
	}
}
