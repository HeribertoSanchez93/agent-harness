package apply

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

const testRelease = "v1.2.3"

func environment(t *testing.T, target string) map[string]any {
	t.Helper()
	var config map[string]any
	mustUnmarshal(t, read(t, target, ".cursor", "environment.json"), &config)
	return config
}

// A cloud agent starts on a machine without harness, and the hooks deny every
// action until it is there: the environment installs it before the agent.
func TestApplyMakesTheCursorEnvironmentInstallTheHarness(t *testing.T) {
	target := t.TempDir()
	mustRun(t, target, Options{Stacks: []string{"react"}, HarnessVersion: testRelease})

	if got := environment(t, target)["install"]; got != installCommand {
		t.Errorf("install = %v, want %q", got, installCommand)
	}
	script := read(t, target, ".cursor", "install-harness.sh")
	if !strings.Contains(script, `VERSION="`+testRelease+`"`) {
		t.Error("the script does not install the version of this harness")
	}
	if strings.Contains(script, "__HARNESS_VERSION__") || strings.Contains(script, "\r") {
		t.Error("the script still has the placeholder or Windows line endings")
	}
	if info, err := os.Stat(filepath.Join(target, ".cursor", "install-harness.sh")); err != nil || (runtime.GOOS != "windows" && info.Mode().Perm()&0o111 == 0) {
		t.Errorf("the script cannot be executed: %v", err)
	}
}

func TestApplyKeepsTheEnvironmentTheProjectHas(t *testing.T) {
	target := t.TempDir()
	write(t, `{"snapshot":"snap-1","install":"pnpm install","terminals":[{"name":"dev","command":"pnpm dev"}]}`, target, ".cursor", "environment.json")

	mustRun(t, target, Options{Stacks: []string{"react"}, HarnessVersion: testRelease})
	config := environment(t, target)
	if got := config["install"]; got != installCommand+" && ( pnpm install )" {
		t.Errorf("install = %v", got)
	}
	if config["snapshot"] != "snap-1" || len(config["terminals"].([]any)) != 1 {
		t.Errorf("the other settings changed: %v", config)
	}

	// A second run adds nothing.
	before := read(t, target, ".cursor", "environment.json")
	mustRun(t, target, Options{Stacks: []string{"react"}, HarnessVersion: testRelease})
	if after := read(t, target, ".cursor", "environment.json"); after != before {
		t.Errorf("the second run changed the file:\n%s", after)
	}
}

func TestApplyRefusesAnEnvironmentItCannotExtend(t *testing.T) {
	for name, existing := range map[string]string{
		"not JSON":             `{"install":`,
		"not an object":        `["pnpm install"]`,
		"empty":                ``,
		"install is not text":  `{"install":["pnpm install"]}`,
		"install is null":      `{"install":null}`,
		"install is a comment": `{"install":"# nothing yet"}`,
		"install has lines":    `{"install":"pnpm install\npnpm build"}`,
		"text after the value": `{} {}`,
	} {
		t.Run(name, func(t *testing.T) {
			target := t.TempDir()
			write(t, existing, target, ".cursor", "environment.json")
			if err := run(t, target, Options{Stacks: []string{"react"}, HarnessVersion: testRelease}); err == nil {
				t.Fatal("apply accepted the file")
			}
			if got := read(t, target, ".cursor", "environment.json"); got != existing {
				t.Errorf("the file changed: %q", got)
			}
			if exists(target, "AGENTS.md") || exists(target, ".cursor", "hooks.json") {
				t.Error("apply wrote before refusing")
			}
		})
	}
}

