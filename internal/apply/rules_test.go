package apply

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const (
	startMark = "<!-- agent-harness:start"
	endMark   = "<!-- agent-harness:end -->"
)

// A project without rules gets only the harness block.
func TestTheRulesOfANewProjectAreOneBlock(t *testing.T) {
	target := t.TempDir()
	mustRun(t, target, Options{Stacks: []string{"react"}})

	rules := read(t, target, "AGENTS.md")
	if !strings.HasPrefix(rules, startMark) || !strings.HasSuffix(rules, endMark+"\n") {
		t.Errorf("AGENTS.md is not one harness block:\n%.120s\n...\n%s", rules, rules[max(0, len(rules)-60):])
	}
	if strings.Count(rules, startMark) != 1 || strings.Count(rules, endMark) != 1 {
		t.Error("AGENTS.md does not have exactly one start and one end mark")
	}
}

// The rules a project wrote itself are kept and the harness rules are added
// below them, in their block.
func TestApplyKeepsTheRulesTheProjectWrote(t *testing.T) {
	for name, own := range map[string]string{
		"unix lines":         "# Mine\n\nNever deploy on Fridays.\n",
		"windows lines":      "# Mine\r\n\r\nNever deploy on Fridays.\r\n",
		"no final line end":  "# Mine\n\nNever deploy on Fridays.",
		"blank lines at end": "# Mine\n\n\n",
	} {
		t.Run(name, func(t *testing.T) {
			target := t.TempDir()
			write(t, own, target, "AGENTS.md")

			var out bytes.Buffer
			if err := Run(repo, Options{Stacks: []string{"react"}, Target: target}, &out); err != nil {
				t.Fatal(err)
			}

			rules := read(t, target, "AGENTS.md")
			if !strings.HasPrefix(rules, own) {
				t.Errorf("the project's own rules were changed:\n%q", rules[:min(len(rules), 80)])
			}
			if !strings.Contains(rules, "Reglas del stack React") {
				t.Error("the harness rules were not added")
			}
			if strings.Count(rules, startMark) != 1 || !strings.HasSuffix(rules, endMark+"\n") {
				t.Error("the harness rules are not in one block at the end")
			}
			if !strings.Contains(out.String(), "AGENTS.md") || !strings.Contains(out.String(), "kept") {
				t.Errorf("the output does not say the project's text was kept:\n%s", out.String())
			}

			mustRun(t, target, Options{Stacks: []string{"react"}})
			if got := read(t, target, "AGENTS.md"); got != rules {
				t.Error("AGENTS.md changed on the second run")
			}
		})
	}
}

// A later run rewrites only the block: the text before and after it stays
// byte for byte, and the rules of a stack no longer installed leave.
func TestApplyRewritesOnlyItsBlock(t *testing.T) {
	for name, eol := range map[string]string{"unix lines": "\n", "windows lines": "\r\n"} {
		t.Run(name, func(t *testing.T) {
			target := t.TempDir()
			before := "# Mine" + eol + eol + "Above the block." + eol + eol
			after := eol + "## Also mine" + eol + eol + "Below the block." + eol
			block := "<!-- agent-harness:start -->" + eol + "stale rules" + eol + endMark
			write(t, before+block+after, target, "AGENTS.md")

			mustRun(t, target, Options{Stacks: []string{"node"}})

			rules := read(t, target, "AGENTS.md")
			if !strings.HasPrefix(rules, before+startMark) {
				t.Errorf("the text above the block changed:\n%q", rules[:min(len(rules), 80)])
			}
			if !strings.HasSuffix(rules, endMark+after) {
				t.Errorf("the text below the block changed:\n%q", rules[max(0, len(rules)-80):])
			}
			if strings.Contains(rules, "stale rules") || !strings.Contains(rules, "Reglas del stack Node.js") {
				t.Error("the block was not rewritten with the rules of the stack")
			}
			if strings.Count(rules, startMark) != 1 || strings.Count(rules, endMark) != 1 {
				t.Error("AGENTS.md does not have exactly one block")
			}

			mustRun(t, target, Options{Stacks: []string{"react"}})
			rules = read(t, target, "AGENTS.md")
			if strings.Contains(rules, "Reglas del stack Node.js") || !strings.Contains(rules, "Reglas del stack React") {
				t.Error("the block kept the rules of a stack that was not installed this time")
			}
			if !strings.HasPrefix(rules, before+startMark) || !strings.HasSuffix(rules, endMark+after) {
				t.Error("the text outside the block changed on the second run")
			}
		})
	}
}

