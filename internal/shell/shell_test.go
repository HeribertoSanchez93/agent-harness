package shell

import (
	"reflect"
	"testing"
)

func programs(line string) []string {
	var names []string
	cmds, _ := Commands(line)
	for _, c := range cmds {
		if name, _ := c.Program(); name != "" {
			names = append(names, name)
		}
	}
	return names
}

func TestCommandsFindsEveryProgram(t *testing.T) {
	tests := []struct {
		name string
		line string
		want []string
	}{
		{"single command", "pnpm install", []string{"pnpm"}},
		{"chained with operators", "pnpm lint && pnpm build; ls | wc -l", []string{"pnpm", "pnpm", "ls", "wc"}},
		{"one command per line", "ls\nnpm ci", []string{"ls", "npm"}},
		{"comment is ignored", "ls # npm install", []string{"ls"}},
		{"quoted text is one argument", `git commit -m "npm install && npx x"`, []string{"git"}},
		{"quoted windows path and suffix", `'C:\tools\NPM.CMD' install`, []string{"npm"}},
		{"forward-slash windows path", `C:/tools/npx.exe serve`, []string{"npx"}},
		// A backslash is an escape in a POSIX shell and a separator in a
		// Windows one, so the command is reported in both readings.
		{"unquoted windows path", `C:\tools\NPM.CMD install`, []string{"c:toolsnpm", "npm"}},
		{"escaped letter", `n\pm install`, []string{"npm", "pm"}},
		{"double-quoted windows path", `"C:\tools\npm.cmd" install`, []string{"npm"}},
		{"assignment before the program", "CI=1 npm test", []string{"npm"}},
		{"prefix with flags", "sudo -E npm install", []string{"npm"}},
		{"env with assignments", "env -i NODE_ENV=production npx serve", []string{"npx"}},
		{"command substitution runs first", "echo $(npm root)", []string{"npm", "echo"}},
		{"nested substitution", "echo $(echo $(npx cowsay hi))", []string{"npx", "echo", "echo"}},
		{"backticks", "echo `npm root`", []string{"npm", "echo"}},
		{"shell with -c", `bash -c "npm install"`, []string{"bash", "npm"}},
		{"eval", "eval npm install", []string{"eval", "npm"}},
		{"subshell", "(cd app && npm ci)", []string{"cd", "npm"}},
		{"assignment only", "FOO=bar", nil},

		// Words are assembled from adjacent quoted and unquoted parts.
		{"quotes inside the name", `n""pm install`, []string{"npm"}},
		{"name split across quotes", `'n'p"m" install`, []string{"npm"}},
		{"dollar-quoted name", `$'npm' install`, []string{"npm"}},
		{"hash after a quote is not a comment", `echo ""#; npm install`, []string{"echo", "npm"}},
		{"hash inside a word is not a comment", "echo a#b; npm ci", []string{"echo", "npm"}},
		{"line continuation", "np\\\nm install", []string{"npm"}},

		// Substitutions run wherever they appear, except in single quotes.
		{"substitution in double quotes", `echo "$(npm install)"`, []string{"npm", "echo"}},
		{"backticks in double quotes", "echo \"`npm root`\"", []string{"npm", "echo"}},
		{"substitution inside a word", "echo pre$(npm root)post", []string{"npm", "echo"}},
		{"substitution in single quotes is text", `echo '$(npm install)'`, []string{"echo"}},
		{"escaped substitution is text", `echo "\$(npm install)"`, []string{"echo"}},

		// Programs that run another program.
		{"prefix flag with a value", "sudo -u root npm install", []string{"npm"}},
		{"prefix flag with an attached value", "sudo -uroot npm install", []string{"npm"}},
		{"prefix long flag with a value", "sudo --user root npm install", []string{"npm"}},
		{"prefix long flag with equals", "sudo --user=root npm install", []string{"npm"}},
		{"end of prefix options", "sudo -- npm install", []string{"npm"}},
		{"nice with a value", "nice -n 5 npm install", []string{"npm"}},
		{"env unsetting a variable", "env -u FOO A=1 npm install", []string{"npm"}},
		{"timeout with its duration", "timeout 5 npm install", []string{"npm"}},
		{"timeout with flags", "timeout -k 1 -s KILL 5 npm install", []string{"npm"}},
		{"xargs", "echo lodash | xargs -n 1 npm install", []string{"echo", "npm"}},
		{"stacked launchers", "sudo -E nice -n 5 timeout 5 npm ci", []string{"npm"}},
		{"assignment after a launcher", "sudo CI=1 npm ci", []string{"npm"}},
		{"corepack", "corepack npm install", []string{"npm"}},
		{"launcher with nothing to run", "sudo -u root", nil},
		{"find -exec", `find . -name x -exec npm install {} \;`, []string{"find", "npm"}},
		{"find -exec with plus", "find . -execdir npx serve {} +", []string{"find", "npx"}},
		{"find -exec twice", `find . -exec ls {} \; -exec npm ci \;`, []string{"find", "ls", "npm"}},
		{"find -exec running a shell", `find . -exec sh -c 'npm ci' \;`, []string{"find", "sh", "npm"}},

		// A shell takes its command line from the first argument after -c.
		{"shell with combined flags", `bash -lc "npm install"`, []string{"bash", "npm"}},
		{"shell with flags before -c", `bash -e -o pipefail -c "npm install"`, []string{"bash", "npm"}},
		{"shell behind a launcher", `sudo -u root sh -ec 'npx serve'`, []string{"sh", "npx"}},
		{"shell running a script", "bash build.sh", []string{"bash"}},
		{"empty", "", nil},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := programs(tt.line); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("programs(%q) = %v, want %v", tt.line, got, tt.want)
			}
		})
	}
}

