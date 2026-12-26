package apply

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// link makes a symbolic link, or skips the test where the system refuses.
func link(t *testing.T, to, at string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(at), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(to, at); err != nil {
		t.Skipf("cannot make symbolic links here: %v", err)
	}
}

func TestApplyDoesNotWriteThroughALinkThatLeavesTheProject(t *testing.T) {
	t.Run("a file", func(t *testing.T) {
		target, outside := t.TempDir(), t.TempDir()
		write(t, "someone else's notes\n", outside, "notes.md")
		link(t, filepath.Join(outside, "notes.md"), filepath.Join(target, "AGENTS.md"))

		err := run(t, target, Options{Stacks: []string{"react"}})
		if err == nil {
			t.Fatal("apply succeeded")
		}
		if !strings.Contains(err.Error(), "AGENTS.md") {
			t.Errorf("error %q does not name the file", err)
		}
		if got := read(t, outside, "notes.md"); got != "someone else's notes\n" {
			t.Errorf("the file outside the project was rewritten: %q", got)
		}
		if exists(target, ".claude") || exists(target, ".harness") {
			t.Error("apply wrote into the project after refusing its rules file")
		}
	})

	t.Run("a directory", func(t *testing.T) {
		target, outside := t.TempDir(), t.TempDir()
		link(t, outside, filepath.Join(target, ".cursor"))

		err := run(t, target, Options{Stacks: []string{"react"}, Harnesses: []string{"cursor"}})
		if err == nil {
			t.Fatal("apply succeeded")
		}
		if entries, _ := os.ReadDir(outside); len(entries) != 0 {
			t.Errorf("apply wrote %d entries outside the project", len(entries))
		}
	})

	t.Run("a link that leads nowhere", func(t *testing.T) {
		target := t.TempDir()
		link(t, filepath.Join(target, "missing.md"), filepath.Join(target, "AGENTS.md"))

		if err := run(t, target, Options{Stacks: []string{"react"}}); err == nil {
			t.Fatal("apply succeeded")
		}
	})
}

func TestApplyWritesThroughALinkThatStaysInTheProject(t *testing.T) {
	target := t.TempDir()
	write(t, "# project rules\n", target, "docs", "rules.md")
	link(t, filepath.Join(target, "docs", "rules.md"), filepath.Join(target, "AGENTS.md"))

	mustRun(t, target, Options{Stacks: []string{"react"}})

	if got := read(t, target, "docs", "rules.md"); !strings.Contains(got, "Reglas del stack React") {
		t.Errorf("the linked file did not get the rules:\n%.200s", got)
	}
	if info, err := os.Lstat(filepath.Join(target, "AGENTS.md")); err != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Errorf("AGENTS.md is no longer a link (%v)", err)
	}
}

func TestApplyRefusesAnEmptyConfiguration(t *testing.T) {
	for _, file := range [][]string{{".claude", "settings.json"}, {".gemini", "settings.json"}, {".cursor", "hooks.json"}} {
		for name, empty := range map[string]string{"empty": "", "blank": " \n\t\n"} {
			t.Run(file[0]+" "+name, func(t *testing.T) {
				target := t.TempDir()
				write(t, empty, append([]string{target}, file...)...)

				err := run(t, target, Options{Stacks: []string{"node"}})
				if err == nil {
					t.Fatal("apply succeeded")
				}
				if !strings.Contains(err.Error(), file[1]) {
					t.Errorf("error %q does not name the file", err)
				}
				if got := read(t, append([]string{target}, file...)...); got != empty {
					t.Errorf("the file was rewritten: %q", got)
				}
				if exists(target, "AGENTS.md") {
					t.Error("apply wrote the rules before refusing the configuration")
				}
			})
		}
	}
}

func TestAWriteThatFailsKeepsTheFileThatWasThere(t *testing.T) {
	target := t.TempDir()
	dest := filepath.Join(target, ".claude", "settings.json")
	write(t, `{"mine":true}`, dest)

	renamed := rename
	rename = func(string, string) error { return errors.New("disk full") }
	t.Cleanup(func() { rename = renamed })

	if err := writeFile(target, dest, []byte(`{"mine":false}`), 0o644, false); err == nil {
		t.Fatal("the write succeeded")
	}
	if got := read(t, dest); got != `{"mine":true}` {
		t.Errorf("the file was damaged: %q", got)
	}
	entries, err := os.ReadDir(filepath.Dir(dest))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Errorf("the failed write left %d entries behind, want only the file", len(entries))
	}
}

