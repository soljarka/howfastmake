// Package config loads and validates the workspace settings, .hfm/settings.yaml
// (spec section 5). Unknown keys produce warnings; invalid values produce an
// error that names the key.
package config

import (
	"errors"
	"fmt"
	"os"
	"reflect"
	"sort"
	"strings"

	"go.yaml.in/yaml/v3"
)

// FileName is the settings file name inside .hfm/.
const FileName = "settings.yaml"

// Settings mirrors spec section 5.
type Settings struct {
	Version    int               `yaml:"version"`
	Records    Records           `yaml:"records"`
	Repos      map[string]string `yaml:"repos"`
	Decider    Decider           `yaml:"decider"`
	Flow       Flow              `yaml:"flow"`
	Review     Review            `yaml:"review"`
	Roles      Roles             `yaml:"roles"`
	Quick      Quick             `yaml:"quick"`
	Sessions   Sessions          `yaml:"sessions"`
	Git        Git               `yaml:"git"`
	Documenter Documenter        `yaml:"documenter"`
	Publish    Publish           `yaml:"publish"`
	Ownership  map[string]string `yaml:"ownership"`
}

type Records struct {
	Root string `yaml:"root"`
}

type Decider struct {
	Backend       string  `yaml:"backend"`
	Model         string  `yaml:"model"`
	MinConfidence float64 `yaml:"min_confidence"`
	Jev           Jev     `yaml:"jev"`
}

type Jev struct {
	Endpoint  string `yaml:"endpoint"`
	APIKeyEnv string `yaml:"api_key_env"`
}

type Flow struct {
	Phases Phases `yaml:"phases"`
}

type Phases struct {
	Spec       string `yaml:"spec"`
	Design     string `yaml:"design"`
	Plan       string `yaml:"plan"`
	StepSpec   string `yaml:"step_spec"`
	StepDesign string `yaml:"step_design"`
	Pair       string `yaml:"pair"`
	Document   string `yaml:"document"`
	Publish    string `yaml:"publish"`
}

type Review struct {
	Mode          string   `yaml:"mode"`
	Verdict       string   `yaml:"verdict"`
	Threshold     float64  `yaml:"threshold"`
	MaxIterations int      `yaml:"max_iterations"`
	HardFailOn    []string `yaml:"hard_fail_on"`
	RuleFailOn    []string `yaml:"rule_fail_on"`
	Lanes         Lanes    `yaml:"lanes"`
}

type Lanes struct {
	Architecture Lane `yaml:"architecture"`
	Style        Lane `yaml:"style"`
	Business     Lane `yaml:"business"`
	Testing      Lane `yaml:"testing"`
	Security     Lane `yaml:"security"`
	Generic      Lane `yaml:"generic"`
	Codex        Lane `yaml:"codex"`
}

// Lane is one review lane. External, Command and Optional apply to lanes run
// by an external command instead of a Claude session.
type Lane struct {
	Enabled  bool     `yaml:"enabled"`
	Weight   float64  `yaml:"weight"`
	External bool     `yaml:"external,omitempty"`
	Command  []string `yaml:"command,omitempty"`
	Optional bool     `yaml:"optional,omitempty"`
}

// ByName returns the lanes keyed by their settings name, in settings order.
func (l *Lanes) ByName() []NamedLane {
	return []NamedLane{
		{"architecture", &l.Architecture},
		{"style", &l.Style},
		{"business", &l.Business},
		{"testing", &l.Testing},
		{"security", &l.Security},
		{"generic", &l.Generic},
		{"codex", &l.Codex},
	}
}

type NamedLane struct {
	Name string
	Lane *Lane
}

type Roles struct {
	Spec        Role         `yaml:"spec"`
	Designer    Role         `yaml:"designer"`
	Planner     Role         `yaml:"planner"`
	Implementer Role         `yaml:"implementer"`
	Pair        Role         `yaml:"pair"`
	Reviewer    Role         `yaml:"reviewer"`
	Documenter  Role         `yaml:"documenter"`
	Publisher   Role         `yaml:"publisher"`
	Observer    OptionalRole `yaml:"observer"`
	Quick       Role         `yaml:"quick"`
}