// Marks apply cannot pair stop the installation before anything is written.
func TestApplyRefusesABlockItCannotFind(t *testing.T) {
	start := "<!-- agent-harness:start -->\n"
	end := endMark + "\n"
	for name, rules := range map[string]string{
		"a start without an end":  "# Mine\n" + start + "rules\n",
		"an end without a start":  "# Mine\nrules\n" + end,
		"the end before start":    end + "rules\n" + start,
		"two blocks":              start + "a\n" + end + "between\n" + start + "b\n" + end,
		"two starts":              start + start + "a\n" + end,
		"a fence never closed":    "# Mine\n\n```bash\npnpm test\n",
		"a block in such a fence": "```\n" + start + "rules\n" + end,
	} {
		t.Run(name, func(t *testing.T) {
			target := t.TempDir()
			write(t, rules, target, "AGENTS.md")

			err := run(t, target, Options{Stacks: []string{"react"}})
			if err == nil {
				t.Fatal("apply succeeded")
			}
			if !strings.Contains(err.Error(), "AGENTS.md") {
				t.Errorf("the error does not name the file: %v", err)
			}
			if got := read(t, target, "AGENTS.md"); got != rules {
				t.Error("AGENTS.md was changed")
			}
			entries, _ := os.ReadDir(target)
			if len(entries) != 1 {
				t.Errorf("apply wrote other files before stopping: %v", entries)
			}
		})
	}
}

// A mark counts only when it is a line of its own.
func TestAMarkInsideALineIsText(t *testing.T) {
	target := t.TempDir()
	own := "The harness writes between `<!-- agent-harness:start -->` and `" + endMark + "`.\n"
	write(t, own, target, "AGENTS.md")

	mustRun(t, target, Options{Stacks: []string{"react"}})

	rules := read(t, target, "AGENTS.md")
	if !strings.HasPrefix(rules, own) || !strings.Contains(rules, "Reglas del stack React") {
		t.Errorf("the line that mentions the marks was not kept as text:\n%.160s", rules)
	}
}

// A file with nothing but blank space has no rules of its own to keep.
func TestABlankRulesFileBecomesTheBlock(t *testing.T) {
	target := t.TempDir()
	write(t, " \n\n", target, "AGENTS.md")

	var out bytes.Buffer
	if err := Run(repo, Options{Stacks: []string{"react"}, Target: target}, &out); err != nil {
		t.Fatal(err)
	}
	if rules := read(t, target, "AGENTS.md"); !strings.HasPrefix(rules, startMark) {
		t.Errorf("AGENTS.md does not start with the block:\n%q", rules[:min(len(rules), 60)])
	}
	if strings.Contains(out.String(), "kept") {
		t.Errorf("the output says text was kept:\n%s", out.String())
	}
}

// The deploy profile is part of the harness rules, so it goes in the block.
func TestTheDeployProfileIsInsideTheBlock(t *testing.T) {
	target := t.TempDir()
	mustRun(t, target, Options{Stacks: []string{"node"}, Deploy: "vercel"})

	rules := read(t, target, "AGENTS.md")
	profile, end := strings.Index(rules, "# Despliegue: Vercel"), strings.Index(rules, endMark)
	if profile < 0 || profile > end {
		t.Error("the deploy profile is not inside the block")
	}
	if exists(filepath.Join(target, "AGENTS.md.bak")) {
		t.Error("apply left a backup file")
	}
}

