package checks

import (
	"fmt"
	"regexp"
	"strings"
)

// Settings are the values a project can change in how the checks decide.
type Settings struct {
	// ProductDirs are the directories that hold product code, relative to
	// the project root.
	ProductDirs []string
}

// DefaultSettings returns the settings of a project that configures nothing.
func DefaultSettings() Settings {
	return Settings{ProductDirs: []string{"src", "app"}}
}

var productDirName = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9._-]*(/[A-Za-z0-9_][A-Za-z0-9._-]*)*$`)

// ParseProductDirs reads a comma-separated list of product directories, such
// as "src,app,components". The list replaces the default one.
func ParseProductDirs(list string) ([]string, error) {
	var dirs []string
	for _, dir := range strings.Split(list, ",") {
		dir = strings.Trim(slashed(strings.TrimSpace(dir)), "/")
		if !productDirName.MatchString(dir) {
			return nil, fmt.Errorf("invalid product directory %q", dir)
		}
		dirs = append(dirs, dir)
	}
	return dirs, nil
}

// productDirs returns the directories as a regular expression alternation.
func (s Settings) productDirs() string {
	quoted := make([]string, len(s.ProductDirs))
	for i, dir := range s.ProductDirs {
		quoted[i] = regexp.QuoteMeta(dir)
	}
	return `(?:` + strings.Join(quoted, `|`) + `)`
}

// isProductPath returns a matcher for paths that are a product directory or
// lie inside one, at any depth of the project.
func (s Settings) isProductPath() func(string) bool {
	if len(s.ProductDirs) == 0 {
		return func(string) bool { return false }
	}
	// Case is ignored: on Windows and macOS, SRC/ and src/ are one directory.
	inside := regexp.MustCompile(`(?i)(^|/)` + s.productDirs() + `(/|$)`)
	return func(path string) bool {
		return inside.MatchString(unquoted(slashed(path)))
	}
}

// productDirList names the directories in a message: "src/, app/".
func (s Settings) productDirList() string {
	return strings.Join(s.ProductDirs, "/, ") + "/"
}
