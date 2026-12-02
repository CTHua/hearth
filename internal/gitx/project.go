package gitx

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
)

// Worktree identifies the current checkout and the shared project settings.
type Worktree struct{ Root, Key, Exclude string }

// Project resolves the first (main or bare) worktree and the shared exclude file.
func (g *Git) Project(ctx context.Context, dir string) (Worktree, error) {
	var p Worktree
	top, err := g.Run(ctx, dir, "rev-parse", "--show-toplevel")
	if err != nil {
		return p, errors.New("run this command inside a git repo worktree")
	}
	super, err := g.Run(ctx, dir, "rev-parse", "--show-superproject-working-tree")
	if err != nil {
		return p, err
	}
	if super != "" {
		return p, errors.New("submodules cannot be personal projects")
	}
	list, err := g.Run(ctx, dir, "worktree", "list", "--porcelain", "-z")
	if err != nil {
		return p, err
	}
	first, _, _ := strings.Cut(list, "\x00")
	key, ok := strings.CutPrefix(first, "worktree ")
	if !ok {
		return p, errors.New("cannot find main worktree")
	}
	p.Key, err = filepath.EvalSymlinks(key)
	if err != nil {
		return p, err
	}
	p.Root, err = filepath.EvalSymlinks(strings.TrimSuffix(top, "\n"))
	if err != nil {
		return p, err
	}
	exclude, err := g.Run(ctx, dir, "rev-parse", "--path-format=absolute", "--git-path", "info/exclude")
	p.Exclude = strings.TrimSuffix(exclude, "\n")
	return p, err
}
