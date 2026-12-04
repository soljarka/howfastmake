// Package doctor checks the prerequisites of spec section 2. Tool lookup and
// version commands are injected through Env so tests do not depend on the machine.
package doctor

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/soljarka/howfastmake/assets"
	"github.com/soljarka/howfastmake/internal/config"
	"github.com/soljarka/howfastmake/internal/hc"
	"github.com/soljarka/howfastmake/internal/records"
)

// Status of one check.
type Status string

const (
	OK    Status = "ok"
	Warn  Status = "warn"
	Error Status = "error"
)

// Check is one line of the doctor report.
type Check struct {
	Name   string `json:"name"`
	Status Status `json:"status"`
	Detail string `json:"detail"`
}

// Report is the full doctor result.
type Report struct {
	Workspace string  `json:"workspace"`
	Checks    []Check `json:"checks"`
	OK        bool    `json:"ok"` // no check has status error
}

// Counts returns the number of checks per status.
func (r *Report) Counts() (ok, warn, errs int) {
	for _, c := range r.Checks {
		switch c.Status {
		case OK:
			ok++
		case Warn:
			warn++
		case Error:
			errs++
		}
	}
	return
}

// Env is everything doctor needs from the outside world.
type Env struct {
	// Workspace is the directory holding .hfm/, or the directory hfm was run
	// in when no workspace was found.
	Workspace string
	// LookPath finds an executable, like exec.LookPath.
	LookPath func(name string) (string, error)
	// Output runs a command and returns its combined output.
	Output func(name string, args ...string) (string, error)
}

// SystemEnv returns an Env backed by the real PATH and processes.
func SystemEnv(workspace string) Env {
	return Env{
		Workspace: workspace,
		LookPath:  exec.LookPath,
		Output: func(name string, args ...string) (string, error) {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			out, err := exec.CommandContext(ctx, name, args...).CombinedOutput()
			return string(out), err
		},
	}
}

// MinPython is the oldest python3 the scripts support.
var MinPython = []int{3, 10}

// Run performs every check.
func Run(env Env) *Report {
	r := &Report{Workspace: env.Workspace}
	add := func(name string, st Status, format string, args ...any) {
		r.Checks = append(r.Checks, Check{Name: name, Status: st, Detail: fmt.Sprintf(format, args...)})
	}

	settings := checkWorkspace(env, add)

	checkVersioned(env, add, "hc", "herdr-core CLI", []string{"--version"}, hc.MinVersion)
	checkVersioned(env, add, "claude", "Claude Code", []string{"--version"}, "")
	checkVersioned(env, add, "python3", "scripts", []string{"--version"}, hc.FormatVersion(MinPython))
	checkVersioned(env, add, "git", "", []string{"--version"}, "")

	if _, err := env.LookPath("gh"); err != nil {
		add("gh", Warn, "not found; needed only to publish pull requests")
	} else {
		add("gh", OK, "found")
	}

	for _, nl := range settings.Review.Lanes.ByName() {
		lane := nl.Lane
		if !lane.External {
			continue
		}
		name := "lane " + nl.Name
		switch {
		case !lane.Enabled:
			add(name, OK, "lane disabled, command not needed")
		case len(lane.Command) == 0:
			add(name, Error, "lane enabled but has no command")
		default:
			bin := lane.Command[0]
			if _, err := env.LookPath(bin); err == nil {
				add(name, OK, "%s found", bin)
			} else if lane.Optional {
				add(name, Warn, "%s not found; the lane is optional and will be skipped", bin)
			} else {
				add(name, Error, "%s not found and the lane is enabled and not optional", bin)
			}
		}
	}

	checkWiki(env, add, settings)
	checkRepos(env, add, settings)

	_, _, errs := r.Counts()
	r.OK = errs == 0
	return r
}

type addFunc func(name string, st Status, format string, args ...any)

// checkWorkspace validates settings and the files of spec section 4. It
// returns the settings to use for the other checks (defaults when absent or invalid).
func checkWorkspace(env Env, add addFunc) *config.Settings {
	root := env.Workspace
	settingsPath := filepath.Join(root, filepath.FromSlash(records.SettingsPath))
	s, warns, err := config.LoadFile(settingsPath)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		add("workspace", Warn, "%s has no %s; run hfm init (checking tools with default settings)", root, records.SettingsPath)
		return config.Defaults()
	case err != nil:
		add("settings", Error, "%v", err)
		return config.Defaults()
	}
	add("settings", OK, "%s is valid", records.SettingsPath)
	for _, w := range warns {
		add("settings", Warn, "%s", w.String())
	}

	expected, err := records.ExpectedFiles()
	if err != nil {
		add("workspace files", Error, "%v", err)
		return s
	}
	var missing []string
	for _, rel := range expected {
		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(rel))); err != nil {
			missing = append(missing, rel)
		}
	}
	if len(missing) > 0 {
		add("workspace files", Error, "missing %s; run hfm init to restore them", strings.Join(missing, ", "))
	} else {
		add("workspace files", OK, "all %d files present", len(expected))
	}

	gi, _ := os.ReadFile(filepath.Join(root, records.GitignoreRel))
	if m := records.MissingIgnores(string(gi), records.IgnoredPaths[:1]); len(m) > 0 {
		add("gitignore", Warn, ".gitignore does not ignore %s", strings.Join(m, ", "))
	} else {
		add("gitignore", OK, ".hfm/run/ is ignored")
	}

	checkAssetVersion(add, "assets", filepath.Join(root, filepath.FromSlash(records.VersionPath)))
	return s
}

