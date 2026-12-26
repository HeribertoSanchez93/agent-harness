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
var lintConfig = Rule{
	File: func(f File, _ Settings) Verdict {
		if isLintConfig(f.Path) {
			return denyLintEdit
		}
		return allow()
	},
	Command: lintConfigCommand,
}

var denyLintEdit = deny(
	"Bloqueado: no se puede crear, editar, sobrescribir ni borrar la configuración de ESLint (eslint.config.* / .eslintrc*).",
	"Política React/Node: la config del linter es zona protegida. No debilites, desactives ni pises eslint.config.js|mjs|cjs|ts ni .eslintrc* para hacer pasar un check. Pide aprobación explícita del equipo si hace falta cambiar reglas.",
)

func lintConfigCommand(command string, _ Settings) Verdict {
	denyEdit := denyLintEdit
	cmds, err := shell.Commands(command)
	if err != nil {
		return FailClosed("lint-config", err.Error())
	}
	for _, cmd := range cmds {
		if redirectsTo(cmd, isLintConfig) || writesTo(cmd, configWriters, isLintConfig) {
			return denyEdit
		}
	}
	return allow()
}
