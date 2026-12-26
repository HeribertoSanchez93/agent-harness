package adapters

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"strings"

	"github.com/HeribertoSanchez93/agent-harness/internal/checks"
)

// Cursor speaks the hook contract of Cursor and Grok Build: the hook always
// exits with 0 and answers with a JSON object whose "permission" field is
// "allow" or "deny".
type Cursor struct{}

var (
	pathKeys    = []string{"path", "file_path", "filePath", "target_file", "targetFile", "notebook_path"}
	contentKeys = []string{"contents", "content", "new_string", "old_string", "instructions", "new_source"}
	commandKeys = []string{"command", "shell_command", "cmd"}
)

type object = map[string]any

// Decode accepts the tool input either under "tool_input" or at the top level.
func (Cursor) Decode(input []byte) (checks.Action, error) {
	return decode(input)
}

// decode reads a hook input whose tool arguments are a JSON object, under
// "tool_input" or at the top level. The harnesses name those arguments
// differently; every known name is read.
func decode(input []byte) (checks.Action, error) {
	if len(bytes.TrimSpace(input)) == 0 {
		return checks.Action{}, errors.New("entrada JSON vacía")
	}

	var data object
	if err := json.Unmarshal(input, &data); err != nil || data == nil {
		return checks.Action{}, errors.New("JSON de entrada malformado")
	}
	tool, err := toolInput(data)
	if err != nil {
		return checks.Action{}, err
	}

	// These tools send one text for the paths they name.
	action := checks.Edit(strings.Join(contents(tool), "\n"), paths(tool)...)
	action.Command = firstString(tool, commandKeys)
	if action.Command == "" {
		action.Command, _ = data["command"].(string)
	}
	return action, nil
}

// toolInput returns the object that carries the tool's arguments: the value
// of "tool_input", or the whole input when that key is absent or null. A
// tool_input of any other shape cannot be read and is an error.
func toolInput(data object) (object, error) {
	switch v := data["tool_input"].(type) {
	case object:
		return v, nil
	case nil:
		return data, nil
	default:
		return nil, errors.New("tool_input no es un objeto")
	}
}

// paths collects every file path the tool names: its own, and the ones of
// each entry in "edits" and "files".
func paths(tool object) []string {
	found := stringsOf(tool, pathKeys)
	for _, key := range []string{"edits", "files"} {
		entries, _ := tool[key].([]any)
		for _, entry := range entries {
			switch v := entry.(type) {
			case string:
				if key == "files" && v != "" {
					found = append(found, v)
				}
			case object:
				found = append(found, stringsOf(v, pathKeys)...)
			}
		}
	}
	return found
}

// contents collects every piece of text the tool writes or replaces.
func contents(tool object) []string {
	var found []string
	for _, key := range contentKeys {
		if text, ok := tool[key].(string); ok {
			found = append(found, text)
		}
	}
	// An entry of "edits" or "files" may bring its own text under any of the
	// known names.
	for _, list := range []string{"edits", "files"} {
		for _, entry := range objectsOf(tool, list) {
			keys := contentKeys
			if list == "edits" {
				keys = append([]string{"new_string", "old_string"}, "contents", "content", "instructions", "new_source")
			}
			for _, key := range keys {
				if text, ok := entry[key].(string); ok {
					found = append(found, text)
				}
			}
		}
	}
	for _, command := range objectsOf(tool, "commands") {
		if text, ok := command["new_string"].(string); ok {
			found = append(found, text)
		}
	}
	return found
}

func objectsOf(o object, key string) []object {
	entries, _ := o[key].([]any)
	var found []object
	for _, entry := range entries {
		if v, ok := entry.(object); ok {
			found = append(found, v)
		}
	}
	return found
}

// stringsOf returns the non-empty string values of the given keys.
func stringsOf(o object, keys []string) []string {
	var found []string
	for _, key := range keys {
		if v, ok := o[key].(string); ok && v != "" {
			found = append(found, v)
		}
	}
	return found
}

func firstString(o object, keys []string) string {
	if found := stringsOf(o, keys); len(found) > 0 {
		return found[0]
	}
	return ""
}

type cursorResponse struct {
	Permission   string `json:"permission"`
	UserMessage  string `json:"user_message,omitempty"`
	AgentMessage string `json:"agent_message,omitempty"`
}

// Respond returns exit code 0, because Cursor reads the decision from stdout.
// The only exception is a response that could not be written.
func (Cursor) Respond(w, _ io.Writer, v checks.Verdict) int {
	response := cursorResponse{Permission: "allow"}
	if v.Deny {
		response = cursorResponse{Permission: "deny", UserMessage: v.UserMessage, AgentMessage: v.AgentMessage}
	}

	encoder := json.NewEncoder(w)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(response); err != nil {
		// The decision could not be delivered; a failing exit code is the
		// only signal left.
		return ExitDenied
	}
	return 0
}
