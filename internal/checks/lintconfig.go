package checks

import (
	"regexp"
	"strings"

	"github.com/HeribertoSanchez93/agent-harness/internal/shell"
)

var (
	flatConfig   = regexp.MustCompile(`^eslint\.config\.(js|mjs|cjs|ts)$`)
	legacyConfig = regexp.MustCompile(`^\.eslintrc(\.(js|cjs|json|yml|yaml))?$`)

	// Programs that write or delete the files they are given.
	configWriters = map[string]bool{
		"tee": true, "cp": true, "mv": true, "install": true, "touch": true,
		"truncate": true, "dd": true, "rm": true, "unlink": true, "sed": true,
		"perl": true, "python": true, "python3": true, "node": true,
	}
)

func isLintConfig(path string) bool {
	clean := unquoted(slashed(path))
	base := clean
	if segments := strings.FieldsFunc(clean, func(r rune) bool { return r == '/' }); len(segments) > 0 {
		base = segments[len(segments)-1]
	}
	base = strings.ToLower(base)
	return flatConfig.MatchString(base) || legacyConfig.MatchString(base)
}

// LintConfig blocks creating, editing, overwriting or deleting the ESLint
// configuration, so a check cannot be made to pass by weakening the linter.
func LintConfig(a Action) Verdict {
	denyEdit := deny(
		"Bloqueado: no se puede crear, editar, sobrescribir ni borrar la configuración de ESLint (eslint.config.* / .eslintrc*).",
		"Política React/Node: la config del linter es zona protegida. No debilites, desactives ni pises eslint.config.js|mjs|cjs|ts ni .eslintrc* para hacer pasar un check. Pide aprobación explícita del equipo si hace falta cambiar reglas.",
	)

	if anyOf(a.Paths, isLintConfig) {
		return denyEdit
	}

	for _, cmd := range shell.Commands(a.Command) {
		for _, r := range cmd.Redirs {
			if r.Writes() && isLintConfig(r.Target) {
				return denyEdit
			}
		}

		name, args := cmd.Program()
		if !configWriters[name] {
			continue
		}
		// sed and perl only write when asked to edit in place.
		writes := (name != "sed" && name != "perl") || editsInPlace(args)
		if writes && anyOf(args, isLintConfig) {
			return denyEdit
		}
	}
	return allow()
}
