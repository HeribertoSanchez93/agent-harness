// Command harness runs the agent-harness checks for any AI harness.
//
//	harness check <name> --from <harness>
//	harness apply [--harness <list>] [--deploy <profile>] <stack>... <project>
//	harness review [--rules <file>] [--report <file>] [<project>]
//	harness pnpm-version [--check [<project>]]
//	harness version
//
// check reads the hook input from stdin and answers in the format of the
// named harness; anything that cannot be evaluated is denied. apply installs
// the rules, the stack templates, the roles and the hooks of each harness in
// a project. review checks the report the Reviewer left. pnpm-version prints
// the pnpm version of every project, or checks that a project sets it.
package main

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"runtime/debug"
	"strings"

	agentharness "github.com/HeribertoSanchez93/agent-harness"
	"github.com/HeribertoSanchez93/agent-harness/internal/adapters"
	"github.com/HeribertoSanchez93/agent-harness/internal/apply"
	"github.com/HeribertoSanchez93/agent-harness/internal/checks"
	"github.com/HeribertoSanchez93/agent-harness/internal/review"
)

// exitDenied is the exit code when no adapter can phrase the denial.
const exitDenied = adapters.ExitDenied

const usage = "usage: harness check <name> --from <harness> [--product-dirs <dir,dir>]"

const applyUsage = "usage: harness apply [--harness <name,name>] [--deploy <profile>] [--harness-version <vX.Y.Z>] [--harness-checksums <file>] [--force-eslint-config] <stack>... <project>"

// version is the release tag, written by the release build
// (-ldflags "-X main.version=vX.Y.Z").
var version = "dev"

var releaseTag = regexp.MustCompile(`^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$`)

// releasedVersion is the release this binary was built from, or empty: only
// a release has binaries a project can download.
func releasedVersion() string {
	if releaseTag.MatchString(version) {
		return version
	}
	// go install module@vX.Y.Z records the version without the flag.
	if info, ok := debug.ReadBuildInfo(); ok && version == "dev" && releaseTag.MatchString(info.Main.Version) {
		return info.Main.Version
	}
	return ""
}

// runVersion prints the release, or "dev" for a build that is not one.
func runVersion(args []string, stdout, stderr io.Writer) int {
	if len(args) > 0 {
		fmt.Fprintln(stderr, "harness version: takes no arguments\nusage: harness version")
		return exitDenied
	}
	if released := releasedVersion(); released != "" {
		fmt.Fprintln(stdout, released)
	} else {
		fmt.Fprintln(stdout, "dev")
	}
	return 0
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) > 0 && args[0] == "apply" {
		return runApply(args[1:], stdout, stderr)
	}
	if len(args) > 0 && args[0] == "version" {
		return runVersion(args[1:], stdout, stderr)
	}
	if len(args) > 0 && args[0] == "review" {
		return runReview(args[1:], stdout, stderr)
	}
	if len(args) > 0 && args[0] == "pnpm-version" {
		return runPnpmVersion(args[1:], stdout, stderr)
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
	if err == nil && opts.HarnessVersion == "" {
		opts.HarnessVersion = releasedVersion()
	}
	if err == nil {
		fmt.Fprintf(stdout, "harness apply: %s -> %s\n", strings.Join(opts.Stacks, ", "), opts.Target)
		err = apply.Run(agentharness.Files, opts, stdout)
	}
	if err != nil {
		fmt.Fprintf(stderr, "harness apply: %v\n%s\navailable harnesses: %s\navailable deploy profiles: %s\n", err, applyUsage, strings.Join(apply.Harnesses(), ", "), strings.Join(apply.DeployProfiles(agentharness.Files), ", "))
		// The same code as a denial: a hook that runs apply by mistake blocks.
		return exitDenied
	}
	fmt.Fprintln(stdout, "done. The hooks call `harness`, so it must be on the PATH of whoever opens the project.")
	return 0
}