// What the project had must not hide a failed installation of the harness,
// and only the command apply writes counts as already there.
func TestApplyPutsTheHarnessBeforeAnyInstallCommand(t *testing.T) {
	for existing, want := range map[string]string{
		"":                                     installCommand,
		"   ":                                  installCommand,
		"pnpm install || true":                 installCommand + " && ( pnpm install || true )",
		"a; b":                                 installCommand + " && ( a; b )",
		"rm -f .cursor/install-harness.sh.bak": installCommand + " && ( rm -f .cursor/install-harness.sh.bak )",
		installCommand:                         installCommand,
		installCommand + " && ( pnpm i )":      installCommand + " && ( pnpm i )",
	} {
		target := t.TempDir()
		data, _ := json.Marshal(map[string]string{"install": existing})
		write(t, string(data), target, ".cursor", "environment.json")
		mustRun(t, target, Options{Stacks: []string{"node"}, HarnessVersion: testRelease})
		if got := environment(t, target)["install"]; got != want {
			t.Errorf("install %q became %v, want %q", existing, got, want)
		}
		if want != installCommand {
			check := exec.Command("bash", "-n", "-c", want)
			if out, err := check.CombinedOutput(); err != nil {
				t.Errorf("%q is not a command a shell accepts: %s", want, out)
			}
		}
	}
}

// A harness built from source has no release to download: nothing is
// written, and apply says so.
func TestApplyWithoutAReleasedVersionWritesNoEnvironment(t *testing.T) {
	target := t.TempDir()
	var out bytes.Buffer
	if err := Run(repo, Options{Stacks: []string{"react"}, Target: target}, &out); err != nil {
		t.Fatal(err)
	}
	if exists(target, ".cursor", "environment.json") || exists(target, ".cursor", "install-harness.sh") {
		t.Error("apply wrote an environment without a version to install")
	}
	if !strings.Contains(out.String(), "environment.json") {
		t.Errorf("apply does not say the environment was left out:\n%s", out.String())
	}
}

func TestOnlyCursorGetsAnEnvironment(t *testing.T) {
	target := t.TempDir()
	var out bytes.Buffer
	opts := Options{Stacks: []string{"react"}, Target: target, Harnesses: []string{"claude-code", "gemini"}, HarnessVersion: testRelease}
	if err := Run(repo, opts, &out); err != nil {
		t.Fatal(err)
	}
	if exists(target, ".cursor") {
		t.Error("apply wrote .cursor for other harnesses")
	}
	// The version was asked for and installs nothing: apply says so.
	if !strings.Contains(out.String(), "harness "+testRelease+" is not installed on new machines") {
		t.Errorf("apply does not say the version was not used:\n%s", out.String())
	}

	out.Reset()
	opts.Target, opts.Harnesses = t.TempDir(), []string{"cursor", "gemini"}
	if err := Run(repo, opts, &out); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out.String(), "is not installed on new machines") {
		t.Errorf("apply says the version was not used although cursor was chosen:\n%s", out.String())
	}
}

// The version ends up inside a shell script and a URL.
func TestApplyRefusesAVersionThatIsNotARelease(t *testing.T) {
	for _, version := range []string{"1.2.3", "v1.2", "latest", "v01.2.3", "v1.2.3-rc1", `v1.2.3"; rm -rf /; "`, "v1.2.3\n", "../v1.2.3"} {
		target := t.TempDir()
		if err := run(t, target, Options{Stacks: []string{"react"}, HarnessVersion: version}); err == nil {
			t.Errorf("version %q was accepted", version)
		}
		if exists(target, "AGENTS.md") {
			t.Errorf("version %q: apply wrote before refusing", version)
		}
	}
}

