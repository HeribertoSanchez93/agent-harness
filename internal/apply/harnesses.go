package apply

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// installer writes what one harness needs in the project. plan reads and
// validates the existing configuration and returns the write to do later.
type installer struct {
	name string
	plan func(target string, enabled stackChecks) (write func() error, err error)
}

var installers = []installer{
	{"cursor", planCursor},
	{"claude-code", planClaudeCode},
	{"gemini", planGemini},
}

type object = map[string]any

const (
	cursorEdits  = "Write|Edit|StrReplace|MultiEdit"
	claudeShell  = "Bash|PowerShell"
	claudeEdits  = "Write|Edit|MultiEdit|NotebookEdit"
	geminiShell  = "run_shell_command"
	geminiEdits  = "write_file|replace"
	lintFeedback = "./.cursor/hooks/post-edit-lint.sh"
)

// planCursor declares one entry per check in .cursor/hooks.json.
func planCursor(target string, enabled stackChecks) (func() error, error) {
	file := filepath.Join(target, ".cursor", "hooks.json")
	config, hooks, err := readHooks(file)
	if err != nil {
		return nil, err
	}
	if _, ok := config["version"]; !ok {
		config["version"] = 1
	}
	add := func(event string, entry object) error {
		entries, err := list(file, hooks, event)
		if err != nil {
			return err
		}
		for _, have := range entries {
			if o, ok := have.(object); ok && o["command"] == entry["command"] && o["matcher"] == entry["matcher"] {
				return nil
			}
		}
		hooks[event] = append(entries, entry)
		return nil
	}
	for _, check := range enabled.Shell {
		if err := add("beforeShellExecution", object{"command": hookCommand(check, "cursor")}); err != nil {
			return nil, err
		}
	}
	for _, check := range enabled.Edit {
		if err := add("preToolUse", object{"command": hookCommand(check, "cursor"), "matcher": cursorEdits}); err != nil {
			return nil, err
		}
	}
	if enabled.postEditLint != nil {
		if err := add("postToolUse", object{"command": lintFeedback, "matcher": cursorEdits}); err != nil {
			return nil, err
		}
	}
	return func() error {
		if err := writeJSON(file, config); err != nil {
			return err
		}
		if enabled.postEditLint == nil {
			return nil
		}
		script := filepath.Join(target, filepath.FromSlash(lintFeedback))
		if err := os.MkdirAll(filepath.Dir(script), 0o755); err != nil {
			return err
		}
		return os.WriteFile(script, enabled.postEditLint, 0o755)
	}, nil
}

// planClaudeCode declares the checks under PreToolUse in
// .claude/settings.json and makes CLAUDE.md import the rules.
func planClaudeCode(target string, enabled stackChecks) (func() error, error) {
	file := filepath.Join(target, ".claude", "settings.json")
	config, hooks, err := readHooks(file)
	if err != nil {
		return nil, err
	}
	for _, group := range []struct {
		matcher string
		checks  []string
	}{{claudeShell, enabled.Shell}, {claudeEdits, enabled.Edit}} {
		var entries []object
		for _, check := range group.checks {
			entries = append(entries, object{"type": "command", "command": hookCommand(check, "claude-code")})
		}
		if err := addGroup(file, hooks, "PreToolUse", group.matcher, entries); err != nil {
			return nil, err
		}
	}

	memory := filepath.Join(target, "CLAUDE.md")
	existing, err := os.ReadFile(memory)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	return func() error {
		if err := writeJSON(file, config); err != nil {
			return err
		}
		if strings.Contains(string(existing), "@AGENTS.md") {
			return nil
		}
		if len(existing) > 0 && !bytes.HasSuffix(existing, []byte("\n")) {
			existing = append(existing, '\n')
		}
		if len(existing) > 0 {
			existing = append(existing, '\n')
		}
		return os.WriteFile(memory, append(existing, "@AGENTS.md\n"...), 0o644)
	}, nil
}

