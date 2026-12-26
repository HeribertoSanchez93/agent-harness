// Package shell splits a shell command line into the simple commands it would
// run, including the ones nested in substitutions, `bash -c`, `eval` and the
// programs that launch another program, such as `sudo`, `timeout` or `find`.
//
// It is a deliberately small approximation of shell syntax, shared by every
// check that needs to know which program a command line runs and which files
// it writes. It does not expand variables, globs or aliases, and it does not
// read what a program receives on standard input. The inputs it is known to
// misread are recorded in tests/bypass.jsonl.
package shell

import (
	"errors"
	"reflect"
	"regexp"
	"strings"
	"unicode"
)

// maxDepth is how many levels of nested command lines are followed. A line
// nested deeper than this is not analyzed at all: Commands reports ErrTooDeep
// and the caller must deny the action.
const maxDepth = 8

// ErrTooDeep means the line nests more command lines than Commands follows.
var ErrTooDeep = errors.New("la línea anida demasiados comandos para analizarla")

type kind int

const (
	word kind = iota
	operator
	redirection
	substitution
)

type token struct {
	kind    kind
	value   string
	literal string // a word with its backslashes read as path separators
}

// Redir is one redirection of a simple command.
type Redir struct {
	Op     string // ">", ">>", "<" or "<<"
	Target string // empty when no word follows the operator
}

// Writes reports whether the redirection writes to its target.
func (r Redir) Writes() bool {
	return r.Op == ">" || r.Op == ">>"
}

// Command is one simple command: its words and its redirections.
type Command struct {
	Words  []string
	Redirs []Redir
}