// ByName returns the configurable roles keyed by name, in settings order.
func (r *Roles) ByName() []NamedRole {
	return []NamedRole{
		{"spec", &r.Spec},
		{"designer", &r.Designer},
		{"planner", &r.Planner},
		{"implementer", &r.Implementer},
		{"pair", &r.Pair},
		{"reviewer", &r.Reviewer},
		{"documenter", &r.Documenter},
		{"publisher", &r.Publisher},
		{"observer", &r.Observer.Role},
		{"quick", &r.Quick},
	}
}

type NamedRole struct {
	Name string
	Role *Role
}

type Role struct {
	Model       string `yaml:"model"`
	Interaction string `yaml:"interaction"`
	Retain      string `yaml:"retain"`
}

// OptionalRole is a role that can be switched off (the observer).
type OptionalRole struct {
	Enabled bool `yaml:"enabled"`
	Role    `yaml:",inline"`
}

type Quick struct {
	IdleMinutes int    `yaml:"idle_minutes"`
	ScratchDir  string `yaml:"scratch_dir"`
}

type Sessions struct {
	NudgeAfterIdleSeconds int `yaml:"nudge_after_idle_seconds"`
	TaskTimeoutMinutes    int `yaml:"task_timeout_minutes"`
}

type Git struct {
	BranchPrefix       string `yaml:"branch_prefix"`
	Worktree           bool   `yaml:"worktree"`
	CommitPerIteration bool   `yaml:"commit_per_iteration"`
}

type Documenter struct {
	Mode       string   `yaml:"mode"`
	Targets    string   `yaml:"targets"`
	WikiDir    string   `yaml:"wiki_dir"`
	Init       bool     `yaml:"init"`
	CLICommand []string `yaml:"cli_command"`
}

type Publish struct {
	Draft bool   `yaml:"draft"`
	Base  string `yaml:"base"`
}

// Defaults returns the settings of spec section 5. A key missing from
// settings.yaml takes its value from here.
func Defaults() *Settings {
	lane := func(enabled bool, w float64) Lane { return Lane{Enabled: enabled, Weight: w} }
	role := func(model, interaction, retain string) Role {
		return Role{Model: model, Interaction: interaction, Retain: retain}
	}
	return &Settings{
		Version: 1,
		Records: Records{Root: "docs"},
		Repos:   map[string]string{},
		Decider: Decider{
			Backend: "claude", Model: "haiku", MinConfidence: 0.7,
			Jev: Jev{Endpoint: "", APIKeyEnv: "JEV_API_KEY"},
		},
		Flow: Flow{Phases: Phases{
			Spec: "auto", Design: "auto", Plan: "auto", StepSpec: "auto", StepDesign: "auto",
			Pair: "auto", Document: "auto", Publish: "always",
		}},
		Review: Review{
			Mode: "full", Verdict: "decider", Threshold: 7.5, MaxIterations: 3,
			HardFailOn: []string{}, RuleFailOn: []string{"critical"},
			Lanes: Lanes{
				Architecture: lane(true, 1.0),
				Style:        lane(true, 0.5),
				Business:     lane(true, 1.0),
				Testing:      lane(true, 1.0),
				Security:     lane(true, 1.0),
				Generic:      lane(false, 1.0),
				Codex: Lane{Enabled: true, Weight: 1.0, External: true,
					Command: []string{"codex", "exec", "--full-auto"}, Optional: true},
			},
		},
		Roles: Roles{
			Spec:        role("opus", "attach", "run"),
			Designer:    role("sonnet", "attach", "phase"),
			Planner:     role("opus", "none", "phase"),
			Implementer: role("sonnet", "none", "step"),
			Pair:        role("sonnet", "none", "step"),
			Reviewer:    role("sonnet", "none", "iteration"),
			Documenter:  role("sonnet", "none", "phase"),
			Publisher:   role("haiku", "none", "phase"),
			Observer:    OptionalRole{Enabled: false, Role: role("haiku", "none", "run")},
			Quick:       role("sonnet", "relay", "idle"),
		},
		Quick:    Quick{IdleMinutes: 30, ScratchDir: ".hfm/scratch"},
		Sessions: Sessions{NudgeAfterIdleSeconds: 60, TaskTimeoutMinutes: 60},
		Git:      Git{BranchPrefix: "hfm/", Worktree: false, CommitPerIteration: true},
		Documenter: Documenter{
			Mode: "agent", Targets: "auto", WikiDir: "openwiki", Init: false,
			CLICommand: []string{"openwiki", "--update"},
		},
		Publish:   Publish{Draft: true, Base: "main"},
		Ownership: map[string]string{},
	}
}

