package main

import (
	"errors"
	"fmt"
	"os"

	"github.com/spf13/cobra"

	"github.com/soljarka/howfastmake/internal/doctor"
	"github.com/soljarka/howfastmake/internal/records"
)

// newDoctorEnv builds the doctor environment; tests replace it.
var newDoctorEnv = doctor.SystemEnv

// getwd is the workspace directory lookup; tests replace it.
var getwd = os.Getwd

func (a *app) initCmd() *cobra.Command {
	var force, upgrade bool
	c := &cobra.Command{
		Use:   "init",
		Short: "Create .hfm/ and .claude/ content in this directory",
		Long: "Create .hfm/ and .claude/ content in the current directory (spec section 4).\n" +
			"An existing file is never overwritten unless --force is given.",
		Args: noArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if upgrade {
				return errors.New("init --upgrade: not implemented yet (milestone M6)")
			}
			root, err := getwd()
			if err != nil {
				return err
			}
			res, err := records.Init(root, force)
			if err != nil {
				return err
			}
			if a.json {
				a.printJSON(struct {
					OK bool `json:"ok"`
					*records.InitResult
				}{true, res})
				return nil
			}
			for _, f := range res.Files {
				fmt.Fprintf(a.stdout, "%-12s %s\n", f.Action, f.Path)
			}
			fmt.Fprintf(a.stdout, "\nhfm init: %d created, %d overwritten, %d skipped (assets %s) in %s\n",
				res.Count(records.Created), res.Count(records.Overwritten), res.Count(records.Skipped),
				res.AssetsVersion, res.Root)
			if n := res.Count(records.Skipped); n > 0 {
				fmt.Fprintf(a.stdout, "%d existing files were left alone; use --force to overwrite them.\n", n)
			}
			return nil
		},
	}
	c.Flags().BoolVar(&force, "force", false, "overwrite existing files with the shipped versions")
	c.Flags().BoolVar(&upgrade, "upgrade", false, "update unedited assets from an older version (M6)")
	return c
}

func (a *app) doctorCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "doctor",
		Short: "Check prerequisites, settings and workspace files",
		Args:  noArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			cwd, err := getwd()
			if err != nil {
				return err
			}
			ws, err := records.FindWorkspace(cwd)
			if err != nil {
				return err
			}
			if ws == "" {
				ws = cwd
			}
			rep := doctor.Run(newDoctorEnv(ws))
			ok, warn, errs := rep.Counts()
			if a.json {
				a.printJSON(rep)
			} else {
				for _, c := range rep.Checks {
					fmt.Fprintf(a.stdout, "%-6s %-18s %s\n", c.Status, c.Name, c.Detail)
				}
				fmt.Fprintf(a.stdout, "\nhfm doctor: %d ok, %d warnings, %d errors (workspace %s)\n", ok, warn, errs, rep.Workspace)
			}
			if !rep.OK {
				return &exitError{code: exitFailure, err: errSilentFailure}
			}
			return nil
		},
	}
}
