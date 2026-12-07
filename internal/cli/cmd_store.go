package cli

import (
	"context"
	"fmt"
	"path/filepath"

	"github.com/CTHua/hearth/internal/apperr"
	"github.com/CTHua/hearth/internal/brand"
	"github.com/CTHua/hearth/internal/core"
	"github.com/CTHua/hearth/internal/gitx"
)

func runStore(ctx context.Context, s streams, _ globals, args []string) error {
	if len(args) == 0 {
		return apperr.New(apperr.Usage, "%s", brand.StoreUsage)
	}
	sub := args[0]
	fs := newFlagSet("store " + sub)
	var dryRun bool
	if sub == "prune" {
		fs.BoolVar(&dryRun, "dry-run", false, "list what would be removed")
	}
	pos, help, err := parseArgs(fs, args[1:])
	if err != nil {
		return err
	}
	if help || sub == "--help" || sub == "-h" {
		fmt.Fprintln(s.out, brand.StoreUsage)
		return nil
	}
	if (sub != "list" && sub != "prune") || len(pos) != 0 {
		return apperr.New(apperr.Usage, "%s", brand.StoreUsage)
	}
	file, m, err := loadMachine()
	if err != nil {
		return err
	}
	git, err := gitx.New(ctx)
	if err != nil {
		return err
	}
	home := filepath.Dir(file)
	if sub == "prune" {
		return core.PruneStore(ctx, git, home, m, dryRun, s.output())
	}
	rows, err := core.ListStore(ctx, git, home, m)
	if err != nil {
		return err
	}
	for _, row := range rows {
		fmt.Fprintf(s.out, "%s\t%d bytes\t%d project(s)\n", row.Path, row.Bytes, row.Projects)
	}
	return nil
}
