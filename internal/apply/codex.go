package apply

import (
	"bytes"
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
)

const (
	codexAgents = ".codex/agents"
	// Codex names every shell command Bash and every edit apply_patch. The
	// matcher is a regular expression, so it is anchored: a tool of an MCP
	// server whose name contains one of the two must not reach the checks.
	codexShell = "^Bash$"
	codexEdits = "^apply_patch$"
	// The role that delegates is the one that chooses a model for others.
	codexDelegates = "harness-orchestrator"
	codexNote      = "Codex skips these hooks until you trust the project and approve each hook: open Codex in the project and run /hooks"
)

// planCodex declares the checks under PreToolUse in .codex/hooks.json. Codex
// reads AGENTS.md by itself, so the rules need nothing else.
//
// Codex has no way to declare a hook that blocks when it cannot run: a hook
// that is missing, crashes or times out lets the action through, and so does
// one the user has not yet trusted in /hooks.
func planCodex(target string, enabled stackChecks) (func() error, error) {
	file := filepath.Join(target, ".codex", "hooks.json")
	config, hooks, err := readHooks(file)
	if err != nil {
		return nil, err
	}
	for _, group := range []struct {
		matcher string
		checks  []string
	}{{codexShell, enabled.Shell}, {codexEdits, enabled.Edit}} {
		var entries []object
		for _, check := range group.checks {
			entries = append(entries, object{"type": "command", "command": hookCommand(check, "codex")})
		}
		if err := addGroup(file, hooks, "PreToolUse", group.matcher, entries); err != nil {
			return nil, err
		}
	}
	return func() error { return writeJSON(target, file, config) }, nil
}

// A row of the profile gives one role its model and its effort:
//
//	| `harness-tester` | `model` | `effort` |
var codexModelRow = regexp.MustCompile("(?m)^\\| `([a-z][a-z-]*)` \\| `([^`\\s]+)` \\| `([^`]*)` \\|[ \\t]*$")

var codexEffort = regexp.MustCompile(`^[a-z]+$`)

// planCodexRoles writes each role as a custom agent of Codex: one TOML file
// with its name, when to use it, its instructions, and the model and effort
// the profile gives it. Codex does not load the Markdown the other harnesses
// read. The files are the harness's own and are replaced on every apply.
func planCodexRoles(target string, roles []role, profile []byte) (func() error, error) {
	const source = "profiles/models/openai.md"
	type choice struct{ model, effort string }
	chosen := map[string]choice{}
	for _, row := range codexModelRow.FindAllSubmatch(profile, -1) {
		name, effort := string(row[1]), string(row[3])
		if _, twice := chosen[name]; twice {
			return nil, fmt.Errorf("%s gives the role %s two models", source, name)
		}
		if !codexEffort.MatchString(effort) {
			return nil, fmt.Errorf("%s: the effort %q of the role %s is not one word", source, effort, name)
		}
		chosen[name] = choice{string(row[2]), effort}
	}

	files := map[string][]byte{}
	for _, role := range roles {
		own, ok := chosen[role.name]
		if !ok {
			return nil, fmt.Errorf("%s names no model for the role %s; add the row | `%s` | `<model>` | `<effort>` |", source, role.name, role.name)
		}
		instructions := bytes.TrimLeft(role.body, "\n")
		if role.name == codexDelegates {
			instructions = append(append(bytes.TrimRight(instructions, "\n"), "\n\n"...), profile...)
		}
		var agent bytes.Buffer
		fmt.Fprintf(&agent, "name = %s\n", tomlLine(role.name))
		fmt.Fprintf(&agent, "description = %s\n", tomlLine(role.description))
		fmt.Fprintf(&agent, "model = %s\n", tomlLine(own.model))
		fmt.Fprintf(&agent, "model_reasoning_effort = %s\n", tomlLine(own.effort))
		fmt.Fprintf(&agent, "developer_instructions = %s\n", tomlText(string(instructions)))
		files[role.name] = agent.Bytes()
	}
	return func() error {
		for _, role := range roles {
			path := filepath.Join(target, filepath.FromSlash(codexAgents), role.name+".toml")
			if err := writeFile(target, path, files[role.name], 0o644, false); err != nil {
				return err
			}
		}
		return nil
	}, nil
}

// tomlLine writes a TOML basic string on one line.
func tomlLine(text string) string {
	var out strings.Builder
	out.WriteByte('"')
	for _, r := range text {
		switch {
		case r == '"' || r == '\\':
			out.WriteByte('\\')
			out.WriteRune(r)
		case r == '\n':
			out.WriteString(`\n`)
		case r == '\t':
			out.WriteString(`\t`)
		case r < 0x20 || r == 0x7f:
			fmt.Fprintf(&out, `\u%04X`, r)
		default:
			out.WriteRune(r)
		}
	}
	out.WriteByte('"')
	return out.String()
}

// tomlText writes a TOML multi-line basic string that ends in a line break.
// Line breaks and quotes stay as they are, so the file reads like the role;
// only what TOML would take as an escape or as the end of the string changes.
func tomlText(text string) string {
	text = strings.TrimRight(strings.ReplaceAll(text, "\r\n", "\n"), "\n") + "\n"
	var out strings.Builder
	out.WriteString("\"\"\"\n")
	quotes := 0
	for _, r := range text {
		if r == '"' {
			// Three quotes in a row would close the string: escape each third.
			if quotes++; quotes == 3 {
				out.WriteByte('\\')
				quotes = 0
			}
			out.WriteByte('"')
			continue
		}
		quotes = 0
		switch {
		case r == '\\':
			out.WriteString(`\\`)
		case r == '\n' || r == '\t':
			out.WriteRune(r)
		case r < 0x20 || r == 0x7f:
			fmt.Fprintf(&out, `\u%04X`, r)
		default:
			out.WriteRune(r)
		}
	}
	out.WriteString(`"""`)
	return out.String()
}
