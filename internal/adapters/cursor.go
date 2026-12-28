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
	contentKeys = []string{"contents", "content", "new_string", "old_string", "instructions", "new_source", "code_edit"}
	commandKeys = []string{"command", "shell_command", "cmd"}
)

type object = map[string]any

// Decode accepts the tool input either under "tool_input" or at the top level,
// and the subagent of a subagentStart event.
func (Cursor) Decode(input []byte) (checks.Action, error) {
	action, err := decode(input)
	if err != nil {
		return action, err
	}
	var data object
	if json.Unmarshal(input, &data) == nil {
		action.Subagent = subagent(data)
	}
	return action, nil
}

// subagent reads what a subagentStart event says about the subagent, or
// returns nil for any other event. A model that is not text is read as none.
func subagent(data object) *checks.Subagent {
	_, hasType := data["subagent_type"]
	_, hasModel := data["subagent_model"]
	if event, _ := data["hook_event_name"].(string); event != "subagentStart" && !hasType && !hasModel {
		return nil
	}
	kind, _ := data["subagent_type"].(string)
	model, _ := data["subagent_model"].(string)
	return &checks.Subagent{Type: kind, Model: model}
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

	action := checks.Action{Files: files(tool)}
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

// files pairs every path the tool names with the text written to it.
//
// A text belongs to a path when the tool says so: an entry of "edits" or
// "files" that carries both a path and a text. Any other text has no stated
// owner (the tool's own text, or the text of an entry that names no path) and
// is given to every path. A path named by the call itself, outside any
// entry, is given every text of the call: nothing says the entries are not
// written to it. Both readings can deny too much but never too little.
func files(tool object) []checks.File {
	shared := textsOf(tool, contentKeys)
	type entry struct{ paths, texts []string }
	var entries []entry
	for _, list := range []string{"edits", "files"} {
		items, _ := tool[list].([]any)
		for _, item := range items {
			switch v := item.(type) {
			case string:
				if list == "files" && v != "" {
					entries = append(entries, entry{paths: []string{v}})
				}
			case object:
				e := entry{stringsOf(v, pathKeys), textsOf(v, contentKeys)}
				if len(e.paths) == 0 {
					shared = append(shared, e.texts...)
					continue
				}
				entries = append(entries, e)
			}
		}
	}
	for _, command := range objectsOf(tool, "commands") {
		shared = append(shared, textsOf(command, []string{"new_string"})...)
	}

	text := strings.Join(shared, "\n")
	all := append([]string{}, shared...)
	for _, e := range entries {
		all = append(all, e.texts...)
	}
	var found []checks.File
	for _, path := range stringsOf(tool, pathKeys) {
		found = append(found, checks.File{Path: path, Content: strings.Join(all, "\n")})
	}
	for _, e := range entries {
		own := strings.Join(append(append([]string{}, shared...), e.texts...), "\n")
		for _, path := range e.paths {
			found = append(found, checks.File{Path: path, Content: own})
		}
	}
	if len(found) == 0 && text != "" {
		found = append(found, checks.File{Content: text})
	}
	return found
}

// textsOf returns the texts found under keys, empty ones included.
func textsOf(o object, keys []string) []string {
	var found []string
	for _, key := range keys {
		if text, ok := o[key].(string); ok {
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
