// Package store installs detached checkouts shared by personal projects.
package store

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/CTHua/hearth/internal/checkout"
	"github.com/CTHua/hearth/internal/config"
	"github.com/CTHua/hearth/internal/dirswap"
	"github.com/CTHua/hearth/internal/giturl"
	"github.com/CTHua/hearth/internal/gitx"
	"github.com/CTHua/hearth/internal/skill"
)

// Dir is the directory under the personal home that holds every checkout.
const Dir = "skills"

// RelPath returns the checkout path under the personal home for a validated pin.
func RelPath(url, pin string) (string, error) {
	key, err := giturl.StoreKey(url)
	if err != nil {
		return "", err
	}
	return filepath.Join(Dir, key+"@"+pin), nil
}

// Ensure reuses a verified checkout or installs a fresh clone at the pin.
func Ensure(ctx context.Context, g *gitx.Git, home string, s config.Skill, force bool) (path string, resultErr error) {
	rel, err := RelPath(s.URL, s.Commit)
	if err != nil {
		return "", err
	}
	if problem := checkout.PathProblem(home, rel); problem != "" {
		return "", errors.New(problem)
	}
	dest := filepath.Join(home, rel)
	_, err = os.Lstat(dest)
	exists := err == nil
	if exists {
		err = verify(ctx, g, dest, s.Commit)
		if err == nil {
			return filepath.EvalSymlinks(dest)
		}
		if !force {
			return "", err
		}
		problem, rootErr := checkout.RootProblem(ctx, g, dest, dest)
		if rootErr != nil {
			return "", rootErr
		}
		if problem != "" {
			return "", fmt.Errorf("%s is not a store checkout (%s); move it away yourself", dest, problem)
		}
	} else if !os.IsNotExist(err) {
		return "", err
	}
	parent := filepath.Dir(dest)
	if err := os.MkdirAll(parent, 0755); err != nil {
		return "", err
	}
	tmp, err := os.MkdirTemp(parent, ".clone-*")
	if err != nil {
		return "", err
	}
	keep := false
	defer func() {
		if !keep {
			resultErr = errors.Join(resultErr, os.RemoveAll(tmp))
		}
	}()
	next := filepath.Join(tmp, "new")
	if err = skill.CloneAtPin(ctx, g, s, s.URL, next, io.Discard); err != nil {
		return "", err
	}
	if err = verify(ctx, g, next, s.Commit); err != nil {
		return "", err
	}
	if exists {
		err = dirswap.Replace(dest, next, filepath.Join(tmp, "old"))
		var stranded *dirswap.StrandedError
		keep = errors.As(err, &stranded)
	} else {
		err = os.Rename(next, dest)
	}
	if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(dest)
}

func verify(ctx context.Context, g *gitx.Git, dir, pin string) error {
	modified, err := modifiedCheckout(ctx, g, dir, pin)
	if err == nil && modified {
		return fmt.Errorf("modified checkout %s; use --force to replace it", dir)
	}
	return err
}

func modifiedCheckout(ctx context.Context, g *gitx.Git, dir, pin string) (bool, error) {
	problem, err := checkout.RootProblem(ctx, g, dir, dir)
	if err != nil {
		return false, err
	}
	if problem != "" {
		return false, errors.New(problem)
	}
	head, detached, err := skill.HeadState(ctx, g, dir)
	if err != nil {
		return false, err
	}
	status, err := g.Run(ctx, dir, "--no-optional-locks", "status", "--porcelain", "--untracked-files=no", "--ignore-submodules=untracked")
	if err != nil {
		return false, err
	}
	return head != pin || !detached || status != "", nil
}
