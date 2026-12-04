package assets

import (
	"strings"
	"testing"
)

func TestEveryRoleHasBriefAndAgentSpec(t *testing.T) {
	files, err := WorkspaceFiles()
	if err != nil {
		t.Fatal(err)
	}
	have := map[string]bool{}
	for _, f := range files {
		have[f.Dest] = true
	}
	want := []string{".hfm/settings.yaml", ".claude/skills/hfm/SKILL.md",
		".hfm/scripts/README.md", ".hfm/schemas/README.md", ".hfm/mod/README.md"}
	for _, r := range Roles {
		want = append(want, ".hfm/briefs/"+r+".md", ".claude/agents/hfm-"+r+".md")
	}
	for _, w := range want {
		if !have[w] {
			t.Errorf("missing asset for %s", w)
		}
	}
}

func TestAgentSpecsAreComplete(t *testing.T) {
	for _, r := range Roles {
		data, err := FS.ReadFile("agents/hfm-" + r + ".md")
		if err != nil {
			t.Fatal(err)
		}
		s := string(data)
		if !strings.HasPrefix(s, "---\nname: hfm-"+r+"\n") {
			t.Errorf("%s: frontmatter must start with name: hfm-%s", r, r)
		}
		for _, section := range []string{"## Scope", "## Allowed tools", "## Must not", "## Reporting"} {
			if !strings.Contains(s, section) {
				t.Errorf("%s: missing section %q (spec section 6)", r, section)
			}
		}
		if r != "conductor" && strings.Contains(s, "\ntools:") {
			fm := s[:strings.Index(s[4:], "---")+4]
			if strings.Contains(fm, "Agent") || strings.Contains(fm, "Task") {
				t.Errorf("%s: only the conductor may start other agents", r)
			}
		}
	}
}
