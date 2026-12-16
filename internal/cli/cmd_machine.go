package cli

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"text/tabwriter"

	"github.com/CTHua/hearth/internal/apperr"
	"github.com/CTHua/hearth/internal/brand"
	"github.com/CTHua/hearth/internal/config"
	"github.com/CTHua/hearth/internal/core"
	"github.com/CTHua/hearth/internal/gitx"
)

func machineCommand(rest []string) (string, []string, bool) {
	if rest[0] == "sync" {
		return "sync", rest[1:], true
	}
	if rest[0] == "skill" && len(rest) > 1 {
		switch rest[1] {
		case "add", "update", "pin", "unpin", "remove", "list", "enable", "disable", "sync":
			return rest[1], rest[2:], true
		}
	}
	return "", nil, false
}

func runMachine(ctx context.Context, s streams, g globals, op string, args []string, topSync bool) error {
	fs := newFlagSet(op)
	var name, commit string
	var subdirs listFlag
	var force, all, check, verbose bool
	if op == "add" {
		fs.StringVar(&name, flagName, "", "")
		fs.Var(&subdirs, flagSubdir, "")
	}
	if op == "add" || op == "update" {
		fs.StringVar(&commit, flagCommit, "", "")
	}
	if op == "sync" {
		fs.BoolVar(&force, "force", false, "")
		fs.BoolVar(&all, "all", false, "sync every registered worktree")
	}
	if topSync {
		fs.BoolVar(&check, flagCheck, false, "preview changes in the current worktree")
		fs.BoolVar(&verbose, flagVerbose, false, "include unchanged paths with --check")
	}
	pos, help, err := parseArgs(fs, args)
	if err != nil {
		return err
	}
	if help {
		switch op {
		case "pin":
			fmt.Fprintf(s.out, "usage: %s skill pin <entry> <commit>\n", brand.Name)
			return nil
		case "unpin":
			fmt.Fprintf(s.out, "usage: %s skill unpin <entry>\n", brand.Name)
			return nil
		}
		fmt.Fprintf(s.out, "%s %s options:\n", brand.Name, op)
		fs.SetOutput(s.out)
		fs.PrintDefaults()
		if topSync {
			fmt.Fprint(s.out, syncCheckHelp)
		}
		return nil
	}
	if check && all {
		return apperr.New(apperr.Usage, checkAllError)
	}
	if verbose && !check {
		return apperr.New(apperr.Usage, "sync --verbose requires --check")
	}
	switch op {
	case "sync", "list":
		if len(pos) != 0 {
			return apperr.New(apperr.Usage, "%s takes no arguments", op)
		}
	case "pin":
		if len(pos) != 2 {
			return apperr.New(apperr.Usage, "skill pin takes an entry and a full commit SHA")
		}
	case "enable", "disable":
		if len(pos) == 0 {
			return apperr.New(apperr.Usage, "%s takes at least one name", op)
		}
	default:
		if len(pos) != 1 {
			return apperr.New(apperr.Usage, "%s takes exactly one argument", op)
		}
	}
	file, err := config.MachineFile()
	if err != nil {
		return err
	}
	service := core.NewMachine(file)
	switch op {
	case "enable", "disable", "pin", "unpin", "list", "sync":
		if op == "sync" && all {
			return service.SyncAllProjects(ctx, force, s.output())
		}
		dir, err := startDir(g)
		if err != nil {
			return err
		}
		if op == "list" {
			rows, err := service.ListSkills(ctx, dir)
			if err != nil {
				return err
			}
			return printMachineSkills(s, rows)
		}
		return runProjectAction(ctx, s, file, dir, op, pos, force, check, verbose)
	}
	given := setFlags(fs)
	pin := givenValue(given, flagCommit, &commit)
	switch op {
	case "add":
		result, err := service.AddSkill(ctx, core.AddSkillParams{
			URL: pos[0], Commit: pin, Name: givenValue(given, flagName, &name), Subdirs: subdirs,
		})
		if result.Skill.Name == "" && err != nil {
			return err
		}
		for _, line := range result.Lines() {
			fmt.Fprintln(s.out, line)
		}
		fmt.Fprintln(s.out, result.EnableHint())
		if err != nil {
			return err
		}
	case "update":
		result, err := service.UpdateSkill(ctx, pos[0], pin)
		if result.Name == "" && err != nil {
			return err
		}
		if result.Unchanged {
			fmt.Fprintf(s.out, "skill %s is already pinned at %s; %s is unchanged\n", result.Name, result.To, file)
			return err
		}
		fmt.Fprintf(s.out, "updated skill %s: %s -> %s; run `%s sync` in each project that uses it\n",
			result.Name, result.From, result.To, brand.Name)
		if err != nil {
			return err
		}
	case "remove":
		affected, err := service.RemoveSkill(pos[0])
		if affected == nil && err != nil {
			return err
		}
		fmt.Fprintf(s.out, "removed skill %s\n", pos[0])
		for _, path := range affected {
			fmt.Fprintf(s.out, "no longer enabled in %s; run `%s sync` there to remove its links\n", path, brand.Name)
		}
		if err != nil {
			return err
		}
	}
	fmt.Fprintf(s.out, "saved to %s\n", file)
	return nil
}

// runProjectAction runs the same selection or worktree sync used by the project UI.
func runProjectAction(ctx context.Context, s streams, file, dir, op string, names []string,
	force, check, verbose bool,
) error {
	git, err := gitx.New(ctx)
	if err != nil {
		return err
	}
	wt, err := git.Project(ctx, dir)
	if err != nil {
		return err
	}
	if check {
		items, err := core.NewProjectToRead(git, wt, file).CheckSync(ctx, force)
		if err != nil {
			return err
		}
		return printSyncCheck(s, items, verbose)
	}
	actions, err := core.NewProject(git, wt, file)
	if err != nil {
		return err
	}
	var changed []string
	switch op {
	case "sync":
		_, err := actions.SyncWithForce(ctx, force, s.output())
		return err
	case "pin":
		err = actions.Pin(names[0], names[1])
	case "unpin":
		err = actions.Unpin(names[0])
	case "enable":
		changed, err = actions.EnableSkills(names)
	case "disable":
		changed, err = actions.DisableSkills(names)
	}
	if changed != nil {
		_, writeErr := fmt.Fprintf(s.out, "%sd for %s: %s; run `%s sync`\n", op, wt.Key, strings.Join(changed, listSep), brand.Name)
		if writeErr != nil {
			return errors.Join(err, writeErr)
		}
	}
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(s.out, "saved to %s\n", file)
	return err
}

// printMachineSkills lists the personal catalog and the current project's
// choices; outside a git repo every skill shows as not enabled.
func printMachineSkills(s streams, rows []core.CatalogSkillRow) error {
	table := tabwriter.NewWriter(s.out, 0, 0, 2, ' ', 0)
	fmt.Fprintln(table, "NAME\tGROUP\tCOMMIT\tENABLED")
	for _, item := range rows {
		group := item.Group
		if group == "" {
			group = noSource
		}
		enabled := noLabel
		if item.Enabled {
			enabled = yesLabel
		}
		fmt.Fprintf(table, "%s\t%s\t%s\t%s\n", item.Name, group, item.Commit, enabled)
	}
	return table.Flush()
}