// planGemini declares the checks under BeforeTool in .gemini/settings.json
// and adds AGENTS.md to the context files Gemini CLI reads.
func planGemini(target string, enabled stackChecks) (func() error, error) {
	file := filepath.Join(target, ".gemini", "settings.json")
	config, hooks, err := readHooks(file)
	if err != nil {
		return nil, err
	}
	for _, group := range []struct {
		matcher string
		checks  []string
	}{{geminiShell, enabled.Shell}, {geminiEdits, enabled.Edit}} {
		var entries []object
		for _, check := range group.checks {
			entries = append(entries, object{"name": check, "type": "command", "command": hookCommand(check, "gemini")})
		}
		if err := addGroup(file, hooks, "BeforeTool", group.matcher, entries); err != nil {
			return nil, err
		}
	}

	context, ok := config["context"].(object)
	if _, present := config["context"]; present && !ok {
		return nil, fmt.Errorf("%s: \"context\" is not an object", file)
	}
	if context == nil {
		context = object{}
		config["context"] = context
	}
	switch names := context["fileName"].(type) {
	case nil:
		// GEMINI.md is the default; naming it keeps it read.
		context["fileName"] = []any{"AGENTS.md", "GEMINI.md"}
	case string:
		if names != "AGENTS.md" {
			context["fileName"] = []any{names, "AGENTS.md"}
		}
	case []any:
		found := false
		for _, name := range names {
			found = found || name == "AGENTS.md"
		}
		if !found {
			context["fileName"] = append(names, "AGENTS.md")
		}
	default:
		return nil, fmt.Errorf("%s: \"context.fileName\" is neither a name nor a list", file)
	}
	return func() error { return writeJSON(file, config) }, nil
}

// addGroup adds the hooks to the group of the event that has this matcher,
// creating the group when there is none. A hook already declared under the
// matcher is not added again.
func addGroup(file string, hooks object, event, matcher string, entries []object) error {
	groups, err := list(file, hooks, event)
	if err != nil {
		return err
	}
	var own object
	declared := map[any]bool{}
	for _, item := range groups {
		group, ok := item.(object)
		if !ok || group["matcher"] != matcher {
			continue
		}
		if own == nil {
			own = group
		}
		inner, _ := group["hooks"].([]any)
		for _, hook := range inner {
			if h, ok := hook.(object); ok {
				declared[h["command"]] = true
			}
		}
	}
	var missing []any
	for _, entry := range entries {
		if !declared[entry["command"]] {
			missing = append(missing, entry)
		}
	}
	if len(missing) == 0 {
		return nil
	}
	if own == nil {
		hooks[event] = append(groups, object{"matcher": matcher, "hooks": missing})
		return nil
	}
	inner, ok := own["hooks"].([]any)
	if _, present := own["hooks"]; present && !ok {
		return fmt.Errorf("%s: the hooks of %s %q are not a list", file, event, matcher)
	}
	own["hooks"] = append(inner, missing...)
	return nil
}

// readHooks reads a configuration file and its "hooks" object. A missing
// file is an empty configuration; one that cannot be read is an error, so it
// is never replaced.
func readHooks(file string) (config, hooks object, err error) {
	data, err := os.ReadFile(file)
	switch {
	case errors.Is(err, fs.ErrNotExist) || (err == nil && len(bytes.TrimSpace(data)) == 0):
		config = object{}
	case err != nil:
		return nil, nil, err
	default:
		if err := strictJSON(data, &config); err != nil || config == nil {
			return nil, nil, fmt.Errorf("%s is not a JSON object apply can extend (%v); fix it or move it away and run apply again", file, err)
		}
	}
	hooks, ok := config["hooks"].(object)
	if _, present := config["hooks"]; present && !ok {
		return nil, nil, fmt.Errorf("%s: \"hooks\" is not an object", file)
	}
	if hooks == nil {
		hooks = object{}
		config["hooks"] = hooks
	}
	return config, hooks, nil
}

func list(file string, hooks object, event string) ([]any, error) {
	entries, ok := hooks[event].([]any)
	if _, present := hooks[event]; present && !ok {
		return nil, fmt.Errorf("%s: \"hooks.%s\" is not a list", file, event)
	}
	return entries, nil
}

func strictJSON(data []byte, v any) error {
	decoder := json.NewDecoder(bytes.NewReader(data))
	if err := decoder.Decode(v); err != nil {
		return err
	}
	if _, err := decoder.Token(); err != io.EOF {
		return errors.New("text after the JSON value")
	}
	return nil
}

func writeJSON(file string, config object) error {
	var out bytes.Buffer
	encoder := json.NewEncoder(&out)
	encoder.SetEscapeHTML(false)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(config); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		return err
	}
	return os.WriteFile(file, out.Bytes(), 0o644)
}
