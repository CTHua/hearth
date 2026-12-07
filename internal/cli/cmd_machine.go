package cli

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"text/tabwriter"

	"github.com/CTHua/hearth/internal/apperr"
	"github.com/CTHua/hearth/internal/brand"
	"github.com/CTHua/hearth/internal/config"
	"github.com/CTHua/hearth/internal/core"
	"github.com/CTHua/hearth/internal/giturl"
	"github.com/CTHua/hearth/internal/gitx"
	"github.com/CTHua/hearth/internal/skill"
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

func runMachine(ctx context.Context, s streams, g globals, op string, args []string) error {
	fs := newFlagSet(op)
	var name, commit string
	var subdirs listFlag
	var force, all bool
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
		return nil
	}
	switch op {
	case "sync", "list":
		if len(pos) != 0 {
			return fmt.Errorf("%s takes no arguments", op)
		}
	case "pin":
		if len(pos) != 2 {
			return apperr.New(apperr.Usage, "skill pin takes an entry and a full commit SHA")
		}
	case "enable", "disable":
		if len(pos) == 0 {
			return fmt.Errorf("%s takes at least one name", op)
		}
	default:
		if len(pos) != 1 {
			return fmt.Errorf("%s takes exactly one argument", op)
		}
	}
	var wt gitx.Worktree
	var git *gitx.Git
	switch op {
	case "enable", "disable", "pin", "unpin", "sync", "list":
		git, err = gitx.New(ctx)
		if err != nil {
			return err
		}
		if !all {
			dir, err := startDir(g)
			if err != nil {
				return err
			}
			wt, err = git.Project(ctx, dir)
			if err != nil && op != "list" {
				return err
			}
		}
	}
	file, m, err := loadMachine()
	if err != nil {
		return err
	}
	idx := slices.IndexFunc(m.Projects, func(p config.Project) bool { return p.Path == wt.Key })
	p := config.Project{Path: wt.Key}
	if idx >= 0 {
		p = m.Projects[idx]
	}
	service := core.MachineSkills(&m, p)
	given := setFlags(fs)
	pin := givenValue(given, flagCommit, &commit)
	switch op {
	case "add":
		if _, err := giturl.StoreKey(pos[0]); err != nil {
			return err
		}
		result, err := service.AddSkill(ctx, core.AddSkillParams{
			URL: pos[0], Commit: pin, Name: givenValue(given, flagName, &name), Subdirs: subdirs,
		})
		if err != nil {
			return machineError(err, file)
		}
		for _, line := range result.Lines() {
			fmt.Fprintln(s.out, line)
		}
		fmt.Fprintln(s.out, result.EnableHint())
	case "update":
		result, err := service.UpdateSkill(ctx, pos[0], pin)
		if err != nil {
			return machineError(err, file)
		}
		if result.Unchanged {
			fmt.Fprintf(s.out, "skill %s is already pinned at %s; %s is unchanged\n", result.Name, result.To, file)
			return nil
		}
		fmt.Fprintf(s.out, "updated skill %s: %s -> %s; run `%s sync` in each project that uses it\n",
			result.Name, result.From, result.To, brand.Name)
	case "pin", "unpin":
		var override *string
		if op == "pin" {
			override = &pos[1]
		}
		if err := core.SetProjectPin(&m, p, pos[0], override); err != nil {
			return err
		}
	case "remove":
		affected, err := service.RemoveProjectSkill(pos[0])
		if err != nil {
			return machineError(err, file)
		}
		fmt.Fprintf(s.out, "removed skill %s\n", pos[0])
		for _, path := range affected {
			fmt.Fprintf(s.out, "no longer enabled in %s; run `%s sync` there to remove its links\n", path, brand.Name)
		}
	case "enable", "disable":
		var changed []string
		if op == "enable" {
			changed, err = service.EnableSkills(pos)
		} else {
			changed, err = service.DisableSkills(pos)
		}
		if err != nil {
			return machineError(err, file)
		}
		fmt.Fprintf(s.out, "%sd for %s: %s; run `%s sync`\n", op, wt.Key, strings.Join(changed, listSep), brand.Name)
		p.Skills = service.Home().Personal.Skills
		if idx < 0 {
			m.Projects = append(m.Projects, p)
		} else {
			m.Projects[idx] = p
		}
	case "list":
		return printMachineSkills(s, m, p)
	case "sync":
		if all {
			return core.SyncAllProjects(ctx, git, filepath.Dir(file), m, force, s.output())
		}
		if err := core.SyncProject(ctx, git, wt, filepath.Dir(file), m, p, force); err != nil {
			fmt.Fprintln(s.err, err)
			return apperr.Exit(apperr.ExitFailed)
		}
		fmt.Fprintf(s.out, "synced %s: %d skill(s) for %s\n", wt.Root, len(p.Skills), agentsLabel(m.Agents))
		return nil
	}
	if err := m.Save(file); err != nil {
		return err
	}
	fmt.Fprintf(s.out, "saved to %s\n", file)
	return nil
}

// printMachineSkills lists the personal catalog and the current project's
// choices; outside a git repo every skill shows as not enabled.
func printMachineSkills(s streams, m config.Machine, p config.Project) error {
	table := tabwriter.NewWriter(s.out, 0, 0, 2, ' ', 0)
	fmt.Fprintln(table, "NAME\tGROUP\tCOMMIT\tENABLED")
	for _, item := range skill.ExternalCatalog(m.Skills).Items() {
		group := item.Group
		if group == "" {
			group = noSource
		}
		commit := item.Skill.Commit
		if pin, pinned := p.Pins[item.Skill.Name]; pinned {
			commit = pin
		}
		enabled := noLabel
		if slices.Contains(p.Skills, item.Name) {
			enabled = yesLabel
		}
		fmt.Fprintf(table, "%s\t%s\t%s\t%s\n", item.Name, group, commit, enabled)
	}
	return table.Flush()
}

func loadMachine() (string, config.Machine, error) {
	file, err := config.MachineFile()
	if err != nil {
		return "", config.Machine{}, err
	}
	m, err := config.LoadMachine(file)
	if err != nil {
		return "", m, fmt.Errorf("%s: %w", file, err)
	}
	return file, m, nil
}

func machineError(err error, file string) error {
	var issue *apperr.Error
	if errors.As(err, &issue) {
		copy := *issue
		copy.Message = strings.NewReplacer(brand.TeamFile, file, brand.LocalFile, file).Replace(issue.Message)
		return &copy
	}
	return err
}
