// Command harness runs the agent-harness checks for any AI harness.
//
//	harness check <name> --from <harness>
//
// The hook input is read from stdin. The answer is written in the format of
// the named harness. Anything that cannot be evaluated is denied.
package main

import (
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/HeribertoSanchez93/agent-harness/internal/adapters"
	"github.com/HeribertoSanchez93/agent-harness/internal/checks"
)

// exitDenied is the exit code when no adapter can phrase the denial.
const exitDenied = adapters.ExitDenied

const usage = "usage: harness check <name> --from <harness> [--product-dirs <dir,dir>]"

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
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
