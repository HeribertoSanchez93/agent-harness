package checks

import (
	"bytes"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"

	"github.com/HeribertoSanchez93/agent-harness/internal/shell"
)

// PnpmVersion is the one pnpm version of every project with the Node or
// React stack. To move the projects to another version, change it here.
const PnpmVersion = "10.34.10"

// pinnedPackageManager is the value of "packageManager" in package.json.
const pinnedPackageManager = "pnpm@" + PnpmVersion

var (
	packageJSONFile     = regexp.MustCompile(`(?i)(^|/)package\.json$`)
	insideNodeModules   = regexp.MustCompile(`(?i)(^|/)node_modules/`)
	packageManagerField = regexp.MustCompile(`"packageManager"\s*:\s*"([^"]*)"`)

	// The files where pnpm reads its settings, and the setting that stops it
	// from switching to the version of package.json.
	pnpmSettingsFile  = regexp.MustCompile(`(?i)(^|/)(\.npmrc|pnpm-workspace\.yaml)$`)
	versionSwitchOff  = regexp.MustCompile(`(?i)manage[-_]?package[-_]?manager[-_]?versions["']?\s*[:=]\s*["']?false`)
	versionSwitchName = regexp.MustCompile(`(?i)manage[-_]?package[-_]?manager[-_]?versions|corepack_enable_strict`)

	// The corepack commands that write a package manager into the project.
	corepackSetters = map[string]bool{"use": true, "prepare": true, "install": true, "pack": true, "hydrate": true}
	// The pnpm commands that only ask the registry about a package.
	pnpmQueries = map[string]bool{"view": true, "info": true, "show": true, "v": true, "why": true, "outdated": true, "search": true}
)

// isPinnedPackageManager accepts the pinned version, alone or followed by the
// hash that corepack appends to it.
func isPinnedPackageManager(value string) bool {
	return value == pinnedPackageManager || strings.HasPrefix(value, pinnedPackageManager+"+")
}

var denyPnpmVersion = deny(
	"Bloqueado por agent-harness: la versión de pnpm de los proyectos es "+PnpmVersion+".",
	"Regla de los stacks node y react: todos los proyectos usan la misma versión de pnpm. En package.json, \"packageManager\" debe ser exactamente \""+pinnedPackageManager+"\", y ningún comando ni ajuste elige otra versión (corepack, pnpm dlx pnpm@…, pnpm self-update, manage-package-manager-versions). No cambies la versión: se decide en agent-harness. Si package.json tiene otra, corrígela reescribiendo el archivo entero o con `pnpm pkg set packageManager="+pinnedPackageManager+"`: una edición parcial que nombra la versión anterior se bloquea.",
)

// pnpmVersion blocks writing another pnpm version in a package.json, turning
// off the switch to that version, and the commands that choose another one.
//
// An edit carries only the text it replaces, so a text without the field is
// allowed: whether the file has the field is checked on the whole file, by
// VerifyPackageManager, when the project commits.
var pnpmVersion = Rule{
	File: func(f File, _ Settings) Verdict {
		p := unquoted(slashed(f.Path))
		if insideNodeModules.MatchString(p) {
			return allow()
		}
		if pnpmSettingsFile.MatchString(p) && versionSwitchOff.MatchString(f.Content) {
			return denyPnpmVersion
		}
		if !packageJSONFile.MatchString(p) {
			return allow()
		}
		for _, field := range packageManagerField.FindAllStringSubmatch(f.Content, -1) {
			if !isPinnedPackageManager(field[1]) {
				return denyPnpmVersion
			}
		}
		return allow()
	},
	Command: func(command string, _ Settings) Verdict {
		cmds, err := shell.Commands(command)
		if err != nil {
			return FailClosed("pnpm-version", err.Error())
		}
		for _, cmd := range cmds {
			if choosesAnotherPnpm(cmd) {
				return denyPnpmVersion
			}
		}
		return allow()
	},
}

