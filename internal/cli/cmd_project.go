package cli

import (
	"context"
	"fmt"

	"github.com/CTHua/hearth/internal/apperr"
	"github.com/CTHua/hearth/internal/brand"
	"github.com/CTHua/hearth/internal/config"
	"github.com/CTHua/hearth/internal/core"
)

func runProject(ctx context.Context, s streams, g globals, args []string) error {
	if len(args) == 0 {
		return apperr.New(apperr.Usage, "%s", brand.ProjectUsage)
	}
	sub := args[0]
	fs := newFlagSet("project " + sub)
	pos, help, err := parseArgs(fs, args[1:])
	if err != nil {
		return err
	}
	if help || sub == "--help" || sub == "-h" {
		fmt.Fprintln(s.out, brand.ProjectUsage)
		return nil
	}
	switch sub {
	case "list":
		if len(pos) != 0 {
			return apperr.New(apperr.Usage, "project list takes no arguments")
		}
	case "remove":
		if len(pos) > 1 {
			return apperr.New(apperr.Usage, "project remove takes at most one path")
		}
	default:
		return apperr.New(apperr.Usage, "%s", brand.ProjectUsage)
	}
	file, err := config.MachineFile()
	if err != nil {
		return err
	}
	actions := core.NewMachine(file)
	if sub == "list" {
		projects, err := actions.ListProjects()
		if err != nil {
			return err
		}
		for _, p := range projects {
			fmt.Fprintf(s.out, "%s\t%d skill(s)\n", p.Path, len(p.Skills))
		}
		return nil
	}
	dir, err := startDir(g)
	if err != nil {
		return err
	}
	var path *string
	if len(pos) == 1 {
		path = &pos[0]
	}
	key, err := actions.RemoveProject(ctx, dir, path)
	if err != nil {
		return err
	}
	fmt.Fprintf(s.out, "removed project %s\n", key)
	return nil
}