// The script runs with a curl that serves a local release, so the test
// needs no network: it installs a binary whose checksum matches and nothing
// when it does not.
func TestTheInstallScriptVerifiesWhatItDownloads(t *testing.T) {
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("bash is not installed")
	}
	if _, err := exec.LookPath("sha256sum"); err != nil {
		if _, err := exec.LookPath("shasum"); err != nil {
			t.Skip("no sha256sum or shasum")
		}
	}

	tests := []struct {
		name      string
		pinned    string // .cursor/harness-checksums.txt; "" leaves it out
		release   string // checksums.txt of the release
		installed bool
		// present is a harness already installed, with the version it prints.
		present string
	}{
		{"checksum of the release matches", "", "GOOD", true, ""},
		{"checksum of the release differs", "", "BAD", false, ""},
		{"release has no checksum for the binary", "", "NONE", false, ""},
		{"pinned checksum matches", "GOOD", "BAD", true, ""},
		{"pinned checksum differs although the release matches", "BAD", "GOOD", false, ""},
		{"checksums file saved on Windows", "GOOD-CRLF", "BAD", true, ""},
		{"an older harness is replaced", "", "GOOD", true, "v0.0.1"},
		// The release cannot be downloaded (DOWN), and it is not needed.
		{"the same version is already installed", "", "DOWN", true, testRelease},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			project, home, bin, served := t.TempDir(), t.TempDir(), t.TempDir(), t.TempDir()
			mustRun(t, project, Options{Stacks: []string{"node"}, Harnesses: []string{"cursor"}, HarnessVersion: testRelease})

			binary := "#!/bin/sh\necho " + testRelease + "\n"
			write(t, binary, served, "harness-linux-amd64")
			sums := map[string]string{
				"GOOD": sha256Hex(binary) + "  harness-linux-amd64\n",
				"BAD":  strings.Repeat("0", 64) + "  harness-linux-amd64\n",
				"NONE": strings.Repeat("0", 64) + "  harness-linux-arm64\n",
			}
			sums["GOOD-CRLF"] = strings.ReplaceAll(sums["GOOD"], "\n", "\r\n")
			if tt.release == "DOWN" {
				if err := os.Remove(filepath.Join(served, "harness-linux-amd64")); err != nil {
					t.Fatal(err)
				}
			} else {
				write(t, sums[tt.release], served, "checksums.txt")
			}
			if tt.pinned != "" {
				write(t, sums[tt.pinned], project, ".cursor", "harness-checksums.txt")
			}
			// Stand-ins for the machine: a Linux amd64 whose curl copies from
			// the served folder the last part of the URL it is asked for.
			stub := func(name, body string) {
				path := filepath.Join(bin, name)
				if err := os.WriteFile(path, []byte("#!/usr/bin/env bash\n"+body+"\n"), 0o755); err != nil {
					t.Fatal(err)
				}
			}
			stub("uname", `if [ "$1" = -s ]; then echo Linux; else echo x86_64; fi`)
			stub("curl", `out=; url=
while [ $# -gt 0 ]; do case "$1" in --output) out="$2"; shift ;; https://*) url="$1" ;; esac; shift; done
case "$url" in https://github.com/HeribertoSanchez93/agent-harness/releases/download/`+testRelease+`/*) ;; *) echo "unexpected url $url" >&2; exit 22 ;; esac
cp "$SERVED/${url##*/}" "$out"`)

			cmd := exec.Command(bash, ".cursor/install-harness.sh")
			cmd.Dir = project
			local := filepath.Join(home, "bin")
			if tt.present != "" {
				write(t, "#!/bin/sh\necho "+tt.present+"\n", local, "harness")
				if err := os.Chmod(filepath.Join(local, "harness"), 0o755); err != nil {
					t.Fatal(err)
				}
			}
			cmd.Env = append(os.Environ(),
				"HOME="+filepath.ToSlash(home),
				"SERVED="+filepath.ToSlash(served),
				// Never the directories of the machine that runs the test.
				"HARNESS_INSTALL_DIR="+filepath.ToSlash(local),
				"PATH="+bin+string(os.PathListSeparator)+local+string(os.PathListSeparator)+os.Getenv("PATH"),
			)
			out, err := cmd.CombinedOutput()

			got, statErr := os.ReadFile(filepath.Join(local, "harness"))
			installed := statErr == nil
			if tt.present != "" && tt.present != testRelease {
				installed = string(got) == binary // the older one is gone
			}
			if leftover, _ := filepath.Glob(filepath.Join(local, ".harness*")); len(leftover) > 0 {
				t.Errorf("the script left %v behind", leftover)
			}
			if installed != tt.installed || (err == nil) != tt.installed {
				t.Fatalf("installed = %v, err = %v, want installed = %v\n%s", installed, err, tt.installed, out)
			}
		})
	}
}

