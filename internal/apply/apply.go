// Package apply installs the harness into a project: the rules every agent
// reads, the stack templates, and the hook configuration of each AI harness.
package apply

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/HeribertoSanchez93/agent-harness/internal/adapters"
	"github.com/HeribertoSanchez93/agent-harness/internal/checks"
)

// Options says what to install and where.
type Options struct {
	Stacks []string
	Target string
	// Harnesses narrows the installation; empty installs every harness.
	Harnesses         []string
	ForceESLintConfig bool
	// Deploy names the profile in profiles/deploy added to the rules; empty
	// leaves the rules without a provider of deployment.
	Deploy string
	// HarnessVersion is the release (vX.Y.Z) the project installs on a
	// machine that does not have harness; empty when this harness was not
	// built from a release, and then no environment is written.
	HarnessVersion string
	// HarnessChecksums is the checksums.txt of that release, which the
	// project pins; empty leaves what the project has.
	HarnessChecksums string
}

// stackChecks is stacks/<stack>/checks.json: the checks a stack turns on.
type stackChecks struct {
	Shell []string `json:"shell"`
	Edit  []string `json:"edit"`

	// postEditLint is the script that gives Cursor lint feedback after an
	// edit, when a stack brings one. It is not a check: it blocks nothing.
	postEditLint []byte

	// release is Options.HarnessVersion, for the harness that writes an
	// environment. It does not come from a stack.
	release string
	// checksums is Options.HarnessChecksums, for that same harness.
	checksums string
}

var stackName = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)

// Run installs the named stacks from files, which holds base/ and stacks/.
// Everything is validated before the first write.
func Run(files fs.FS, opts Options, out io.Writer) error {
	if len(opts.Stacks) == 0 {
		return errors.New("name at least one stack")
	}
	opts.Stacks = appendNew(nil, opts.Stacks...) // a stack named twice counts once
	if err := validRelease(opts.HarnessVersion); err != nil {
		return err
	}
	installers, err := chosenInstallers(opts.Harnesses)
	if err != nil {
		return err
	}
	enabled, err := readStackChecks(files, opts.Stacks)
	if err != nil {
		return err
	}
	enabled.release = opts.HarnessVersion
	if opts.HarnessChecksums != "" {
		// Checksums nothing would use must not look like they were pinned.
		switch {
		case opts.HarnessVersion == "":
			return errors.New("--harness-checksums needs a released version and this harness is not one: add --harness-version vX.Y.Z")
		case !installs(installers, "cursor"):
			return errors.New("--harness-checksums is only used by cursor, which was not chosen")
		}
		enabled.checksums = opts.HarnessChecksums
	}
	rules, err := mergedRules(files, opts.Stacks)
	if err != nil {
		return err
	}
	roles, err := readRoles(files)
	if err != nil {
		return err
	}
	reviewRules, err := readReviewRules(files, opts.Stacks)
	if err != nil {
		return err
	}
	if opts.Deploy != "" {
		deploy, err := readProfile(files, "deploy", opts.Deploy)
		if err != nil {
			return err
		}
		rules = append(append(rules, "\n---\n\n"...), deploy...)
	}

	// Each harness reads its existing configuration before anything is
	// written, so a file that cannot be read stops the whole installation.
	var writes []func() error
	models := make([]func() (bool, error), len(installers))
	roleWrites := make([]func() error, len(installers))
	for i, install := range installers {
		write, err := install.plan(opts.Target, enabled)
		if err != nil {
			return err
		}
		writes = append(writes, write)
		var profile []byte
		if install.models != nil {
			if profile, err = readProfile(files, "models", install.models.profile); err != nil {
				return err
			}
		}
		roleWrites[i] = func() error { return writeRoles(opts.Target, install.agents, roles) }
		if install.roles != nil {
			if roleWrites[i], err = install.roles(opts.Target, roles, profile); err != nil {
				return err
			}
		}
		switch {
		case install.models == nil:
		case install.models.plan == nil:
			models[i] = func() (bool, error) { return len(roles) > 0, nil }
		default:
			if models[i], err = install.models.plan(opts.Target, profile); err != nil {
				return err
			}
		}
	}

	// The rules the project already has are read before the first write too:
	// a block apply cannot find stops the installation with nothing written.
	rules, kept, err := planRules(opts.Target, rules)
	if err != nil {
		return err
	}

	if err := os.MkdirAll(opts.Target, 0o755); err != nil {
		return err
	}
	if err := writeFile(opts.Target, filepath.Join(opts.Target, "AGENTS.md"), rules, 0o644, false); err != nil {
		return err
	}
	fmt.Fprintln(out, "  AGENTS.md")
	if kept {
		fmt.Fprintln(out, "    kept the text AGENTS.md already had and added the harness rules below it, in their block;")
		fmt.Fprintln(out, "    if that text is an earlier copy of the harness rules, delete it: the rules are there twice")
	}
	if err := writeReviewRules(opts.Target, reviewRules); err != nil {
		return err
	}
	fmt.Fprintf(out, "  %s\n", reviewRulesFile)
	gitHooks := false
	for _, stack := range opts.Stacks {
		installed, err := copyTemplates(files, stack, opts, out)
		if err != nil {
			return err
		}
		gitHooks = gitHooks || installed
	}
	for i, write := range writes {
		if err := write(); err != nil {
			return err
		}
		fmt.Fprintf(out, "  hooks: %s\n", installers[i].name)
		if installers[i].note != "" {
			fmt.Fprintf(out, "    %s\n", installers[i].note)
		}
		if installers[i].name == "cursor" {
			if opts.HarnessVersion != "" {
				fmt.Fprintf(out, "  environment: %s installs harness %s on a new machine\n", environmentFile, opts.HarnessVersion)
				if opts.HarnessChecksums != "" {
					fmt.Fprintf(out, "  checksums: %s pins the binaries of harness %s\n", pinnedChecksums, opts.HarnessVersion)
				}
			} else if _, err := os.Stat(filepath.Join(opts.Target, filepath.FromSlash(installScript))); err == nil {
				fmt.Fprintf(out, "  %s left as it was: this harness is not a released version\n", environmentFile)
			} else {
				fmt.Fprintf(out, "  %s not written: this harness is not a released version, so there is nothing to download;\n", environmentFile)
				fmt.Fprintln(out, "    a cloud agent on a new machine is blocked by the hooks until harness is installed there (--harness-version vX.Y.Z)")
			}
		}
		if err := roleWrites[i](); err != nil {
			return err
		}
		if len(roles) > 0 {
			fmt.Fprintf(out, "  roles: %s/\n", installers[i].agents)
		}
		if models[i] == nil {
			continue
		}
		wrote, err := models[i]()
		if err != nil {
			return err
		}
		if wrote {
			fmt.Fprintf(out, "  models: %s -> %s\n", installers[i].models.profile, installers[i].models.file)
		}
	}
	if opts.HarnessVersion != "" && !installs(installers, "cursor") {
		// A version that installs nothing must not look like it did.
		fmt.Fprintf(out, "  harness %s is not installed on new machines: only cursor has an environment (%s), and it was not chosen\n", opts.HarnessVersion, environmentFile)
	}
	if gitHooks {
		useGitHooks(opts.Target, out)
	}
	return nil
}

