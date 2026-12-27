package conformance

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// eslintE2E turns on the tests that install ESLint from the registry and run
// it with the template of the React stack. They need pnpm and the network,
// so they run only where this variable is set; CI sets it.
//
// eslintPinned installs pinnedVersions, so a pull request is judged against
// a known set and a release of those packages cannot fail it. eslintLatest
// installs the newest version pnpm accepts (the stack makes it wait a day
// after a release): the scheduled workflow uses it to learn that a new
// release breaks the template. Any other value is refused.
const (
	eslintE2E    = "HARNESS_ESLINT_E2E"
	eslintPinned = "1"
	eslintLatest = "latest"
)

// pinnedVersions are the versions the template was last tested with. Raise
// them together, after the scheduled run with the latest versions passes.
// Only these packages are pinned, not what they depend on.
var pinnedVersions = map[string]string{
	"eslint":               "10.17.0",
	"typescript":           "7.1.2",
	"@babel/core":          "8.1.9",
	"@babel/eslint-parser": "8.1.8",
}

var exactVersion = regexp.MustCompile(`^\d+\.\d+\.\d+$`)

// eslintPackages names what pnpm installs for the mode of the run.
func eslintPackages(mode string, names []string) ([]string, error) {
	if mode != eslintPinned && mode != eslintLatest {
		return nil, fmt.Errorf("%s=%q: use %q for the pinned versions or %q for the latest ones", eslintE2E, mode, eslintPinned, eslintLatest)
	}
	specs := make([]string, 0, len(names))
	for _, name := range names {
		version, pinned := pinnedVersions[name]
		if !pinned {
			return nil, fmt.Errorf("%s has no pinned version; add it to pinnedVersions", name)
		}
		if mode == eslintLatest {
			version = "latest"
		}
		specs = append(specs, name+"@"+version)
	}
	return specs, nil
}

// eslintProject installs the React stack in a new project and adds the
// packages named, as a project would.
func eslintProject(t *testing.T, packages ...string) string {
	t.Helper()
	mode := os.Getenv(eslintE2E)
	if mode == "" {
		t.Skipf("set %s=1 to install ESLint and run it with the template", eslintE2E)
	}
	specs, err := eslintPackages(mode, packages)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := exec.LookPath("pnpm"); err != nil {
		t.Fatalf("%s is set and pnpm is not installed", eslintE2E)
	}
	// EvalSymlinks: ESLint matches files against the real path of the project.
	target, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, target, "package.json", `{"name":"probe","private":true,"type":"module"}`+"\n")

	bin, err := filepath.Abs(harnessBin)
	if err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command(bin, "apply", "--harness", "claude-code", "react", target).CombinedOutput(); err != nil {
		t.Fatalf("harness apply: %v\n%s", err, out)
	}
	install := exec.Command("pnpm", append([]string{"add", "-D"}, specs...)...)
	install.Dir = target
	if out, err := install.CombinedOutput(); err != nil {
		t.Fatalf("pnpm add %v: %v\n%s", specs, err, out)
	}
	for _, name := range packages {
		installed := installedVersion(t, target, name)
		if mode == eslintPinned && installed != pinnedVersions[name] {
			t.Fatalf("%s %s is installed, and %s is the pinned version", name, installed, pinnedVersions[name])
		}
		t.Logf("%s %s", name, installed)
	}
	return target
}

// installedVersion reads the version of a package from what pnpm installed.
func installedVersion(t *testing.T, target, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(target, "node_modules", filepath.FromSlash(name), "package.json"))
	if err != nil {
		t.Fatal(err)
	}
	var manifest struct {
		Version string `json:"version"`
	}
	if err := json.Unmarshal(data, &manifest); err != nil {
		t.Fatal(err)
	}
	return manifest.Version
}