func TestTheEnvironmentFileIsValidJSONWithTwoSpaces(t *testing.T) {
	target := t.TempDir()
	mustRun(t, target, Options{Stacks: []string{"node"}, HarnessVersion: testRelease})
	data := read(t, target, ".cursor", "environment.json")
	if !json.Valid([]byte(data)) || !strings.HasPrefix(data, "{\n  \"install\"") {
		t.Errorf("unexpected file:\n%s", data)
	}
}

func sha256Hex(text string) string {
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:])
}

// checksumsOf is a checksums.txt as the release publishes it, with one hash
// for every binary, all made of the given digit.
func checksumsOf(digit string) string {
	var lines strings.Builder
	for _, asset := range []string{"harness-darwin-amd64", "harness-darwin-arm64", "harness-linux-amd64", "harness-linux-arm64", "harness-windows-amd64.exe"} {
		lines.WriteString(strings.Repeat(digit, 64) + "  " + asset + "\n")
	}
	return lines.String()
}

// checksumsFile writes a checksums.txt outside the project and returns it.
func checksumsFile(t *testing.T, content string) string {
	t.Helper()
	file := filepath.Join(t.TempDir(), "checksums.txt")
	write(t, content, file)
	return file
}

// The project pins the binaries of one version. A script that downloads
// another version and compares it with those checksums installs nothing, and
// on a new machine the hooks then deny everything.
func TestApplyRefusesANewVersionUnderTheChecksumsOfAnother(t *testing.T) {
	target := t.TempDir()
	mustRun(t, target, Options{Stacks: []string{"react"}, HarnessVersion: testRelease})
	write(t, checksumsOf("a"), target, filepath.FromSlash(pinnedChecksums))
	script, hooks := read(t, target, ".cursor", "install-harness.sh"), read(t, target, ".cursor", "hooks.json")
	if err := os.Remove(filepath.Join(target, "AGENTS.md")); err != nil {
		t.Fatal(err)
	}

	err := run(t, target, Options{Stacks: []string{"react"}, HarnessVersion: "v1.3.0"})
	if err == nil {
		t.Fatal("apply changed the version and left the checksums of the other")
	}
	for _, want := range []string{"--harness-checksums", testRelease, "v1.3.0"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("the error does not name %q: %v", want, err)
		}
	}
	if read(t, target, ".cursor", "install-harness.sh") != script || read(t, target, ".cursor", "hooks.json") != hooks {
		t.Error("apply rewrote the script or the hooks before refusing")
	}
	if exists(target, "AGENTS.md") {
		t.Error("apply wrote the rules before refusing")
	}
	if got := read(t, target, filepath.FromSlash(pinnedChecksums)); got != checksumsOf("a") {
		t.Error("the pinned checksums changed")
	}
}

func TestApplyReplacesThePinnedChecksumsWithTheOnesItIsGiven(t *testing.T) {
	target := t.TempDir()
	mustRun(t, target, Options{Stacks: []string{"react"}, HarnessVersion: testRelease})
	write(t, checksumsOf("a"), target, filepath.FromSlash(pinnedChecksums))

	// A file saved on Windows is written with the line endings of the script.
	given := checksumsFile(t, strings.ReplaceAll(checksumsOf("b"), "\n", "\r\n"))
	mustRun(t, target, Options{Stacks: []string{"react"}, HarnessVersion: "v1.3.0", HarnessChecksums: given})

	if got := read(t, target, filepath.FromSlash(pinnedChecksums)); got != checksumsOf("b") {
		t.Errorf("pinned checksums = %q", got)
	}
	if !strings.Contains(read(t, target, ".cursor", "install-harness.sh"), `VERSION="v1.3.0"`) {
		t.Error("the script does not install the new version")
	}
}

