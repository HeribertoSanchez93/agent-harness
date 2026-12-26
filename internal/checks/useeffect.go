package checks

import "regexp"

var (
	harnessZones = []*regexp.Regexp{
		regexp.MustCompile(`(^|/)\.cursor(/|$)`),
		regexp.MustCompile(`(^|/)\.githooks(/|$)`),
		regexp.MustCompile(`(?i)eslint\.config`),
		regexp.MustCompile(`(^|/)\.github/workflows(/|$)`),
	}
	scriptFile    = regexp.MustCompile(`(?i)\.(tsx?|jsx?|mjs|cjs)$`)
	effectHookUse = regexp.MustCompile(`\buse(?:Layout)?Effect\b`)
)

// UseEffect blocks edits to the harness's own files and blocks useEffect and
// useLayoutEffect in the project's product code.
func UseEffect(a Action, s Settings) Verdict {
	for _, p := range a.Paths() {
		p = slashed(p)
		for _, zone := range harnessZones {
			if zone.MatchString(p) {
				return deny(
					"Bloqueado: no se puede editar .cursor/, .githooks/, eslint.config ni .github/workflows/ desde el agente.",
					"Zonas de seguridad del harness; estas rutas no son editables por herramientas del agente.",
				)
			}
		}
	}

	isProductPath := s.isProductPath()
	for _, f := range a.Files {
		isProductCode := isProductPath(f.Path) && scriptFile.MatchString(slashed(f.Path))
		if isProductCode && effectHookUse.MatchString(f.Content) {
			return deny(
				"Bloqueado por agent-harness: useEffect/useLayoutEffect están prohibidos en código de producto ("+s.productDirList()+").",
				"Regla dura de stacks/react: está prohibido usar useEffect o useLayoutEffect en código de producto. Usa valores derivados en render, manejadores de eventos o CSS/APIs declarativas.",
			)
		}
	}
	return allow()
}
