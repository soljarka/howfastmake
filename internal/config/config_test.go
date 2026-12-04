package config

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/soljarka/howfastmake/assets"
)

func mustParse(t *testing.T, src string) (*Settings, []Issue) {
	t.Helper()
	s, w, err := Parse([]byte(src))
	if err != nil {
		t.Fatalf("Parse: unexpected error: %v", err)
	}
	return s, w
}

func parseErr(t *testing.T, src string) *ValidationError {
	t.Helper()
	_, _, err := Parse([]byte(src))
	var ve *ValidationError
	if !errors.As(err, &ve) {
		t.Fatalf("Parse(%q): want *ValidationError, got %v", src, err)
	}
	return ve
}

func TestShippedSettingsEqualDefaults(t *testing.T) {
	data, err := assets.FS.ReadFile("settings.yaml")
	if err != nil {
		t.Fatal(err)
	}
	s, warns := mustParse(t, string(data))
	if len(warns) != 0 {
		t.Fatalf("shipped settings.yaml has warnings: %v", warns)
	}
	if !reflect.DeepEqual(s, Defaults()) {
		t.Fatalf("shipped settings.yaml differs from Defaults():\n got %+v\nwant %+v", s, Defaults())
	}
}

func TestShippedSettingsCommentEveryParameter(t *testing.T) {
	data, _ := assets.FS.ReadFile("settings.yaml")
	for i, line := range strings.Split(string(data), "\n") {
		trimmed := strings.TrimSpace(line)
		// section headers ("review:") hold no value; their parameters carry the comments
		if trimmed == "" || strings.HasPrefix(trimmed, "#") || strings.HasSuffix(trimmed, ":") {
			continue
		}
		if !strings.Contains(line, "#") {
			t.Errorf("line %d has no comment: %q", i+1, line)
		}
	}
}

func TestEmptyFileGivesDefaults(t *testing.T) {
	for _, src := range []string{"", "# only a comment\n", "version: 1\n"} {
		s, w := mustParse(t, src)
		if len(w) != 0 || !reflect.DeepEqual(s, Defaults()) {
			t.Errorf("%q: want defaults without warnings, got %+v %v", src, s, w)
		}
	}
}

func TestPartialSectionKeepsOtherDefaults(t *testing.T) {
	s, _ := mustParse(t, "review:\n  lanes:\n    style: { enabled: false }\nroles:\n  implementer: { model: opus }\n")
	if s.Review.Lanes.Style.Enabled || s.Review.Lanes.Style.Weight != 0.5 {
		t.Errorf("style lane: got %+v", s.Review.Lanes.Style)
	}
	if s.Roles.Implementer.Model != "opus" || s.Roles.Implementer.Retain != "step" {
		t.Errorf("implementer: got %+v", s.Roles.Implementer)
	}
	if s.Review.Threshold != 7.5 {
		t.Errorf("threshold lost its default: %v", s.Review.Threshold)
	}
}

func TestUnknownKeysAreWarnings(t *testing.T) {
	s, w := mustParse(t, "colour: blue\nreview:\n  threshhold: 9\n  lanes:\n    perf: { enabled: true }\nroles:\n  observer: { enabled: true }\n")
	got := map[string]bool{}
	for _, is := range w {
		got[is.Key] = true
		if is.Line == 0 {
			t.Errorf("warning %v has no line", is)
		}
	}
	for _, k := range []string{"colour", "review.threshhold", "review.lanes.perf"} {
		if !got[k] {
			t.Errorf("missing warning for %s; got %v", k, w)
		}
	}
	if len(w) != 3 {
		t.Errorf("want 3 warnings, got %v", w)
	}
	if !s.Roles.Observer.Enabled {
		t.Errorf("observer.enabled not applied")
	}
}

