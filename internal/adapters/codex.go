package adapters

import (
	"encoding/json"
	"errors"
	"io"
	"strings"
	"unicode/utf8"

	"github.com/HeribertoSanchez93/agent-harness/internal/checks"
)

// Codex translates PreToolUse events for Bash and apply_patch.
type Codex struct{}

// Respond uses the same exit-status contract as Claude Code. Silence on
// success leaves the decision to the harness's own permission flow.
func (Codex) Respond(stdout, stderr io.Writer, v checks.Verdict) int {
	return (ClaudeCode{}).Respond(stdout, stderr, v)
}

// Decode keeps the shared file-edit format for the conformance tables.
// A declared patch must never fall back to a shell command on a parse error.
func (Codex) Decode(input []byte) (checks.Action, error) {
	var data object
	if !utf8.Valid(input) || json.Unmarshal(input, &data) != nil || data == nil {
		return checks.Action{}, errors.New("JSON de entrada malformado")
	}
	tool, err := toolInput(data)
	if err != nil {
		return checks.Action{}, err
	}
	// Shared fixtures may omit tool_name. A malformed name is not an omission.
	name, validName := data["tool_name"].(string)
	if _, present := data["tool_name"]; present && (!validName || strings.TrimSpace(name) == "") {
		return checks.Action{}, errors.New("tool_name debe ser texto no vacío")
	}
	command, ok := tool["command"].(string)
	if _, present := tool["command"]; present && !ok {
		return checks.Action{}, errors.New("command no es texto")
	}
	switch {
	case name == "apply_patch" || (name == "" && strings.HasPrefix(strings.TrimSpace(command), "***")):
		return decodePatch(command)
	case name == "Bash":
		if strings.TrimSpace(command) == "" {
			return checks.Action{}, errors.New("comando vacío")
		}
		return checks.Action{Command: command}, nil
	default:
		a, err := decode(input)
		// The shared decoder can retain text in a File with no path.
		if err == nil && strings.TrimSpace(a.Command) == "" && len(a.Paths()) == 0 {
			return checks.Action{}, errors.New("acción de Codex no reconocida")
		}
		return a, err
	}
}

var errCodexPatch = errors.New("parche de Codex malformado")

// decodePatch consumes entire file sections. Do not return a partial action
// if a later section cannot be checked.
func decodePatch(command string) (checks.Action, error) {
	lines := strings.Split(strings.TrimSpace(strings.ReplaceAll(command, "\r\n", "\n")), "\n")
	if len(lines) < 3 || lines[0] != "*** Begin Patch" || lines[len(lines)-1] != "*** End Patch" {
		return checks.Action{}, errCodexPatch
	}
	lines = lines[1 : len(lines)-1]
	var a checks.Action
	for len(lines) > 0 {
		kind, path, ok := strings.Cut(lines[0], ": ")
		if !ok || !validPatchPath(path) {
			return checks.Action{}, errCodexPatch
		}
		var content []string
		var dst string
		lines = lines[1:]
		switch kind {
		case "*** Delete File":
		case "*** Add File":
			for len(lines) > 0 && strings.HasPrefix(lines[0], "+") {
				content = append(content, lines[0][1:])
				lines = lines[1:]
			}
		case "*** Update File":
			if len(lines) > 0 && strings.HasPrefix(lines[0], "*** Move to: ") {
				dst = strings.TrimPrefix(lines[0], "*** Move to: ")
				if !validPatchPath(dst) {
					return checks.Action{}, errCodexPatch
				}
				lines = lines[1:]
			}
			var n int
			n, content = patchChanges(lines)
			if n == 0 {
				return checks.Action{}, errCodexPatch
			}
			lines = lines[n:]
		default:
			return checks.Action{}, errCodexPatch
		}

		text := strings.Join(content, "\n")
		a.Files = append(a.Files, checks.File{Path: path, Content: text})
		if dst != "" {
			a.Files = append(a.Files, checks.File{Path: dst, Content: text})
		}
	}
	return a, nil
}

func validPatchPath(path string) bool {
	return path != "" && path == strings.TrimSpace(path) && !strings.ContainsAny(path, "\x00\r")
}

// The first hunk may omit @@. Each hunk must contain an addition or
// removal; context lines locate the edit but are not written content.
func patchChanges(lines []string) (int, []string) {
	var changes []string
	changed := false
	for i, line := range lines {
		switch {
		case line == "*** End of File":
			if !changed {
				return 0, nil
			}
			return i + 1, changes
		case strings.HasPrefix(line, "*** "):
			if !changed {
				return 0, nil
			}
			return i, changes
		case line == "@@" || strings.HasPrefix(line, "@@ "):
			if i > 0 && !changed {
				return 0, nil
			}
			changed = false
		case strings.HasPrefix(line, "+"), strings.HasPrefix(line, "-"):
			changes = append(changes, line[1:])
			changed = true
		case line == "", strings.HasPrefix(line, " "):
			// Context.
		default:
			return 0, nil
		}
	}
	if !changed {
		return 0, nil
	}
	return len(lines), changes
}