func readStackChecks(files fs.FS, stacks []string) (stackChecks, error) {
	var enabled stackChecks
	for _, stack := range stacks {
		if !stackName.MatchString(stack) {
			return enabled, fmt.Errorf("stack %q: not a stack name", stack)
		}
		if info, err := fs.Stat(files, path.Join("stacks", stack)); err != nil || !info.IsDir() {
			return enabled, fmt.Errorf("stack %q does not exist", stack)
		}
		if script, err := fs.ReadFile(files, path.Join("stacks", stack, ".cursor/hooks/post-edit-lint.sh")); err == nil {
			enabled.postEditLint = unixLines(script)
		}
		data, err := fs.ReadFile(files, path.Join("stacks", stack, "checks.json"))
		if errors.Is(err, fs.ErrNotExist) {
			continue // a stack may bring rules and no checks
		}
		if err != nil {
			return enabled, err
		}
		var own stackChecks
		decoder := json.NewDecoder(bytes.NewReader(data))
		decoder.DisallowUnknownFields() // a misspelled key must not install nothing
		err = decoder.Decode(&own)
		if _, extra := decoder.Token(); err == nil && extra != io.EOF {
			err = errors.New("text after the JSON value")
		}
		if err != nil {
			return enabled, fmt.Errorf("stacks/%s/checks.json: %v", stack, err)
		}
		for _, name := range append(append([]string{}, own.Shell...), own.Edit...) {
			if _, ok := checks.Lookup(name); !ok {
				return enabled, fmt.Errorf("stacks/%s/checks.json names the unknown check %q", stack, name)
			}
		}
		enabled.Shell = appendNew(enabled.Shell, own.Shell...)
		enabled.Edit = appendNew(enabled.Edit, own.Edit...)
	}
	return enabled, nil
}

// mergedRules is base/AGENTS.md followed by the rules of each stack.
func mergedRules(files fs.FS, stacks []string) ([]byte, error) {
	base, err := fs.ReadFile(files, "base/AGENTS.md")
	if err != nil {
		return nil, err
	}
	var rules bytes.Buffer
	rules.Write(unixLines(base))
	for _, stack := range stacks {
		own, err := fs.ReadFile(files, path.Join("stacks", stack, "AGENTS.md"))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		rules.WriteString("\n---\n\n")
		rules.Write(unixLines(own))
	}
	return rules.Bytes(), nil
}

var eslintConfigs = []string{
	"eslint.config.js", "eslint.config.mjs", "eslint.config.cjs", "eslint.config.ts",
	".eslintrc", ".eslintrc.js", ".eslintrc.cjs", ".eslintrc.json", ".eslintrc.yml", ".eslintrc.yaml",
}