func TestInvalidValuesNameTheKey(t *testing.T) {
	cases := []struct{ src, key string }{
		{"version: 2", "version"},
		{"records: { root: '' }", "records.root"},
		{"decider: { backend: gpt }", "decider.backend"},
		{"decider: { min_confidence: 1.5 }", "decider.min_confidence"},
		{"decider: { backend: jev }", "decider.jev.endpoint"},
		{"flow: { phases: { spec: sometimes } }", "flow.phases.spec"},
		{"review: { mode: cheap }", "review.mode"},
		{"review: { verdict: vote }", "review.verdict"},
		{"review: { threshold: 11 }", "review.threshold"},
		{"review: { threshold: high }", "review.threshold"},
		{"review: { max_iterations: 0 }", "review.max_iterations"},
		{"review: { max_iterations: 2.5 }", "review.max_iterations"},
		{"review: { hard_fail_on: [blocker] }", "review.hard_fail_on"},
		{"review: { rule_fail_on: critical }", "review.rule_fail_on"},
		{"review: { lanes: { style: { weight: -1 } } }", "review.lanes.style.weight"},
		{"review: { lanes: { style: { enabled: maybe } } }", "review.lanes.style.enabled"},
		{"review: { lanes: { codex: { command: [] } } }", "review.lanes.codex.command"},
		{"roles: { spec: { interaction: shout } }", "roles.spec.interaction"},
		{"roles: { planner: { retain: forever } }", "roles.planner.retain"},
		{"roles: { implementer: { retain: idle } }", "roles.implementer.retain"},
		{"roles: { reviewer: { model: '' } }", "roles.reviewer.model"},
		{"roles: { spec: opus }", "roles.spec"},
		{"quick: { idle_minutes: 0 }", "quick.idle_minutes"},
		{"sessions: { task_timeout_minutes: -5 }", "sessions.task_timeout_minutes"},
		{"git: { worktree: sometimes }", "git.worktree"},
		{"documenter: { mode: script }", "documenter.mode"},
		{"documenter: { targets: everywhere }", "documenter.targets"},
		{"documenter: { mode: cli, cli_command: [] }", "documenter.cli_command"},
		{"publish: { base: '' }", "publish.base"},
		{"repos: { api: '' }", "repos.api"},
		{"repos: [a, b]", "repos"},
		{"ownership: { 'plan.md': janitor }", "ownership.plan.md"},
	}
	for _, c := range cases {
		ve := parseErr(t, c.src)
		found := false
		for _, is := range ve.Issues {
			if is.Key == c.key {
				found = true
			}
		}
		if !found {
			t.Errorf("%q: want an issue for key %s, got %v", c.src, c.key, ve.Issues)
		}
		if !strings.Contains(ve.Error(), c.key) {
			t.Errorf("%q: error message does not name %s: %s", c.src, c.key, ve.Error())
		}
	}
}

func TestErrorCarriesLine(t *testing.T) {
	ve := parseErr(t, "version: 1\nreview:\n  threshold: 42\n")
	if len(ve.Issues) != 1 || ve.Issues[0].Line != 3 {
		t.Fatalf("want one issue on line 3, got %v", ve.Issues)
	}
	if !strings.Contains(ve.Error(), "review.threshold (line 3)") {
		t.Errorf("message: %s", ve.Error())
	}
}

func TestAllIssuesReported(t *testing.T) {
	ve := parseErr(t, "review: { mode: x, verdict: y }\ndocumenter: { mode: z }\n")
	if len(ve.Issues) != 3 {
		t.Fatalf("want 3 issues, got %v", ve.Issues)
	}
}

func TestInvalidYAML(t *testing.T) {
	ve := parseErr(t, "review: [unclosed")
	if !strings.Contains(ve.Error(), "not valid YAML") {
		t.Errorf("got %v", ve)
	}
	ve = parseErr(t, "- a\n- b\n")
	if !strings.Contains(ve.Error(), "mapping") {
		t.Errorf("got %v", ve)
	}
}

func TestValidValuesAccepted(t *testing.T) {
	s, w := mustParse(t, `
repos: { api: ../api, web: /src/web }
decider: { backend: jev, jev: { endpoint: "https://jev.example/v1" } }
review: { mode: economy, verdict: rule, hard_fail_on: [critical, major], lanes: { generic: { enabled: true } } }
documenter: { mode: cli, targets: both, init: true }
ownership: { "notes/**": planner, "intent.md": nobody }
`)
	if len(w) != 0 {
		t.Fatalf("warnings: %v", w)
	}
	if s.Repos["api"] != "../api" || s.Decider.Backend != "jev" || s.Review.Mode != "economy" ||
		!s.Review.Lanes.Generic.Enabled || s.Documenter.Targets != "both" || s.Ownership["intent.md"] != "nobody" {
		t.Errorf("values not applied: %+v", s)
	}
}

func TestLoadFile(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "settings.yaml")
	if err := os.WriteFile(p, []byte("review: { threshold: -1 }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, _, err := LoadFile(p)
	if err == nil || !strings.Contains(err.Error(), p) || !strings.Contains(err.Error(), "review.threshold") {
		t.Fatalf("want error naming file and key, got %v", err)
	}
	if _, _, err := LoadFile(filepath.Join(dir, "missing.yaml")); !os.IsNotExist(err) {
		t.Fatalf("want not-exist error, got %v", err)
	}
}