// Pinning is also how a project starts: the option writes the file.
func TestApplyPinsTheChecksumsOfAProjectThatHadNone(t *testing.T) {
	target := t.TempDir()
	mustRun(t, target, Options{Stacks: []string{"react"}, HarnessVersion: testRelease, HarnessChecksums: checksumsFile(t, checksumsOf("c"))})
	if got := read(t, target, filepath.FromSlash(pinnedChecksums)); got != checksumsOf("c") {
		t.Errorf("pinned checksums = %q", got)
	}
}

func TestApplyKeepsThePinnedChecksumsOfTheSameVersion(t *testing.T) {
	target := t.TempDir()
	mustRun(t, target, Options{Stacks: []string{"react"}, HarnessVersion: testRelease})
	write(t, checksumsOf("a"), target, filepath.FromSlash(pinnedChecksums))

	mustRun(t, target, Options{Stacks: []string{"react"}, HarnessVersion: testRelease})
	if got := read(t, target, filepath.FromSlash(pinnedChecksums)); got != checksumsOf("a") {
		t.Error("the pinned checksums changed")
	}
	// A build that is not a release downloads nothing and changes nothing.
	mustRun(t, target, Options{Stacks: []string{"react"}})
	if got := read(t, target, filepath.FromSlash(pinnedChecksums)); got != checksumsOf("a") {
		t.Error("a build without a version changed the pinned checksums")
	}
}

// Checksums pinned before the script exists belong to no known version.
func TestApplyRefusesPinnedChecksumsOfAnUnknownVersion(t *testing.T) {
	target := t.TempDir()
	write(t, checksumsOf("a"), target, filepath.FromSlash(pinnedChecksums))
	if err := run(t, target, Options{Stacks: []string{"react"}, HarnessVersion: testRelease}); err == nil || !strings.Contains(err.Error(), "--harness-checksums") {
		t.Errorf("err = %v, want one that asks for the checksums", err)
	}
	if exists(target, "AGENTS.md") {
		t.Error("apply wrote before refusing")
	}
}

func TestApplyRefusesChecksumsItCannotUse(t *testing.T) {
	missingAsset := strings.Join(strings.Split(checksumsOf("a"), "\n")[1:], "\n")
	for name, content := range map[string]string{
		"empty":                "",
		"not checksums":        "hello\n",
		"a short hash":         strings.Replace(checksumsOf("a"), strings.Repeat("a", 64), strings.Repeat("a", 63), 1),
		"a hash that is not":   strings.Replace(checksumsOf("a"), strings.Repeat("a", 64), strings.Repeat("z", 64), 1),
		"a binary is missing":  missingAsset,
		"a line with one word": checksumsOf("a") + strings.Repeat("a", 64) + "\n",
		"a binary named twice": checksumsOf("a") + strings.Repeat("b", 64) + "  harness-linux-amd64\n",
	} {
		t.Run(name, func(t *testing.T) {
			target := t.TempDir()
			err := run(t, target, Options{Stacks: []string{"react"}, HarnessVersion: testRelease, HarnessChecksums: checksumsFile(t, content)})
			if err == nil {
				t.Fatal("apply accepted the file")
			}
			if exists(target, "AGENTS.md") || exists(target, ".cursor") {
				t.Error("apply wrote before refusing")
			}
		})
	}

	target := t.TempDir()
	if err := run(t, target, Options{Stacks: []string{"react"}, HarnessVersion: testRelease, HarnessChecksums: filepath.Join(t.TempDir(), "none.txt")}); err == nil || exists(target, "AGENTS.md") {
		t.Errorf("a file that is not there: err = %v", err)
	}
}

