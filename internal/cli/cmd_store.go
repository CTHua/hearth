package cli

import (
	"context"
	"fmt"

	"github.com/CTHua/hearth/internal/apperr"
	"github.com/CTHua/hearth/internal/brand"
	"github.com/CTHua/hearth/internal/config"
	"github.com/CTHua/hearth/internal/core"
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
	file, err := config.MachineFile()
	if err != nil {
		return err
	}
	actions := core.NewMachine(file)
	if sub == "prune" {
		return actions.PruneStore(ctx, dryRun, s.output())
	}
	rows, err := actions.ListStore(ctx)
	if err != nil {
		return err
	}
	for _, row := range rows {
		fmt.Fprintf(s.out, "%s\t%d bytes\t%d project(s)\n", row.Path, row.Bytes, row.Projects)
	}
	return nil
}
