package shell

import (
	"reflect"
	"slices"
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
		{"valued long option before -c", `bash --rcfile /dev/null -c "npm install"`, []string{"bash", "npm"}},
		{"init file before -c", `bash --init-file x -c "npm install"`, []string{"bash", "npm"}},
		{"long option after -c", `bash -c --norc "npm install"`, []string{"bash", "npm"}},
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

// A quote opened inside a here-document, or a parenthesis inside quotes, must
// not hide the commands written after it.
func TestCommandsAreNotHiddenByEarlierText(t *testing.T) {
	tests := []struct {
		name string
		line string
		want []string
	}{
		{"apostrophe in a here-document", "cat <<EOF\nDon't\nEOF\nnpm i", []string{"cat", "don't", "don't", "npm"}},
		{"quoted delimiter", "cat <<'EOF' > n.md\nDon't\nEOF\nnpm i", []string{"cat", "don't", "don't", "npm"}},
		{"tab-stripping here-document", "cat <<-EOF\n\tit's\n\tEOF\nnpm i", []string{"cat", "it's", "it's", "npm"}},
		{"two here-documents", "cat <<A <<B\na's\nA\nb's\nB\nnpm i", []string{"cat", "a's", "a's", "b's", "b's", "npm"}},
		{"unfinished here-document", "cat <<EOF\nit's", []string{"cat", "it's", "it's"}},
		{"line continuation in a here-document", "bash <<EOF\nsudo -u \\\nroot npm i\nEOF", []string{"bash", "npm"}},
		{"multi-line quote in a here-document", "bash <<EOF\ngit commit -m \"a\nb\" -n\nEOF\nls", []string{"bash", "git", "git", "b", "ls"}},
		{"empty here-document", "cat <<EOF\nEOF\nnpm i", []string{"cat", "npm"}},
		{"shift operator", "(( x = 1<<2 ))\nnpm i", []string{"x", "npm"}},
		{"unclosed quote in a shell argument", `bash -c "npm i`, []string{"bash", "npm"}},
		{"multi-line quote outside a here-document", "git commit -m \"one\n\nnpm install\"", []string{"git"}},
		{"escaped quote in dollar quotes", `echo $'it\'s'; npm i`, []string{"echo", "npm"}},
		{"quoted parenthesis in a substitution", `echo "$(echo ")")"; npm i`, []string{"echo", "echo", "npm"}},
		{"single-quoted parenthesis in a substitution", `echo $(echo ')'); npm i`, []string{"echo", "echo", "npm"}},
		{"escaped parenthesis in a substitution", `echo $(echo \)); npm i`, []string{"echo", "echo", "npm"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := programs(tt.line); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("programs(%q) = %v, want %v", tt.line, got, tt.want)
			}
		})
	}
}

func TestCommandsFollowsKeywordsAndOtherShells(t *testing.T) {
	tests := []struct {
		line string
		want []string
	}{
		{"if [ -f x ]; then npm i; else npx y; fi", []string{"[", "npm", "npx", "fi"}},
		{"while true; do npm i; done", []string{"true", "npm", "done"}},
		{"test -d x || { npm i; }", []string{"test", "npm", "}"}},
		{"! npm i", []string{"npm"}},
		{"winpty npm i", []string{"npm"}},
		{"doas -u root npm i", []string{"npm"}},
		{"2>/dev/null npm i", []string{"npm"}},
		{"npm i 2>&1", []string{"npm"}},
		{`bash <<< "npm i"`, []string{"bash", "npm"}},
		{`su -c "npm i" deploy`, []string{"su", "npm"}},
		{"cmd //c npm i", []string{"cmd", "npm"}},
		{"cmd /d/c npm i", []string{"cmd", "npm"}},
		{"powershell npm i", []string{"powershell", "npm"}},
		{`powershell -NoProfile -ExecutionPolicy Bypass -Com "npm i"`, []string{"powershell", "npm"}},
		{`pwsh -Command "& { npm i }"`, []string{"pwsh", "npm"}},
		{"powershell -File build.ps1 npm", []string{"powershell"}},
	}

	for _, tt := range tests {
		t.Run(tt.line, func(t *testing.T) {
			if got := programs(tt.line); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("programs(%q) = %v, want %v", tt.line, got, tt.want)
			}
		})
	}
}

