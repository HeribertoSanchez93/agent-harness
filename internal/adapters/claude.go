package adapters

import (
	"fmt"
	"io"
	"strings"

	"github.com/HeribertoSanchez93/agent-harness/internal/checks"
)

// ClaudeCode speaks the PreToolUse hook contract of Claude Code: the tool's
// arguments arrive under "tool_input", and the hook blocks the tool call by
// exiting with 2 after writing the reason to stderr.
type ClaudeCode struct{}

// Decode reads the tool's arguments the same way for every harness: the
// names Claude Code gives them (command, file_path, content, old_string,
// new_string, edits, notebook_path, new_source) are among the ones decode
// knows.
func (ClaudeCode) Decode(input []byte) (checks.Action, error) {
	return decode(input)
}

// Respond blocks a denied action with exit code 2 and the reason on stderr,
// which Claude Code gives back to the model.
//
// An allowed action gets exit code 0 and no output at all, which means "no
// decision": the tool call goes on through Claude Code's own permission
// flow. Answering with an explicit "allow" would skip the prompts and deny
// rules the user configured, and a check only ever has grounds to deny.
func (ClaudeCode) Respond(_, stderr io.Writer, v checks.Verdict) int {
	if !v.Deny {
		return 0
	}

	reason := strings.Join(nonEmpty(v.UserMessage, v.AgentMessage), "\n")
	if reason == "" {
		reason = "Bloqueado por una regla del harness."
	}
	// The exit code carries the decision, so a failed write changes nothing.
	fmt.Fprintln(stderr, reason)
	return ExitDenied
}

func nonEmpty(values ...string) []string {
	var found []string
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			found = append(found, value)
		}
	}
	return found
}