func TestCommandsReportsRedirections(t *testing.T) {
	tests := []struct {
		line string
		want []Redir
	}{
		{"echo x > out.txt", []Redir{{">", "out.txt"}}},
		{"echo x>>out.txt", []Redir{{">>", "out.txt"}}},
		{"echo x >| out.txt", []Redir{{">", "out.txt"}}},
		{`cat < in.txt > "my out.txt"`, []Redir{{"<", "in.txt"}, {">", "my out.txt"}}},
		{"echo x >", []Redir{{">", ""}}},
	}

	for _, tt := range tests {
		t.Run(tt.line, func(t *testing.T) {
			cmds, err := Commands(tt.line)
			if err != nil {
				t.Fatal(err)
			}
			if len(cmds) != 1 {
				t.Fatalf("got %d commands, want 1", len(cmds))
			}
			if got := cmds[0].Redirs; !reflect.DeepEqual(got, tt.want) {
				t.Errorf("redirections = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestRedirWrites(t *testing.T) {
	for op, want := range map[string]bool{">": true, ">>": true, "<": false, "<<": false} {
		if got := (Redir{Op: op}).Writes(); got != want {
			t.Errorf("Redir{%q}.Writes() = %v, want %v", op, got, want)
		}
	}
}

func nest(line string, levels int) string {
	for i := 0; i < levels; i++ {
		line = "echo $(" + line + ")"
	}
	return line
}

func TestCommandsFollowsUpToMaxDepth(t *testing.T) {
	cmds, err := Commands(nest("npm install", maxDepth))
	if err != nil {
		t.Fatalf("unexpected error at the limit: %v", err)
	}
	if name, _ := cmds[0].Program(); name != "npm" {
		t.Errorf("innermost program = %q, want npm", name)
	}
}

// A line that cannot be followed to the end must not look harmless.
func TestCommandsRefusesDeeperNesting(t *testing.T) {
	for _, line := range []string{
		nest("npm install", maxDepth+1),
		"ls; " + nest("npm install", maxDepth+1),
	} {
		cmds, err := Commands(line)
		if err != ErrTooDeep {
			t.Errorf("error = %v, want ErrTooDeep", err)
		}
		if len(cmds) != 0 {
			t.Errorf("got %d commands along with the error, want none", len(cmds))
		}
	}
}

func TestCommandsFollowsWindowsShells(t *testing.T) {
	tests := []struct {
		line string
		want []string
	}{
		{"cmd /c npm install", []string{"cmd", "npm"}},
		{`cmd.exe /C "npm install"`, []string{"cmd", "npm"}},
		{`powershell -NoProfile -Command "npm install; ls"`, []string{"powershell", "npm", "ls"}},
		{"pwsh -c npx serve", []string{"pwsh", "npx"}},
		{"cmd /?", []string{"cmd"}},
	}

	for _, tt := range tests {
		t.Run(tt.line, func(t *testing.T) {
			if got := programs(tt.line); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("programs(%q) = %v, want %v", tt.line, got, tt.want)
			}
		})
	}
}

func TestCommandsReportsRedirectionsInBothReadings(t *testing.T) {
	cmds, err := Commands(`echo x >src\a.ts`)
	if err != nil {
		t.Fatal(err)
	}
	var targets []string
	for _, c := range cmds {
		targets = append(targets, c.Redirs[0].Target)
	}
	if want := []string{"srca.ts", `src\a.ts`}; !reflect.DeepEqual(targets, want) {
		t.Errorf("targets = %q, want %q", targets, want)
	}
}

func TestCommandsToleratesUnfinishedInput(t *testing.T) {
	for _, line := range []string{`echo "unterminated`, "echo 'unterminated", "echo $(npm", "echo `npm", `echo \`, "sudo", "find . -exec", "bash -c", "cmd /c", `"`, "$(", ">"} {
		if _, err := Commands(line); err != nil {
			t.Errorf("Commands(%q) failed: %v", line, err)
		}
	}
}
