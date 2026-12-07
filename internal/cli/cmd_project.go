package cli

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"github.com/CTHua/hearth/internal/apperr"
	"github.com/CTHua/hearth/internal/brand"
	"github.com/CTHua/hearth/internal/core"
	"github.com/CTHua/hearth/internal/gitx"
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
	file, m, err := loadMachine()
	if err != nil {
		return err
	}
	if sub == "list" {
		for _, p := range m.Projects {
			fmt.Fprintf(s.out, "%s\t%d skill(s)\n", p.Path, len(p.Skills))
		}
		return nil
	}
	git, err := gitx.New(ctx)
	if err != nil {
		return err
	}
	dir, err := startDir(g)
	if err != nil {
		return err
	}
	var key string
	if len(pos) == 0 {
		wt, err := git.Project(ctx, dir)
		if err != nil {
			return err
		}
		key = wt.Key
	} else {
		key = pos[0]
		if !filepath.IsAbs(key) {
			if !filepath.IsAbs(dir) {
				cwd, err := os.Getwd()
				if err != nil {
					return err
				}
				dir = cwd + string(filepath.Separator) + dir
			}
			// Keep ".." until the project lookup has resolved preceding symlinks.
			key = dir + string(filepath.Separator) + key
		}
	}
	if err := core.RemoveProject(ctx, git, filepath.Dir(file), &m, key); err != nil {
		return err
	}
	if err := m.Save(file); err != nil {
		return err
	}
	fmt.Fprintf(s.out, "removed project %s\n", key)
	return nil
}
