package records

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/soljarka/howfastmake/assets"
	"github.com/soljarka/howfastmake/internal/config"
)

func read(t *testing.T, root, rel string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestInitCreatesEverySection4File(t *testing.T) {
	root := t.TempDir()
	res, err := Init(root, false)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{".hfm/settings.yaml", ".hfm/version", ".claude/skills/hfm/SKILL.md", ".gitignore"}
	for _, r := range assets.Roles {
		want = append(want, ".hfm/briefs/"+r+".md", ".claude/agents/hfm-"+r+".md")
	}
	for _, w := range want {
		if _, err := os.Stat(filepath.Join(root, w)); err != nil {
			t.Errorf("missing %s", w)
		}
	}
	for _, d := range []string{".hfm/scripts", ".hfm/schemas", ".hfm/mod"} {
		if fi, err := os.Stat(filepath.Join(root, d)); err != nil || !fi.IsDir() {
			t.Errorf("missing directory %s", d)
		}
	}
	if res.Count(Skipped) != 0 || res.Count(Overwritten) != 0 {
		t.Errorf("fresh init skipped or overwrote files: %+v", res.Files)
	}
	if got := strings.TrimSpace(read(t, root, VersionPath)); got != assets.Version {
		t.Errorf("version stamp %q, want %q", got, assets.Version)
	}
	gi := read(t, root, ".gitignore")
	if !strings.Contains(gi, "\n.hfm/run/\n") {
		t.Errorf(".gitignore lacks .hfm/run/: %q", gi)
	}
	if _, warns, err := config.LoadFile(filepath.Join(root, SettingsPath)); err != nil || len(warns) > 0 {
		t.Errorf("written settings do not load cleanly: %v %v", err, warns)
	}
}

func TestInitIsIdempotent(t *testing.T) {
	root := t.TempDir()
	first, err := Init(root, false)
	if err != nil {
		t.Fatal(err)
	}
	before := snapshot(t, root)
	second, err := Init(root, false)
	if err != nil {
		t.Fatal(err)
	}
	if second.Count(Created)+second.Count(Overwritten)+second.Count(Appended) != 0 {
		t.Errorf("second init changed files: %+v", second.Files)
	}
	if second.Count(Skipped) != len(first.Files)-1 || second.Count(Unchanged) != 1 {
		t.Errorf("second init: want every file skipped and .gitignore unchanged, got %+v", second.Files)
	}
	after := snapshot(t, root)
	if len(before) != len(after) {
		t.Fatalf("file count changed: %d -> %d", len(before), len(after))
	}
	for p, c := range before {
		if after[p] != c {
			t.Errorf("%s changed on second init", p)
		}
	}
}

func TestInitDoesNotOverwriteWithoutForce(t *testing.T) {
	root := t.TempDir()
	if _, err := Init(root, false); err != nil {
		t.Fatal(err)
	}
	edited := "# my own brief\n"
	briefPath := filepath.Join(root, ".hfm/briefs/implementer.md")
	if err := os.WriteFile(briefPath, []byte(edited), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(root, ".hfm/briefs/pair.md")); err != nil {
		t.Fatal(err)
	}
	res, err := Init(root, false)
	if err != nil {
		t.Fatal(err)
	}
	if read(t, root, ".hfm/briefs/implementer.md") != edited {
		t.Error("edited brief was overwritten without --force")
	}
	if !hasAction(res, ".hfm/briefs/pair.md", Created) || !hasAction(res, ".hfm/briefs/implementer.md", Skipped) {
		t.Errorf("want deleted file recreated and edited one skipped: %+v", res.Files)
	}

	res, err = Init(root, true)
	if err != nil {
		t.Fatal(err)
	}
	orig, _ := assets.FS.ReadFile("briefs/implementer.md")
	if read(t, root, ".hfm/briefs/implementer.md") != string(orig) {
		t.Error("--force did not restore the shipped brief")
	}
	if !hasAction(res, ".hfm/briefs/implementer.md", Overwritten) || res.Count(Skipped) != 0 {
		t.Errorf("--force: want every file overwritten, got %+v", res.Files)
	}
}

func TestInitKeepsExistingGitignore(t *testing.T) {
	root := t.TempDir()
	orig := "node_modules/\n/dist"
	os.WriteFile(filepath.Join(root, ".gitignore"), []byte(orig), 0o644)
	for _, force := range []bool{false, true, true} {
		if _, err := Init(root, force); err != nil {
			t.Fatal(err)
		}
	}
	gi := read(t, root, ".gitignore")
	if !strings.HasPrefix(gi, orig+"\n") {
		t.Errorf("existing entries lost: %q", gi)
	}
	if strings.Count(gi, ".hfm/run/") != 1 {
		t.Errorf("want .hfm/run/ exactly once: %q", gi)
	}
}

func TestInitRecognisesEquivalentIgnoreEntry(t *testing.T) {
	root := t.TempDir()
	os.WriteFile(filepath.Join(root, ".gitignore"), []byte("/.hfm/run\n.hfm/scratch/\n"), 0o644)
	res, err := Init(root, false)
	if err != nil {
		t.Fatal(err)
	}
	if !hasAction(res, ".gitignore", Unchanged) {
		t.Errorf("want .gitignore unchanged, got %+v", res.Files)
	}
}

func TestInitRefusesMissingRoot(t *testing.T) {
	if _, err := Init(filepath.Join(t.TempDir(), "nope"), false); err == nil {
		t.Error("want error for a missing directory")
	}
}

func TestFindWorkspace(t *testing.T) {
	root := t.TempDir()
	if got, _ := FindWorkspace(root); got != "" {
		t.Errorf("uninitialised: got %q", got)
	}
	Init(root, false)
	sub := filepath.Join(root, "a", "b")
	os.MkdirAll(sub, 0o755)
	got, err := FindWorkspace(sub)
	want, _ := filepath.EvalSymlinks(root)
	gotReal, _ := filepath.EvalSymlinks(got)
	if err != nil || gotReal != want {
		t.Errorf("FindWorkspace(sub) = %q, %v; want %q", got, err, root)
	}
}

func hasAction(res *InitResult, path string, a Action) bool {
	for _, f := range res.Files {
		if f.Path == path {
			return f.Action == a
		}
	}
	return false
}

func snapshot(t *testing.T, root string) map[string]string {
	t.Helper()
	out := map[string]string{}
	filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			data, _ := os.ReadFile(p)
			out[p] = string(data)
		}
		return err
	})
	return out
}
