package checks

import (
	"regexp"
	"strings"

	"github.com/HeribertoSanchez93/agent-harness/internal/shell"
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

	// Ways of writing a file from the shell without going through an edit tool.
	inlineWrite = `sed{s}+-i|perl{s}+-pi|perl{s}+-i\b|tee\b|python3?{s}+-c\b|node{s}+-e\b|cat{s}+[^|>]*>|echo{s}+[^|>]*>|{s}>>{s}|{s}>{s}`
	writesFile  = pattern(`(` + inlineWrite + `)`)
	// The same, plus the programs that move, delete or change files.
	altersFile = pattern(`(` + inlineWrite + `|(^|[^\w])(mv|rm|cp|chmod|unlink|truncate)\b)`)

	// --no-verify and the abbreviations git accepts for it.
	noVerifyFlag = regexp.MustCompile(`^--no-veri(f|fy)?$`)

	// Options of git itself, before the subcommand, that take a value.
	gitValueOptions = map[string]bool{
		"-c": true, "-C": true, "--git-dir": true, "--work-tree": true,
		"--namespace": true, "--super-prefix": true, "--config-env": true,
	}
	// Short options of git commit that take a value, attached or not.
	commitValueFlags = "mFCctSuU"
	// Long options of git commit whose value is the next word.
	commitValueOptions = map[string]bool{
		"--message": true, "--file": true, "--author": true, "--date": true,
		"--reuse-message": true, "--reedit-message": true, "--fixup": true,
		"--squash": true, "--template": true, "--cleanup": true, "--trailer": true,
	}

	// Programs that write their last argument, or the directory given by -t.
	copiers = map[string]bool{"cp": true, "mv": true, "install": true}
)

// ShellBypass blocks shell commands that would get around the other controls:
// skipping git hooks, changing the harness's own files, or editing product
// code without going through the edit tools.
//
// Each rule is checked twice: with the patterns inherited from the scripts,
// which read the line as text, and on the commands the line actually runs.
func ShellBypass(a Action, s Settings) Verdict {
	if a.Command == "" {
		return allow()
	}
	cmds, err := shell.Commands(a.Command)
	if err != nil {
		return FailClosed("shell-bypass", err.Error())
	}
	anyCommand := func(match func(shell.Command) bool) bool {
		for _, cmd := range cmds {
			if match(cmd) {
				return true
			}
		}
		return false
	}

	c := slashed(a.Command)
	productPath := pattern(`(^|[{S}/'"])` + s.productDirs() + `/`)
	isProductPath := s.isProductPath()
	isHarnessPath := func(path string) bool { return harnessPath.MatchString(slashed(path)) }

	switch {
	case gitWord.MatchString(c) && noVerify.MatchString(c), anyCommand(skipsGitHooks):
		return deny(
			"Bloqueado: git --no-verify (o su forma corta -n en commit) desactiva los hooks de commit/push.",
			"No uses --no-verify ni git commit -n. Corrige lint/build y haz commit normalmente.",
		)
	case gitConfig.MatchString(c) && hooksPath.MatchString(c), anyCommand(overridesHooksPath):
		return deny(
			"Bloqueado: no se puede cambiar core.hooksPath (bypass de .githooks).",
			"core.hooksPath está fijado por agent-harness; no lo modifiques por shell, tampoco con git -c ni con variables GIT_CONFIG_*.",
		)
	case altersFile.MatchString(c) && harnessPath.MatchString(c), anyCommand(writesInto(isHarnessPath)):
		return deny(
			"Bloqueado: no se pueden modificar .cursor/, .githooks/, eslint.config.*, .eslintrc* ni .github/workflows/ por shell.",
			"Zonas de seguridad del harness: no sobrescribas ni borres la config de ESLint ni otras zonas protegidas por redirecciones, sed, tee, rm o cp.",
		)
	case writesFile.MatchString(c) && productPath.MatchString(c), anyCommand(writesInto(isProductPath)):
		return deny(
			"Bloqueado: no edites archivos de código de producto ("+s.productDirList()+") por shell; usa las herramientas Write/Edit/StrReplace.",
			"Las ediciones en código de producto deben pasar por preToolUse (block-use-effect y ESLint). Tampoco copies ni muevas archivos hacia esas carpetas con cp, mv o redirecciones.",
		)
	}
	return allow()
}

// skipsGitHooks reports whether the command is a git invocation that skips
// the commit or push hooks.
func skipsGitHooks(cmd shell.Command) bool {
	name, args := cmd.Program()
	if name != "git" {
		return false
	}
	if anyOf(args, noVerifyFlag.MatchString) {
		return true
	}

	subcommand, options := gitSubcommand(args)
	// -n means --no-verify only for commit; for push it is --dry-run.
	return subcommand == "commit" && hasShortFlag(options, 'n')
}

// overridesHooksPath reports whether a git invocation names core.hooksPath in
// any of its words: `git config`, `git -c`, or a GIT_CONFIG_* variable.
func overridesHooksPath(cmd shell.Command) bool {
	name, _ := cmd.Program()
	return name == "git" && anyOf(cmd.Words, hooksPath.MatchString)
}

// gitSubcommand skips the options of git itself and returns the subcommand
// and the words after it.
func gitSubcommand(args []string) (string, []string) {
	for i := 0; i < len(args); i++ {
		switch arg := args[i]; {
		case gitValueOptions[arg]:
			i++
		case strings.HasPrefix(arg, "-"):
		default:
			return arg, args[i+1:]
		}
	}
	return "", nil
}

// hasShortFlag reports whether the options of git commit include the short
// flag, alone or grouped as in -anm. The value of an option is not a flag,
// whether it is attached (-mnote) or the next word (-m "-n in the title").
func hasShortFlag(options []string, flag rune) bool {
	for i := 0; i < len(options); i++ {
		option := options[i]
		switch {
		case option == "--":
			return false
		case commitValueOptions[option]:
			i++
		case strings.HasPrefix(option, "--") || !strings.HasPrefix(option, "-"):
		default:
			letters := []rune(option[1:])
			for at, letter := range letters {
				if letter == flag {
					return true
				}
				if strings.ContainsRune(commitValueFlags, letter) {
					if at == len(letters)-1 {
						i++ // its value is the next word
					}
					break
				}
			}
		}
	}
	return false
}

// writesInto returns a matcher for commands that write a protected path by
// redirecting to it or by copying or moving a file onto it.
func writesInto(isProtected func(string) bool) func(shell.Command) bool {
	return func(cmd shell.Command) bool {
		if redirectsTo(cmd, isProtected) {
			return true
		}
		name, args := cmd.Program()
		return copiers[name] && isProtected(destination(args))
	}
}

// destination returns where cp, mv or install write: the directory given
// with -t, or the last of two or more operands. It is empty when there is
// none.
func destination(args []string) string {
	var operands []string
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "-t" || arg == "--target-directory":
			if i+1 < len(args) {
				return args[i+1]
			}
		case strings.HasPrefix(arg, "--target-directory="):
			return strings.TrimPrefix(arg, "--target-directory=")
		case strings.HasPrefix(arg, "-") && arg != "-":
		default:
			operands = append(operands, arg)
		}
	}
	if len(operands) < 2 {
		return ""
	}
	return operands[len(operands)-1]
}