func writeFile(t *testing.T, dir, name, content string) {
	t.Helper()
	file := filepath.Join(dir, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// lint runs ESLint on the whole project and returns, for each file it
// linted, what it reported: rule names, or "parsing error" for a file it
// could not read. stderr is what ESLint printed besides its report.
func lint(t *testing.T, target string) (found map[string][]string, stderr string) {
	t.Helper()
	cmd := exec.Command("pnpm", "exec", "eslint", ".", "--format", "json")
	cmd.Dir = target
	var out, errs bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errs
	_ = cmd.Run() // ESLint exits with 1 when it reports errors

	var report []struct {
		FilePath string `json:"filePath"`
		Messages []struct {
			RuleID  *string `json:"ruleId"`
			Fatal   bool    `json:"fatal"`
			Message string  `json:"message"`
		} `json:"messages"`
	}
	if err := json.Unmarshal(out.Bytes(), &report); err != nil {
		t.Fatalf("ESLint did not print a report: %v\nstdout: %s\nstderr: %s", err, out.String(), errs.String())
	}
	found = map[string][]string{}
	for _, file := range report {
		name, err := filepath.Rel(target, file.FilePath)
		if err != nil {
			t.Fatal(err)
		}
		name = filepath.ToSlash(name)
		found[name] = []string{}
		for _, message := range file.Messages {
			switch {
			case message.Fatal:
				found[name] = append(found[name], "parsing error")
			case message.RuleID != nil:
				found[name] = append(found[name], *message.RuleID)
			default:
				found[name] = append(found[name], message.Message)
			}
		}
		sort.Strings(found[name])
	}
	return found, errs.String()
}

func expectLint(t *testing.T, found map[string][]string, want map[string]string) {
	t.Helper()
	for name, rules := range want {
		got, linted := found[name]
		if !linted {
			t.Errorf("%s was not linted", name)
			continue
		}
		if joined := strings.Join(got, ", "); joined != rules {
			t.Errorf("%s: ESLint reported [%s], want [%s]", name, joined, rules)
		}
	}
}

const (
	cleanTS = `import type { ReactNode } from 'react';
export type Node = ReactNode;
export enum Filter { All, Active }
interface Todo { id: number; done: boolean }
export const first = { id: 1, done: false } satisfies Todo;
export function pick<const T>(value: T): T { return value; }
export const cast = <number>(1 as unknown);
function mark(target: unknown, context?: unknown) { void target; void context; }
@mark
export class Store {
  accessor count = 0;
  #secret = 1;
  constructor(private readonly name: string) { void this.#secret; void this.name; }
  @mark save(@mark value: number) { return value; }
}
export abstract class Base { protected abstract run(): void; }
declare module 'virtual' { export const flag: boolean; }
`
	cleanTSX = `type Props = { title: string };
export const identity = <T,>(value: T) => value;
export const Title = ({ title }: Props) => <h1>{title}</h1>;
`
	cleanJSX = `export const Item = ({ label }) => <li className="item">{label}</li>;
`
	importedEffect = `import { useEffect } from 'react';
export function useTitle(title: string): void { useEffect(() => { document.title = title; }); }
`
	importedLayoutEffect = `import { useLayoutEffect } from 'react';
export const Box = () => { useLayoutEffect(() => {}); return <div />; };
`
	calledEffect = `import React from 'react';
export const Panel = () => { React.useEffect(() => {}); return <div />; };
`
	calledLayoutEffect = `import React from 'react';
export const Panel = () => { React.useLayoutEffect(() => {}); return null; };
`
)

// A TypeScript project lints with the parser the template names, whatever
// TypeScript it has installed, and the rule against effects fires in every
// form and in every kind of product file.
func TestTheESLintTemplateLintsATypeScriptProject(t *testing.T) {
	target := eslintProject(t, "eslint", "typescript", "@babel/core", "@babel/eslint-parser")
	for name, content := range map[string]string{
		"src/clean.ts":          cleanTS,
		"src/clean.tsx":         cleanTSX,
		"src/clean.jsx":         cleanJSX,
		"src/imported.ts":       importedEffect,
		"src/layout.tsx":        importedLayoutEffect,
		"src/called.tsx":        calledEffect,
		"app/called.ts":         calledLayoutEffect,
		"app/called.jsx":        calledEffect,
		"app/imported.js":       strings.ReplaceAll(importedEffect, "(title: string): void", "(title)"),
		"app/typed.ts":          cleanTS,
		"src/deferred.ts":       "import defer * as lazy from './clean';\nexport const later = lazy;\n",
		"scripts/not-linted.ts": importedEffect,
		// The Babel configuration of the project must not reach the parser.
		"babel.config.js": "throw new Error('the project Babel configuration was loaded');\n",
	} {
		writeFile(t, target, name, content)
	}

	found, stderr := lint(t, target)
	expectLint(t, found, map[string]string{
		"src/clean.ts":    "",
		"src/clean.tsx":   "",
		"src/clean.jsx":   "",
		"src/imported.ts": "no-restricted-imports",
		"src/layout.tsx":  "no-restricted-imports",
		"src/called.tsx":  "no-restricted-syntax",
		"app/called.ts":   "no-restricted-syntax",
		"app/called.jsx":  "no-restricted-syntax",
		"app/imported.js": "no-restricted-imports",
		"app/typed.ts":    "",
		"src/deferred.ts": "",
	})
	if _, linted := found["scripts/not-linted.ts"]; linted {
		t.Error("a TypeScript file outside the product folders was linted; before the template ESLint ignored it")
	}
	if strings.Contains(stderr, "agent-harness") {
		t.Errorf("the template warned in a project that has the parser:\n%s", stderr)
	}
}

// A JavaScript project needs nothing but ESLint. Without the parser a
// TypeScript file cannot be read, which is what the rules of the stack say.
func TestTheESLintTemplateLintsAJavaScriptProject(t *testing.T) {
	target := eslintProject(t, "eslint")
	for name, content := range map[string]string{
		"src/clean.jsx":  cleanJSX,
		"src/called.jsx": calledEffect,
		"src/typed.ts":   cleanTS,
	} {
		writeFile(t, target, name, content)
	}

	found, stderr := lint(t, target)
	expectLint(t, found, map[string]string{
		"src/clean.jsx":  "",
		"src/called.jsx": "no-restricted-syntax",
		"src/typed.ts":   "parsing error",
	})
	if strings.Contains(stderr, "agent-harness") {
		t.Errorf("the template warned in a project that never installed the parser:\n%s", stderr)
	}
}

// A parser that is installed and cannot load is said, not hidden behind the
// parsing errors that follow.
func TestTheESLintTemplateSaysWhenTheParserCannotLoad(t *testing.T) {
	target := eslintProject(t, "eslint")
	writeFile(t, target, "node_modules/@babel/eslint-parser/package.json", `{"name":"@babel/eslint-parser","version":"0.0.0","main":"index.cjs"}`)
	writeFile(t, target, "node_modules/@babel/eslint-parser/index.cjs", "require('@babel/core');\n")
	writeFile(t, target, "src/clean.jsx", cleanJSX)

	found, stderr := lint(t, target)
	expectLint(t, found, map[string]string{"src/clean.jsx": ""})
	if !strings.Contains(stderr, "agent-harness") || !strings.Contains(stderr, "@babel/core") {
		t.Errorf("the template did not say that the parser could not load:\n%s", stderr)
	}
}
