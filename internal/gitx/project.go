package gitx

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/CTHua/hearth/internal/apperr"
)

// notWorktreeMessages are how git says a directory is outside any repository
// or inside one with no work tree, such as a bare repo. The check runs git
// under untranslatedLocale so a translated git says them the same way.
var notWorktreeMessages = []string{"not a git repository", "must be run in a work tree"}

// untranslatedLocale makes git print its messages in English; under the C
// locale gettext also ignores LANGUAGE.
var untranslatedLocale = []string{"LC_ALL=C"}

// Worktree identifies the current checkout and the shared project settings.
type Worktree struct{ Root, Key, Exclude string }

func outsideWorktree(stderr string) bool {
	for _, message := range notWorktreeMessages {
		if strings.Contains(stderr, message) {
			return true
		}
	}
	return false
}

// Project resolves the first (main or bare) worktree and the shared exclude file.
func (g *Git) Project(ctx context.Context, dir string) (Worktree, error) {
	var p Worktree
	top, err := g.runEnv(ctx, untranslatedLocale, dir, "rev-parse", "--show-toplevel")
	if err != nil {
		if ctx.Err() != nil {
			return p, ctx.Err()
		}
		// Only git's own "not a repository" answer is a usage error; others,
		// such as a refused dubious-ownership repo, keep git's diagnosis.
		var runErr *RunError
		if errors.As(err, &runErr) && outsideWorktree(runErr.Stderr) {
			return p, apperr.New(apperr.Usage, "run this command inside a git repo worktree")
		}
		return p, err
	}
	super, err := g.Run(ctx, dir, "rev-parse", "--show-superproject-working-tree")
	if err != nil {
		return p, err
	}
	if super != "" {
		return p, apperr.New(apperr.Usage, "submodules cannot be personal projects")
	}
	p.Key, _, err = g.worktreeList(ctx, dir)
	if err != nil {
		return p, err
	}
	p.Root, err = filepath.EvalSymlinks(strings.TrimSuffix(top, "\n"))
	if err != nil {
		return p, err
	}
	p.Exclude, err = g.ExcludePath(ctx, dir)
	return p, err
}

// ExcludePath resolves the shared exclude file, including for a bare project.
func (g *Git) ExcludePath(ctx context.Context, dir string) (string, error) {
	exclude, err := g.Run(ctx, dir, "rev-parse", "--path-format=absolute", "--git-path", "info/exclude")
	return strings.TrimSuffix(exclude, "\n"), err
}

func (g *Git) worktreeList(ctx context.Context, dir string) (string, []string, error) {
	list, err := g.Run(ctx, dir, "worktree", "list", "--porcelain", "-z")
	if err != nil {
		return "", nil, err
	}
	var key string
	var paths []string
	for record := range strings.SplitSeq(strings.TrimSuffix(list, "\x00\x00"), "\x00\x00") {
		fields := strings.Split(record, "\x00")
		path, ok := strings.CutPrefix(fields[0], "worktree ")
		if !ok || !filepath.IsAbs(path) {
			return "", nil, errors.New("cannot identify worktree")
		}
		if key == "" {
			key, err = filepath.EvalSymlinks(path)
			if err != nil {
				return "", nil, err
			}
		}
		if !slices.Contains(fields[1:], "bare") {
			paths = append(paths, path)
		}
	}
	return key, paths, nil
}

// LooksLikeRepo reports whether dir has a .git entry, or the HEAD file and
// the objects and refs directories of a bare repo. Names alone are not
// enough: an ordinary directory may happen to have files called that.
func LooksLikeRepo(dir string) bool {
	if _, err := os.Lstat(filepath.Join(dir, ".git")); !os.IsNotExist(err) {
		return true
	}
	head, err := os.Lstat(filepath.Join(dir, "HEAD"))
	if err != nil || !head.Mode().IsRegular() {
		return false
	}
	for _, name := range []string{"objects", "refs"} {
		info, err := os.Lstat(filepath.Join(dir, name))
		if err != nil || !info.IsDir() {
			return false
		}
	}
	return true
}

// ErrNotProject marks a registration that no longer names a main checkout or bare repo.
var ErrNotProject = errors.New("not a registered git repo root")

// VisitWorktrees calls visit for each existing checkout of the registered repo.
// It checks ownership before each visit: Git can discover an unrelated parent
// repo at a stale path. A failed visit does not prevent the remaining visits.
func (g *Git) VisitWorktrees(ctx context.Context, key string, visit func(Worktree) error) error {
	info, err := os.Stat(key)
	if os.IsNotExist(err) || (err == nil && !info.IsDir()) {
		return fmt.Errorf("%s: %w", key, ErrNotProject)
	}
	if err != nil {
		return err
	}
	main, paths, err := g.worktreeList(ctx, key)
	if err != nil {
		// Missing Git metadata means an ordinary directory. A damaged repo or
		// a permissions failure needs attention before worktree links can be counted.
		if LooksLikeRepo(key) {
			return err
		}
		return fmt.Errorf("%s: %w", key, ErrNotProject)
	}
	if main != key {
		mainInfo, err := os.Stat(main)
		if err != nil {
			return err
		}
		if !os.SameFile(info, mainInfo) {
			return fmt.Errorf("%s: %w", key, ErrNotProject)
		}
	}
	var failures []error
	for _, path := range paths {
		if err := ctx.Err(); err != nil {
			return err
		}
		physical, err := filepath.EvalSymlinks(path)
		if os.IsNotExist(err) {
			continue
		}
		if err == nil {
			// Project rechecks the worktree list. Quadratic in worktrees for one
			// repo; revisit if personal repos routinely have hundreds of them.
			var wt Worktree
			wt, err = g.Project(ctx, path)
			if err == nil && (wt.Key != main || wt.Root != physical) {
				err = fmt.Errorf("worktree no longer belongs to %s", key)
			}
			if err == nil {
				err = visit(wt)
			}
		}
		if err != nil {
			failures = append(failures, fmt.Errorf("%s: %w", path, err))
		}
	}
	return errors.Join(failures...)
}