// parseApplyArgs reads `[--harness <list>] [--deploy <profile>] [--force-eslint-config]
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
		case flag == "--deploy":
			if !hasValue {
				if i+1 >= len(args) {
					return opts, fmt.Errorf("--deploy needs a profile")
				}
				i++
				value = args[i]
			}
			if opts.Deploy = strings.TrimSpace(value); opts.Deploy == "" {
				return opts, fmt.Errorf("--deploy needs a profile")
			}
		case flag == "--harness-version":
			if !hasValue {
				if i+1 >= len(args) {
					return opts, fmt.Errorf("--harness-version needs a release (vX.Y.Z)")
				}
				i++
				value = args[i]
			}
			if opts.HarnessVersion = strings.TrimSpace(value); opts.HarnessVersion == "" {
				return opts, fmt.Errorf("--harness-version needs a release (vX.Y.Z)")
			}
		case flag == "--harness-checksums":
			if !hasValue {
				if i+1 >= len(args) {
					return opts, fmt.Errorf("--harness-checksums needs the checksums.txt of the release")
				}
				i++
				value = args[i]
			}
			if opts.HarnessChecksums = strings.TrimSpace(value); opts.HarnessChecksums == "" {
				return opts, fmt.Errorf("--harness-checksums needs the checksums.txt of the release")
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

const pnpmVersionUsage = "usage: harness pnpm-version [--check [<project>]]"

// runPnpmVersion prints the pnpm version every project uses, or with --check
// tells whether the package.json of a project sets it. A project without a
// package.json has nothing to check.
func runPnpmVersion(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprintln(stdout, checks.PnpmVersion)
		return 0
	}
	if args[0] != "--check" || len(args) > 2 {
		fmt.Fprintf(stderr, "harness pnpm-version: cannot read the arguments\n%s\n", pnpmVersionUsage)
		return exitDenied
	}
	project := "."
	if len(args) == 2 {
		project = args[1]
	}
	data, err := os.ReadFile(filepath.Join(project, "package.json"))
	if errors.Is(err, fs.ErrNotExist) {
		return 0
	}
	if err == nil {
		err = checks.VerifyPackageManager(data)
	}
	if err != nil {
		fmt.Fprintf(stderr, "harness pnpm-version: %v\n", err)
		return exitDenied
	}
	return 0
}

const reviewUsage = "usage: harness review [--rules <file>] [--report <file>] [<project>]"

// runReview checks the Reviewer's report of a project: every review rule has
// a verdict with evidence, none fails, and the project is still at the
// reviewed commit. Any problem ends with the exit code of a denial.
func runReview(args []string, stdout, stderr io.Writer) int {
	project, rulesFile, reportFile := ".", "", ""
	var positional []string
	for i := 0; i < len(args); i++ {
		name, value, hasValue := strings.Cut(args[i], "=")
		if name != "--rules" && name != "--report" {
			if strings.HasPrefix(args[i], "-") {
				fmt.Fprintf(stderr, "harness review: unknown flag %s\n%s\n", args[i], reviewUsage)
				return exitDenied
			}
			positional = append(positional, args[i])
			continue
		}
		if !hasValue {
			if i+1 >= len(args) {
				fmt.Fprintf(stderr, "harness review: %s needs a file\n%s\n", name, reviewUsage)
				return exitDenied
			}
			i++
			value = args[i]
		}
		if value == "" {
			// An empty name must not fall back to the project's own file.
			fmt.Fprintf(stderr, "harness review: %s needs a file\n%s\n", name, reviewUsage)
			return exitDenied
		}
		if name == "--rules" {
			rulesFile = value
		} else {
			reportFile = value
		}
	}
	if len(positional) > 1 {
		fmt.Fprintf(stderr, "harness review: more than one project\n%s\n", reviewUsage)
		return exitDenied
	}
	if len(positional) == 1 {
		project = positional[0]
	}
	if rulesFile == "" {
		rulesFile = filepath.Join(project, ".harness", "review-rules.json")
	}
	if reportFile == "" {
		reportFile = filepath.Join(project, ".harness", "review-report.json")
	}

	problems, summary, err := reviewProject(project, rulesFile, reportFile)
	if err != nil {
		fmt.Fprintf(stderr, "harness review: %v\n", err)
		return exitDenied
	}
	if len(problems) > 0 {
		fmt.Fprintf(stderr, "harness review: the report does not approve this project (%d problem(s)):\n", len(problems))
		for _, problem := range problems {
			fmt.Fprintf(stderr, "  - %s\n", problem)
		}
		return exitDenied
	}
	fmt.Fprintf(stdout, "harness review: %s\n", summary)
	return 0
}

func reviewProject(project, rulesFile, reportFile string) (problems []string, summary string, err error) {
	data, err := os.ReadFile(rulesFile)
	if err != nil {
		return nil, "", fmt.Errorf("no list of review rules (%v); `harness apply` writes it", err)
	}
	rules, err := review.ParseRules(data)
	if err != nil {
		return nil, "", fmt.Errorf("%s: %v", rulesFile, err)
	}
	data, err = os.ReadFile(reportFile)
	if err != nil {
		return nil, "", fmt.Errorf("no report from the Reviewer (%v)", err)
	}
	report, err := review.ParseReport(data)
	if err != nil {
		return nil, "", fmt.Errorf("%s: %v", reportFile, err)
	}
	problems = append(review.Check(rules, report), review.Tree(project, report.Commit, reportInProject(project, reportFile))...)
	return problems, fmt.Sprintf("%d rule(s) judged, none failed, on commit %s", len(rules), report.Commit), nil
}

// reportInProject is the report's path as git names it: from the project,
// with forward slashes. When that cannot be worked out the path is left as
// given; the report then counts as one more changed file, which denies.
func reportInProject(project, report string) string {
	root, err := filepath.Abs(project)
	if err != nil {
		return filepath.ToSlash(report)
	}
	file, err := filepath.Abs(report)
	if err != nil {
		return filepath.ToSlash(report)
	}
	inside, err := filepath.Rel(root, file)
	if err != nil {
		return filepath.ToSlash(report)
	}
	return filepath.ToSlash(inside)
}
