package apply

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// rename puts a finished file in its place; a test makes it fail.
var rename = os.Rename

// writeFile is the only way apply writes into a project.
//
// The file is written whole under another name and then renamed, so a write
// that fails leaves what was there. A file with other hard links is the
// exception: renaming would leave the other names with the old text, so it
// is written where it is.
//
// A file that exists keeps its permissions, unless the harness owns it
// (force), and one that cannot be written is not replaced. A destination
// that a link takes out of the project is refused.
func writeFile(target, dest string, data []byte, mode os.FileMode, force bool) error {
	real, err := resolve(target, dest)
	if err != nil {
		return err
	}
	shared := false
	if info, err := os.Stat(real); err == nil {
		if info.IsDir() {
			return fmt.Errorf("%s is a directory", dest)
		}
		if info.Mode().Perm()&0o200 == 0 {
			return fmt.Errorf("%s is read-only; apply does not replace it", dest)
		}
		if !force {
			mode = info.Mode().Perm()
		}
		shared = hardLinks(real, info) > 1
	} else if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if shared {
		if err := os.WriteFile(real, data, mode); err != nil {
			return err
		}
		return os.Chmod(real, mode)
	}

	if err := os.MkdirAll(filepath.Dir(real), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(real), ".harness-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name()) // nothing to remove once it is renamed

	_, err = tmp.Write(data)
	if err == nil {
		err = tmp.Sync()
	}
	if closeErr := tmp.Close(); err == nil {
		err = closeErr
	}
	if err == nil {
		err = os.Chmod(tmp.Name(), mode)
	}
	if err == nil {
		err = rename(tmp.Name(), real)
	}
	return err
}

// resolve returns where a write to dest lands once every link on the way is
// followed, so a link inside the project keeps working and is not replaced.
// It refuses a place outside the project and a link that leads nowhere.
func resolve(target, dest string) (string, error) {
	// Links resolve to full paths, so both ends are compared as full paths.
	target, err := filepath.Abs(target)
	if err != nil {
		return "", err
	}
	if dest, err = filepath.Abs(dest); err != nil {
		return "", err
	}
	root, err := filepath.EvalSymlinks(target)
	if err != nil {
		return "", err
	}
	// Only what exists can be a link: follow the deepest part that does.
	existing, rest := dest, ""
	for {
		_, err := os.Lstat(existing)
		if err == nil {
			break
		}
		if !errors.Is(err, fs.ErrNotExist) {
			return "", err
		}
		parent := filepath.Dir(existing)
		if parent == existing {
			return "", fmt.Errorf("%s: no part of the path exists", dest)
		}
		rest = filepath.Join(filepath.Base(existing), rest)
		existing = parent
	}
	followed, err := filepath.EvalSymlinks(existing)
	if err != nil {
		return "", fmt.Errorf("%s is a link apply cannot follow (%v); remove it and run apply again", existing, err)
	}
	real := filepath.Join(followed, rest)
	inside, err := filepath.Rel(root, real)
	if err != nil || inside == ".." || strings.HasPrefix(inside, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("%s is a link that leaves the project (to %s); apply does not write through it", dest, real)
	}
	return real, nil
}
