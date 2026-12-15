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
	"github.com/CTHua/hearth/internal/genfile"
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

// CheckoutPlan describes one store path. Problem is the error Ensure would
// return for a blocked path. Only modified checkouts can be replaced.
type CheckoutPlan struct {
	Path     string
	Status   genfile.Status
	Modified bool
	Problem  error
}

// Plan inspects a pin without creating directories or contacting the remote.
func Plan(ctx context.Context, g *gitx.Git, home string, s config.Skill, force bool) (CheckoutPlan, error) {
	rel, err := RelPath(s.URL, s.Commit)
	if err != nil {
		return CheckoutPlan{}, err
	}
	dest := filepath.Join(home, rel)
	plan := CheckoutPlan{Path: dest, Status: genfile.Conflict}
	if problem, symlink := checkout.CheckPath(home, filepath.ToSlash(rel)); problem != "" {
		if symlink {
			plan.Status = genfile.SymlinkBlocked
		}
		plan.Problem = errors.New(problem)
		return plan, nil
	}
	if _, err := os.Lstat(dest); os.IsNotExist(err) {
		plan.Status = genfile.Clone
		return plan, nil
	} else if err != nil {
		plan.Problem = err
		return plan, nil
	}
	modified, err := modifiedCheckout(ctx, g, dest, s.Commit)
	if err != nil {
		if ctx.Err() != nil {
			return CheckoutPlan{}, ctx.Err()
		}
		if !force {
			plan.Problem = err
			return plan, nil
		}
		// Even a failed verification is repairable with --force only
		// when the destination is the root of its own checkout.
		problem, rootErr := checkout.RootProblem(ctx, g, dest, dest)
		if rootErr != nil {
			return CheckoutPlan{}, rootErr
		}
		if problem != "" {
			plan.Problem = fmt.Errorf("%s is not a store checkout (%s); move it away yourself", dest, problem)
			return plan, nil
		}
	} else if !modified {
		plan.Status = genfile.Unchanged
		return plan, nil
	}
	plan.Modified = true
	if force {
		plan.Status = genfile.Overwrite
	} else {
		plan.Problem = modifiedError(dest)
	}
	return plan, nil
}

// Ensure reuses a verified checkout or installs a fresh clone at the pin.
func Ensure(ctx context.Context, g *gitx.Git, home string, s config.Skill, force bool) (path string, resultErr error) {
	plan, err := Plan(ctx, g, home, s, force)
	if err != nil {
		return "", err
	}
	if plan.Problem != nil {
		return "", plan.Problem
	}
	dest := plan.Path
	if plan.Status == genfile.Unchanged {
		return filepath.EvalSymlinks(dest)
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
	// Cloning can take time. Recheck the destination before moving it
	// aside, and never replace a checkout that appeared during a clone.
	plan, err = Plan(ctx, g, home, s, plan.Status == genfile.Overwrite)
	if err != nil {
		return "", err
	}
	if plan.Problem != nil {
		return "", plan.Problem
	}
	if plan.Status == genfile.Unchanged {
		return filepath.EvalSymlinks(dest)
	}
	if plan.Status == genfile.Overwrite {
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

func modifiedError(dir string) error {
	return fmt.Errorf("modified checkout %s; use --force to replace it", dir)
}

func verify(ctx context.Context, g *gitx.Git, dir, pin string) error {
	modified, err := modifiedCheckout(ctx, g, dir, pin)
	if err == nil && modified {
		return modifiedError(dir)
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