var (
	assignment = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*=`)

	executableSuffix = regexp.MustCompile(`(?i)\.(cmd|exe|bat)$`)

	shells = map[string]bool{
		"bash": true, "sh": true, "zsh": true, "dash": true, "ksh": true, "ash": true, "fish": true,
	}

	// The options of find that run the words after them, up to ";" or "+".
	findExec = map[string]bool{"-exec": true, "-execdir": true, "-ok": true, "-okdir": true}
)

// A launcher is a program that runs the command written after its own options.
type launcher struct {
	short      string          // short options that take a value
	long       map[string]bool // long options that take a value in the next word
	positional int             // leading arguments that are not the command
}

func options(names ...string) map[string]bool {
	set := map[string]bool{}
	for _, name := range names {
		set[name] = true
	}
	return set
}

var launchers = map[string]launcher{
	"sudo": {short: "CDghpRrTtUu", long: options(
		"--user", "--group", "--host", "--prompt", "--chdir", "--chroot", "--role", "--type",
		"--other-user", "--close-from", "--command-timeout")},
	"doas":     {short: "Cu"},
	"env":      {short: "uC", long: options("--unset", "--chdir")},
	"nice":     {short: "n", long: options("--adjustment")},
	"ionice":   {short: "cn", long: options("--class", "--classdata")},
	"stdbuf":   {short: "ioe", long: options("--input", "--output", "--error")},
	"timeout":  {short: "ks", long: options("--kill-after", "--signal"), positional: 1},
	"xargs":    {short: "adEILnPs", long: options("--arg-file", "--delimiter", "--max-args", "--max-procs", "--max-lines", "--max-chars")},
	"exec":     {short: "a"},
	"time":     {short: "fo", long: options("--format", "--output")},
	"command":  {},
	"builtin":  {},
	"nohup":    {},
	"setsid":   {},
	"busybox":  {},
	"corepack": {},
}

// command returns the words that follow the launcher's own options.
func (l launcher) command(words []string) []string {
	i := 0
options:
	for i < len(words) {
		w := words[i]
		switch {
		case w == "--":
			i++
			break options
		case assignment.MatchString(w):
			i++
		case strings.HasPrefix(w, "--"):
			if l.long[w] {
				i++ // its value is the next word
			}
			i++
		case strings.HasPrefix(w, "-"):
			// In a group such as -Eu, only a value option in last place
			// takes the next word; anywhere else its value is attached.
			if at := strings.IndexAny(w[1:], l.short); at >= 0 && at == len(w)-2 {
				i++
			}
			i++
		default:
			break options
		}
	}
	return words[min(i+l.positional, len(words)):]
}

// BaseName returns the program name of a command word: no directory, no
// Windows executable suffix, lower case.
func BaseName(wordValue string) string {
	normalized := strings.ReplaceAll(wordValue, `\`, "/")
	base := normalized
	if i := strings.LastIndex(normalized, "/"); i >= 0 && i < len(normalized)-1 {
		base = normalized[i+1:]
	}
	return strings.ToLower(executableSuffix.ReplaceAllString(base, ""))
}

// Program returns the program the command runs and its arguments, skipping
// variable assignments and launchers such as sudo, env or timeout together
// with their options. The name is empty when the command has no program.
func (c Command) Program() (name string, args []string) {
	words := c.Words
	for {
		for len(words) > 0 && assignment.MatchString(words[0]) {
			words = words[1:]
		}
		if len(words) == 0 {
			return "", nil
		}
		l, isLauncher := launchers[BaseName(words[0])]
		if !isLauncher {
			return BaseName(words[0]), words[1:]
		}
		words = l.command(words[1:])
	}
}

// Commands returns the simple commands the line would run: the ones inside
// $(...) and backticks, the ones of the line itself, and the ones handed to
// another program, such as a shell's -c, eval or find -exec.
//
// A backslash is an escape in a POSIX shell and a path separator in a Windows
// one. A command that reads differently in each is returned twice, once per
// reading, so a check sees both.
//
// It returns ErrTooDeep, and no commands, when the line nests deeper than it
// follows.
func Commands(line string) ([]Command, error) {
	return commands(line, 0)
}

func commands(line string, depth int) ([]Command, error) {
	if line == "" {
		return nil, nil
	}
	if depth > maxDepth {
		return nil, ErrTooDeep
	}

	tokens := tokenize(line)
	var found []Command
	var failure error
	descend := func(inner string) {
		cmds, err := commands(inner, depth+1)
		found = append(found, cmds...)
		if err != nil {
			failure = err
		}
	}

	for _, t := range tokens {
		if t.kind == substitution {
			descend(t.value)
		}
	}

	var add func(Command)
	add = func(c Command) {
		if len(c.Words) == 0 && len(c.Redirs) == 0 {
			return
		}
		found = append(found, c)
		for _, inner := range nestedLines(c) {
			descend(inner)
		}
		for _, inner := range launched(c) {
			add(inner)
		}
	}

	var posix, windows Command
	flush := func() {
		add(posix)
		if !reflect.DeepEqual(posix, windows) {
			add(windows)
		}
		posix, windows = Command{}, Command{}
	}

	for i := 0; i < len(tokens); i++ {
		switch t := tokens[i]; t.kind {
		case operator:
			flush()
		case redirection:
			target := token{}
			if i+1 < len(tokens) && tokens[i+1].kind == word {
				target = tokens[i+1]
				i++
			}
			posix.Redirs = append(posix.Redirs, Redir{Op: t.value, Target: target.value})
			windows.Redirs = append(windows.Redirs, Redir{Op: t.value, Target: target.literal})
		case word:
			posix.Words = append(posix.Words, t.value)
			windows.Words = append(windows.Words, t.literal)
		}
	}
	flush()
	if failure != nil {
		return nil, failure
	}
	return found, nil
}

// nestedLines returns the command lines a simple command hands to another
// interpreter.
func nestedLines(c Command) []string {
	name, args := c.Program()
	rest := func(i int) []string { return []string{strings.Join(args[i+1:], " ")} }

	switch {
	case shells[name]:
		return shellCommandLine(args)
	case name == "eval":
		return rest(-1)
	case name == "cmd":
		for i, arg := range args {
			if strings.EqualFold(arg, "/c") || strings.EqualFold(arg, "/k") {
				return rest(i)
			}
		}
	case name == "powershell" || name == "pwsh":
		for i, arg := range args {
			if strings.EqualFold(arg, "-command") || strings.EqualFold(arg, "-c") {
				return rest(i)
			}
		}
	}
	return nil
}

// shellCommandLine returns what a shell runs when one of its options is -c,
// alone or grouped as in -lc: the first argument that is not an option.
func shellCommandLine(args []string) []string {
	takesLine := false
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "-o" || arg == "-O" || arg == "+o" || arg == "+O":
			i++ // the option name
		case strings.HasPrefix(arg, "--") || strings.HasPrefix(arg, "+"):
		case strings.HasPrefix(arg, "-"):
			takesLine = takesLine || strings.ContainsRune(arg, 'c')
		case takesLine:
			return []string{arg}
		default:
			return nil // a script file: what follows are its own arguments
		}
	}
	return nil
}

// launched returns the commands that find runs with -exec and its variants.
func launched(c Command) []Command {
	name, args := c.Program()
	if name != "find" {
		return nil
	}

	var cmds []Command
	for i := 0; i < len(args); i++ {
		if !findExec[args[i]] {
			continue
		}
		end := i + 1
		for end < len(args) && args[end] != ";" && args[end] != "+" {
			end++
		}
		cmds = append(cmds, Command{Words: args[i+1 : end]})
		i = end
	}
	return cmds
}

func tokenize(line string) []token {
	var tokens []token
	s := []rune(line)
	push := func(k kind, v string) { tokens = append(tokens, token{kind: k, value: v, literal: v}) }
	hasPrefix := func(i int, prefix string) bool {
		return strings.HasPrefix(string(s[i:min(i+len(prefix), len(s))]), prefix)
	}

	for i := 0; i < len(s); {
		ch := s[i]
		switch {
		case ch == '\n':
			push(operator, ";")
			i++
		case isBlank(ch):
			i++
		case ch == '#':
			// Only at the start of a word; inside one it is ordinary text.
			for i < len(s) && s[i] != '\n' {
				i++
			}
		case hasPrefix(i, "&&"), hasPrefix(i, "||"):
			push(operator, string(s[i:i+2]))
			i += 2
		case hasPrefix(i, ">>"), hasPrefix(i, "<<"):
			push(redirection, string(s[i:i+2]))
			i += 2
		case hasPrefix(i, ">|"):
			push(redirection, ">")
			i += 2
		case strings.ContainsRune("|&;()", ch):
			push(operator, string(ch))
			i++
		case ch == '>' || ch == '<':
			push(redirection, string(ch))
			i++
		default:
			r := wordReader{s: s, i: i}
			r.read()
			i = r.i
			for _, inner := range r.substitutions {
				push(substitution, inner)
			}
			if r.present {
				tokens = append(tokens, token{kind: word, value: r.posix.String(), literal: r.windows.String()})
			}
		}
	}
	return tokens
}

// wordReader assembles one word from its adjacent parts: unquoted text,
// quoted text and substitutions, as in n""pm or pre$(cmd)post.
type wordReader struct {
	s []rune
	i int

	posix, windows strings.Builder // the word in each reading of a backslash
	present        bool            // the word exists, even if it is empty ("")
	substitutions  []string
}

func (r *wordReader) write(ch rune) {
	r.posix.WriteRune(ch)
	r.windows.WriteRune(ch)
	r.present = true
}

func (r *wordReader) next() (rune, bool) {
	if r.i+1 < len(r.s) {
		return r.s[r.i+1], true
	}
	return 0, false
}

func (r *wordReader) read() {
	for r.i < len(r.s) {
		ch := r.s[r.i]
		next, hasNext := r.next()
		switch {
		case ch == '\\' && hasNext && next == '\n':
			r.i += 2 // line continuation
		case ch == '\\' && hasNext:
			// As a path separator the backslash stays; as an escape it goes.
			if isNameChar(next) {
				r.windows.WriteRune('\\')
			}
			r.write(next)
			r.i += 2
		case ch == '\'':
			r.i++
			r.singleQuoted()
		case ch == '"':
			r.i++
			r.doubleQuoted()
		case ch == '$' && hasNext && (next == '\'' || next == '"'):
			r.i++ // $'...' and $"...": the quoted part is read next
		case r.substitution():
		case endsWord(ch):
			return
		default:
			r.write(ch)
			r.i++
		}
	}
}

// substitution reads a $(...) or a backtick substitution at the current
// position, if there is one.
func (r *wordReader) substitution() bool {
	ch := r.s[r.i]
	next, hasNext := r.next()

	var inner string
	switch {
	case ch == '`':
		inner, r.i = backticks(r.s, r.i+1)
	case ch == '$' && hasNext && next == '(':
		inner, r.i = parenthesized(r.s, r.i+2)
	default:
		return false
	}
	r.substitutions = append(r.substitutions, inner)
	return true
}

