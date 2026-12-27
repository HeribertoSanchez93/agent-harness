package apply

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"unicode/utf8"
)

// The harness rules live in AGENTS.md between two marks, each on a line of
// its own. apply rewrites what is between them and leaves the rest of the
// file to the project.
const (
	rulesStart = "<!-- agent-harness:start (harness apply rewrites this block; write your own rules outside it) -->"
	rulesEnd   = "<!-- agent-harness:end -->"
)

var utf8BOM = []byte("\xef\xbb\xbf")

var (
	startLine = regexp.MustCompile(`^<!-- agent-harness:start( [^>]*)?-->$`)
	endLine   = regexp.MustCompile(`^<!-- agent-harness:end -->$`)
)

// planRules reads the AGENTS.md the project has and returns the text to
// write: the project's own text with the harness rules in their block. kept
// reports that the file had text of its own and no block yet, so the block
// was added below it.
func planRules(target string, rules []byte) (merged []byte, kept bool, err error) {
	file := filepath.Join(target, "AGENTS.md")
	block := append([]byte(rulesStart+"\n"), bytes.TrimRight(rules, "\n")...)
	block = append(block, "\n"+rulesEnd...)

	existing, err := os.ReadFile(file)
	if errors.Is(err, fs.ErrNotExist) {
		return append(block, '\n'), false, nil
	}
	if err != nil {
		return nil, false, err
	}

	// Text apply cannot read as UTF-8 would get the rules appended in
	// another encoding; a file like that is the project's to convert.
	if !utf8.Valid(existing) || bytes.IndexByte(existing, 0) >= 0 {
		return nil, false, fmt.Errorf("%s is not UTF-8 text; save it as UTF-8 and run apply again", file)
	}

	start, end, err := findBlock(existing)
	if err != nil {
		return nil, false, fmt.Errorf("%s: %v; fix it and run apply again", file, err)
	}
	if start >= 0 {
		merged = append(merged, existing[:start]...)
		merged = append(merged, block...)
		return append(merged, existing[end:]...), false, nil
	}
	if len(bytes.TrimSpace(bytes.TrimPrefix(existing, utf8BOM))) == 0 {
		return append(block, '\n'), false, nil
	}

	eol := "\n"
	if bytes.Contains(existing, []byte("\r\n")) {
		eol = "\r\n"
	}
	merged = append(merged, existing...)
	if !bytes.HasSuffix(existing, []byte("\n")) {
		merged = append(merged, eol...)
	}
	merged = append(merged, eol...)
	merged = append(merged, block...)
	return append(merged, '\n'), true, nil
}

// findBlock returns the span of the harness block in text: from the first
// byte of the start mark to the last byte of the end mark, without the blank
// space or the line ending that follows it. start is -1 when text has no
// mark. A mark is a line of its own; one shown inside a code fence is an
// example the project wrote, and is text.
func findBlock(text []byte) (start, end int, err error) {
	start, end = -1, -1
	starts, ends := 0, 0
	var fence []byte // the run of backticks or tildes that opened the fence
	for offset := len(text) - len(bytes.TrimPrefix(text, utf8BOM)); offset < len(text); {
		next := len(text)
		if i := bytes.IndexByte(text[offset:], '\n'); i >= 0 {
			next = offset + i + 1
		}
		line := bytes.TrimRight(text[offset:next], " \t\r\n")
		switch run := fenceRun(line); {
		case fence != nil:
			// Only a run of the same character, at least as long and with
			// nothing after it, closes the fence.
			if len(run) >= len(fence) && run[0] == fence[0] && len(bytes.TrimLeft(line, " ")) == len(run) {
				fence = nil
			}
		case run != nil:
			fence = run
		case startLine.Match(line):
			starts++
			if start < 0 {
				start = offset
			}
		case endLine.Match(line):
			ends++
			if end < 0 {
				end = offset + len(line)
			}
		}
		offset = next
	}
	switch {
	case fence != nil:
		// The rules would be added inside the fence, as code, and no later
		// run would find their block.
		return 0, 0, errors.New("it has a code fence that is never closed")
	case starts == 0 && ends == 0:
		return -1, -1, nil
	case starts != 1 || ends != 1:
		return 0, 0, fmt.Errorf("it has %d start marks and %d end marks of the agent-harness block, want one of each", starts, ends)
	case end < start:
		return 0, 0, errors.New("the end mark of the agent-harness block comes before its start mark")
	}
	return start, end, nil
}

// fenceRun returns the backticks or tildes that start line when they are a
// Markdown code fence: three or more, indented by at most three spaces.
func fenceRun(line []byte) []byte {
	rest := bytes.TrimLeft(line, " ")
	if len(line)-len(rest) > 3 || len(rest) == 0 || (rest[0] != '`' && rest[0] != '~') {
		return nil
	}
	n := 0
	for n < len(rest) && rest[n] == rest[0] {
		n++
	}
	if n < 3 {
		return nil
	}
	return rest[:n]
}
