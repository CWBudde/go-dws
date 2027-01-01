package units

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/cwbudde/go-dws/internal/sourcefs"
	"github.com/cwbudde/go-dws/pkg/ident"
)

var errUnitNotFound = errors.New("unit file not found")

// FindUnit searches for a unit file by name in the given search paths.
// It tries common DWScript file extensions (.dws, .pas) and supports both
// relative and absolute paths.
//
// Search order:
//  1. Current directory (if "." is in paths)
//  2. Each specified path in order
//  3. Tries both UnitName.dws and UnitName.pas
//
// Returns:
//   - The absolute path to the unit file if found
//   - An error if the unit file cannot be found in any search path
//
// Example:
//
//	path, err := FindUnit("MyUnit", []string{".", "./lib", "/usr/share/dwscript"})
func FindUnit(name string, paths []string) (string, error) {
	return findUnitExcluding(nil, name, paths, "")
}

// findUnitExcluding retains the normal search order while skipping the source
// currently being compiled, which can share a stem with a Pascal unit.
func findUnitExcluding(roots *sourcefs.Roots, name string, paths []string, sourceFile string, extensions ...string) (string, error) {
	if len(extensions) == 0 {
		extensions = []string{".dws", ".pas"}
	}
	if roots == nil {
		sourceFile = absoluteSourcePath(sourceFile)
		paths = withDefaultPath(paths)
	}

	var attempted []string
	var searchErr error
	for _, dir := range paths {
		if dir == "" {
			continue
		}
		if roots == nil {
			abs, err := filepath.Abs(dir)
			if err != nil {
				searchErr = err
				continue
			}
			dir = abs
		}
		search := directorySearch{roots: roots, dir: dir, excluded: sourceFile}
		for _, ext := range extensions {
			filename := name + ext
			attempted = append(attempted, filepath.Join(dir, filename))
			path, err := search.match(filename)
			if path != "" {
				return path, nil
			}
			if err != nil {
				if roots != nil {
					return "", err
				}
				searchErr = err
			}
		}
	}
	if searchErr != nil {
		return "", searchErr
	}
	return "", fmt.Errorf("%w: '%s' (searched %d locations: %s)", errUnitNotFound, name, len(attempted), strings.Join(attempted[:min(5, len(attempted))], ", "))
}

// Prefer an exact name within each extension. Directory entries are sorted
// for the historical first-match rule. Restricted compilers reject ambiguous
// fallback rather than silently selecting one of two different files.
type directorySearch struct {
	roots         *sourcefs.Roots
	dir, excluded string
	entries       []os.DirEntry
}

func (s *directorySearch) match(filename string) (string, error) {
	path := filepath.Join(s.dir, filename)
	found, searchErr := unitFileExists(s.roots, path, s.excluded)
	if found {
		return path, nil
	}
	if searchErr != nil && s.roots != nil {
		return "", searchErr
	}
	if s.entries == nil {
		entries, err := s.roots.ReadDir(s.dir)
		if errors.Is(err, os.ErrNotExist) {
			return "", searchErr
		}
		if err != nil {
			return "", err
		}
		s.entries = entries
	}
	match, err := s.caseMatch(filename)
	if err != nil || match != "" {
		return match, err
	}
	return "", searchErr
}

func (s *directorySearch) caseMatch(filename string) (string, error) {
	var match string
	var searchErr error
	for _, entry := range s.entries {
		if !ident.Equal(entry.Name(), filename) {
			continue
		}
		candidate := filepath.Join(s.dir, entry.Name())
		found, err := unitFileExists(s.roots, candidate, s.excluded)
		if err != nil {
			searchErr = err
		}
		if !found {
			continue
		}
		if s.roots == nil {
			return candidate, nil
		}
		if match != "" {
			return "", fmt.Errorf("ambiguous unit filename %q", filename)
		}
		match = candidate
	}
	if searchErr != nil {
		return "", searchErr
	}
	return match, nil
}

func withDefaultPath(paths []string) []string {
	if len(paths) == 0 {
		return []string{"."}
	}
	return paths
}

func absoluteSourcePath(path string) string {
	if path == "" {
		return ""
	}
	absolute, err := filepath.Abs(path)
	if err != nil {
		return path
	}
	return absolute
}