func TestRedirectionSpellings(t *testing.T) {
	tests := []struct {
		line string
		want []Redir
	}{
		{"echo x >&out.txt", []Redir{{">", "out.txt"}}},
		{"echo x &>out.txt", []Redir{{">", "out.txt"}}},
		{"echo x &>>out.txt", []Redir{{">>", "out.txt"}}},
		{"echo x 2>err.txt", []Redir{{">", "err.txt"}}},
		{"echo x 2>&1", []Redir{{">", "1"}}},
		{"cat - <<< text", []Redir{{"<<<", "text"}}},
	}

	for _, tt := range tests {
		t.Run(tt.line, func(t *testing.T) {
			cmds, err := Commands(tt.line)
			if err != nil || len(cmds) != 1 {
				t.Fatalf("got %d commands and error %v, want 1 command", len(cmds), err)
			}
			if got := cmds[0].Redirs; !reflect.DeepEqual(got, tt.want) {
				t.Errorf("redirections = %v, want %v", got, tt.want)
			}
			if words := cmds[0].Words; len(words) != 2 {
				t.Errorf("words = %q, want the program and one argument", words)
			}
		})
	}
}

// A quote that never closes is text, so it cannot swallow the rest of the line.
func TestUnclosedQuoteDoesNotHideCommands(t *testing.T) {
	tests := []struct {
		name string
		line string
		want []string
	}{
		{"apostrophe in a windows path", `cd C:\repo\it's && npm i`, []string{"cd", "cd", "npm"}},
		{"unclosed single quote", "echo 'unterminated\nnpm i", []string{"echo", "npm"}},
		{"unclosed double quote", "echo \"unterminated\nnpm i", []string{"echo", "npm"}},
		{"unclosed dollar quote", "echo $'unterminated; npm i", []string{"echo", "npm"}},
		{"here-document inside a substitution", "printf x \"$(cat <<EOF\nit's\nEOF\n)\"; npm i", []string{"cat", "it's", "it's", "printf", "npm"}},
		{"parenthesis in a nested here-document", "echo $(cat <<EOF\n:-)\nEOF\n); npm i", []string{"cat", ":-", "echo", "npm"}},
		{"apostrophe inside a substitution", "echo $(echo it's); npm i", []string{"echo", "echo", "npm"}},
		{"closed quotes still group", `echo 'a; npm i'; echo "b && npx c"`, []string{"echo", "echo"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := programs(tt.line); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("programs(%q) = %v, want %v", tt.line, got, tt.want)
			}
		})
	}
}

// Commands must return for any input: a hook that hangs blocks the agent.
// The test binary's own time limit turns a hang into a failure.
func TestCommandsReturnsForComposedInput(t *testing.T) {
	fragments := []string{
		"npm i", "'", `"`, "`", "$(", ")", "(", "<<EOF", "<<-'EOF'", "<<<", "<<", "\n", "EOF\n", `\`, "$'", `$"`,
		"#", ";", "&&", ">&", "&>>", "2>", " ", "\t", "{", "}", "it's", "find . -exec", "bash -c", "cmd /c", "sudo -u",
	}
	lines := 0
	for _, a := range fragments {
		for _, b := range fragments {
			for _, c := range fragments {
				for _, line := range []string{a + b + c, a + " " + b + " " + c, a + "\n" + b + "\n" + c} {
					if _, err := Commands(line); err != nil {
						t.Fatalf("Commands(%q) failed: %v", line, err)
					}
					lines++
				}
			}
		}
	}
	t.Logf("%d lines", lines)
}

// When the delimiter of a here-document is never found, its body runs to the
// end of the text. A quote in it must not pair with one further down and hide
// the command between them.
func TestUnfinishedHeredocDoesNotHideCommands(t *testing.T) {
	lines := []string{
		"cat <<EOF\nit's\nEOFX\nnpm i\necho 'ok'",
		"x=$(cat <<EOF\nit's\nEOF)\nnpm i\necho 'ok'",
		"x=\"$(cat <<EOF\nit's\nEOF)\"\nnpm i\necho 'ok'",
		"cat <<EOF\nsay \"hi\nnpm i\necho \"bye\"",
		"cat <<EOF\na `b\nnpm i\nc` d",
	}

	for _, line := range lines {
		t.Run(line, func(t *testing.T) {
			if got := programs(line); !slices.Contains(got, "npm") {
				t.Errorf("programs(%q) = %v, want npm among them", line, got)
			}
		})
	}
}
