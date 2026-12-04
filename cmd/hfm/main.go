// Command hfm is the howfastmake CLI and engine. M1 implements init and
// doctor; every other command of spec section 3 is registered and reports the
// milestone that will implement it.
package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/spf13/cobra"
)

// version is stamped at build time:
//
//	go build -ldflags "-X main.version=v0.1.0" ./cmd/hfm
var version = "dev"

// Exit codes, spec section 3.
const (
	exitOK      = 0
	exitFailure = 1
	exitUsage   = 2
	exitRefused = 3
)

// exitError carries an exit code with an error.
type exitError struct {
	code int
	err  error
}

func (e *exitError) Error() string { return e.err.Error() }
func (e *exitError) Unwrap() error { return e.err }

func usageErr(err error) error { return &exitError{code: exitUsage, err: err} }

// errSilentFailure is returned when the command already printed its result and
// only the exit code remains to be set (doctor with errors).
var errSilentFailure = errors.New("")

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

// app holds what commands share: output streams and the --json flag.
type app struct {
	stdout, stderr io.Writer
	json           bool
}

func run(args []string, stdout, stderr io.Writer) int {
	a := &app{stdout: stdout, stderr: stderr}
	root := a.rootCmd()
	root.SetArgs(args)
	root.SetOut(stdout)
	root.SetErr(stderr)
	err := root.Execute()
	if err == nil {
		return exitOK
	}
	code := exitFailure
	var ee *exitError
	if errors.As(err, &ee) {
		code = ee.code
	} else if isCobraUsageError(err) {
		code = exitUsage
	}
	if errors.Is(err, errSilentFailure) {
		return code
	}
	a.printError(err, code)
	return code
}

// isCobraUsageError recognises the argument errors cobra produces itself.
func isCobraUsageError(err error) bool {
	msg := err.Error()
	for _, p := range []string{"unknown command", "unknown flag", "unknown shorthand flag", "accepts ", "requires ", "invalid argument", "flag needs an argument"} {
		if strings.HasPrefix(msg, p) {
			return true
		}
	}
	return false
}

func (a *app) printError(err error, code int) {
	if a.json {
		a.printJSON(map[string]any{"ok": false, "error": err.Error(), "exit_code": code})
		return
	}
	fmt.Fprintf(a.stderr, "hfm: %v\n", err)
	if code == exitUsage {
		fmt.Fprintln(a.stderr, "Run 'hfm --help' for usage.")
	}
}

func (a *app) printJSON(v any) {
	enc := json.NewEncoder(a.stdout)
	enc.SetIndent("", "  ")
	_ = enc.Encode(v)
}

