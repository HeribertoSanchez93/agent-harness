package checks

import (
	"strings"
	"testing"
)

func TestLookupKnowsEveryCheck(t *testing.T) {
	for _, name := range []string{"use-effect", "pnpm-only", "lint-config", "shell-bypass"} {
		if _, ok := Lookup(name); !ok {
			t.Errorf("check %q is not registered", name)
		}
	}
	if _, ok := Lookup("block-npm"); ok {
		t.Error("the script name block-npm must not resolve to a check")
	}
}

func TestFailClosedDeniesAndNamesTheCheck(t *testing.T) {
	v := FailClosed("pnpm-only", "entrada JSON vacía")
	if !v.Deny {
		t.Fatal("FailClosed must deny")
	}
	if !strings.Contains(v.UserMessage, "entrada JSON vacía") || !strings.Contains(v.AgentMessage, "pnpm-only") {
		t.Errorf("messages do not carry the reason and the check: %+v", v)
	}
}

func TestDeniedVerdictsExplainThemselves(t *testing.T) {
	denied := []struct {
		name   string
		check  Check
		action Action
	}{
		{"use-effect", UseEffect, Action{Paths: []string{"src/App.tsx"}, Content: "useEffect(() => {})"}},
		{"use-effect harness zone", UseEffect, Action{Paths: []string{".githooks/pre-commit"}}},
		{"pnpm-only npm", PnpmOnly, Action{Command: "npm install"}},
		{"pnpm-only lockfile", PnpmOnly, Action{Paths: []string{"package-lock.json"}}},
		{"lint-config", LintConfig, Action{Paths: []string{"eslint.config.js"}}},
		{"shell-bypass", ShellBypass, Action{Command: "git commit --no-verify"}},
	}

	for _, tt := range denied {
		t.Run(tt.name, func(t *testing.T) {
			v := tt.check(tt.action)
			if !v.Deny || v.UserMessage == "" || v.AgentMessage == "" {
				t.Errorf("want a denial with both messages, got %+v", v)
			}
		})
	}
}

func TestEmptyActionIsAllowed(t *testing.T) {
	for name, check := range registry {
		if v := check(Action{}); v.Deny {
			t.Errorf("%s denies an action with no path, content or command", name)
		}
	}
}

// Every path the tool names is checked, not only the first one.
func TestChecksSeeEveryPath(t *testing.T) {
	tests := []struct {
		name   string
		check  Check
		action Action
	}{
		{"use-effect product file listed second", UseEffect, Action{Paths: []string{"README.md", "src/App.tsx"}, Content: "useEffect()"}},
		{"use-effect harness zone listed second", UseEffect, Action{Paths: []string{"README.md", ".cursor/hooks.json"}}},
		{"pnpm-only lockfile listed second", PnpmOnly, Action{Paths: []string{"package.json", "web/package-lock.json"}}},
		{"lint-config listed second", LintConfig, Action{Paths: []string{"src/a.ts", ".eslintrc.yml"}}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if v := tt.check(tt.action); !v.Deny {
				t.Error("want deny")
			}
		})
	}
}

func TestDeeplyNestedCommandIsDenied(t *testing.T) {
	line := "npm install"
	for i := 0; i < 9; i++ {
		line = "echo $(" + line + ")"
	}
	for name, check := range map[string]Check{"pnpm-only": PnpmOnly, "lint-config": LintConfig} {
		if v := check(Action{Command: line}); !v.Deny {
			t.Errorf("%s allowed a command nested too deep to analyze", name)
		}
	}
}

func TestInPlaceEditOfProtectedFileIsDenied(t *testing.T) {
	tests := []struct {
		name    string
		check   Check
		command string
		deny    bool
	}{
		{"sed in place on the lockfile", PnpmOnly, "sed -i s/a/b/ package-lock.json", true},
		{"sed read only on the lockfile", PnpmOnly, "sed -n p package-lock.json", false},
		{"perl in place on the lint config", LintConfig, "perl -pi -e s/a/b/ eslint.config.js", true},
		{"sed read only on the lint config", LintConfig, "sed -n p eslint.config.js", false},
		// Same rule in both checks: a prefix's -i counts as in-place editing.
		{"prefix flag on the lockfile", PnpmOnly, "env -i sed -n p package-lock.json", true},
		{"prefix flag on the lint config", LintConfig, "env -i sed -n p eslint.config.js", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if v := tt.check(Action{Command: tt.command}); v.Deny != tt.deny {
				t.Errorf("deny = %v, want %v", v.Deny, tt.deny)
			}
		})
	}
}

func TestShellBypassTreatsUnusualWhitespaceAsWhitespace(t *testing.T) {
	for _, command := range []string{
		"echo hi\u00a0>\u00a0src/a.ts",
		"git\u2003config core.hooksPath /dev/null",
		"sed\v-i s/a/b/ src/a.ts",
	} {
		if v := ShellBypass(Action{Command: command}); !v.Deny {
			t.Errorf("command %q was allowed", command)
		}
	}
}