// Issue is a problem with one key. Line is 0 when unknown.
type Issue struct {
	Key     string `json:"key"`
	Line    int    `json:"line,omitempty"`
	Message string `json:"message"`
}

func (i Issue) String() string {
	if i.Line > 0 {
		return fmt.Sprintf("%s (line %d): %s", i.Key, i.Line, i.Message)
	}
	return fmt.Sprintf("%s: %s", i.Key, i.Message)
}

// ValidationError lists every invalid value found.
type ValidationError struct {
	File   string
	Issues []Issue
}

func (e *ValidationError) Error() string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s: invalid settings", e.File)
	for _, is := range e.Issues {
		b.WriteString("\n  ")
		b.WriteString(is.String())
	}
	return b.String()
}

// LoadFile reads and validates a settings file. Warnings (unknown keys) are
// returned even when err is nil. A *ValidationError is returned for invalid values.
func LoadFile(path string) (*Settings, []Issue, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, nil, err
	}
	s, warns, err := Parse(data)
	var ve *ValidationError
	if errors.As(err, &ve) {
		ve.File = path
	}
	return s, warns, err
}

// Parse decodes settings over the defaults and validates them.
func Parse(data []byte) (*Settings, []Issue, error) {
	s := Defaults()
	var root yaml.Node
	if err := yaml.Unmarshal(data, &root); err != nil {
		return nil, nil, &ValidationError{File: FileName, Issues: []Issue{{Key: "(file)", Message: "not valid YAML: " + err.Error()}}}
	}
	d := &decoder{}
	if len(root.Content) > 0 {
		doc := root.Content[0]
		if doc.Kind == yaml.MappingNode {
			d.decode(doc, reflect.ValueOf(s).Elem(), "")
		} else if !isNull(doc) {
			d.errs = append(d.errs, Issue{Key: "(file)", Line: doc.Line, Message: "top level must be a mapping"})
		}
	}
	d.errs = append(d.errs, validate(s, d.lines)...)
	if len(d.errs) > 0 {
		return nil, d.warns, &ValidationError{File: FileName, Issues: d.errs}
	}
	return s, d.warns, nil
}

// decoder walks the YAML tree against the Settings struct, so that unknown
// keys become warnings and type errors name their key.
type decoder struct {
	warns []Issue
	errs  []Issue
	lines map[string]int // key path -> line, for validation messages
}

func isNull(n *yaml.Node) bool {
	return n.Kind == yaml.ScalarNode && n.Tag == "!!null"
}

func join(prefix, key string) string {
	if prefix == "" {
		return key
	}
	return prefix + "." + key
}

// fieldsByTag maps yaml names to field values, flattening inline structs.
func fieldsByTag(v reflect.Value) map[string]reflect.Value {
	out := map[string]reflect.Value{}
	t := v.Type()
	for i := 0; i < t.NumField(); i++ {
		f := t.Field(i)
		tag := f.Tag.Get("yaml")
		name, opts, _ := strings.Cut(tag, ",")
		if strings.Contains(opts, "inline") {
			for k, fv := range fieldsByTag(v.Field(i)) {
				out[k] = fv
			}
			continue
		}
		if name == "" || name == "-" {
			continue
		}
		out[name] = v.Field(i)
	}
	return out
}

