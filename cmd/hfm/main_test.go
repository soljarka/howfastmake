package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/soljarka/howfastmake/internal/doctor"
)

func runCLI(t *testing.T, dir string, args ...string) (int, string, string) {
	t.Helper()
	if dir != "" {
		old := getwd
		getwd = func() (string, error) { return dir, nil }
		t.Cleanup(func() { getwd = old })
	}
	var out, errb bytes.Buffer
	code := run(args, &out, &errb)
	return code, out.String(), errb.String()
}

func fakeTools(t *testing.T, required bool) {
	old := newDoctorEnv
	newDoctorEnv = func(ws string) doctor.Env {
		tools := map[string]string{"hc": "hc 0.1.22", "claude": "2.1.336", "python3": "Python 3.11.7"}
		if required {
			tools["git"] = "git version 2.51.0"
		}
		return doctor.Env{
			Workspace: ws,
			LookPath: func(n string) (string, error) {
				if _, ok := tools[n]; ok {
					return "/bin/" + n, nil
				}
				return "", errors.New("not found")
			},
			Output: func(n string, _ ...string) (string, error) { return tools[n], nil },
		}
	}
	t.Cleanup(func() { newDoctorEnv = old })
}

func TestExitCodes(t *testing.T) {
	cases := []struct {
		args []string
		code int
		msg  string
	}{
		{[]string{"--version"}, 0, "hfm dev"},
		{[]string{"bogus"}, 2, "unknown command"},
		{[]string{"init", "--bogus"}, 2, "unknown flag"},
		{[]string{"init", "extra"}, 2, "unknown command"},
		{[]string{"flow", "bogus"}, 2, "unknown command"},
		{[]string{"start", "intent.md"}, 1, "not implemented yet (milestone M4)"},
		{[]string{"flow", "skip", "review", "--step", "2"}, 1, "not implemented yet (milestone M5)"},
		{[]string{"guard"}, 1, "milestone M3"},
		{[]string{"repo", "add", "../x", "--name", "x"}, 1, "milestone M6"},
		{[]string{"chat"}, 1, "milestone M7"},
		{[]string{"init", "--upgrade"}, 1, "milestone M6"},
		{[]string{"flow", "skip", "--step", "x"}, 2, "invalid argument"},
	}
	for _, c := range cases {
		code, out, errOut := runCLI(t, t.TempDir(), c.args...)
		if code != c.code || !strings.Contains(out+errOut, c.msg) {
			t.Errorf("hfm %v: got code %d, out %q, err %q; want code %d containing %q",
				c.args, code, out, errOut, c.code, c.msg)
		}
	}
}

func TestEveryCommandRegistered(t *testing.T) {
	cmds := [][]string{
		{"init"}, {"repo", "add"}, {"repo", "ls"}, {"repo", "rm"}, {"doctor"}, {"chat"}, {"start"},
		{"status"}, {"flow", "show"}, {"flow", "skip"}, {"flow", "add"}, {"flow", "rerun"},
		{"flow", "approve"}, {"quick"}, {"answer"}, {"pause"}, {"resume"}, {"abort"}, {"attach"},
		{"log"}, {"report"}, {"msg"}, {"ask"}, {"guard"}, {"context"}, {"daemon"},
	}
	root := (&app{}).rootCmd()
	for _, c := range cmds {
		found, _, err := root.Find(c)
		if err != nil || found.Name() != c[len(c)-1] {
			t.Errorf("command %v not registered", c)
		}
	}
}

func TestJSONError(t *testing.T) {
	code, out, _ := runCLI(t, t.TempDir(), "msg", "--to", "spec", "hi", "--json")
	var v struct {
		OK       bool   `json:"ok"`
		Error    string `json:"error"`
		ExitCode int    `json:"exit_code"`
	}
	if err := json.Unmarshal([]byte(out), &v); err != nil || code != 1 || v.OK || v.ExitCode != 1 || !strings.Contains(v.Error, "M3") {
		t.Errorf("got code %d, %q (%v)", code, out, err)
	}
}

func TestInitThenDoctor(t *testing.T) {
	dir := t.TempDir()
	fakeTools(t, true)
	code, out, errOut := runCLI(t, dir, "init")
	if code != 0 || !strings.Contains(out, "0 skipped") {
		t.Fatalf("init: %d %q %q", code, out, errOut)
	}
	if _, err := os.Stat(filepath.Join(dir, ".hfm/settings.yaml")); err != nil {
		t.Fatal(err)
	}
	code, out, _ = runCLI(t, dir, "init")
	if code != 0 || !strings.Contains(out, "0 created") || !strings.Contains(out, "--force") {
		t.Errorf("second init: %d %q", code, out)
	}
	code, out, _ = runCLI(t, dir, "doctor")
	if code != 0 || !strings.Contains(out, "0 errors") {
		t.Errorf("doctor: %d %q", code, out)
	}
	code, out, _ = runCLI(t, dir, "doctor", "--json")
	var rep doctor.Report
	if err := json.Unmarshal([]byte(out), &rep); err != nil || code != 0 || !rep.OK {
		t.Errorf("doctor --json: %d %q %v", code, out, err)
	}
	code, out, _ = runCLI(t, dir, "init", "--json")
	var res struct {
		OK    bool `json:"ok"`
		Files []struct{ Path, Action string }
	}
	if err := json.Unmarshal([]byte(out), &res); err != nil || code != 0 || !res.OK || len(res.Files) == 0 {
		t.Errorf("init --json: %d %q %v", code, out, err)
	}
}

func TestDoctorFailsOnMissingRequiredTool(t *testing.T) {
	dir := t.TempDir()
	fakeTools(t, false) // no git
	runCLI(t, dir, "init")
	code, out, errOut := runCLI(t, dir, "doctor")
	if code != 1 || !strings.Contains(out, "error  git") || errOut != "" {
		t.Errorf("doctor without git: %d %q %q", code, out, errOut)
	}
}