// Marks shown as an example inside a code fence are text of the project.
func TestMarksInsideACodeFenceAreText(t *testing.T) {
	for _, fence := range []string{"```", "~~~", "````markdown"} {
		t.Run(fence, func(t *testing.T) {
			target := t.TempDir()
			closing := strings.TrimSuffix(fence, "markdown")
			own := "# Mine\n\n" + fence + "\n<!-- agent-harness:start -->\nMY EXAMPLE TEXT\n" + endMark + "\n" + closing + "\n"
			write(t, own, target, "AGENTS.md")

			mustRun(t, target, Options{Stacks: []string{"react"}})

			rules := read(t, target, "AGENTS.md")
			if !strings.HasPrefix(rules, own) || !strings.Contains(rules, "Reglas del stack React") {
				t.Fatalf("the fenced example was not kept as text:\n%.200s", rules)
			}
			mustRun(t, target, Options{Stacks: []string{"react"}})
			if got := read(t, target, "AGENTS.md"); got != rules {
				t.Error("AGENTS.md changed on the second run")
			}
		})
	}
}

// An editor may save the file with a byte order mark or leave blank space
// after a mark; the block is still the block.
func TestTheBlockIsFoundAfterAnEditorSavedTheFile(t *testing.T) {
	const bom = "\uFEFF"
	for name, edit := range map[string]func(string) string{
		"a byte order mark": func(rules string) string { return bom + rules },
		"space after the marks": func(rules string) string {
			rules = strings.Replace(rules, "-->\n", "--> \t\n", 1)
			return strings.Replace(rules, endMark+"\n", endMark+"  \n", 1)
		},
		"a byte order mark and text": func(rules string) string { return bom + "# Mine\n\n" + rules + "\nBelow.\n" },
	} {
		t.Run(name, func(t *testing.T) {
			target := t.TempDir()
			mustRun(t, target, Options{Stacks: []string{"node"}})
			saved := edit(read(t, target, "AGENTS.md"))
			write(t, saved, target, "AGENTS.md")

			mustRun(t, target, Options{Stacks: []string{"react"}})

			rules := read(t, target, "AGENTS.md")
			if strings.Count(rules, startMark) != 1 || strings.Count(rules, endMark) != 1 {
				t.Fatalf("AGENTS.md does not have exactly one block:\n%.200s", rules)
			}
			if strings.Contains(rules, "Reglas del stack Node.js") || !strings.Contains(rules, "Reglas del stack React") {
				t.Error("the block was not rewritten")
			}
			if strings.HasPrefix(saved, bom) != strings.HasPrefix(rules, bom) {
				t.Error("the byte order mark was not kept")
			}
			if strings.Contains(saved, "Below.") && !strings.HasSuffix(rules, "\nBelow.\n") {
				t.Error("the text below the block changed")
			}
		})
	}
}

// Rules in an encoding apply does not read are refused, not appended to.
func TestApplyRefusesRulesThatAreNotUTF8(t *testing.T) {
	for name, rules := range map[string]string{
		"UTF-16 little endian": "\xff\xfe#\x00 \x00M\x00i\x00n\x00e\x00\n\x00",
		"UTF-16 big endian":    "\xfe\xff\x00#\x00 \x00M\x00i\x00n\x00e\x00\n",
		"a NUL byte":           "# Mine\x00\n",
	} {
		t.Run(name, func(t *testing.T) {
			target := t.TempDir()
			write(t, rules, target, "AGENTS.md")

			err := run(t, target, Options{Stacks: []string{"react"}})
			if err == nil || !strings.Contains(err.Error(), "AGENTS.md") {
				t.Fatalf("err = %v, want a refusal that names the file", err)
			}
			if got := read(t, target, "AGENTS.md"); got != rules {
				t.Error("AGENTS.md was changed")
			}
		})
	}
}
