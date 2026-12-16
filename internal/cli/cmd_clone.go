package cli

import (
	"context"
	"fmt"

	"github.com/CTHua/hearth/internal/brand"
	"github.com/CTHua/hearth/internal/core"
)

func runClone(ctx context.Context, s streams, g globals, args []string) error {
	fs := newFlagSet("clone")
	var groups listFlag
	fs.Var(&groups, flagGroup, "")
	names, help, err := parseArgs(fs, args)
	if err != nil {
		return err
	}
	if help {
		fmt.Fprintf(s.out, "usage: %s clone [--group <group>]... [<name>...]\n", brand.Name)
		fmt.Fprintln(s.out, "--group includes every repo under products/<group>/, including subgroups")
		return nil
	}
	home, err := loadHome(s, g)
	if err != nil {
		return err
	}
	_, err = core.New(home).CloneWithGroups(ctx, names, groups, s.output())
	return err
}