func (d *decoder) decode(n *yaml.Node, v reflect.Value, path string) {
	if d.lines == nil {
		d.lines = map[string]int{}
	}
	if path != "" {
		d.lines[path] = n.Line
	}
	if n.Kind == yaml.AliasNode {
		n = n.Alias
	}
	if isNull(n) && v.Kind() == reflect.Struct {
		return // an empty section keeps its defaults
	}
	switch v.Kind() {
	case reflect.Struct:
		if n.Kind != yaml.MappingNode {
			d.errs = append(d.errs, Issue{Key: path, Line: n.Line, Message: "expected a mapping"})
			return
		}
		fields := fieldsByTag(v)
		for i := 0; i+1 < len(n.Content); i += 2 {
			k, val := n.Content[i], n.Content[i+1]
			key := join(path, k.Value)
			fv, ok := fields[k.Value]
			if !ok {
				d.warns = append(d.warns, Issue{Key: key, Line: k.Line, Message: "unknown key, ignored"})
				continue
			}
			d.lines[key] = k.Line
			d.decode(val, fv, key)
		}
	case reflect.Map:
		if isNull(n) {
			v.Set(reflect.MakeMap(v.Type()))
			return
		}
		if n.Kind != yaml.MappingNode {
			d.errs = append(d.errs, Issue{Key: path, Line: n.Line, Message: "expected a mapping"})
			return
		}
		m := reflect.MakeMap(v.Type())
		for i := 0; i+1 < len(n.Content); i += 2 {
			k, val := n.Content[i], n.Content[i+1]
			key := join(path, k.Value)
			d.lines[key] = k.Line
			elem := reflect.New(v.Type().Elem()).Elem()
			if err := val.Decode(elem.Addr().Interface()); err != nil || val.Kind != yaml.ScalarNode {
				d.errs = append(d.errs, Issue{Key: key, Line: val.Line, Message: "expected " + kindName(elem.Type())})
				continue
			}
			m.SetMapIndex(reflect.ValueOf(k.Value), elem)
		}
		v.Set(m)
	default:
		tmp := reflect.New(v.Type())
		if v.Kind() != reflect.Slice && n.Kind != yaml.ScalarNode {
			d.errs = append(d.errs, Issue{Key: path, Line: n.Line, Message: "expected " + kindName(v.Type())})
			return
		}
		// yaml.v3 truncates floats into integers; an integer key must hold an integer.
		intMismatch := v.Kind() == reflect.Int && n.Tag != "!!int"
		if err := n.Decode(tmp.Interface()); err != nil || intMismatch {
			d.errs = append(d.errs, Issue{Key: path, Line: n.Line, Message: fmt.Sprintf("expected %s, got %q", kindName(v.Type()), n.Value)})
			return
		}
		if v.Kind() == reflect.Slice && tmp.Elem().IsNil() {
			tmp.Elem().Set(reflect.MakeSlice(v.Type(), 0, 0))
		}
		v.Set(tmp.Elem())
	}
}

func kindName(t reflect.Type) string {
	switch t.Kind() {
	case reflect.String:
		return "a string"
	case reflect.Bool:
		return "true or false"
	case reflect.Int:
		return "an integer"
	case reflect.Float64:
		return "a number"
	case reflect.Slice:
		return "a list of " + strings.TrimPrefix(kindName(t.Elem()), "a ") + "s"
	case reflect.Map:
		return "a mapping"
	}
	return t.String()
}

var (
	severities   = []string{"critical", "major", "minor", "nit"}
	phaseValues  = []string{"auto", "always", "never"}
	interactions = []string{"attach", "relay", "none"}
	retains      = []string{"run", "step", "phase", "iteration", "idle"}
)

// OwnerValues are the non-role values accepted in the ownership table.
var OwnerValues = []string{"nobody", "engine"}

func oneOf(v string, allowed []string) bool {
	for _, a := range allowed {
		if v == a {
			return true
		}
	}
	return false
}