// The checksums are of a release and only the environment of Cursor uses
// them: given anywhere else they would be dropped without a word.
func TestApplyRefusesChecksumsNothingWouldUse(t *testing.T) {
	given := checksumsFile(t, checksumsOf("a"))
	for name, opts := range map[string]Options{
		"no version": {Stacks: []string{"react"}, HarnessChecksums: given},
		"no cursor":  {Stacks: []string{"react"}, Harnesses: []string{"claude-code"}, HarnessVersion: testRelease, HarnessChecksums: given},
	} {
		target := t.TempDir()
		if err := run(t, target, opts); err == nil || !strings.Contains(err.Error(), "--harness-checksums") {
			t.Errorf("%s: err = %v", name, err)
		}
		if exists(target, "AGENTS.md") {
			t.Errorf("%s: apply wrote before refusing", name)
		}
	}
}

// The checksums the project already pins, given back for another version,
// would leave exactly the script and the checksums that do not match.
func TestApplyRefusesTheOldChecksumsForANewVersion(t *testing.T) {
	target := t.TempDir()
	mustRun(t, target, Options{Stacks: []string{"react"}, HarnessVersion: testRelease})
	write(t, checksumsOf("a"), target, filepath.FromSlash(pinnedChecksums))
	script := read(t, target, ".cursor", "install-harness.sh")

	for name, given := range map[string]string{
		"the pinned file itself": filepath.Join(target, filepath.FromSlash(pinnedChecksums)),
		"a copy of it":           checksumsFile(t, strings.ReplaceAll(checksumsOf("a"), "\n", "\r\n")),
	} {
		err := run(t, target, Options{Stacks: []string{"react"}, HarnessVersion: "v1.3.0", HarnessChecksums: given})
		if err == nil || !strings.Contains(err.Error(), testRelease) {
			t.Errorf("%s: err = %v, want a refusal that names %s", name, err, testRelease)
		}
		if read(t, target, ".cursor", "install-harness.sh") != script {
			t.Fatalf("%s: the script changed", name)
		}
	}
	// For the version they are of, the same checksums are just pinned again.
	mustRun(t, target, Options{Stacks: []string{"react"}, HarnessVersion: testRelease, HarnessChecksums: checksumsFile(t, checksumsOf("a"))})
}

// The script and the checksums change together. When the checksums cannot be
// written the script goes back, so a failed update never leaves the script of
// one version over the checksums of another, which nothing would notice
// until a machine installs nothing.
func TestAFailedUpdateLeavesTheScriptAndTheChecksumsTogether(t *testing.T) {
	failChecksums := func(t *testing.T) {
		t.Helper()
		real := rename
		rename = func(from, to string) error {
			if filepath.Base(to) == filepath.Base(pinnedChecksums) {
				return errors.New("the disk is full")
			}
			return real(from, to)
		}
		t.Cleanup(func() { rename = real })
	}

	t.Run("an update", func(t *testing.T) {
		target := t.TempDir()
		mustRun(t, target, Options{Stacks: []string{"react"}, HarnessVersion: testRelease})
		write(t, checksumsOf("a"), target, filepath.FromSlash(pinnedChecksums))
		script := read(t, target, ".cursor", "install-harness.sh")

		failChecksums(t)
		err := run(t, target, Options{Stacks: []string{"react"}, HarnessVersion: "v1.3.0", HarnessChecksums: checksumsFile(t, checksumsOf("b"))})
		if err == nil || !strings.Contains(err.Error(), "the disk is full") {
			t.Fatalf("err = %v, want the failed write", err)
		}
		if read(t, target, ".cursor", "install-harness.sh") != script {
			t.Error("the script names the new version and its checksums were not written")
		}
		if got := read(t, target, filepath.FromSlash(pinnedChecksums)); got != checksumsOf("a") {
			t.Error("the pinned checksums changed")
		}
	})

	t.Run("a first install", func(t *testing.T) {
		target := t.TempDir()
		failChecksums(t)
		if err := run(t, target, Options{Stacks: []string{"react"}, HarnessVersion: testRelease, HarnessChecksums: checksumsFile(t, checksumsOf("a"))}); err == nil {
			t.Fatal("apply did not report the failed write")
		}
		if exists(target, ".cursor", "install-harness.sh") {
			t.Error("a script was left without the checksums the project asked to pin")
		}
	})
}
