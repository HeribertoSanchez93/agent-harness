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
// sed and perl only write when asked to edit in place. The flag is looked
// for in every word of the command, including those of a prefix such as
// `env -i`: reading too much as a write denies a harmless command, while
// reading too little would let a write through.
func writesTo(cmd shell.Command, writers map[string]bool, isProtected func(string) bool) bool {
	name, args := cmd.Program()
	if !writers[name] {
		return false
	}
	if valueFlags, editsOnRequest := inPlaceValueFlags[name]; editsOnRequest && !editsInPlace(cmd.Words, valueFlags) {
		return false
	}
	return anyOf(args, isProtected)
}

// inPlaceValueFlags names, for each program that only rewrites its files on
// request, the short flags that take a value. What follows one of them in a
// group of flags is its value, not more flags.
var inPlaceValueFlags = map[string]string{
	"sed":  "efl",
	"perl": "MmIeExFCD",
}

// editsInPlace reports whether one of the words asks the program to rewrite
// its files: -i alone, with a backup suffix, grouped with other flags as in
// -Ei or -Wpi, or spelled --in-place.
//
// A flag with a value that merely contains the letter, such as perl's
// -Mstrict or -Ilib, is not a request to edit in place.
func editsInPlace(words []string, valueFlags string) bool {
	for _, word := range words {
		if strings.HasPrefix(word, "--in-place") {
			return true
		}
		if !strings.HasPrefix(word, "-") || strings.HasPrefix(word, "--") {
			continue
		}
		for _, flag := range word[1:] {
			if flag == 'i' {
				return true
			}
			if strings.ContainsRune(valueFlags, flag) {
				break
			}
		}
	}
	return false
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