func (r *wordReader) singleQuoted() {
	r.present = true
	for r.i < len(r.s) && r.s[r.i] != '\'' {
		r.write(r.s[r.i])
		r.i++
	}
	r.i++ // the closing quote
}

// doubleQuoted reads up to the closing quote. Inside double quotes a
// backslash only escapes $, `, " and itself, and substitutions still run.
func (r *wordReader) doubleQuoted() {
	r.present = true
	for r.i < len(r.s) && r.s[r.i] != '"' {
		ch := r.s[r.i]
		next, hasNext := r.next()
		switch {
		case ch == '\\' && hasNext && next == '\n':
			r.i += 2
		case ch == '\\' && hasNext:
			if !strings.ContainsRune("$`\"\\", next) {
				r.write('\\')
			}
			r.write(next)
			r.i += 2
		case r.substitution():
		default:
			r.write(ch)
			r.i++
		}
	}
	r.i++ // the closing quote
}

// backticks reads up to the closing backtick and returns the text inside it.
func backticks(s []rune, i int) (string, int) {
	start := i
	for i < len(s) && s[i] != '`' {
		i++
	}
	inner := string(s[start:i])
	if i < len(s) {
		i++
	}
	return inner, i
}

// parenthesized reads the body of $( ... ), honoring nested parentheses.
func parenthesized(s []rune, i int) (string, int) {
	var inner strings.Builder
	for depth := 1; i < len(s); i++ {
		switch s[i] {
		case '(':
			depth++
		case ')':
			depth--
		}
		if depth == 0 {
			return inner.String(), i + 1
		}
		inner.WriteRune(s[i])
	}
	return inner.String(), i
}

func isBlank(r rune) bool {
	return unicode.IsSpace(r) || r == '\ufeff'
}

// isNameChar reports whether r can start a file or directory name.
func isNameChar(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r) || strings.ContainsRune("._-~", r)
}

func endsWord(r rune) bool {
	return isBlank(r) || strings.ContainsRune("|&;()<>", r)
}
