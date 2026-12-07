package cli

import (
	"context"
	"errors"
	"fmt"

	"github.com/CTHua/hearth/internal/apperr"
	"github.com/CTHua/hearth/internal/brand"
	"github.com/CTHua/hearth/internal/config"
	"github.com/CTHua/hearth/internal/core"
	"github.com/CTHua/hearth/internal/gitx"
	"github.com/CTHua/hearth/internal/tui"
)

// runDefault opens the appropriate terminal UI or prints help.
func runDefault(ctx context.Context, s streams, g globals) error {
	return runUIEntry(ctx, s, g, false)
}

func runUIEntry(ctx context.Context, s streams, g globals, explicit bool) error {
	root, err := findRoot(g)
	if isNoRoot(err) {
		return runProjectEntry(ctx, s, g, explicit)
	}
	if err != nil {
		return err
	}
	if !g.terminal {
		printUsage(s.out)
		return nil
	}
	home, err := loadRoot(s, root)
	if err != nil {
		return err
	}
	return showUI(ctx, s, home)
}

func runProjectEntry(ctx context.Context, s streams, g globals, explicit bool) error {
	dir, err := startDir(g)
	if err != nil {
		return err
	}
	git, err := gitx.New(ctx)
	var wt gitx.Worktree
	if err == nil {
		wt, err = git.Project(ctx, dir)
	}
	if err != nil {
		if explicit || ctx.Err() != nil {
			return err
		}
		// With no usable git worktree the default entry is the setup help.
		printUsage(s.out)
		_, err = fmt.Fprintf(s.out, "\nno %s here or in any parent directory; run `%s init <dir>` first\n", brand.TeamFile, brand.Name)
		return err
	}
	if !g.terminal {
		printUsage(s.out)
		return nil
	}
	file, err := config.MachineFile()
	if err != nil {
		return err
	}
	actions, err := core.NewProject(git, wt, file)
	if err != nil {
		return err
	}
	syncOnQuit, err := openProjectUI(ctx, actions)
	if err != nil || !syncOnQuit {
		return err
	}
	return runCommand(ctx, s, g, []string{"sync"})
}

// isNoRoot reports whether the root search ended without a team file; a
// -C that names no directory is a usage error and is reported as one.
func isNoRoot(err error) bool {
	var noRoot *config.NoRootError
	return errors.As(err, &noRoot)
}

func runUI(ctx context.Context, s streams, g globals, args []string) error {
	fs := newFlagSet("ui")
	positional, help, err := parseArgs(fs, args)
	if err != nil {
		return err
	}
	if help {
		fmt.Fprintf(s.out, "usage: %s ui\n", brand.Name)
		return nil
	}
	if len(positional) > 0 {
		return apperr.New(apperr.Usage, "ui takes no arguments")
	}
	if !g.terminal {
		return apperr.New(apperr.Usage, "ui needs a terminal: stdin and stdout must both be terminals")
	}
	return runUIEntry(ctx, s, g, true)
}

// showUI runs the terminal UI on a home repo that passed the version gate.
// When the user quit with choices saved but not synced, it then syncs as
// `sync` does, printing to the terminal the UI has left; the exit code is
// that sync's.
func showUI(ctx context.Context, s streams, home *config.Home) error {
	actions := core.New(home)
	syncOnQuit, err := openUI(ctx, actions)
	if err != nil || !syncOnQuit {
		return err
	}
	_, err = actions.Sync(ctx, false, s.output())
	return err
}

// openUI runs the terminal UI and reports whether to sync after it.
// Tests swap it through export_test.go, since the real UI needs a terminal.
var openUI = func(ctx context.Context, actions core.Actions) (bool, error) {
	return tui.Run(ctx, actions)
}

// openProjectUI is the corresponding entry for a personal project worktree.
var openProjectUI = tui.RunProject
