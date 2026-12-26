package adapters

import (
	"io"

	"github.com/HeribertoSanchez93/agent-harness/internal/checks"
)

// Gemini speaks the BeforeTool hook contract of Gemini CLI: the tool's
// arguments arrive under "tool_input", and the hook blocks the tool by
// exiting with 2 after writing the reason to stderr, which the agent
// receives as a tool error.
type Gemini struct{}

// Decode reads the arguments of Gemini CLI's tools with the common reader:
// command (run_shell_command), file_path and content (write_file), and
// file_path, old_string and new_string (replace).
func (Gemini) Decode(input []byte) (checks.Action, error) {
	return decode(input)
}

// Respond blocks a denied action with exit code 2 and the reason on stderr.
//
// An allowed action gets exit code 0 and no output. With exit code 0 Gemini
// CLI parses stdout as JSON, so nothing is written there; an explicit
// {"decision":"allow"} is avoided because a check only has grounds to deny
// and must not stand in for the confirmation Gemini CLI asks the user for.
func (Gemini) Respond(_, stderr io.Writer, v checks.Verdict) int {
	return blockWithExitCode(stderr, v)
}