// copyTemplates installs the files a stack brings for the project itself. A
// file the project already has is kept, except the git hooks and the CI
// workflows, which are the harness's own. It reports whether the stack
// installed git hooks.
func copyTemplates(files fs.FS, stack string, opts Options, out io.Writer) (gitHooks bool, err error) {
	from := path.Join("stacks", stack)

	hasESLint := false
	for _, name := range eslintConfigs {
		if _, err := os.Stat(filepath.Join(opts.Target, name)); err == nil {
			hasESLint = true
		}
	}
	kept := []struct {
		name      string
		overwrite bool
	}{
		{"eslint.config.js", opts.ForceESLintConfig},
		{"pnpm-workspace.yaml", false},
		{".npmrc", false},
	}
	for _, file := range kept {
		dest := filepath.Join(opts.Target, file.name)
		if file.name == "eslint.config.js" && hasESLint && !file.overwrite {
			continue
		}
		if _, err := os.Stat(dest); err == nil && !file.overwrite {
			continue
		}
		if err := copyFile(files, path.Join(from, file.name), opts.Target, dest, 0o644, false, out); err != nil {
			return false, err
		}
	}

	for _, dir := range []struct {
		name string
		mode os.FileMode
	}{{".githooks", 0o755}, {".github/workflows", 0o644}} {
		entries, err := fs.ReadDir(files, path.Join(from, dir.name))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return false, err
		}
		for _, entry := range entries {
			if entry.IsDir() || entry.Name() == ".gitkeep" {
				continue
			}
			dest := filepath.Join(opts.Target, filepath.FromSlash(dir.name), entry.Name())
			if err := copyFile(files, path.Join(from, dir.name, entry.Name()), opts.Target, dest, dir.mode, true, out); err != nil {
				return false, err
			}
			gitHooks = gitHooks || dir.name == ".githooks"
		}
	}
	return gitHooks, nil
}

// copyFile writes a template with LF line endings; a template the stack does
// not have is skipped. force gives the file its mode even when the project
// already has it: the git hooks and the CI workflows are the harness's own.
func copyFile(files fs.FS, from, target, dest string, mode os.FileMode, force bool, out io.Writer) error {
	data, err := fs.ReadFile(files, from)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if err := writeFile(target, dest, unixLines(data), mode, force); err != nil {
		return err
	}
	fmt.Fprintf(out, "  %s\n", strings.TrimPrefix(from, "stacks/"))
	return nil
}

// useGitHooks points git at the installed .githooks when the project is a
// repository. The files are already installed, so a git that is missing or
// fails is reported and does not fail the installation.
func useGitHooks(target string, out io.Writer) {
	if _, err := os.Stat(filepath.Join(target, ".git")); err != nil {
		fmt.Fprintln(out, "  not a git repository yet; afterwards run: git config core.hooksPath .githooks")
		return
	}
	// A hooks path already in effect, set in the project or by the user, is kept.
	current, _ := exec.Command("git", "-C", target, "config", "--get", "core.hooksPath").Output()
	if other := strings.TrimSpace(string(current)); other != "" && other != ".githooks" {
		fmt.Fprintf(out, "  git core.hooksPath is %s and was kept; the hooks in .githooks will not run until it points there\n", other)
		return
	}
	if msg, err := exec.Command("git", "-C", target, "config", "core.hooksPath", ".githooks").CombinedOutput(); err != nil {
		fmt.Fprintf(out, "  could not set git core.hooksPath (%v: %s); run: git config core.hooksPath .githooks\n", err, bytes.TrimSpace(msg))
		return
	}
	fmt.Fprintln(out, "  git core.hooksPath=.githooks")
}

func installs(chosen []installer, name string) bool {
	for _, install := range chosen {
		if install.name == name {
			return true
		}
	}
	return false
}

func chosenInstallers(names []string) ([]installer, error) {
	if len(names) == 0 {
		return installers, nil
	}
	var chosen []installer
	for _, name := range names {
		found := false
		for _, candidate := range installers {
			if candidate.name == name {
				chosen, found = append(chosen, candidate), true
			}
		}
		if !found {
			return nil, fmt.Errorf("harness %q cannot be installed; available: %s", name, strings.Join(Harnesses(), ", "))
		}
	}
	return chosen, nil
}

// Harnesses lists the harnesses apply can install.
func Harnesses() []string {
	var names []string
	for _, install := range installers {
		names = append(names, install.name)
	}
	return names
}

func hookCommand(check, harness string) string {
	if _, ok := adapters.Lookup(harness); !ok {
		panic("apply: no adapter for " + harness)
	}
	return "harness check " + check + " --from " + harness
}

func unixLines(data []byte) []byte {
	return bytes.ReplaceAll(data, []byte("\r\n"), []byte("\n"))
}

func appendNew(list []string, items ...string) []string {
	for _, item := range items {
		found := false
		for _, have := range list {
			found = found || have == item
		}
		if !found {
			list = append(list, item)
		}
	}
	return list
}
