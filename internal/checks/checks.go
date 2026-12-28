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
	Files   []File // every file the action changes, each with its own text
	Command string // the shell command line
	// Subagent is the subagent the action starts; nil when it starts none.
	Subagent *Subagent
}

// File is one file an action creates, edits, moves or deletes, with the text
// the action writes to it or replaces in it.
//
// An action that changes several files (a patch) must never be judged as if
// the text of one file were written to another, so a rule never receives the
// action: it receives one File at a time (see Rule).
type File struct {
	Path    string // empty when the tool names no file for the text
	Content string
}

// Edit is the action of a tool call that writes one text to the paths it
// names. Every path gets the text: with a single text there is no telling
// which path it belongs to, and denying is the safe reading. An adapter whose
// harness sends a text per file builds Files itself.
func Edit(content string, paths ...string) Action {
	var a Action
	for _, p := range paths {
		a.Files = append(a.Files, File{Path: p, Content: content})
	}
	if len(paths) == 0 && content != "" {
		a.Files = []File{{Content: content}}
	}
	return a
}

// Paths lists every file the action names.
func (a Action) Paths() []string {
	var paths []string
	for _, f := range a.Files {
		if f.Path != "" {
			paths = append(paths, f.Path)
		}
	}
	return paths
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

// Rule is how a check is written: one function that judges a single file, one
// that judges the shell command and one that judges the subagent the action
// starts. Any may be nil.
//
// A rule is never handed the whole action, only one piece of it at a time.
// Written without state kept between calls, it has no way to judge the text
// of one file by the path of another, or a file by the command. Only a Rule
// can be registered. A rule that keeps its own state between calls could
// still relate the pieces; nothing here prevents that, so do not write one.
type Rule struct {
	File    func(File, Settings) Verdict
	Command func(command string, s Settings) Verdict
	// Subagent receives nil when the action starts no subagent: a rule about
	// subagents has nothing else to judge, and decides what that means.
	Subagent func(sub *Subagent, s Settings) Verdict
}

// Check judges an action piece by piece: it is denied when one of its files
// is denied, its command is denied or its subagent is denied, and by nothing
// else.
func (r Rule) Check(a Action, s Settings) Verdict {
	if r.Subagent != nil {
		if v := r.Subagent(a.Subagent, s); v.Deny {
			return v
		}
	}
	if r.File != nil {
		for _, f := range a.Files {
			if v := r.File(f, s); v.Deny {
				return v
			}
		}
	}
	if r.Command != nil && a.Command != "" {
		return r.Command(a.Command, s)
	}
	return allow()
}

var registry = map[string]Rule{
	"use-effect":   useEffect,
	"pnpm-only":    pnpmOnly,
	"pnpm-version": pnpmVersion,
	"lint-config":  lintConfig,
	"shell-bypass": shellBypass,
	// Not a check of a stack: the harness that can run it installs it.
	"subagent-models": subagentModels,
}

// The checks, as functions over a whole action.
var (
	UseEffect Check = useEffect.Check
	PnpmOnly  Check = pnpmOnly.Check
	// PnpmVersionCheck is the check; PnpmVersion is the version it pins.
	PnpmVersionCheck Check = pnpmVersion.Check
	LintConfig       Check = lintConfig.Check
	ShellBypass      Check = shellBypass.Check
	SubagentModels   Check = subagentModels.Check
)

// Lookup returns the check registered under name.
func Lookup(name string) (Check, bool) {
	rule, ok := registry[name]
	if !ok {
		return nil, false
	}
	return rule.Check, true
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
