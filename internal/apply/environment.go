package apply

import (
	"bytes"
	_ "embed"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// A cloud agent of Cursor starts on a new machine, where harness is not
// installed, and its hooks deny every action until it is: the agent cannot
// even run the command that would install it. The environment of the project
// installs it while the machine is built, before the agent and its hooks.
const (
	environmentFile = ".cursor/environment.json"
	installScript   = ".cursor/install-harness.sh"
	installCommand  = "bash " + installScript
	// pinnedChecksums is the checksums.txt of one release, kept in the
	// project: the script checks what it downloads against it.
	pinnedChecksums = ".cursor/harness-checksums.txt"
)

//go:embed install-harness.sh
var installScriptTemplate []byte

// releaseVersion is a tag the release workflow publishes binaries for. The
// version is written into a shell script and a URL, so nothing else passes.
var releaseVersion = regexp.MustCompile(`^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$`)

func validRelease(version string) error {
	if version != "" && !releaseVersion.MatchString(version) {
		return fmt.Errorf("harness version %q is not a release (vX.Y.Z)", version)
	}
	return nil
}

// planEnvironment makes the environment of the project install the given
// release of harness. Without a release there is nothing to download, and
// it plans nothing. checksumsFile, when given, is the checksums.txt of that
// release, which the project pins.
func planEnvironment(target, release, checksumsFile string) (func() error, error) {
	if release == "" {
		return func() error { return nil }, nil
	}
	if err := validRelease(release); err != nil {
		return nil, err
	}
	checksums, err := planChecksums(target, release, checksumsFile)
	if err != nil {
		return nil, err
	}
	file := filepath.Join(target, filepath.FromSlash(environmentFile))
	config := object{}
	data, err := os.ReadFile(file)
	switch {
	case errors.Is(err, fs.ErrNotExist):
	case err != nil:
		return nil, err
	case len(bytes.TrimSpace(data)) == 0:
		return nil, fmt.Errorf("%s is empty; write {} in it or remove it and run apply again", file)
	default:
		if err := strictJSON(data, &config); err != nil || config == nil {
			return nil, fmt.Errorf("%s is not a JSON object apply can extend (%v); fix it or move it away and run apply again", file, err)
		}
	}

	install, isText := config["install"].(string)
	_, present := config["install"]
	switch own := strings.TrimSpace(install); {
	case present && !isText:
		return nil, fmt.Errorf("%s: \"install\" is not a command apply can extend", file)
	case own == "":
		config["install"] = installCommand
	case own == installCommand || strings.HasPrefix(own, installCommand+" && ("):
		// Already there, as apply writes it.
	case strings.ContainsAny(own, "\n\r") || strings.HasPrefix(own, "#"):
		return nil, fmt.Errorf("%s: apply cannot put the harness before this \"install\"; start it with %q yourself and run apply again", file, installCommand+" && ( ... )")
	default:
		// The harness goes first, and what the project had runs only if it
		// was installed. The parentheses keep a "||" or a ";" of that
		// command from hiding a failed installation.
		config["install"] = installCommand + " && ( " + own + " )"
	}

	script := bytes.ReplaceAll(unixLines(installScriptTemplate), []byte("__HARNESS_VERSION__"), []byte(release))
	scriptFile := filepath.Join(target, filepath.FromSlash(installScript))
	return func() error {
		if err := writeJSON(target, file, config); err != nil {
			return err
		}
		if checksums == nil {
			return writeFile(target, scriptFile, script, 0o755, true)
		}
		// The script and the checksums must change together, and two files
		// cannot be written at once: if the checksums cannot be written the
		// script goes back to what it was, so a failed update never leaves
		// one version in the script and the checksums of another.
		before, readErr := os.ReadFile(scriptFile)
		if readErr != nil && !errors.Is(readErr, fs.ErrNotExist) {
			return readErr
		}
		if err := writeFile(target, scriptFile, script, 0o755, true); err != nil {
			return err
		}
		err := writeFile(target, filepath.Join(target, filepath.FromSlash(pinnedChecksums)), checksums, 0o644, false)
		if err == nil {
			return nil
		}
		restore := os.Remove(scriptFile)
		if readErr == nil {
			restore = writeFile(target, scriptFile, before, 0o755, true)
		}
		if restore != nil {
			return fmt.Errorf("%v; and %s could not be put back (%v): it names harness %s, whose checksums were not written", err, installScript, restore, release)
		}
		return err
	}, nil
}

// planChecksums returns the checksums to pin for the release, or nil to
// leave the project as it is.
//
// A project that pins the checksums of one release cannot move to another
// with the same file: the script would download the new binary, compare it
// with the old checksums and install nothing. Nobody but apply can write the
// file, because an agent may not edit .cursor/, so apply refuses to change
// the version until it is given the checksums that go with it.
func planChecksums(target, release, checksumsFile string) ([]byte, error) {
	pinned := filepath.Join(target, filepath.FromSlash(pinnedChecksums))
	had, installed := "a version apply cannot tell", ""
	script, err := os.ReadFile(filepath.Join(target, filepath.FromSlash(installScript)))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	if version := scriptVersion.FindSubmatch(script); version != nil && len(version[1]) > 0 {
		installed = string(version[1])
		had = "harness " + installed
	}
	if checksumsFile != "" {
		given, err := readChecksums(checksumsFile)
		if err != nil {
			return nil, err
		}
		// The file the project already pins, handed back for another
		// version, is the very mismatch this option exists to prevent.
		if old, err := os.ReadFile(pinned); err == nil && installed != "" && installed != release && bytes.Equal(unixLines(old), given) {
			return nil, fmt.Errorf("--harness-checksums: %s holds the checksums the project already pins, of %s, and not those of %s", checksumsFile, had, release)
		}
		return given, nil
	}
	if _, err := os.Lstat(pinned); errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	if installed == release {
		return nil, nil
	}
	return nil, fmt.Errorf("%s pins the binaries of %s and this would install %s: pass --harness-checksums <the checksums.txt of %s>, or remove that file to stop pinning them", pinnedChecksums, had, release, release)
}

// scriptVersion finds the release an installed script downloads.
var scriptVersion = regexp.MustCompile(`(?m)^VERSION="([^"\r\n]*)"\r?$`)

// checksumLine is a line of sha256sum: the hash and the name of the file.
var checksumLine = regexp.MustCompile(`^[0-9a-f]{64}[ \t]+\*?(\S+)$`)

// downloadedBinaries are the ones the script may download: every one needs
// a checksum, or the machine that asks for it installs nothing.
var downloadedBinaries = []string{"harness-darwin-amd64", "harness-darwin-arm64", "harness-linux-amd64", "harness-linux-arm64"}

// readChecksums reads a checksums.txt and returns it with Unix line endings.
// It only checks the shape: nothing in the file says which release it is of.
func readChecksums(file string) ([]byte, error) {
	data, err := os.ReadFile(file)
	if err != nil {
		return nil, fmt.Errorf("--harness-checksums: %v", err)
	}
	named := map[string]bool{}
	var kept []string
	for _, line := range strings.Split(string(unixLines(data)), "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		entry := checksumLine.FindStringSubmatch(line)
		if entry == nil {
			return nil, fmt.Errorf("--harness-checksums: %s is not a checksums.txt: %q is not a SHA-256 and a file name", file, line)
		}
		if named[entry[1]] {
			return nil, fmt.Errorf("--harness-checksums: %s names %s twice", file, entry[1])
		}
		named[entry[1]] = true
		kept = append(kept, line)
	}
	for _, binary := range downloadedBinaries {
		if !named[binary] {
			return nil, fmt.Errorf("--harness-checksums: %s has no checksum for %s", file, binary)
		}
	}
	return []byte(strings.Join(kept, "\n") + "\n"), nil
}
