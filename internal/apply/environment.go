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
// it plans nothing.
func planEnvironment(target, release string) (func() error, error) {
	if release == "" {
		return func() error { return nil }, nil
	}
	if err := validRelease(release); err != nil {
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
	return func() error {
		if err := writeJSON(target, file, config); err != nil {
			return err
		}
		return writeFile(target, filepath.Join(target, filepath.FromSlash(installScript)), script, 0o755, true)
	}, nil
}
