// Package adapters translates between an AI harness and the checks: the
// harness's hook input becomes an Action, and the Verdict becomes the output
// and exit code that harness understands.
package adapters

import (
	"io"

	"github.com/HeribertoSanchez93/agent-harness/internal/checks"
)

// ExitDenied is the exit code for a denial that no adapter could phrase.
const ExitDenied = 2

// Adapter speaks the hook contract of one AI harness.
type Adapter interface {
	// Decode reads the hook input. An error means the action could not be
	// understood, and the caller must deny it.
	Decode(input []byte) (checks.Action, error)

	// Respond writes the verdict where and how the harness reads it, on
	// stdout or on stderr, and returns the process exit code that goes with
	// it.
	Respond(stdout, stderr io.Writer, v checks.Verdict) (exitCode int)
}

var registry = map[string]Adapter{
	"cursor":      Cursor{},
	"claude-code": ClaudeCode{},
	"codex":       Codex{},
	"gemini":      Gemini{},
}

// Lookup returns the adapter registered under name.
func Lookup(name string) (Adapter, bool) {
	adapter, ok := registry[name]
	return adapter, ok
}