func (a *app) rootCmd() *cobra.Command {
	root := &cobra.Command{
		Use:           "hfm",
		Short:         "howfastmake: turn an intent into a pull request with a team of Claude Code roles",
		Version:       version,
		SilenceErrors: true,
		SilenceUsage:  true,
		Args:          noArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return cmd.Help()
		},
	}
	root.SetVersionTemplate("hfm {{.Version}}\n")
	root.PersistentFlags().BoolVar(&a.json, "json", false, "machine-readable JSON output")
	root.SetFlagErrorFunc(func(_ *cobra.Command, err error) error { return usageErr(err) })
	root.CompletionOptions.DisableDefaultCmd = true

	root.AddGroup(
		&cobra.Group{ID: "user", Title: "Commands for the user and the conductor:"},
		&cobra.Group{ID: "role", Title: "Commands for role sessions:"},
		&cobra.Group{ID: "internal", Title: "Internal:"},
	)
	root.SetHelpCommandGroupID("user")

	user := []*cobra.Command{
		a.initCmd(),
		a.doctorCmd(),
		group("repo", "Register, list and unregister code repositories",
			stub("add <path>", "Register a code repository and create its footprint", "M6", func(c *cobra.Command) {
				c.Flags().String("name", "", "repository name (default: directory name)")
			}),
			stub("ls", "List registered repositories with their asset version", "M6", nil),
			stub("rm <name>", "Unregister a repository without deleting its files", "M6", nil),
		),
		stub("chat", "Attach to the conductor, starting it if needed", "M7", nil),
		stub("start <intent.md>", "Start a run from an intent", "M4", func(c *cobra.Command) {
			c.Flags().String("name", "", "run slug (default: from the intent title)")
		}),
		stub("status", "Show the flow plan, role states, iteration and pending questions", "M4", func(c *cobra.Command) {
			c.Flags().Bool("watch", false, "keep refreshing")
		}),
		group("flow", "Show or change the flow plan",
			stub("show", "Show the flow plan with status and who decided each entry", "M5", nil),
			stub("skip <phase>", "Mark a pending phase skipped", "M5", stepFlag),
			stub("add <phase>", "Insert a phase instance", "M5", func(c *cobra.Command) {
				stepFlag(c)
				c.Flags().String("after", "", "insert after this phase")
			}),
			stub("rerun <phase>", "Run a finished phase again", "M5", stepFlag),
			stub("approve", "Accept the current step despite a failed review", "M5", stepFlag),
		),
		stub("quick <task>", "Give a small task to the quick role", "M5", func(c *cobra.Command) {
			c.Flags().String("repo", "", "run in this registered repository")
			c.Flags().Bool("new", false, "start a new session instead of reusing a warm one")
			c.Flags().Bool("wait", false, "block until the role reports and print its result")
		}),
		stub("answer <question-id> <text>", "Answer a relayed question", "M3", nil),
		stub("pause", "Start no new phase until resumed", "M5", nil),
		stub("resume", "Resume a paused run", "M5", nil),
		stub("abort", "Kill all run terminals and mark the run aborted", "M4", nil),
		stub("attach <role>", "Attach to a role's terminal", "M3", nil),
		stub("log", "Show the run's event log", "M4", func(c *cobra.Command) {
			c.Flags().Bool("follow", false, "keep printing new events")
		}),
	}
	role := []*cobra.Command{
		stub("report <done|blocked|failed>", "End or suspend the caller's current task", "M3", func(c *cobra.Command) {
			c.Flags().String("note", "", "short note")
			c.Flags().String("file", "", "path of the produced file")
		}),
		stub("msg <text>", "Send a routed message to another role", "M3", func(c *cobra.Command) {
			c.Flags().String("to", "", "target role")
		}),
		stub("ask <question>", "Queue a question for the user", "M3", nil),
		stub("guard", "PreToolUse hook entry point", "M3", nil),
		stub("context", "Print the caller's context bundle paths again", "M3", nil),
	}
	internal := []*cobra.Command{
		stub("daemon", "Run the engine", "M3", nil),
	}
	for _, c := range user {
		c.GroupID = "user"
		root.AddCommand(c)
	}
	for _, c := range role {
		c.GroupID = "role"
		root.AddCommand(c)
	}
	for _, c := range internal {
		c.GroupID = "internal"
		root.AddCommand(c)
	}
	return root
}

func noArgs(cmd *cobra.Command, args []string) error {
	if len(args) > 0 {
		return usageErr(fmt.Errorf("unknown command %q for %q", args[0], cmd.CommandPath()))
	}
	return nil
}

func stepFlag(c *cobra.Command) { c.Flags().Int("step", 0, "step number") }

// group is a command that only holds subcommands.
func group(name, short string, subs ...*cobra.Command) *cobra.Command {
	c := &cobra.Command{
		Use:   name,
		Short: short,
		Args:  noArgs,
		RunE:  func(cmd *cobra.Command, args []string) error { return cmd.Help() },
	}
	c.AddCommand(subs...)
	return c
}

// stub registers a command of a later milestone.
func stub(use, short, milestone string, flags func(*cobra.Command)) *cobra.Command {
	c := &cobra.Command{
		Use:   use,
		Short: short + " (" + milestone + ")",
		Args:  cobra.ArbitraryArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return fmt.Errorf("%s: not implemented yet (milestone %s)", strings.TrimPrefix(cmd.CommandPath(), "hfm "), milestone)
		},
	}
	if flags != nil {
		flags(c)
	}
	return c
}
