package apply

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/HeribertoSanchez93/agent-harness/internal/review"
)

// reviewRulesFile is where a project keeps the list of its review rules.
const reviewRulesFile = ".harness/review-rules.json"

type role struct {
	name        string
	description string
	text        []byte // the whole file, header included
	body        []byte // what follows the header
}

// A role starts with its name and description and nothing else: the header
// the three harnesses accept. Gemini CLI refuses a key it does not know.
var roleHeader = regexp.MustCompile(`^---\nname: ([a-z][a-z-]*)\ndescription: (\S[^\n]*)\n---\n`)

// readRoles returns the roles in base/roles, each checked to be a file every
// harness loads.
func readRoles(files fs.FS) ([]role, error) {
	entries, err := fs.ReadDir(files, "base/roles")
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var roles []role
	for _, entry := range entries {
		name, isRole := strings.CutSuffix(entry.Name(), ".md")
		if entry.IsDir() || !isRole {
			continue
		}
		data, err := fs.ReadFile(files, path.Join("base/roles", entry.Name()))
		if err != nil {
			return nil, err
		}
		text := unixLines(data)
		header := roleHeader.FindSubmatch(text)
		if header == nil {
			return nil, fmt.Errorf("base/roles/%s: must start with a header of name and description, in that order and nothing else", entry.Name())
		}
		if string(header[1]) != name {
			return nil, fmt.Errorf("base/roles/%s: is named %q in its header", entry.Name(), header[1])
		}
		description := strings.TrimSpace(string(header[2]))
		roles = append(roles, role{name, description, text, text[len(header[0]):]})
	}
	return roles, nil
}

// readReviewRules returns the review rules of the base followed by those of
// each stack. A rule two stacks share is listed once.
func readReviewRules(files fs.FS, stacks []string) ([]review.Rule, error) {
	sources := []string{"base/review.json"}
	for _, stack := range stacks {
		sources = append(sources, path.Join("stacks", stack, "review.json"))
	}
	var rules []review.Rule
	text := map[string]string{}
	for _, source := range sources {
		data, err := fs.ReadFile(files, source)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		own, err := review.ParseRules(data)
		if err != nil {
			return nil, fmt.Errorf("%s: %v", source, err)
		}
		for _, rule := range own {
			if known, ok := text[rule.ID]; ok {
				if known != rule.Rule {
					return nil, fmt.Errorf("%s: rule %s has a different text elsewhere", source, rule.ID)
				}
				continue
			}
			text[rule.ID] = rule.Rule
			rules = append(rules, rule)
		}
	}
	return rules, nil
}

func writeReviewRules(target string, rules []review.Rule) error {
	if rules == nil {
		rules = []review.Rule{}
	}
	data, err := json.MarshalIndent(rules, "", "  ")
	if err != nil {
		return err
	}
	return writeFile(target, filepath.Join(target, filepath.FromSlash(reviewRulesFile)), append(data, '\n'), 0o644, false)
}

func writeRoles(target, dir string, roles []role) error {
	for _, role := range roles {
		if err := writeFile(target, filepath.Join(target, filepath.FromSlash(dir), role.name+".md"), role.text, 0o644, false); err != nil {
			return err
		}
	}
	return nil
}

// cursorRoleRules closes every role of Cursor and Grok Build. A subagent
// starts without the context of the agent that launched it, so the role
// itself says where the rules are and which models it may hand work to.
const cursorRoleRules = "\n## Reglas y modelos\n\n" +
	"- Antes de empezar lee `AGENTS.md` y `" + cursorModelsFile + "`: arrancas sin el contexto de quien te lanzó.\n" +
	"- Si lanzas otro subagente, hazlo con un modelo `grok-*` o `composer-*` del perfil, o con `model: inherit`. El hook `" + subagentModelsCheck + "` rechaza cualquier otro.\n"

// planCursorRoles writes the roles with the model each one runs on, the one
// of the agent that starts it, and with cursorRoleRules at the end. Only this
// harness gets them: the base roles keep the header every harness accepts.
func planCursorRoles(target string, roles []role, _ []byte) (func() error, error) {
	return func() error {
		for _, role := range roles {
			text := fmt.Sprintf("---\nname: %s\ndescription: %s\nmodel: inherit\n---\n%s", role.name, role.description, role.body)
			if !strings.HasSuffix(text, "\n") {
				text += "\n"
			}
			file := filepath.Join(target, ".cursor", "agents", role.name+".md")
			if err := writeFile(target, file, []byte(text+cursorRoleRules), 0o644, false); err != nil {
				return err
			}
		}
		return nil
	}, nil
}
