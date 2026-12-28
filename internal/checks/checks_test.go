package checks

import (
	"strings"
	"testing"
)

func TestLookupKnowsEveryCheck(t *testing.T) {
	for _, name := range []string{"use-effect", "pnpm-only", "pnpm-version", "lint-config", "shell-bypass", "subagent-models"} {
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
		{"use-effect", UseEffect, Edit("useEffect(() => {})", "src/App.tsx")},
		{"use-effect harness zone", UseEffect, Edit("", ".githooks/pre-commit")},
		{"pnpm-only npm", PnpmOnly, Action{Command: "npm install"}},
		{"pnpm-only lockfile", PnpmOnly, Edit("", "package-lock.json")},
		{"lint-config", LintConfig, Edit("", "eslint.config.js")},
		{"shell-bypass", ShellBypass, Action{Command: "git commit --no-verify"}},
	}

	for _, tt := range denied {
		t.Run(tt.name, func(t *testing.T) {
			v := tt.check(tt.action, DefaultSettings())
			if !v.Deny || v.UserMessage == "" || v.AgentMessage == "" {
				t.Errorf("want a denial with both messages, got %+v", v)
			}
		})
	}
}

func TestEmptyActionIsAllowed(t *testing.T) {
	for name, rule := range registry {
		if rule.Subagent != nil {
			// A rule about subagents denies what is not one; see its own tests.
			continue
		}
		if v := rule.Check(Action{}, DefaultSettings()); v.Deny {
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
		{"use-effect product file listed second", UseEffect, Edit("useEffect()", "README.md", "src/App.tsx")},
		{"use-effect harness zone listed second", UseEffect, Edit("", "README.md", ".cursor/hooks.json")},
		{"pnpm-only lockfile listed second", PnpmOnly, Edit("", "package.json", "web/package-lock.json")},
		{"lint-config listed second", LintConfig, Edit("", "src/a.ts", ".eslintrc.yml")},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if v := tt.check(tt.action, DefaultSettings()); !v.Deny {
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
		if v := check(Action{Command: line}, DefaultSettings()); !v.Deny {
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
			if v := tt.check(Action{Command: tt.command}, DefaultSettings()); v.Deny != tt.deny {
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
		if v := ShellBypass(Action{Command: command}, DefaultSettings()); !v.Deny {
			t.Errorf("command %q was allowed", command)
		}
	}
}

func TestPnpmOnlyBlocksEveryOtherPackageManager(t *testing.T) {
	tests := []struct {
		command string
		deny    bool
	}{
		{"yarn add lodash", true},
		{"yarnpkg install", true},
		{"bun install", true},
		{"bunx create-vite", true},
		{"./node_modules/.bin/yarn.cmd add x", true},
		{"corepack yarn install", true},
		{"pnpm add lodash", false},
		{"corepack pnpm install", false},
		{"corepack enable", false},
		{"echo yarn", false},
		{"cat yarn.lock", false},
		{"git add yarn.lock", false},
		{"cp yarn.lock /tmp/yarn.lock", true},
		{"touch bun.lockb", true},
		{"echo x > npm-shrinkwrap.json", true},
		{"echo x > docs/yarn.lock.md", false},
	}

	for _, tt := range tests {
		t.Run(tt.command, func(t *testing.T) {
			if v := PnpmOnly(Action{Command: tt.command}, DefaultSettings()); v.Deny != tt.deny {
				t.Errorf("deny = %v, want %v", v.Deny, tt.deny)
			}
		})
	}
}

func TestShellBypassReadsGitOptions(t *testing.T) {
	tests := []struct {
		command string
		deny    bool
	}{
		{"git commit -n", true},
		{"git commit -nm x", true},
		{"git commit -an -m x", true},
		{"git -C repo commit -n -m x", true},
		{"git -c user.name=x commit -n", true},
		{"sudo git commit -n", true},
		{"git commit --no-verif -m x", true},
		{"git push --no-veri", true},
		{`bash -c "git commit -n -m x"`, true},
		{"git -c core.hookspath=/dev/null commit -m x", true},
		{"git --config-env=core.hooksPath=X commit -m x", true},

		{"git commit -m x", false},
		{"git commit -am x", false},
		{"git commit -mn", false},
		{"git commit -m -n", false},
		{"git commit --message -n", false},
		{"git commit -F notes-n.txt", false},
		{"git commit -S -m x", false},
		{"git commit -m x -- -n", false},
		{"git push -n", false},
		{"git merge -n topic", false},
		{"git log -n 5", false},
		{"git -C commit log -n 5", false},
		{"git config --get user.name", false},
		{"echo core.hooksPath", false},
	}

	for _, tt := range tests {
		t.Run(tt.command, func(t *testing.T) {
			if v := ShellBypass(Action{Command: tt.command}, DefaultSettings()); v.Deny != tt.deny {
				t.Errorf("deny = %v, want %v", v.Deny, tt.deny)
			}
		})
	}
}

func TestShellBypassFollowsWritesIntoProtectedPaths(t *testing.T) {
	withComponents := Settings{ProductDirs: []string{"src", "components"}}
	tests := []struct {
		name     string
		command  string
		settings Settings
		deny     bool
	}{
		{"redirect without spaces", "printf x >src/A.tsx", DefaultSettings(), true},
		{"append without spaces", "printf x>>app/page.tsx", DefaultSettings(), true},
		{"redirect with a windows path", `printf x >src\A.tsx`, DefaultSettings(), true},
		{"redirect inside a subshell", "(cd web && printf x >src/A.tsx)", DefaultSettings(), true},
		{"redirect into a harness zone", "printf x >.githooks/pre-commit", DefaultSettings(), true},
		{"cp onto a file", "cp /tmp/A.tsx src/A.tsx", DefaultSettings(), true},
		{"cp into the directory", "cp /tmp/A.tsx src", DefaultSettings(), true},
		{"cp with flags", "cp -f -- /tmp/A.tsx ./src/A.tsx", DefaultSettings(), true},
		{"cp with a target directory", "cp -t app /tmp/A.tsx", DefaultSettings(), true},
		{"cp with a long target directory", "cp --target-directory=app /tmp/A.tsx", DefaultSettings(), true},
		{"mv behind sudo", "sudo mv /tmp/A.tsx src/A.tsx", DefaultSettings(), true},
		{"install", "install -m 644 /tmp/A.tsx src/A.tsx", DefaultSettings(), true},
		{"install into a harness zone", "install /tmp/hook .githooks/pre-commit", DefaultSettings(), true},
		{"configured directory", "cp /tmp/A.tsx components/A.tsx", withComponents, true},
		{"configured directory by redirection", "printf x >components/A.tsx", withComponents, true},

		{"cp out of product code", "cp src/A.tsx /tmp/A.tsx", DefaultSettings(), false},
		{"cp with one operand", "cp src/A.tsx", DefaultSettings(), false},
		{"mv elsewhere", "mv notes.md docs/notes.md", DefaultSettings(), false},
		{"redirect elsewhere", "pnpm test >out.log 2>&1", DefaultSettings(), false},
		{"read by redirection", "wc -l <src/A.tsx", DefaultSettings(), false},
		{"unconfigured directory", "cp /tmp/A.tsx components/A.tsx", DefaultSettings(), false},
		{"directory replaced by the configured list", "cp /tmp/A.tsx app/A.tsx", withComponents, false},
		{"a directory is not a name prefix", "cp /tmp/A.tsx src-old/A.tsx", DefaultSettings(), false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if v := ShellBypass(Action{Command: tt.command}, tt.settings); v.Deny != tt.deny {
				t.Errorf("deny = %v, want %v", v.Deny, tt.deny)
			}
		})
	}
}

func TestUseEffectFollowsTheProductDirs(t *testing.T) {
	effect := "useEffect(() => {})"
	tests := []struct {
		name string
		path string
		dirs []string
		deny bool
	}{
		{"default", "src/A.tsx", []string{"src", "app"}, true},
		{"nested project", "packages/web/app/page.tsx", []string{"src", "app"}, true},
		{"configured", "components/A.tsx", []string{"components"}, true},
		{"configured nested dir", "packages/web/lib/a.ts", []string{"packages/web/lib"}, true},
		{"windows path", `components\A.tsx`, []string{"components"}, true},
		{"outside", "components/A.tsx", []string{"src", "app"}, false},
		{"not a script file", "src/notes.md", []string{"src"}, false},
		{"name prefix", "srcs/A.tsx", []string{"src"}, false},
		{"no product dirs", "src/A.tsx", nil, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			v := UseEffect(Edit(effect, tt.path), Settings{ProductDirs: tt.dirs})
			if v.Deny != tt.deny {
				t.Errorf("deny = %v, want %v", v.Deny, tt.deny)
			}
		})
	}
}

func TestParseProductDirs(t *testing.T) {
	got, err := ParseProductDirs(` src , packages\web\app/ `)
	if err != nil {
		t.Fatal(err)
	}
	if want := "src,packages/web/app"; strings.Join(got, ",") != want {
		t.Errorf("got %v, want %s", got, want)
	}

	for _, list := range []string{"", " ", "src,", ",src", ".", "..", "../src", "src/../app", "a b", "src|app", "(src)", "/"} {
		if dirs, err := ParseProductDirs(list); err == nil {
			t.Errorf("list %q was accepted as %v", list, dirs)
		}
	}
}

// Naming core.hooksPath is not the same as setting it.
func TestShellBypassOnlyBlocksSettingHooksPath(t *testing.T) {
	tests := []struct {
		command string
		deny    bool
	}{
		{"git -c core.hooksPath=/dev/null commit -m x", true},
		{"git -C repo -c CORE.HOOKSPATH=x commit -m y", true},
		{"git --config-env=core.hooksPath=X commit -m x", true},
		{"git --config-env core.hooksPath=X commit -m x", true},
		{"GIT_CONFIG_COUNT=1 GIT_CONFIG_KEY_0=core.hooksPath GIT_CONFIG_VALUE_0=/x git commit -m x", true},
		{"export GIT_CONFIG_KEY_0=core.hooksPath; git commit -m x", true},
		{"env GIT_CONFIG_PARAMETERS=\"'core.hooksPath=/x'\" git commit -m x", true},
		{"git config core.hooksPath .githooks-off", true},
		{"git -C . config core.hooksPath x", true},
		{"git -C repo config --unset core.hooksPath", true},
		{"git -c a=b config core.hooksPath x", true},
		{"git --no-pager config --global core.hooksPath x", true},
		{"git.exe config core.hooksPath x", true},
		{`git "config" core.hooksPath x`, true},
		{"git clone -c core.hooksPath=x url d", true},
		{"git clone --config core.hooksPath=x url d", true},
		{"git clone --config=core.hooksPath=x url d", true},
		{"git clone -ccore.hooksPath=x url d", true},
		{"git clone -qc core.hooksPath=x url d", true},
		{"git clone --conf=core.hooksPath=x url d", true},
		{"readonly GIT_CONFIG_KEY_0=core.hooksPath", true},
		{"local GIT_CONFIG_KEY_0=core.hooksPath", true},
		{"setx GIT_CONFIG_KEY_0 core.hooksPath", true},
		{`$env:GIT_CONFIG_KEY_0 = "core.hooksPath"`, true},
		{"env GIT_CONFIG_KEY_0=core.hooksPath GIT_CONFIG_COUNT=1 git commit -m x", true},
		{"$env:GIT_CONFIG_KEY_0=core.hooksPath", true},

		{`git commit -m "fix: handle core.hooksPath docs"`, false},
		{"git grep core.hooksPath", false},
		{"git log --grep core.hooksPath", false},
		{"git commit -m core.hooksPath=x", false},
		{"export GIT_CONFIG_COUNT=0", false},
		{`git commit -m "docs: GIT_CONFIG_KEY_0=core.hooksPath"`, false},
		{`grep -r "GIT_CONFIG_KEY_0=core.hooksPath" docs`, false},
		{"git clone -c core.autocrlf=false url d", false},
		{`echo "export GIT_CONFIG_KEY_0=core.hooksPath"`, false},
		{"export NODE_ENV=production", false},
		{"git config --get user.email", false},
	}

	for _, tt := range tests {
		t.Run(tt.command, func(t *testing.T) {
			if v := ShellBypass(Action{Command: tt.command}, DefaultSettings()); v.Deny != tt.deny {
				t.Errorf("deny = %v, want %v", v.Deny, tt.deny)
			}
		})
	}
}

func TestShellBypassReadsEveryWayOfNamingTheTarget(t *testing.T) {
	tests := []struct {
		command string
		deny    bool
	}{
		{"cp -rt src/ a", true},
		{"cp -at .githooks x", true},
		{"cp -t.githooks x", true},
		{"mv -vt app a b", true},
		{"cp pre-commit .githooks", true},
		{"mv x.json .cursor", true},
		{"cp ci.yml .github/workflows", true},
		{"install hook .githooks/pre-commit", true},
		{"ln -sf x src/a.ts", true},
		{"rm -rf .githooks", true},
		{"rmdir .cursor", true},
		{"mv .githooks /tmp/x", true},
		{"chmod -x .githooks/pre-commit", true},
		{"sed -E -i s/a/b/ src/a.ts", true},
		{"sed -n -i s/a/b/ src/a.ts", true},
		{"sed --in-place=.bak s/a/b/ src/a.ts", true},
		{"perl -0pi -e s/a/b/ app/page.tsx", true},
		{`echo x | tee s""rc/a.ts`, true},
		{"truncate -s 0 src/a.ts", true},
		{"echo x >&src/a.ts", true},
		{"echo x &>src/a.ts", true},

		{"cp -r docs /tmp/docs", false},
		{"cp -rt /tmp/out a b", false},
		{"ls .githooks", false},
		{"sed -n 1,5p src/a.ts", false},
		{"sed -E s/a/b/ src/a.ts", false},
		{"tee out.log", false},
		{"pnpm test >&2", false},
		{"pnpm test 2>&1", false},
		{"ln -s ../shared docs/shared", false},
		{"rm -rf dist", false},

		// An option that only contains the letter i does not edit in place.
		{"perl -Mstrict -ne print src/a.ts", false},
		{"perl -MFile::Basename -e 1 src/a.ts", false},
		{"perl -Ilib -ne print src/a.ts", false},
		{"perl -pi -e s/a/b/ src/a.ts", true},
		{"perl -Wpi -e s/a/b/ src/a.ts", true},
		{"perl -0777 -pi -e s/a/b/ src/a.ts", true},
		{"sed -bi s/a/b/ src/a.ts", true},
		{"sed --in-place=.bak s/a/b/ src/a.ts", true},
		{"sed -e s/i/x/ src/a.ts", false},
		{"sed -f fix.sed src/a.ts", false},
		{"perl -e 1 src/a.ts", false},
		{"perl -i.bak -pe s/a/b/ src/a.ts", true},
		{"sed -Ei s/a/b/ src/a.ts", true},
		{"sed -i.bak s/a/b/ src/a.ts", true},

		// Directory names are compared as written.
		{"cp a.apk ~/Desktop/App/", false},

		// The files that decide which hooks git runs.
		{"echo x >> .git/config", true},
		{"sed -i s/a/b/ .git/config", true},
		{"rm -rf .git/hooks", true},
		{"cp hook .git/hooks/pre-commit", true},
		{"cat .git/config", false},
		{"ls .git/hooks", false},
		{"rm -rf .git/index.lock", false},
	}

	for _, tt := range tests {
		t.Run(tt.command, func(t *testing.T) {
			if v := ShellBypass(Action{Command: tt.command}, DefaultSettings()); v.Deny != tt.deny {
				t.Errorf("deny = %v, want %v", v.Deny, tt.deny)
			}
		})
	}
}

func TestPnpmOnlyBlocksBothBunLockfiles(t *testing.T) {
	for _, path := range []string{"bun.lock", "bun.lockb", "packages/web/bun.lock"} {
		if v := PnpmOnly(Edit("", path), DefaultSettings()); !v.Deny {
			t.Errorf("editing %s was allowed", path)
		}
	}
	if v := PnpmOnly(Edit("", "bun.lockfile.md"), DefaultSettings()); v.Deny {
		t.Error("a file that only starts like a lockfile was denied")
	}
}

// What Codex loads from the project (its hooks and its agents) is a zone of
// the harness like .cursor/: an agent that could rewrite it could switch the
// checks off.
func TestTheCodexFilesAreAHarnessZone(t *testing.T) {
	for _, path := range []string{".codex/hooks.json", ".codex/agents/harness-tester.toml", "packages/web/.codex/config.toml", `.codex\hooks.json`} {
		if v := UseEffect(Edit("{}", path), DefaultSettings()); !v.Deny || !strings.Contains(v.UserMessage, ".codex/") {
			t.Errorf("edit %s: deny = %v, message %q", path, v.Deny, v.UserMessage)
		}
	}
	for _, path := range []string{"docs/codex.md", "src/.codexrc.ts", "my.codex/notes.md"} {
		if v := UseEffect(Edit("hello", path), DefaultSettings()); v.Deny {
			t.Errorf("edit %s: denied: %s", path, v.UserMessage)
		}
	}
	for command, deny := range map[string]bool{
		"rm -rf .codex":                            true,
		"rm .codex/hooks.json":                     true,
		"echo '{}' > .codex/hooks.json":            true,
		"cp /tmp/hooks.json .codex/hooks.json":     true,
		"mv .codex /tmp/gone":                      true,
		"sed -i s/harness/true/ .codex/hooks.json": true,
		"cat .codex/hooks.json":                    false,
		"ls .codex/agents":                         false,
		"rm docs/codex.md":                         false,
	} {
		if v := ShellBypass(Action{Command: command}, DefaultSettings()); v.Deny != deny {
			t.Errorf("%s: deny = %v, want %v", command, v.Deny, deny)
		}
	}
}
