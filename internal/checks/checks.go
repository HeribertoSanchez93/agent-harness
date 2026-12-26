// Package checks holds the decision logic of the harness, once.
//
// A check receives an Action that is already normalized, so it knows nothing
// about the AI harness that produced it. Adapters translate each harness's
// input into an Action and each Verdict back into that harness's format.
package checks

import (
	"fmt"
	"strings"

	"github.com/HeribertoSanchez93/agent-harness/internal/shell"
)

// Action is what the agent is about to do, in harness-neutral form.
type Action struct {
	Paths   []string // every file the tool names
	Content string   // the text being written
	Command string   // the shell command line
}

// Verdict is the answer of a check. The zero value allows the action.
type Verdict struct {
	Deny         bool
	UserMessage  string // shown to the person
	AgentMessage string // shown to the agent, with what to do instead
}

func allow() Verdict { return Verdict{} }

func deny(userMessage, agentMessage string) Verdict {
	return Verdict{Deny: true, UserMessage: userMessage, AgentMessage: agentMessage}
}

// FailClosed is the verdict for an action that could not be evaluated.
func FailClosed(check, reason string) Verdict {
	return deny(
		fmt.Sprintf("Bloqueado por agent-harness (fail-closed): %s.", reason),
		fmt.Sprintf("Check %s: %s. No se aplicó el cambio por seguridad.", check, reason),
	)
}

// Check decides whether an action is allowed in a project with the given
// settings.
type Check func(Action, Settings) Verdict

var registry = map[string]Check{
	"use-effect":   UseEffect,
	"pnpm-only":    PnpmOnly,
	"lint-config":  LintConfig,
	"shell-bypass": ShellBypass,
}

// Lookup returns the check registered under name.
func Lookup(name string) (Check, bool) {
	check, ok := registry[name]
	return check, ok
}

// slashed returns a path or command line with forward slashes only.
func slashed(s string) string {
	return strings.ReplaceAll(s, `\`, "/")
}

// unquoted removes the quote characters a path may carry inside a command.
func unquoted(s string) string {
	return strings.NewReplacer(`'`, "", `"`, "").Replace(s)
}

func anyOf(values []string, match func(string) bool) bool {
	for _, v := range values {
		if match(v) {
			return true
		}
	}
	return false
}

// writesTo reports whether the command runs one of the given file-writing
// programs on a file that isProtected accepts.
//
// sed and perl only write when asked to edit in place. The -i flag is looked
// for in every word of the command, including those of a prefix such as
// `env -i`: reading too much as a write denies a harmless command, while
// reading too little would let a write through.
func writesTo(cmd shell.Command, writers map[string]bool, isProtected func(string) bool) bool {
	name, args := cmd.Program()
	if !writers[name] {
		return false
	}
	if name == "sed" || name == "perl" {
		inPlace := anyOf(cmd.Words, func(word string) bool {
			return strings.HasPrefix(word, "-i") || strings.HasPrefix(word, "-pi")
		})
		if !inPlace {
			return false
		}
	}
	return anyOf(args, isProtected)
}

// redirectsTo reports whether the command redirects its output to a file that
// isProtected accepts.
func redirectsTo(cmd shell.Command, isProtected func(string) bool) bool {
	for _, r := range cmd.Redirs {
		if r.Writes() && isProtected(r.Target) {
			return true
		}
	}
	return false
}
