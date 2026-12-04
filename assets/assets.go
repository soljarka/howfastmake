// Package assets holds the files hfm init writes into a workspace: settings,
// briefs, agent specs, the conductor skill, scripts, schemas and the mod.
package assets

import (
	"embed"
	"io/fs"
	"path"
	"sort"
	"strings"
)

// Version is the asset version stamped into .hfm/version. Bump it whenever a
// shipped asset changes, so doctor can report workspaces with older assets.
const Version = "0.1.0"

//go:embed settings.yaml briefs agents skill scripts schemas mod
var FS embed.FS

// Roles of spec section 6, in flow order. Every role has a brief and an agent spec.
var Roles = []string{
	"conductor", "spec", "designer", "planner", "implementer", "pair",
	"reviewer", "documenter", "publisher", "observer", "quick",
}

// RepoRoles are the roles that run in a code repository (spec section 4.1).
var RepoRoles = []string{"implementer", "pair", "reviewer", "documenter", "publisher", "quick"}

// File is one embedded asset and where it goes, relative to the workspace root.
type File struct {
	Src  string // path in FS
	Dest string // slash-separated path in the workspace
}

// destPrefix maps a top-level asset directory to its place in the workspace.
var destPrefix = map[string]string{
	"briefs":  ".hfm/briefs",
	"agents":  ".claude/agents",
	"skill":   ".claude/skills/hfm",
	"scripts": ".hfm/scripts",
	"schemas": ".hfm/schemas",
	"mod":     ".hfm/mod",
}

// WorkspaceFiles lists every asset hfm init writes, sorted by destination.
func WorkspaceFiles() ([]File, error) {
	files := []File{{Src: "settings.yaml", Dest: ".hfm/settings.yaml"}}
	err := fs.WalkDir(FS, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || p == "settings.yaml" {
			return err
		}
		top, rest, _ := strings.Cut(p, "/")
		prefix, ok := destPrefix[top]
		if !ok {
			return nil
		}
		files = append(files, File{Src: p, Dest: path.Join(prefix, rest)})
		return nil
	})
	sort.Slice(files, func(i, j int) bool { return files[i].Dest < files[j].Dest })
	return files, err
}
