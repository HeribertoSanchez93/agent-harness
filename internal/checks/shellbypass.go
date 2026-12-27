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
	harnessPath = pattern(`(?i)(\.cursor/|\.codex/|\.githooks/|eslint\.config(?:\.[A-Za-z0-9]+)?|\.eslintrc(?:\.[A-Za-z0-9]+)?|\.github/workflows/)`)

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

	// A GIT_CONFIG_* variable that sets core.hooksPath for the git commands
	// that inherit it: given to one command, defined by a program that
	// defines variables, or assigned the way PowerShell does ($env:).
	hooksPathInEnv     = regexp.MustCompile(`(?i)^GIT_CONFIG_\w*=.*core\.hookspath`)
	hooksPathDefined   = regexp.MustCompile(`(?i)\bGIT_CONFIG_\w*[\s=].*core\.hookspath`)
	powershellVariable = regexp.MustCompile(`(?i)^\$env:GIT_CONFIG_\w*`)
	// Programs that define variables for the commands that follow.
	exporters = map[string]bool{
		"export": true, "declare": true, "typeset": true, "readonly": true, "local": true,
		"set": true, "setx": true,
	}

	// The value git reads as a setting of core.hooksPath, and the options
	// that carry one: -c and --config, grouped with other flags (-qc),
	// abbreviated (--conf) or with the value attached (-ccore.hooksPath=x).
	hooksPathSetting   = regexp.MustCompile(`(?i)^core\.hookspath=`)
	gitSettingOption   = regexp.MustCompile(`^(-[A-Za-z]*c|--conf[a-z-]*)$`)
	gitSettingAttached = regexp.MustCompile(`^(-[A-Za-z]*c|--conf[a-z-]*=)(?i:core\.hookspath=)`)

	// Files of the repository that decide which hooks git runs.
	gitHookFiles = regexp.MustCompile(`(^|/)\.git/(config|hooks)(/|$)`)

	// Programs that write their last argument, or the directory given by -t.
	copiers = map[string]bool{"cp": true, "mv": true, "install": true, "ln": true}
	// Programs that write the files they are given.
	fileWriters = map[string]bool{"tee": true, "sed": true, "perl": true, "truncate": true}
	// Programs that change or remove the files they are given.
	fileAlterers = map[string]bool{
		"tee": true, "sed": true, "perl": true, "truncate": true, "rm": true, "rmdir": true,
		"mv": true, "unlink": true, "chmod": true, "chown": true,
	}
)

// isHarnessPath reports whether the path is one of the harness's own files or
// directories, with or without a trailing slash.
func isHarnessPath(path string) bool {
	path = unquoted(slashed(path))
	if harnessPath.MatchString(path) || gitHookFiles.MatchString(path) {
		return true
	}
	for _, zone := range harnessZones {
		if zone.MatchString(path) {
			return true
		}
	}
	return false
}

// ShellBypass blocks shell commands that would get around the other controls:
// skipping git hooks, changing the harness's own files, or editing product
// code without going through the edit tools.
//
// Each rule is checked twice: with the patterns inherited from the scripts,
// which read the line as text, and on the commands the line actually runs.
var shellBypass = Rule{Command: shellBypassCommand}

func shellBypassCommand(command string, s Settings) Verdict {
	cmds, err := shell.Commands(command)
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

	c := slashed(command)
	productPath := pattern(`(^|[{S}/'"])` + s.productDirs() + `/`)
	isProductPath := s.isProductPath()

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
	case altersFile.MatchString(c) && harnessPath.MatchString(c), anyCommand(writesInto(isHarnessPath, fileAlterers)):
		return deny(
			"Bloqueado: no se pueden modificar .cursor/, .codex/, .githooks/, eslint.config.*, .eslintrc* ni .github/workflows/ por shell.",
			"Zonas de seguridad del harness: no sobrescribas ni borres la config de ESLint ni otras zonas protegidas por redirecciones, sed, tee, rm o cp.",
		)
	case writesFile.MatchString(c) && productPath.MatchString(c), anyCommand(writesInto(isProductPath, fileWriters)):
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

	subcommand, options, _ := gitWords(args)
	// -n means --no-verify only for commit; for push it is --dry-run.
	return subcommand == "commit" && hasShortFlag(options, 'n')
}

// overridesHooksPath reports whether the command sets core.hooksPath:
//
//   - in a GIT_CONFIG_* variable, given to one command or defined for the
//     commands that follow;
//   - with git config, whatever options of git come before the subcommand;
//   - with a setting option of git or of a subcommand (-c, --config,
//     --config-env), as in git -c core.hooksPath=x or git clone -c.
//
// A command that only mentions the setting, such as git grep core.hooksPath
// or a commit message, does not change it.
func overridesHooksPath(cmd shell.Command) bool {
	name, args := cmd.Program()

	// The words before the arguments: assignments, launchers and the program.
	before := cmd.Words[:len(cmd.Words)-len(args)]
	if anyOf(before, hooksPathInEnv.MatchString) {
		return true
	}
	line := strings.Join(cmd.Words, " ")
	if exporters[name] && hooksPathDefined.MatchString(line) {
		return true
	}
	if len(cmd.Words) > 0 && powershellVariable.MatchString(cmd.Words[0]) && hooksPath.MatchString(line) {
		return true
	}
	if name != "git" {
		return false
	}

	if subcommand, rest, _ := gitWords(args); subcommand == "config" && anyOf(rest, hooksPath.MatchString) {
		return true
	}
	for i, arg := range args {
		if gitSettingAttached.MatchString(arg) {
			return true
		}
		if gitSettingOption.MatchString(arg) && i+1 < len(args) && hooksPathSetting.MatchString(args[i+1]) {
			return true
		}
	}
	return false
}

// gitWords splits the arguments of git into its subcommand, the words after
// it, and the options of git itself that come before it.
func gitWords(args []string) (subcommand string, rest, own []string) {
	for i := 0; i < len(args); i++ {
		switch arg := args[i]; {
		case gitValueOptions[arg]:
			i++
		case strings.HasPrefix(arg, "-"):
		default:
			return arg, args[i+1:], args[:i]
		}
	}
	return "", nil, args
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

// writesInto returns a matcher for commands that write a protected path: by
// redirecting to it, by copying, moving or linking a file onto it, or by
// running on it one of the given programs.
func writesInto(isProtected func(string) bool, programs map[string]bool) func(shell.Command) bool {
	return func(cmd shell.Command) bool {
		if redirectsTo(cmd, isProtected) || writesTo(cmd, programs, isProtected) {
			return true
		}
		name, args := cmd.Program()
		return copiers[name] && isProtected(destination(args))
	}
}

// destination returns where cp, mv, install or ln write: the directory given
// with -t, or the last of two or more operands. It is empty when there is
// none.
func destination(args []string) string {
	var operands []string
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--target-directory":
			if i+1 < len(args) {
				return args[i+1]
			}
		case strings.HasPrefix(arg, "--target-directory="):
			return strings.TrimPrefix(arg, "--target-directory=")
		case strings.HasPrefix(arg, "--") || arg == "-":
		case strings.HasPrefix(arg, "-"):
			// -t can be grouped with other flags (-rt dir) and can carry
			// the directory attached (-tdir).
			if _, attached, found := strings.Cut(arg, "t"); found {
				if attached != "" {
					return attached
				}
				if i+1 < len(args) {
					return args[i+1]
				}
			}
		default:
			operands = append(operands, arg)
		}
	}
	if len(operands) < 2 {
		return ""
	}
	return operands[len(operands)-1]
}
