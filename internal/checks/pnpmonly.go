package checks

import (
	"regexp"

	"github.com/HeribertoSanchez93/agent-harness/internal/shell"
)

var (
	packageLock = regexp.MustCompile(`(?i)(^|/)package-lock\.json$`)

	// Programs that write the files they are given.
	lockWriters = map[string]bool{
		"tee": true, "cp": true, "mv": true, "install": true, "touch": true,
		"truncate": true, "dd": true, "sed": true, "perl": true,
		"python": true, "python3": true, "node": true,
	}
)

func isPackageLock(path string) bool {
	return packageLock.MatchString(unquoted(slashed(path)))
}

// PnpmOnly blocks npm and npx, and blocks creating or editing
// package-lock.json. pnpm is the only package manager allowed.
func PnpmOnly(a Action) Verdict {
	denyLock := deny(
		"Bloqueado: package-lock.json está prohibido. Usa pnpm-lock.yaml.",
		"Política Node/React: no crees ni edites package-lock.json. El lockfile del proyecto debe ser pnpm-lock.yaml.",
	)

	if anyOf(a.Paths, isPackageLock) {
		return denyLock
	}

	cmds, err := shell.Commands(a.Command)
	if err != nil {
		return FailClosed("pnpm-only", err.Error())
	}
	for _, cmd := range cmds {
		if redirectsTo(cmd, isPackageLock) || writesTo(cmd, lockWriters, isPackageLock) {
			return denyLock
		}
		if name, _ := cmd.Program(); name == "npm" || name == "npx" {
			return deny(
				"Bloqueado: npm y npx están prohibidos por seguridad de cadena de suministro. Usa pnpm o pnpm dlx.",
				"Política Node/React: no invoques npm ni npx (tampoco por ruta, encadenados, subshells ni bash -c). Instala con pnpm install, ejecuta scripts con pnpm run y binarios puntuales con pnpm dlx o pnpm exec.",
			)
		}
	}
	return allow()
}
