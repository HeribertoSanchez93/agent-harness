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
	Op     string // ">", ">>", "<", "<<" or "<<<"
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

	// cmd runs what follows /c or /k. The switch can be written //c, as Git
	// Bash requires, or joined to others, as in /d/c.
	cmdRunSwitch = regexp.MustCompile(`(?i)^/{1,2}(?:[a-z]/)*[ck]$`)

	// Options of PowerShell that take a value, each one abbreviable.
	powershellValueOptions = []string{
		"-executionpolicy", "-ep", "-windowstyle", "-inputformat", "-if", "-outputformat", "-of",
		"-workingdirectory", "-wd", "-configurationname", "-version", "-settingsfile",
		"-psconsolefile", "-custompipename", "-encodedcommand", "-ec",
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
	"winpty":   {},

	// Shell keywords that are followed by a command.
	"if": {}, "then": {}, "elif": {}, "else": {}, "while": {}, "until": {}, "do": {}, "!": {}, "{": {},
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
	// A stray quote, left by a quote that never closes, is not part of the name.
	normalized := strings.ReplaceAll(strings.Trim(wordValue, `"'`), `\`, "/")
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
		lines := shellCommandLine(args)
		for _, r := range c.Redirs {
			if r.Op == "<<<" {
				lines = append(lines, r.Target) // a here-string is the script
			}
		}
		return lines
	case name == "eval":
		return rest(-1)
	case name == "su":
		for i, arg := range args {
			if (arg == "-c" || arg == "--command") && i+1 < len(args) {
				return []string{args[i+1]}
			}
		}
	case name == "cmd":
		for i, arg := range args {
			if cmdRunSwitch.MatchString(arg) {
				return rest(i)
			}
		}
	case name == "powershell" || name == "pwsh":
		return powershellCommand(args)
	}
	return nil
}

// powershellCommand returns what PowerShell runs: the words after -Command,
// which can be abbreviated down to -c, or after its own options when
// -Command is left out.
func powershellCommand(args []string) []string {
	abbreviates := func(arg, option string) bool {
		return len(arg) >= 2 && strings.HasPrefix(option, arg)
	}
	for i := 0; i < len(args); i++ {
		arg := strings.ToLower(args[i])
		switch {
		case !strings.HasPrefix(arg, "-"):
			return []string{strings.Join(args[i:], " ")}
		case abbreviates(arg, "-command"):
			return []string{strings.Join(args[i+1:], " ")}
		case abbreviates(arg, "-file"):
			return nil // a script file and its arguments
		default:
			for _, option := range powershellValueOptions {
				if abbreviates(arg, option) {
					i++ // its value
					break
				}
			}
		}
	}
	return nil
}

// shellCommandLine returns what a shell runs when one of its options is -c,
// alone or grouped as in -lc: the first argument after it that is not an
// option.
//
// A word before -c that is not an option does not end the search: it may be
// the value of a long option, as in bash --rcfile x -c "...". When it is a
// script file instead, the -c after it belongs to the script and the word
// that follows is read as a command line it never was, which can only add a
// reading, never hide one.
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

	// Delimiters of the here-documents opened on the current line.
	var heredocs []string

	for i := 0; i < len(s); {
		ch := s[i]
		switch {
		case ch == '\n':
			push(operator, ";")
			i++
			for _, delimiter := range heredocs {
				var body []token
				body, i = heredocBody(s, i, delimiter)
				tokens = append(tokens, body...)
			}
			heredocs = nil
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
		case hasPrefix(i, "<<<"):
			push(redirection, "<<<")
			i += 3
		case hasPrefix(i, "<<"):
			push(redirection, "<<")
			var delimiter string
			delimiter, i = heredocDelimiter(s, i+2)
			push(word, delimiter)
			heredocs = append(heredocs, delimiter)
		case hasPrefix(i, "&>>"):
			push(redirection, ">>")
			i += 3
		case hasPrefix(i, "&>"), hasPrefix(i, ">&"):
			push(redirection, ">")
			i += 2
		case hasPrefix(i, ">>"):
			push(redirection, ">>")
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
			for _, inner := range r.substitutions {
				push(substitution, inner)
			}
			// Digits right before a redirection, as in 2>file, name a file
			// descriptor and are not a word of the command.
			isDescriptor := r.i < len(s) && (s[r.i] == '>' || s[r.i] == '<') && isDigits(s[i:r.i])
			i = r.i
			if r.present && !isDescriptor {
				tokens = append(tokens, token{kind: word, value: r.posix.String(), literal: r.windows.String()})
			}
		}
	}
	return tokens
}

// heredocBody reads the lines of a here-document, up to the line that holds
// only its delimiter.
//
// The body is text for the command that receives it, but that command may be
// a shell, so the body is still read as command lines. It is read apart from
// the rest of the line: a quote opened in the body, such as an apostrophe,
// ends with the body and cannot hide the commands that come after it.
func heredocBody(s []rune, i int, delimiter string) ([]token, int) {
	end := skipHeredoc(s, i, delimiter)
	bodyEnd := end
	if end < len(s) || isHeredocEnd(lastLine(s[i:end]), delimiter) {
		// Leave the delimiter line out of the body.
		for bodyEnd > i && s[bodyEnd-1] != '\n' {
			bodyEnd--
		}
	}
	separator := token{kind: operator, value: ";"}
	body := string(s[i:bodyEnd])
	tokens := append(tokenize(body), separator)

	// The body is also read line by line. Read as one text, a quote can pair
	// with another one many lines below and hide what lies between; that
	// happens when the delimiter is never found and the body runs to the end.
	if strings.ContainsAny(body, "'\"`") {
		for _, line := range strings.Split(body, "\n") {
			tokens = append(append(tokens, tokenize(line)...), separator)
		}
	}
	return tokens, min(end+1, len(s))
}

