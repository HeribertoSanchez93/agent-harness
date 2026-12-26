// Command harness runs the agent-harness checks for any AI harness.
//
//	harness check <name> --from <harness>
//	harness apply [--harness <list>] <stack>... <project>
//
// check reads the hook input from stdin and answers in the format of the
// named harness; anything that cannot be evaluated is denied. apply installs
// the rules, the stack templates and the hooks of each harness in a project.
package main

import (
	"fmt"
	"io"
	"os"
	"strings"

	agentharness "github.com/HeribertoSanchez93/agent-harness"
	"github.com/HeribertoSanchez93/agent-harness/internal/adapters"
	"github.com/HeribertoSanchez93/agent-harness/internal/apply"
	"github.com/HeribertoSanchez93/agent-harness/internal/checks"
)

// exitDenied is the exit code when no adapter can phrase the denial.
const exitDenied = adapters.ExitDenied

const usage = "usage: harness check <name> --from <harness> [--product-dirs <dir,dir>]"

const applyUsage = "usage: harness apply [--harness <name,name>] [--force-eslint-config] <stack>... <project>"

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) > 0 && args[0] == "apply" {
		return runApply(args[1:], stdout, stderr)
	}
	name, harness, settings, err := parseCheckArgs(args)
	if err != nil {
		fmt.Fprintf(stderr, "harness: %v\n%s\n", err, usage)
		return exitDenied
	}

	adapter, ok := adapters.Lookup(harness)
	if !ok {
		fmt.Fprintf(stderr, "harness: unknown harness %q; the action is denied\n", harness)
		return exitDenied
	}
	return adapter.Respond(stdout, stderr, evaluate(name, settings, adapter, stdin))
}

// runApply installs the harness in a project. It writes nothing when the
// arguments name something it does not know, and fails with the exit code
// of a denial.
func runApply(args []string, stdout, stderr io.Writer) int {
	opts, err := parseApplyArgs(args)
	if err == nil {
		fmt.Fprintf(stdout, "harness apply: %s -> %s\n", strings.Join(opts.Stacks, ", "), opts.Target)
		err = apply.Run(agentharness.Files, opts, stdout)
	}
	if err != nil {
		fmt.Fprintf(stderr, "harness apply: %v\n%s\navailable harnesses: %s\n", err, applyUsage, strings.Join(apply.Harnesses(), ", "))
		// The same code as a denial: a hook that runs apply by mistake blocks.
		return exitDenied
	}
	fmt.Fprintln(stdout, "done. The hooks call `harness`, so it must be on the PATH of whoever opens the project.")
	return 0
}

// parseApplyArgs reads `[--harness <list>] [--force-eslint-config]
// <stack>... <project>`; the last positional argument is the project.
func parseApplyArgs(args []string) (apply.Options, error) {
	var opts apply.Options
	var positional []string
	for i := 0; i < len(args); i++ {
		flag, value, hasValue := strings.Cut(args[i], "=")
		switch {
		case flag == "--harness":
			if !hasValue {
				if i+1 >= len(args) {
					return opts, fmt.Errorf("--harness needs a value")
				}
				i++
				value = args[i]
			}
			for _, name := range strings.Split(value, ",") {
				if name = strings.TrimSpace(name); name != "" {
					opts.Harnesses = append(opts.Harnesses, name)
				}
			}
			if len(opts.Harnesses) == 0 {
				return opts, fmt.Errorf("--harness names no harness")
			}
		case args[i] == "--force-eslint-config":
			opts.ForceESLintConfig = true
		case strings.HasPrefix(args[i], "-"):
			return opts, fmt.Errorf("unknown flag %s", args[i])
		default:
			positional = append(positional, args[i])
		}
	}
	if len(positional) < 2 {
		return opts, fmt.Errorf("expected at least one stack and the project directory")
	}
	opts.Stacks, opts.Target = positional[:len(positional)-1], positional[len(positional)-1]
	return opts, nil
}

// evaluate never lets an action through by accident: every failure, including
// a bug in a check, becomes a denial.
func evaluate(name string, settings checks.Settings, adapter adapters.Adapter, stdin io.Reader) (verdict checks.Verdict) {
	defer func() {
		if r := recover(); r != nil {
			verdict = checks.FailClosed(name, fmt.Sprintf("error interno del check (%v)", r))
		}
	}()

	check, ok := checks.Lookup(name)
	if !ok {
		return checks.FailClosed(name, "check desconocido")
	}
	input, err := io.ReadAll(stdin)
	if err != nil {
		return checks.FailClosed(name, "no se pudo leer la entrada")
	}
	action, err := adapter.Decode(input)
	if err != nil {
		return checks.FailClosed(name, err.Error())
	}
	return check(action, settings)
}

// parseCheckArgs reads `check <name> --from <harness> [--product-dirs <list>]`,
// with the flags in any position and in either of their two spellings.
func parseCheckArgs(args []string) (name, harness string, settings checks.Settings, err error) {
	settings = checks.DefaultSettings()
	fail := func(format string, a ...any) (string, string, checks.Settings, error) {
		return "", "", checks.Settings{}, fmt.Errorf(format, a...)
	}
	if len(args) == 0 || args[0] != "check" {
		return fail("expected the check subcommand")
	}

	var positional []string
	var productDirs *string
	for i := 1; i < len(args); i++ {
		arg := args[i]
		flag, value, hasValue := strings.Cut(arg, "=")
		switch {
		case flag == "--from" || flag == "--product-dirs":
			if !hasValue {
				if i+1 >= len(args) {
					return fail("%s needs a value", flag)
				}
				i++
				value = args[i]
			}
			if flag == "--from" {
				harness = value
			} else {
				productDirs = &value
			}
		case strings.HasPrefix(arg, "-"):
			return fail("unknown flag %s", arg)
		default:
			positional = append(positional, arg)
		}
	}

	switch {
	case len(positional) != 1:
		return fail("expected exactly one check name")
	case harness == "":
		return fail("--from is required")
	}
	if productDirs != nil {
		if settings.ProductDirs, err = checks.ParseProductDirs(*productDirs); err != nil {
			return fail("--product-dirs: %v", err)
		}
	}
	return positional[0], harness, settings, nil
}
