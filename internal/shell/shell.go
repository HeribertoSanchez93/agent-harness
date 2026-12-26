// Package shell splits a shell command line into the simple commands it would
// run, including the ones nested in substitutions, `bash -c` and `eval`.
//
// It is a deliberately small approximation of shell syntax, shared by every
// check that needs to know which program a command line runs and which files
// it writes. It does not expand variables, globs or aliases, and it does not
// look for substitutions inside double quotes. The inputs it is known to
// misread are recorded in tests/bypass.jsonl.
package shell

import (
	"errors"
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
	kind  kind
	value string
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

	// Words that run the command that follows them.
	prefixes = map[string]bool{
		"sudo": true, "command": true, "builtin": true, "exec": true, "time": true,
		"nohup": true, "nice": true, "env": true, "stdbuf": true,
	}
	shells = map[string]bool{"bash": true, "sh": true, "zsh": true, "dash": true, "ksh": true}

	executableSuffix = regexp.MustCompile(`(?i)\.(cmd|exe|bat)$`)
)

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
// leading variable assignments and prefixes such as sudo or env. The name is
// empty when the command has no program.
func (c Command) Program() (name string, args []string) {
	i := 0
	for i < len(c.Words) && assignment.MatchString(c.Words[i]) {
		i++
	}
	for i < len(c.Words) && prefixes[BaseName(c.Words[i])] {
		prefix := BaseName(c.Words[i])
		i++
		for i < len(c.Words) {
			isFlag := strings.HasPrefix(c.Words[i], "-")
			isEnvAssignment := prefix == "env" && assignment.MatchString(c.Words[i])
			if !isFlag && !isEnvAssignment {
				break
			}
			i++
		}
	}
	if i >= len(c.Words) {
		return "", nil
	}
	return BaseName(c.Words[i]), c.Words[i+1:]
}

// Commands returns the simple commands the line would run: the ones inside
// unquoted $(...) and backticks, the ones of the line itself, and the ones
// passed to a shell with -c or to eval. It returns ErrTooDeep, and no
// commands, when the line nests deeper than it follows.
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

	var current Command
	flush := func() {
		if len(current.Words) > 0 || len(current.Redirs) > 0 {
			found = append(found, current)
			for _, inner := range nested(current) {
				descend(inner)
			}
		}
		current = Command{}
	}

	for i := 0; i < len(tokens); i++ {
		switch t := tokens[i]; t.kind {
		case operator:
			flush()
		case redirection:
			redir := Redir{Op: t.value}
			if i+1 < len(tokens) && tokens[i+1].kind == word {
				redir.Target = tokens[i+1].value
				i++
			}
			current.Redirs = append(current.Redirs, redir)
		case word:
			current.Words = append(current.Words, t.value)
		}
	}
	flush()
	if failure != nil {
		return nil, failure
	}
	return found, nil
}

// nested returns the command lines a simple command hands to another
// interpreter: the argument of a shell's -c, and the arguments of eval.
func nested(c Command) []string {
	name, args := c.Program()

	var lines []string
	if shells[name] {
		for i := 0; i+1 < len(args); i++ {
			if args[i] == "-c" {
				lines = append(lines, args[i+1])
			}
		}
	}
	if name == "eval" {
		lines = append(lines, strings.Join(args, " "))
	}
	return lines
}

func tokenize(line string) []token {
	var tokens []token
	s := []rune(line)
	push := func(k kind, v string) { tokens = append(tokens, token{k, v}) }
	hasPrefix := func(i int, prefix string) bool {
		return strings.HasPrefix(string(s[i:min(i+len(prefix), len(s))]), prefix)
	}

	for i := 0; i < len(s); {
		ch := s[i]
		switch {
		case ch == ' ' || ch == '\t' || ch == '\r':
			i++
		case ch == '\n':
			push(operator, ";")
			i++
		case ch == '#':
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
		case ch == '`':
			var inner string
			inner, i = backticks(s, i+1)
			push(substitution, inner)
		case ch == '$' && i+1 < len(s) && s[i+1] == '(':
			var inner string
			inner, i = parenthesized(s, i+2)
			push(substitution, inner)
		case ch == '\'' || ch == '"':
			var value string
			value, i = quoted(s, i+1, ch)
			push(word, value)
		default:
			var value string
			value, i = bare(s, i)
			if value != "" {
				push(word, value)
			} else {
				i++
			}
		}
	}
	return tokens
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

// quoted reads a quoted word. Backslash escapes only inside double quotes.
func quoted(s []rune, i int, quote rune) (string, int) {
	var value strings.Builder
	for i < len(s) && s[i] != quote {
		if quote == '"' && s[i] == '\\' && i+1 < len(s) {
			value.WriteRune(s[i+1])
			i += 2
			continue
		}
		value.WriteRune(s[i])
		i++
	}
	if i < len(s) {
		i++
	}
	return value.String(), i
}

// bare reads an unquoted word up to the next separator.
func bare(s []rune, i int) (string, int) {
	var value strings.Builder
	for i < len(s) && !endsWord(s[i]) {
		if s[i] == '\\' && i+1 < len(s) {
			value.WriteRune(s[i+1])
			i += 2
			continue
		}
		value.WriteRune(s[i])
		i++
	}
	return value.String(), i
}

func endsWord(r rune) bool {
	return unicode.IsSpace(r) || r == '\ufeff' || strings.ContainsRune("|&;()<>`", r)
}
