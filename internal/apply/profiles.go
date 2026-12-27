package apply

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
)

// The rules every harness reads name no provider. A profile says how one
// provider meets them: profiles/models/<provider>.md translates the levels
// of the rules into models, and profiles/deploy/<name>.md says where the
// environment before production comes from.

// modelsTarget is where one harness receives the models of its provider. It
// is a place only that harness reads: the shared rules stay neutral.
type modelsTarget struct {
	profile string // the name in profiles/models
	file    string // what the installation reports
	// plan validates what the project already has and returns the write to
	// do later; the write reports whether it wrote. It is nil where the
	// roles of the harness carry the profile.
	plan func(target string, profile []byte) (write func() (bool, error), err error)
}

const (
	cursorModelsFile = ".cursor/rules/harness-models.mdc"
	cursorModelsHead = "---\ndescription: Modelos recomendados por nivel de tarea (perfil del harness)\nalwaysApply: true\n---\n\n"
	modelsStart      = "<!-- harness:models:start -->"
	modelsEnd        = "<!-- harness:models:end -->"
)

var modelsBlock = regexp.MustCompile(`(?s)` + regexp.QuoteMeta(modelsStart) + `.*?` + regexp.QuoteMeta(modelsEnd) + `\r?\n?`)

// readProfile reads profiles/<kind>/<name>.md.
func readProfile(files fs.FS, kind, name string) ([]byte, error) {
	if !stackName.MatchString(name) {
		return nil, fmt.Errorf("%s profile %q: not a profile name", kind, name)
	}
	data, err := fs.ReadFile(files, path.Join("profiles", kind, name+".md"))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("%s profile %q does not exist (available: %s)", kind, name, strings.Join(profileNames(files, kind), ", "))
	}
	if err != nil {
		return nil, err
	}
	text := bytes.TrimSpace(unixLines(data))
	if len(text) == 0 {
		return nil, fmt.Errorf("profiles/%s/%s.md is empty", kind, name)
	}
	return append(text, '\n'), nil
}

func profileNames(files fs.FS, kind string) []string {
	var names []string
	entries, _ := fs.ReadDir(files, path.Join("profiles", kind))
	for _, entry := range entries {
		if name, ok := strings.CutSuffix(entry.Name(), ".md"); ok && !entry.IsDir() {
			names = append(names, name)
		}
	}
	return names
}

// DeployProfiles lists the names --deploy accepts.
func DeployProfiles(files fs.FS) []string { return profileNames(files, "deploy") }

// planCursorModels writes the profile as a project rule that always applies.
// The file is the harness's own: it is replaced on every installation.
func planCursorModels(target string, profile []byte) (func() (bool, error), error) {
	rule := append([]byte(cursorModelsHead), profile...)
	return func() (bool, error) {
		return true, writeFile(target, filepath.Join(target, filepath.FromSlash(cursorModelsFile)), rule, 0o644, false)
	}, nil
}

// planClaudeModels keeps the profile in CLAUDE.md, between two markers, and
// leaves the rest of the file as the project wrote it.
func planClaudeModels(target string, profile []byte) (func() (bool, error), error) {
	memory := filepath.Join(target, "CLAUDE.md")
	existing, err := os.ReadFile(memory)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	if _, err := withModels(existing, profile); err != nil {
		return nil, fmt.Errorf("%s: %w", memory, err)
	}
	return func() (bool, error) {
		// CLAUDE.md may be AGENTS.md itself; the models of one provider do
		// not go into the rules every harness reads.
		if rules, err := os.Stat(filepath.Join(target, "AGENTS.md")); err == nil {
			if linked, err := os.Stat(memory); err == nil && os.SameFile(rules, linked) {
				return false, nil
			}
		}
		existing, err := os.ReadFile(memory)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return false, err
		}
		updated, err := withModels(existing, profile)
		if err != nil {
			return false, fmt.Errorf("%s: %w", memory, err)
		}
		if bytes.Equal(updated, existing) {
			return true, nil
		}
		return true, writeFile(target, memory, updated, 0o644, false)
	}, nil
}

// withModels returns the text with the profile between the markers: it
// replaces the block the text has, or adds one at the end.
func withModels(text, profile []byte) ([]byte, error) {
	block := []byte(modelsStart + "\n" + string(profile) + modelsEnd + "\n")
	start, end := bytes.Index(text, []byte(modelsStart)), bytes.Index(text, []byte(modelsEnd))
	switch {
	case start < 0 && end < 0:
		var out []byte
		out = append(out, text...)
		if len(out) > 0 && !bytes.HasSuffix(out, []byte("\n")) {
			out = append(out, '\n')
		}
		if len(out) > 0 {
			out = append(out, '\n')
		}
		return append(out, block...), nil
	case start >= 0 && start < end && bytes.Count(text, []byte(modelsStart)) == 1 && bytes.Count(text, []byte(modelsEnd)) == 1:
		return modelsBlock.ReplaceAllLiteral(text, block), nil
	default:
		return nil, fmt.Errorf("the models block needs one %q followed by one %q", modelsStart, modelsEnd)
	}
}
