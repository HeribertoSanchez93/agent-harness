package shell

import (
	"reflect"
	"testing"
)

func programs(line string) []string {
	var names []string
	for _, c := range Commands(line) {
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
		// Unquoted backslashes are shell escapes, so the directories collapse
		// into the name. Recorded as a known leak in tests/bypass.jsonl.
		{"unquoted windows path", `C:\tools\NPM.CMD install`, []string{"c:toolsnpm"}},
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
			cmds := Commands(tt.line)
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

func TestCommandsStopsAtMaxDepth(t *testing.T) {
	line := "npm install"
	for i := 0; i <= maxDepth; i++ {
		line = "echo $(" + line + ")"
	}
	for _, name := range programs(line) {
		if name == "npm" {
			t.Fatal("recursion went past maxDepth")
		}
	}
}