// checkAssetVersion warns when a version stamp is missing or older than the
// assets of the installed hfm.
func checkAssetVersion(add addFunc, name, path string) {
	data, err := os.ReadFile(path)
	if err != nil {
		add(name, Warn, "no version stamp at %s", path)
		return
	}
	stamp := strings.TrimSpace(string(data))
	have, err := hc.ParseVersion(stamp)
	if err != nil {
		add(name, Warn, "unreadable version stamp %q in %s", stamp, path)
		return
	}
	want, _ := hc.ParseVersion(assets.Version)
	switch hc.CompareVersions(have, want) {
	case -1:
		add(name, Warn, "assets version %s is older than this hfm (%s); run hfm init --upgrade", stamp, assets.Version)
	case 1:
		add(name, Warn, "assets version %s is newer than this hfm (%s); upgrade hfm", stamp, assets.Version)
	default:
		add(name, OK, "assets version %s", stamp)
	}
}

// checkVersioned checks that a required tool exists and, when min is set, that
// its version is at least min.
func checkVersioned(env Env, add addFunc, bin, purpose string, args []string, min string) {
	if _, err := env.LookPath(bin); err != nil {
		if purpose != "" {
			add(bin, Error, "not found on PATH (required: %s)", purpose)
		} else {
			add(bin, Error, "not found on PATH (required)")
		}
		return
	}
	out, err := env.Output(bin, args...)
	v, perr := hc.ParseVersion(out)
	if err != nil || perr != nil {
		if min != "" {
			add(bin, Error, "cannot read version from `%s %s`: %s", bin, strings.Join(args, " "), firstLine(out, err))
		} else {
			add(bin, Warn, "found, but cannot read version: %s", firstLine(out, err))
		}
		return
	}
	if min == "" {
		add(bin, OK, "%s", hc.FormatVersion(v))
		return
	}
	mv, _ := hc.ParseVersion(min)
	if hc.CompareVersions(v, mv) < 0 {
		add(bin, Error, "version %s is older than the minimum %s", hc.FormatVersion(v), min)
		return
	}
	add(bin, OK, "%s (minimum %s)", hc.FormatVersion(v), min)
}

func firstLine(out string, err error) string {
	out = strings.TrimSpace(out)
	if out == "" && err != nil {
		return err.Error()
	}
	line, _, _ := strings.Cut(out, "\n")
	return line
}

// checkWiki checks the OpenWiki CLI: required for documenter mode cli or
// init: true, otherwise reported as a warning when missing.
func checkWiki(env Env, add addFunc, s *config.Settings) {
	d := s.Documenter
	bin := "openwiki"
	if d.Mode == "cli" && len(d.CLICommand) > 0 {
		bin = d.CLICommand[0]
	}
	needed := d.Mode == "cli" || d.Init
	if _, err := env.LookPath(bin); err == nil {
		add("openwiki", OK, "%s found", bin)
		return
	}
	if needed {
		add("openwiki", Error, "%s not found; required because documenter.mode is %s and documenter.init is %v", bin, d.Mode, d.Init)
		return
	}
	add("openwiki", Warn, "%s not found; needed only for documenter.mode cli or documenter.init true", bin)
}

// checkRepos checks each registered code repository: a git repository with
// the footprint of spec section 4.1, and its asset version.
func checkRepos(env Env, add addFunc, s *config.Settings) {
	for _, name := range sortedKeys(s.Repos) {
		path := s.Repos[name]
		if !filepath.IsAbs(path) {
			path = filepath.Join(env.Workspace, path)
		}
		label := "repo " + name
		if fi, err := os.Stat(path); err != nil || !fi.IsDir() {
			add(label, Error, "%s is not a directory", path)
			continue
		}
		if _, err := os.Stat(filepath.Join(path, ".git")); err != nil {
			add(label, Error, "%s is not a git repository", path)
			continue
		}
		var missing []string
		for _, rel := range RepoFootprint() {
			if _, err := os.Stat(filepath.Join(path, filepath.FromSlash(rel))); err != nil {
				missing = append(missing, rel)
			}
		}
		if len(missing) > 0 {
			add(label, Error, "footprint incomplete in %s, missing %s; run hfm repo add again", path, strings.Join(missing, ", "))
			continue
		}
		add(label, OK, "%s has the hfm footprint", path)
		checkAssetVersion(add, label+" assets", filepath.Join(path, filepath.FromSlash(records.VersionPath)))
	}
}

// RepoFootprint lists the files spec section 4.1 requires in a code repository.
func RepoFootprint() []string {
	var out []string
	for _, r := range assets.RepoRoles {
		out = append(out, ".claude/agents/hfm-"+r+".md", ".hfm/briefs/"+r+".md")
	}
	return append(out, ".claude/settings.json", ".hfm/repo.yaml", records.VersionPath)
}

func sortedKeys(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