func lastLine(s []rune) string {
	start := len(s)
	for start > 0 && s[start-1] != '\n' {
		start--
	}
	return string(s[start:])
}

func isDigits(s []rune) bool {
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return len(s) > 0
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
		case ch == '\'' && r.closes(r.i+1, '\'', false):
			r.i++
			r.singleQuoted()
		case ch == '"' && r.closes(r.i+1, '"', true):
			r.i++
			r.doubleQuoted()
		case ch == '$' && hasNext && next == '\'' && r.closes(r.i+2, '\'', true):
			r.i += 2
			r.ansiQuoted()
		case ch == '$' && hasNext && next == '"' && r.closes(r.i+2, '"', true):
			r.i++ // $"...": the quoted part is read next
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

// closes reports whether the quote opened just before position i is closed
// later in the text.
//
// A quote that never closes is read as an ordinary character. Reading it as
// the start of quoted text would turn the rest of the line into one word and
// hide every command in it, and an apostrophe is common in text that is not
// shell syntax: an unquoted Windows path, or a here-document nested where its
// lines are not read one by one.
func (r *wordReader) closes(i int, quote rune, escapes bool) bool {
	return closingQuote(r.s, i, quote, escapes) < len(r.s)
}

func (r *wordReader) singleQuoted() {
	r.present = true
	for r.i < len(r.s) && r.s[r.i] != '\'' {
		r.write(r.s[r.i])
		r.i++
	}
	r.i++ // the closing quote
}

// ansiQuoted reads the body of $'...', where a backslash escapes the next
// character, including a single quote.
func (r *wordReader) ansiQuoted() {
	r.present = true
	for r.i < len(r.s) && r.s[r.i] != '\'' {
		if r.s[r.i] == '\\' && r.i+1 < len(r.s) {
			r.i++
		}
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

// parenthesized reads the body of $( ... ), honoring nested parentheses. A
// parenthesis is text, and does not count, when it is escaped, quoted or in
// the body of a here-document.
func parenthesized(s []rune, i int) (string, int) {
	start := i
	var heredocs []string
	for depth := 1; i < len(s); i++ {
		switch ch := s[i]; {
		case ch == '\\':
			i++
		case ch == '\'' || ch == '"':
			// A quote that never closes is text; see wordReader.closes.
			if end := closingQuote(s, i+1, ch, ch == '"'); end < len(s) {
				i = end
			}
		case ch == '<' && i+1 < len(s) && s[i+1] == '<' && (i+2 >= len(s) || s[i+2] != '<'):
			var delimiter string
			delimiter, i = heredocDelimiter(s, i+2)
			heredocs = append(heredocs, delimiter)
			i-- // the loop moves on to the character after the delimiter
		case ch == '\n':
			for _, delimiter := range heredocs {
				i = skipHeredoc(s, i+1, delimiter) - 1
			}
			heredocs = nil
		case ch == '(':
			depth++
		case ch == ')':
			depth--
			if depth == 0 {
				return string(s[start:i]), i + 1
			}
		}
	}
	return string(s[start:]), len(s)
}

// heredocDelimiter reads the word after << or <<-, without its quotes, and
// returns it with the position that follows it.
func heredocDelimiter(s []rune, i int) (string, int) {
	if i < len(s) && s[i] == '-' {
		i++
	}
	for i < len(s) && (s[i] == ' ' || s[i] == '\t') {
		i++
	}
	r := wordReader{s: s, i: i}
	r.read()
	return r.posix.String(), r.i
}

// skipHeredoc returns the position of the line break that ends the
// here-document whose body starts at i, or the end of the text.
func skipHeredoc(s []rune, i int, delimiter string) int {
	for i < len(s) {
		end := i
		for end < len(s) && s[end] != '\n' {
			end++
		}
		if isHeredocEnd(string(s[i:end]), delimiter) {
			return end
		}
		i = end + 1
	}
	return len(s)
}

func isHeredocEnd(line, delimiter string) bool {
	return strings.TrimRight(strings.TrimLeft(line, "\t"), "\r") == delimiter
}

// closingQuote returns the position of the quote that closes the one opened
// just before i, or the end of the text when nothing closes it.
func closingQuote(s []rune, i int, quote rune, escapes bool) int {
	for ; i < len(s); i++ {
		switch {
		case escapes && s[i] == '\\':
			i++
		case s[i] == quote:
			return i
		}
	}
	return len(s)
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
