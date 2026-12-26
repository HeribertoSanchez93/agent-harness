package checks

import (
	"regexp"

	"github.com/HeribertoSanchez93/agent-harness/internal/shell"
)

var (
	// Lockfiles of the package managers that are not allowed.
	foreignLockfile = regexp.MustCompile(`(?i)(^|/)(package-lock\.json|npm-shrinkwrap\.json|yarn\.lock|bun\.lockb?)$`)

	// Package managers that install without the supply-chain settings the
	// harness configures for pnpm.
	foreignPackageManagers = map[string]bool{
		"npm": true, "npx": true, "yarn": true, "yarnpkg": true, "bun": true, "bunx": true,
	}

	// Programs that write the files they are given.
	lockWriters = map[string]bool{
		"tee": true, "cp": true, "mv": true, "install": true, "touch": true,
		"truncate": true, "dd": true, "sed": true, "perl": true,
		"python": true, "python3": true, "node": true,
	}
)

func isForeignLockfile(path string) bool {
	return foreignLockfile.MatchString(unquoted(slashed(path)))
}

// PnpmOnly blocks every package manager other than pnpm (npm, npx, yarn, bun
// and bunx) and blocks creating or editing their lockfiles.
var pnpmOnly = Rule{
	File: func(f File, _ Settings) Verdict {
		if isForeignLockfile(f.Path) {
			return denyForeignLock
		}
		return allow()
	},
	Command: pnpmOnlyCommand,
}

var denyForeignLock = deny(
	"Bloqueado: package-lock.json, yarn.lock y bun.lock están prohibidos. Usa pnpm-lock.yaml.",
	"Política Node/React: no crees ni edites el lockfile de otro gestor de paquetes (package-lock.json, npm-shrinkwrap.json, yarn.lock, bun.lock, bun.lockb). El lockfile del proyecto debe ser pnpm-lock.yaml.",
)

func pnpmOnlyCommand(command string, _ Settings) Verdict {
	denyLock := denyForeignLock
	cmds, err := shell.Commands(command)
	if err != nil {
		return FailClosed("pnpm-only", err.Error())
	}
	for _, cmd := range cmds {
		if redirectsTo(cmd, isForeignLockfile) || writesTo(cmd, lockWriters, isForeignLockfile) {
			return denyLock
		}
		if name, _ := cmd.Program(); foreignPackageManagers[name] {
			return deny(
				"Bloqueado: npm, npx, yarn y bun están prohibidos por seguridad de cadena de suministro. Usa pnpm o pnpm dlx.",
				"Política Node/React: no invoques npm, npx, yarn, bun ni bunx (tampoco por ruta, encadenados, subshells, bash -c ni detrás de sudo, env o timeout). Instala con pnpm install, ejecuta scripts con pnpm run y binarios puntuales con pnpm dlx o pnpm exec.",
			)
		}
	}
	return allow()
}