func unitFileExists(roots *sourcefs.Roots, path, excluded string) (bool, error) {
	if path == excluded {
		return false, nil
	}
	info, err := roots.Stat(path)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return !info.IsDir(), nil
}

// dirExists checks if a path exists and is a directory.
// It is the directory-side counterpart of fileExists.
func dirExists(path string) bool {
	info, err := os.Stat(path)
	if err != nil {
		return false
	}
	return info.IsDir()
}

// min returns the minimum of two integers.
func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// FindUnitInPath searches for a unit file in a single directory path.
// This is a convenience function that calls FindUnit with a single search path.
func FindUnitInPath(name, path string) (string, error) {
	return FindUnit(name, []string{path})
}

// AddSearchPath adds a new search path to a list of search paths if it's not already present.
// The path is converted to an absolute path before adding.
func AddSearchPath(paths []string, newPath string) ([]string, error) {
	absPath, err := filepath.Abs(newPath)
	if err != nil {
		return paths, fmt.Errorf("invalid search path '%s': %w", newPath, err)
	}

	// Check if already in the list
	for _, p := range paths {
		if p == absPath {
			return paths, nil // Already present
		}
	}

	// Add to the list
	return append(paths, absPath), nil
}

// SearchPathEnvVar is the environment variable holding extra unit search paths.
// Its value is a list of directories separated by the platform list separator
// (":" on Unix, ";" on Windows), searched after the current directory and before
// the user and system library directories.
const SearchPathEnvVar = "DWSCRIPT_PATH"

// GetDefaultSearchPaths returns the default search paths for units, in order:
//
//  1. Current directory (".")
//  2. Each existing directory listed in the DWSCRIPT_PATH environment variable
//  3. The user's DWScript library directory, ~/.dwscript/lib (if it exists)
//  4. The system DWScript library directories (if they exist):
//     /usr/local/share/dwscript/lib then /usr/share/dwscript/lib on Unix,
//     %ProgramData%\dwscript\lib on Windows
//
// Every entry except "." is made absolute and de-duplicated, and is only
// included when the directory actually exists.
func GetDefaultSearchPaths() []string {
	// os.UserHomeDir fails when no home directory is configured; an empty
	// home simply skips the user library path.
	home, err := os.UserHomeDir()
	if err != nil {
		home = ""
	}

	return defaultSearchPaths(home, os.Getenv(SearchPathEnvVar), systemLibraryDirs(), dirExists)
}

// systemLibraryDirs returns the OS-specific system library directories, most
// specific first. A runtime.GOOS switch is used rather than build tags because
// the whole list is a handful of string constants: keeping it in one function
// makes the full cross-platform ordering reviewable in one place, and the
// interesting logic lives in defaultSearchPaths, which takes the list as a
// parameter and is therefore testable on every OS.
func systemLibraryDirs() []string {
	if runtime.GOOS == "windows" {
		programData := os.Getenv("ProgramData")
		if programData == "" {
			return nil
		}
		return []string{filepath.Join(programData, "dwscript", "lib")}
	}

	return []string{
		filepath.Join("/usr", "local", "share", "dwscript", "lib"),
		filepath.Join("/usr", "share", "dwscript", "lib"),
	}
}

// defaultSearchPaths builds the default search path list from explicit inputs.
// It is the testable core of GetDefaultSearchPaths: home is the user's home
// directory ("" when unknown), envPath the raw DWSCRIPT_PATH value, sysDirs the
// system library directories in priority order, and exists reports whether a
// directory is present.
func defaultSearchPaths(home, envPath string, sysDirs []string, exists func(string) bool) []string {
	paths := []string{"."}

	add := func(dir string) {
		if dir == "" || !exists(dir) {
			return
		}
		updated, err := AddSearchPath(paths, dir)
		if err != nil {
			return
		}
		paths = updated
	}

	for _, dir := range filepath.SplitList(envPath) {
		add(dir)
	}

	if home != "" {
		add(filepath.Join(home, ".dwscript", "lib"))
	}

	for _, dir := range sysDirs {
		add(dir)
	}

	return paths
}
