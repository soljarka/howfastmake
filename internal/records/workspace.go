// Package records knows the paths of a workspace and its run records, and
// scaffolds them. M1 covers the workspace itself: finding it and hfm init.
package records

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/soljarka/howfastmake/assets"
)

// Workspace paths, relative to the workspace root.
const (
	HfmDir       = ".hfm"
	SettingsPath = ".hfm/settings.yaml"
	VersionPath  = ".hfm/version"
	RunDir       = ".hfm/run"
	GitignoreRel = ".gitignore"
)

// IgnoredPaths are the .gitignore entries hfm init ensures: the runtime
// directory (spec section 4) and the default quick scratch directory
// (settings quick.scratch_dir is documented as git-ignored).
var IgnoredPaths = []string{".hfm/run/", ".hfm/scratch/"}

// FindWorkspace returns the nearest directory at or above start that contains
// .hfm/settings.yaml, or "" if there is none.
func FindWorkspace(start string) (string, error) {
	dir, err := filepath.Abs(start)
	if err != nil {
		return "", err
	}
	for {
		if fi, err := os.Stat(filepath.Join(dir, filepath.FromSlash(SettingsPath))); err == nil && !fi.IsDir() {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", nil
		}
		dir = parent
	}
}

// Action is what init did with one file.
type Action string

const (
	Created     Action = "created"
	Overwritten Action = "overwritten"
	Skipped     Action = "skipped"   // existed, left alone (no --force)
	Appended    Action = "appended"  // .gitignore entries added
	Unchanged   Action = "unchanged" // .gitignore already had the entries
)

// FileResult reports one file touched or skipped by init.
type FileResult struct {
	Path   string `json:"path"`
	Action Action `json:"action"`
}

// InitResult is the outcome of Init.
type InitResult struct {
	Root          string       `json:"root"`
	AssetsVersion string       `json:"assets_version"`
	Files         []FileResult `json:"files"`
}

// Count returns how many files had the given action.
func (r *InitResult) Count(a Action) int {
	n := 0
	for _, f := range r.Files {
		if f.Action == a {
			n++
		}
	}
	return n
}

// ExpectedFiles lists every file of spec section 4 that init creates,
// slash-separated and relative to the workspace root.
func ExpectedFiles() ([]string, error) {
	files, err := assets.WorkspaceFiles()
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(files)+1)
	for _, f := range files {
		out = append(out, f.Dest)
	}
	return append(out, VersionPath), nil
}

// Init writes every embedded asset and the version stamp into root and makes
// sure .gitignore ignores the runtime directory. An existing file is never
// overwritten unless force is set; .gitignore is only ever appended to.
func Init(root string, force bool) (*InitResult, error) {
	fi, err := os.Stat(root)
	if err != nil {
		return nil, err
	}
	if !fi.IsDir() {
		return nil, fmt.Errorf("%s is not a directory", root)
	}
	res := &InitResult{Root: root, AssetsVersion: assets.Version}

	files, err := assets.WorkspaceFiles()
	if err != nil {
		return nil, err
	}
	write := func(rel string, data []byte) error {
		a, err := writeFile(filepath.Join(root, filepath.FromSlash(rel)), data, force)
		if err != nil {
			return fmt.Errorf("%s: %w", rel, err)
		}
		res.Files = append(res.Files, FileResult{Path: rel, Action: a})
		return nil
	}
	for _, f := range files {
		data, err := assets.FS.ReadFile(f.Src)
		if err != nil {
			return nil, err
		}
		if err := write(f.Dest, data); err != nil {
			return res, err
		}
	}
	if err := write(VersionPath, []byte(assets.Version+"\n")); err != nil {
		return res, err
	}
	a, err := ensureIgnored(filepath.Join(root, GitignoreRel), IgnoredPaths)
	if err != nil {
		return res, fmt.Errorf("%s: %w", GitignoreRel, err)
	}
	res.Files = append(res.Files, FileResult{Path: GitignoreRel, Action: a})
	return res, nil
}

func writeFile(path string, data []byte, force bool) (Action, error) {
	action := Created
	if fi, err := os.Lstat(path); err == nil {
		if fi.IsDir() {
			return "", errors.New("exists and is a directory")
		}
		if !force {
			return Skipped, nil
		}
		action = Overwritten
	} else if !errors.Is(err, fs.ErrNotExist) {
		return "", err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return "", err
	}
	return action, os.WriteFile(path, data, 0o644)
}

// MissingIgnores reports which of entries are missing from the .gitignore content.
func MissingIgnores(content string, entries []string) []string {
	have := map[string]bool{}
	for _, line := range strings.Split(content, "\n") {
		l := strings.TrimSpace(line)
		have[l] = true
		have[strings.TrimPrefix(l, "/")] = true
		have[strings.TrimSuffix(strings.TrimPrefix(l, "/"), "/")+"/"] = true
	}
	var missing []string
	for _, e := range entries {
		if !have[e] {
			missing = append(missing, e)
		}
	}
	return missing
}

func ensureIgnored(path string, entries []string) (Action, error) {
	data, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return "", err
	}
	exists := err == nil
	missing := MissingIgnores(string(data), entries)
	if len(missing) == 0 {
		return Unchanged, nil
	}
	var b strings.Builder
	b.Write(data)
	if len(data) > 0 && !strings.HasSuffix(string(data), "\n") {
		b.WriteString("\n")
	}
	if len(data) > 0 {
		b.WriteString("\n")
	}
	b.WriteString("# hfm runtime\n")
	for _, m := range missing {
		b.WriteString(m + "\n")
	}
	if err := os.WriteFile(path, []byte(b.String()), 0o644); err != nil {
		return "", err
	}
	if exists {
		return Appended, nil
	}
	return Created, nil
}