// choosesAnotherPnpm reports whether a command of pnpm, pnpx or corepack
// names, installs or switches to a pnpm that is not the pinned one.
func choosesAnotherPnpm(cmd shell.Command) bool {
	program, args := pnpmCommand(cmd)
	if program == "" {
		return false
	}
	for _, word := range cmd.Words {
		if versionSwitchName.MatchString(word) {
			return true // a setting or a variable that stops the version switch
		}
	}
	for i := range args {
		args[i] = unquoted(args[i])
	}
	if program == "corepack" {
		return corepackChoosesAnother(args)
	}

	var query, selfUpdate, global, pkg, remove, bare, pinned, help bool
	for _, arg := range args {
		spec := arg
		if strings.HasPrefix(arg, "-") {
			_, spec, _ = strings.Cut(arg, "=") // --package=pnpm@9
		}
		switch {
		case strings.HasPrefix(spec, "pnpm@"):
			if isPinnedPackageManager(spec) {
				pinned = true
			} else if !query {
				return true
			}
		case strings.HasPrefix(arg, "packageManager="):
			if !isPinnedPackageManager(strings.TrimPrefix(arg, "packageManager=")) {
				return true // pnpm pkg set
			}
		case arg == PnpmVersion:
			pinned = true
		case pnpmQueries[arg]:
			query = true
		case arg == "self-update":
			selfUpdate = true
		case arg == "-g" || arg == "--global":
			global = true
		case arg == "pkg":
			pkg = true
		case arg == "delete" || arg == "rm" || arg == "remove":
			remove = true
		case arg == "pnpm" || arg == "packageManager":
			bare = true
		case arg == "--help" || arg == "-h":
			help = true
		}
	}
	switch {
	case help:
		return false
	case selfUpdate && !pinned: // without a version it takes the latest
		return true
	case global && bare && !remove: // pnpm add -g pnpm
		return true
	case pkg && remove && bare: // pnpm pkg delete packageManager
		return true
	}
	return false
}

// pnpmCommand returns the program that chooses which pnpm runs ("pnpm",
// "pnpx" counted as pnpm, or "corepack") and a copy of its arguments; the
// name is empty for any other command.
//
// corepack is also a launcher (corepack pnpm install), so Program skips it:
// it is looked for among the words. When it launches pnpm, the command is
// read as that pnpm command.
func pnpmCommand(cmd shell.Command) (program string, args []string) {
	for i, word := range cmd.Words {
		if shell.BaseName(word) != "corepack" {
			continue
		}
		rest := append([]string{}, cmd.Words[i+1:]...)
		first := firstWord(rest)
		if first < 0 {
			return "corepack", rest
		}
		switch launched := unquoted(rest[first]); {
		case launched == "pnpm" || launched == "pnpx":
			return "pnpm", rest[first+1:]
		case strings.HasPrefix(launched, "pnpm@"):
			return "pnpm", rest[first:] // corepack pnpm@9 install: the version is judged
		}
		return "corepack", rest
	}
	if name, args := cmd.Program(); name == "pnpm" || name == "pnpx" {
		return "pnpm", append([]string{}, args...)
	}
	return "", nil
}

// corepackChoosesAnother judges the commands of corepack itself.
func corepackChoosesAnother(args []string) bool {
	first := firstWord(args)
	if first < 0 {
		return false
	}
	if args[first] == "up" {
		return true // moves the project to the latest version
	}
	if !corepackSetters[args[first]] {
		return false
	}
	for _, arg := range args[first+1:] {
		if arg == "pnpm" || (strings.HasPrefix(arg, "pnpm@") && !isPinnedPackageManager(arg)) {
			return true // without a version corepack takes the latest
		}
	}
	return false
}

// firstWord is the index of the first argument that is not an option.
func firstWord(args []string) int {
	for i, arg := range args {
		if !strings.HasPrefix(arg, "-") {
			return i
		}
	}
	return -1
}

// VerifyPackageManager reads a whole package.json and says what is wrong
// with its "packageManager", or nil when it is the pinned version.
func VerifyPackageManager(packageJSON []byte) error {
	var manifest struct {
		PackageManager *string `json:"packageManager"`
	}
	// Editors on Windows may start the file with a byte order mark.
	packageJSON = bytes.TrimPrefix(packageJSON, []byte("\xef\xbb\xbf"))
	if err := json.Unmarshal(packageJSON, &manifest); err != nil {
		return fmt.Errorf("package.json cannot be read (%v); it must set \"packageManager\": %q", err, pinnedPackageManager)
	}
	if manifest.PackageManager == nil {
		return fmt.Errorf("package.json has no \"packageManager\"; add \"packageManager\": %q", pinnedPackageManager)
	}
	if !isPinnedPackageManager(*manifest.PackageManager) {
		return fmt.Errorf("package.json sets \"packageManager\": %q; it must be %q", *manifest.PackageManager, pinnedPackageManager)
	}
	return nil
}
