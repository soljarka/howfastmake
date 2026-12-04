package doctor

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/soljarka/howfastmake/internal/records"
)

// fakeEnv simulates a machine: tools maps a binary to its --version output.
func fakeEnv(t *testing.T, workspace string, tools map[string]string) Env {
	return Env{
		Workspace: workspace,
		LookPath: func(name string) (string, error) {
			if _, ok := tools[name]; ok {
				return "/fake/bin/" + name, nil
			}
			return "", errors.New("executable file not found in $PATH")
		},
		Output: func(name string, args ...string) (string, error) {
			out, ok := tools[name]
			if !ok {
				t.Fatalf("ran %s, which is not installed", name)
			}
			return out, nil
		},
	}
}

func thisMachine() map[string]string {
	return map[string]string{
		"hc": "hc 0.1.22", "claude": "2.1.336 (Claude Code)",
		"python3": "Python 3.11.7", "git": "git version 2.51.0",
	}
}

func initWorkspace(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	if _, err := records.Init(root, false); err != nil {
		t.Fatal(err)
	}
	return root
}

func find(r *Report, name string) Check {
	for _, c := range r.Checks {
		if c.Name == name {
			return c
		}
	}
	return Check{Name: name, Status: "absent"}
}

func writeSettings(t *testing.T, root, extra string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(root, records.SettingsPath), []byte(extra), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestFreshWorkspaceOptionalToolsMissing(t *testing.T) {
	r := Run(fakeEnv(t, initWorkspace(t), thisMachine()))
	if !r.OK {
		t.Fatalf("want OK, got %+v", r.Checks)
	}
	for _, name := range []string{"settings", "workspace files", "gitignore", "assets", "hc", "claude", "python3", "git"} {
		if c := find(r, name); c.Status != OK {
			t.Errorf("%s: want ok, got %+v", name, c)
		}
	}
	for _, name := range []string{"gh", "lane codex", "openwiki"} {
		if c := find(r, name); c.Status != Warn {
			t.Errorf("%s: want warn, got %+v", name, c)
		}
	}
}

func TestAllToolsPresent(t *testing.T) {
	tools := thisMachine()
	tools["gh"], tools["codex"], tools["openwiki"] = "gh version 2.60.0", "codex 1.0", "openwiki 0.3.0"
	r := Run(fakeEnv(t, initWorkspace(t), tools))
	_, warn, errs := r.Counts()
	if warn != 0 || errs != 0 {
		t.Errorf("want all ok, got %+v", r.Checks)
	}
}

func TestMissingRequiredToolIsError(t *testing.T) {
	for _, bin := range []string{"hc", "claude", "python3", "git"} {
		tools := thisMachine()
		delete(tools, bin)
		r := Run(fakeEnv(t, initWorkspace(t), tools))
		if r.OK || find(r, bin).Status != Error {
			t.Errorf("%s missing: want error, got %+v", bin, find(r, bin))
		}
	}
}

func TestVersionMinimums(t *testing.T) {
	tools := thisMachine()
	tools["hc"] = "hc 0.1.9"
	tools["python3"] = "Python 3.9.18"
	r := Run(fakeEnv(t, initWorkspace(t), tools))
	if r.OK {
		t.Fatal("want failure for old versions")
	}
	if c := find(r, "hc"); c.Status != Error || !strings.Contains(c.Detail, "0.1.22") {
		t.Errorf("hc: %+v", c)
	}
	if c := find(r, "python3"); c.Status != Error || !strings.Contains(c.Detail, "3.10") {
		t.Errorf("python3: %+v", c)
	}
	tools["hc"] = "something odd"
	tools["python3"] = "Python 3.13.0"
	r = Run(fakeEnv(t, initWorkspace(t), tools))
	if find(r, "hc").Status != Error || find(r, "python3").Status != OK {
		t.Errorf("unreadable hc version must fail, newer python must pass: %+v", r.Checks)
	}
}

func TestCodexLaneSettings(t *testing.T) {
	root := initWorkspace(t)
	writeSettings(t, root, "review: { lanes: { codex: { optional: false } } }\n")
	if r := Run(fakeEnv(t, root, thisMachine())); r.OK || find(r, "lane codex").Status != Error {
		t.Errorf("non-optional codex missing: want error, got %+v", find(r, "lane codex"))
	}
	writeSettings(t, root, "review: { lanes: { codex: { enabled: false } } }\n")
	if r := Run(fakeEnv(t, root, thisMachine())); !r.OK || find(r, "lane codex").Status != OK {
		t.Errorf("disabled codex: want ok, got %+v", find(r, "lane codex"))
	}
}

func TestOpenwikiRequiredInCliMode(t *testing.T) {
	root := initWorkspace(t)
	writeSettings(t, root, "documenter: { mode: cli }\n")
	if r := Run(fakeEnv(t, root, thisMachine())); r.OK || find(r, "openwiki").Status != Error {
		t.Errorf("cli mode without openwiki: want error, got %+v", find(r, "openwiki"))
	}
	writeSettings(t, root, "documenter: { init: true }\n")
	if r := Run(fakeEnv(t, root, thisMachine())); r.OK {
		t.Errorf("init: true without openwiki: want error")
	}
}

func TestInvalidSettingsIsError(t *testing.T) {
	root := initWorkspace(t)
	writeSettings(t, root, "review: { threshold: 12 }\n")
	r := Run(fakeEnv(t, root, thisMachine()))
	if c := find(r, "settings"); r.OK || c.Status != Error || !strings.Contains(c.Detail, "review.threshold") {
		t.Errorf("want error naming review.threshold, got %+v", c)
	}
}

func TestUnknownSettingIsWarning(t *testing.T) {
	root := initWorkspace(t)
	writeSettings(t, root, "colour: blue\n")
	r := Run(fakeEnv(t, root, thisMachine()))
	found := false
	for _, c := range r.Checks {
		if c.Name == "settings" && c.Status == Warn && strings.Contains(c.Detail, "colour") {
			found = true
		}
	}
	if !r.OK || !found {
		t.Errorf("want a warning about colour and overall ok, got %+v", r.Checks)
	}
}

func TestUninitialisedWorkspace(t *testing.T) {
	r := Run(fakeEnv(t, t.TempDir(), thisMachine()))
	if c := find(r, "workspace"); c.Status != Warn || !strings.Contains(c.Detail, "hfm init") {
		t.Errorf("want warning suggesting hfm init, got %+v", c)
	}
	if !r.OK {
		t.Errorf("tools are fine, want OK: %+v", r.Checks)
	}
}

func TestMissingWorkspaceFileAndOldVersion(t *testing.T) {
	root := initWorkspace(t)
	os.Remove(filepath.Join(root, ".claude/agents/hfm-reviewer.md"))
	os.WriteFile(filepath.Join(root, records.VersionPath), []byte("0.0.1\n"), 0o644)
	os.WriteFile(filepath.Join(root, ".gitignore"), []byte("bin/\n"), 0o644)
	r := Run(fakeEnv(t, root, thisMachine()))
	if c := find(r, "workspace files"); c.Status != Error || !strings.Contains(c.Detail, "hfm-reviewer.md") {
		t.Errorf("workspace files: %+v", c)
	}
	if c := find(r, "assets"); c.Status != Warn || !strings.Contains(c.Detail, "older") {
		t.Errorf("assets: %+v", c)
	}
	if c := find(r, "gitignore"); c.Status != Warn {
		t.Errorf("gitignore: %+v", c)
	}
}

func TestRepos(t *testing.T) {
	root := initWorkspace(t)
	notGit := filepath.Join(root, "plain")
	os.MkdirAll(notGit, 0o755)
	bare := filepath.Join(root, "bare")
	os.MkdirAll(filepath.Join(bare, ".git"), 0o755)
	full := filepath.Join(root, "full")
	os.MkdirAll(filepath.Join(full, ".git"), 0o755)
	for _, rel := range RepoFootprint() {
		p := filepath.Join(full, filepath.FromSlash(rel))
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, []byte("0.0.9\n"), 0o644)
	}
	writeSettings(t, root, "repos: { plain: plain, bare: "+bare+", full: full, gone: missing }\n")
	r := Run(fakeEnv(t, root, thisMachine()))
	if r.OK {
		t.Error("want failure")
	}
	checks := map[string]Status{
		"repo plain": Error, "repo bare": Error, "repo gone": Error,
		"repo full": OK, "repo full assets": Warn,
	}
	for name, want := range checks {
		if c := find(r, name); c.Status != want {
			t.Errorf("%s: want %s, got %+v", name, want, c)
		}
	}
	if c := find(r, "repo bare"); !strings.Contains(c.Detail, "repo.yaml") {
		t.Errorf("footprint detail should list missing files: %+v", c)
	}
}
