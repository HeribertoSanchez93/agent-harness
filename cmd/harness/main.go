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

const usage = "usage: harness check <name> --from <harness>"

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	name, harness, err := parseCheckArgs(args)
	if err != nil {
		fmt.Fprintf(stderr, "harness: %v\n%s\n", err, usage)
		return exitDenied
	}

	adapter, ok := adapters.Lookup(harness)
	if !ok {
		fmt.Fprintf(stderr, "harness: unknown harness %q; the action is denied\n", harness)
		return exitDenied
	}
	return adapter.Respond(stdout, evaluate(name, adapter, stdin))
}

// evaluate never lets an action through by accident: every failure, including
// a bug in a check, becomes a denial.
func evaluate(name string, adapter adapters.Adapter, stdin io.Reader) (verdict checks.Verdict) {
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
	return check(action)
}

// parseCheckArgs reads `check <name> --from <harness>`, with the flag in any
// position and in either of its two spellings.
func parseCheckArgs(args []string) (name, harness string, err error) {
	if len(args) == 0 || args[0] != "check" {
		return "", "", fmt.Errorf("expected the check subcommand")
	}

	var positional []string
	for i := 1; i < len(args); i++ {
		switch arg := args[i]; {
		case arg == "--from":
			if i+1 >= len(args) {
				return "", "", fmt.Errorf("--from needs a harness name")
			}
			i++
			harness = args[i]
		case strings.HasPrefix(arg, "--from="):
			harness = strings.TrimPrefix(arg, "--from=")
		case strings.HasPrefix(arg, "-"):
			return "", "", fmt.Errorf("unknown flag %s", arg)
		default:
			positional = append(positional, arg)
		}
	}

	switch {
	case len(positional) != 1:
		return "", "", fmt.Errorf("expected exactly one check name")
	case harness == "":
		return "", "", fmt.Errorf("--from is required")
	}
	return positional[0], harness, nil
}