func TestApplyLeavesNoTemporaryFiles(t *testing.T) {
	target := t.TempDir()
	mustRun(t, target, Options{Stacks: []string{"react"}})

	err := filepath.WalkDir(target, func(path string, _ os.DirEntry, err error) error {
		if err == nil && strings.HasSuffix(path, ".tmp") {
			t.Errorf("left behind: %s", path)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestApplyMakesTheLintScriptRunAgain(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows has no permission to run a file")
	}
	target := t.TempDir()
	opts := Options{Stacks: []string{"react"}, Harnesses: []string{"cursor"}}
	mustRun(t, target, opts)
	script := filepath.Join(target, filepath.FromSlash(lintFeedback))
	if err := os.Chmod(script, 0o644); err != nil {
		t.Fatal(err)
	}

	mustRun(t, target, opts)

	info, err := os.Stat(script)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm()&0o111 == 0 {
		t.Errorf("the script cannot be run: mode %v", info.Mode().Perm())
	}
}

func TestALinkInsideARelativeTargetIsFollowed(t *testing.T) {
	target := t.TempDir()
	write(t, "old\n", target, "docs", "rules.md")
	link(t, filepath.Join(target, "docs", "rules.md"), filepath.Join(target, "AGENTS.md"))
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(target); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chdir(wd) })

	if err := writeFile(".", "AGENTS.md", []byte("new\n"), 0o644, false); err != nil {
		t.Fatal(err)
	}
	if got := read(t, target, "docs", "rules.md"); got != "new\n" {
		t.Errorf("the linked file holds %q", got)
	}
}

func TestApplyKeepsThePermissionsOfAFile(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows has no permissions to keep")
	}
	target := t.TempDir()
	opts := Options{Stacks: []string{"react"}}
	mustRun(t, target, opts)
	for _, name := range []string{"AGENTS.md", "CLAUDE.md", filepath.Join(".claude", "settings.json")} {
		if err := os.Chmod(filepath.Join(target, name), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(t, "{}\n", target, ".claude", "settings.json") // so the second run has something to write
	if err := os.Chmod(filepath.Join(target, ".claude", "settings.json"), 0o600); err != nil {
		t.Fatal(err)
	}

	mustRun(t, target, opts)

	for _, name := range []string{"AGENTS.md", "CLAUDE.md", filepath.Join(".claude", "settings.json")} {
		info, err := os.Stat(filepath.Join(target, name))
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm() != 0o600 {
			t.Errorf("%s: mode %v, want the 0600 it had", name, info.Mode().Perm())
		}
	}
}

func TestApplyDoesNotReplaceAReadOnlyFile(t *testing.T) {
	target := t.TempDir()
	file := filepath.Join(target, "AGENTS.md")
	write(t, "mine\n", file)
	if err := os.Chmod(file, 0o444); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(file, 0o644) })

	err := run(t, target, Options{Stacks: []string{"react"}})
	if err == nil {
		t.Fatal("apply succeeded")
	}
	if !strings.Contains(err.Error(), "AGENTS.md") {
		t.Errorf("error %q does not name the file", err)
	}
	if got := read(t, file); got != "mine\n" {
		t.Errorf("the file was rewritten: %q", got)
	}
}

func TestEveryHardLinkToTheRulesGetsTheRules(t *testing.T) {
	for _, other := range []string{"CLAUDE.md", "GEMINI.md", filepath.Join("docs", "rules.md")} {
		t.Run(other, func(t *testing.T) {
			target := t.TempDir()
			write(t, "old\n", target, "AGENTS.md")
			if err := os.MkdirAll(filepath.Dir(filepath.Join(target, other)), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.Link(filepath.Join(target, "AGENTS.md"), filepath.Join(target, other)); err != nil {
				t.Skipf("cannot link files here: %v", err)
			}

			mustRun(t, target, Options{Stacks: []string{"react"}})

			rules := read(t, target, "AGENTS.md")
			if !strings.Contains(rules, "Reglas del stack React") {
				t.Fatalf("AGENTS.md did not get the rules:\n%.200s", rules)
			}
			if got := read(t, target, other); got != rules {
				t.Errorf("%s kept other text:\n%.200s", other, got)
			}
		})
	}
}
