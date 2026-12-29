package cli

import (
	"context"
	"fmt"

	"github.com/CTHua/hearth/internal/apperr"
	"github.com/CTHua/hearth/internal/brand"
	"github.com/CTHua/hearth/internal/core"
)

func runCode(_ context.Context, s streams, g globals, args []string) error {
	if len(args) == 0 {
		return apperr.New(apperr.Usage, "code needs a subcommand: workspace")
	}
	if args[0] != "workspace" {
		return apperr.New(apperr.Usage, "unknown code subcommand %q; choose workspace", args[0])
	}
	fs := newFlagSet("code workspace")
	positional, help, err := parseArgs(fs, args[1:])
	if err != nil {
		return err
	}
	if help {
		fmt.Fprintf(s.out, "usage: %s code workspace\n", brand.Name)
		return nil
	}
	if len(positional) > 0 {
		return apperr.New(apperr.Usage, "code workspace takes no arguments")
	}
	home, err := loadHome(s, g)
	if err != nil {
		return err
	}
	if err := core.New(home).CreateWorkspace(); err != nil {
		return err
	}
	fmt.Fprintf(s.out, "created %s\n", brand.WorkspaceFile)
	return nil
}