func validate(s *Settings, lines map[string]int) []Issue {
	var out []Issue
	bad := func(key, format string, args ...any) {
		out = append(out, Issue{Key: key, Line: lines[key], Message: fmt.Sprintf(format, args...)})
	}
	enum := func(key, v string, allowed []string) {
		if !oneOf(v, allowed) {
			bad(key, "invalid value %q, must be one of: %s", v, strings.Join(allowed, ", "))
		}
	}
	nonEmpty := func(key, v string) {
		if strings.TrimSpace(v) == "" {
			bad(key, "must not be empty")
		}
	}
	rng := func(key string, v, lo, hi float64) {
		if v < lo || v > hi {
			bad(key, "invalid value %v, must be between %v and %v", v, lo, hi)
		}
	}
	positive := func(key string, v int) {
		if v < 1 {
			bad(key, "invalid value %d, must be at least 1", v)
		}
	}

	if s.Version != 1 {
		bad("version", "unsupported settings version %d, must be 1", s.Version)
	}
	nonEmpty("records.root", s.Records.Root)

	for _, name := range sortedKeys(s.Repos) {
		key := "repos." + name
		if strings.TrimSpace(name) == "" || strings.ContainsAny(name, "/ \t") {
			bad(key, "repository name must be a single word without spaces or slashes")
		}
		nonEmpty(key, s.Repos[name])
	}

	enum("decider.backend", s.Decider.Backend, []string{"claude", "jev"})
	nonEmpty("decider.model", s.Decider.Model)
	rng("decider.min_confidence", s.Decider.MinConfidence, 0, 1)
	if s.Decider.Backend == "jev" {
		nonEmpty("decider.jev.endpoint", s.Decider.Jev.Endpoint)
		nonEmpty("decider.jev.api_key_env", s.Decider.Jev.APIKeyEnv)
	}

	ph := s.Flow.Phases
	for _, p := range []struct{ k, v string }{
		{"spec", ph.Spec}, {"design", ph.Design}, {"plan", ph.Plan}, {"step_spec", ph.StepSpec},
		{"step_design", ph.StepDesign}, {"pair", ph.Pair}, {"document", ph.Document}, {"publish", ph.Publish},
	} {
		enum("flow.phases."+p.k, p.v, phaseValues)
	}

	enum("review.mode", s.Review.Mode, []string{"full", "economy"})
	enum("review.verdict", s.Review.Verdict, []string{"decider", "rule"})
	rng("review.threshold", s.Review.Threshold, 0, 10)
	positive("review.max_iterations", s.Review.MaxIterations)
	for i, sev := range s.Review.HardFailOn {
		if !oneOf(sev, severities) {
			bad("review.hard_fail_on", "invalid severity %q at position %d, must be one of: %s", sev, i+1, strings.Join(severities, ", "))
		}
	}
	for i, sev := range s.Review.RuleFailOn {
		if !oneOf(sev, severities) {
			bad("review.rule_fail_on", "invalid severity %q at position %d, must be one of: %s", sev, i+1, strings.Join(severities, ", "))
		}
	}
	for _, nl := range s.Review.Lanes.ByName() {
		key := "review.lanes." + nl.Name
		if nl.Lane.Weight < 0 {
			bad(key+".weight", "invalid value %v, must not be negative", nl.Lane.Weight)
		}
		if nl.Lane.External && nl.Lane.Enabled && len(nl.Lane.Command) == 0 {
			bad(key+".command", "an enabled external lane needs a command")
		}
	}

	for _, nr := range s.Roles.ByName() {
		key := "roles." + nr.Name
		nonEmpty(key+".model", nr.Role.Model)
		enum(key+".interaction", nr.Role.Interaction, interactions)
		enum(key+".retain", nr.Role.Retain, retains)
		if nr.Role.Retain == "idle" && nr.Name != "quick" {
			bad(key+".retain", "invalid value \"idle\", only the quick role may use it")
		}
	}

	positive("quick.idle_minutes", s.Quick.IdleMinutes)
	nonEmpty("quick.scratch_dir", s.Quick.ScratchDir)
	positive("sessions.nudge_after_idle_seconds", s.Sessions.NudgeAfterIdleSeconds)
	positive("sessions.task_timeout_minutes", s.Sessions.TaskTimeoutMinutes)
	nonEmpty("git.branch_prefix", s.Git.BranchPrefix)

	enum("documenter.mode", s.Documenter.Mode, []string{"agent", "cli"})
	enum("documenter.targets", s.Documenter.Targets, []string{"auto", "touched_repos", "workspace", "both"})
	nonEmpty("documenter.wiki_dir", s.Documenter.WikiDir)
	if s.Documenter.Mode == "cli" && len(s.Documenter.CLICommand) == 0 {
		bad("documenter.cli_command", "must not be empty when documenter.mode is cli")
	}

	nonEmpty("publish.base", s.Publish.Base)

	roleNames := []string{}
	for _, nr := range s.Roles.ByName() {
		roleNames = append(roleNames, nr.Name)
	}
	allowedOwners := append(roleNames, OwnerValues...)
	for _, p := range sortedKeys(s.Ownership) {
		if !oneOf(s.Ownership[p], allowedOwners) {
			bad("ownership."+p, "invalid owner %q, must be a role name or one of: %s", s.Ownership[p], strings.Join(OwnerValues, ", "))
		}
	}
	return out
}

func sortedKeys(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
