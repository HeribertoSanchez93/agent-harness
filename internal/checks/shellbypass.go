package checks

import (
	"regexp"
	"strings"
)

// space is the whitespace class of the original JavaScript patterns, which is
// wider than Go's \s. A narrower class would let a non-breaking space through.
const (
	spaceChars = `\s\v\x{00a0}\x{1680}\x{2000}-\x{200a}\x{2028}\x{2029}\x{202f}\x{205f}\x{3000}\x{feff}`
	space      = `[` + spaceChars + `]`
)

// pattern compiles a regular expression in which every {s} stands for one
// whitespace character and {S} for the same set inside a character class.
func pattern(expr string) *regexp.Regexp {
	return regexp.MustCompile(strings.NewReplacer(`{s}`, space, `{S}`, spaceChars).Replace(expr))
}

var (
	gitWord     = pattern(`\bgit\b`)
	noVerify    = pattern(`--no-verify\b`)
	gitConfig   = pattern(`(?i)\bgit{s}+config\b`)
	hooksPath   = pattern(`(?i)core\.hooksPath`)
	harnessPath = pattern(`(?i)(\.cursor/|\.githooks/|eslint\.config(?:\.[A-Za-z0-9]+)?|\.eslintrc(?:\.[A-Za-z0-9]+)?|\.github/workflows/)`)
	productPath = pattern(`(^|[{S}/'"])(src/|app/)`)

	// Ways of writing a file from the shell without going through an edit tool.
	inlineWrite = `sed{s}+-i|perl{s}+-pi|perl{s}+-i\b|tee\b|python3?{s}+-c\b|node{s}+-e\b|cat{s}+[^|>]*>|echo{s}+[^|>]*>|{s}>>{s}|{s}>{s}`
	writesFile  = pattern(`(` + inlineWrite + `)`)
	// The same, plus the programs that move, delete or change files.
	altersFile = pattern(`(` + inlineWrite + `|(^|[^\w])(mv|rm|cp|chmod|unlink|truncate)\b)`)
)

// ShellBypass blocks shell commands that would get around the other controls:
// skipping git hooks, changing the harness's own files, or editing product
// code without going through the edit tools.
func ShellBypass(a Action) Verdict {
	if a.Command == "" {
		return allow()
	}
	c := slashed(a.Command)

	switch {
	case gitWord.MatchString(c) && noVerify.MatchString(c):
		return deny(
			"Bloqueado: git --no-verify desactiva los hooks de commit/push.",
			"No uses --no-verify. Corrige lint/build y haz commit normalmente.",
		)
	case gitConfig.MatchString(c) && hooksPath.MatchString(c):
		return deny(
			"Bloqueado: no se puede cambiar core.hooksPath (bypass de .githooks).",
			"core.hooksPath está fijado por agent-harness; no lo modifiques por shell.",
		)
	case altersFile.MatchString(c) && harnessPath.MatchString(c):
		return deny(
			"Bloqueado: no se pueden modificar .cursor/, .githooks/, eslint.config.*, .eslintrc* ni .github/workflows/ por shell.",
			"Zonas de seguridad del harness: no sobrescribas ni borres la config de ESLint ni otras zonas protegidas por redirecciones, sed, tee, rm o cp.",
		)
	case writesFile.MatchString(c) && productPath.MatchString(c):
		return deny(
			"Bloqueado: no edites archivos en src/ o app/ por shell; usa las herramientas Write/Edit/StrReplace.",
			"Las ediciones en código de producto deben pasar por preToolUse (block-use-effect y ESLint).",
		)
	}
	return allow()
}
