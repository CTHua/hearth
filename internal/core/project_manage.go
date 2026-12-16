package core

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"syscall"

	"github.com/CTHua/hearth/internal/apperr"
	"github.com/CTHua/hearth/internal/config"
	"github.com/CTHua/hearth/internal/gitx"
	"github.com/CTHua/hearth/internal/skill"
	"github.com/CTHua/hearth/internal/store"
)

// setProjectPin changes the current project's override for a catalog entry.
// A nil commit restores the catalog pin, including for an unregistered project.
func setProjectPin(m *config.Machine, p config.Project, name string, commit *string) error {
	team := config.Team{Skills: m.Skills}
	entry, ok := team.FindSkill(name)
	if !ok {
		return apperr.New(apperr.Usage, "unknown skill entry %q", name)
	}
	if commit == nil {
		delete(p.Pins, entry.Name)
	} else {
		if _, err := team.WithSkillCommit(entry.Name, *commit); err != nil {
			return apperr.New(apperr.Usage, "%v", err)
		}
		if p.Pins == nil {
			p.Pins = make(map[string]string)
		}
		p.Pins[entry.Name] = *commit
	}
	updateProject(m, p, commit != nil)
	return nil
}

// updateProject keeps a project's position. Only a first choice or pin registers it.
func updateProject(m *config.Machine, p config.Project, register bool) {
	for i := range m.Projects {
		if m.Projects[i].Path == p.Path {
			m.Projects[i] = p
			return
		}
	}
	if register {
		m.Projects = append(m.Projects, p)
	}
}

// syncAllProjects syncs every registered worktree. Missing projects only warn.
func syncAllProjects(ctx context.Context, g *gitx.Git, home string, m config.Machine, force bool, out Output) error {
	failed := 0
	for _, p := range m.Projects {
		err := g.VisitWorktrees(ctx, p.Path, func(wt gitx.Worktree) error {
			root, err := config.FindRoot(wt.Root)
			var missing *config.NoRootError
			if err == nil {
				fmt.Fprintf(out.Err, "warning: skipping %s inside Home Repo %s\n", wt.Root, root)
				return nil
			}
			if !errors.As(err, &missing) {
				return err
			}
			if _, err := syncProject(ctx, g, wt, home, m, p, true, force); err != nil {
				return err
			}
			fmt.Fprintf(out.Out, "synced %s\n", wt.Root)
			return nil
		})
		if errors.Is(err, gitx.ErrNotProject) {
			fmt.Fprintf(out.Err, "warning: skipping %v\n", err)
		} else if err != nil {
			fmt.Fprintln(out.Err, err)
			failed++
		}
		if err := ctx.Err(); err != nil {
			return err
		}
	}
	return failedExit(failed)
}

// removeProject cleans the registered worktrees before dropping the config row.
// A failed cleanup leaves the registration available for a retry.
func removeProject(ctx context.Context, g *gitx.Git, home string, m *config.Machine, path string) error {
	// Resolve existing parents even when the project itself is gone (for
	// example /var on macOS). Old missing paths stay as written on load.
	key, known := resolveExisting(path)
	given, statErr := os.Stat(path)
	idx := slices.IndexFunc(m.Projects, func(p config.Project) bool {
		if p.Path == path {
			return true
		}
		// On a case-insensitive volume two spellings can name one directory.
		if statErr == nil {
			if info, err := os.Stat(p.Path); err == nil && os.SameFile(given, info) {
				return true
			}
		}
		registered, ok := resolveExisting(p.Path)
		return known && ok && registered == key
	})
	if idx < 0 {
		return apperr.New(apperr.Usage, "project is not registered: %s", path)
	}
	path = m.Projects[idx].Path
	storeRoot := filepath.Join(home, store.Dir)
	err := g.VisitWorktrees(ctx, path, func(wt gitx.Worktree) error {
		return removeManagedLinks(storeRoot, wt.Root)
	})
	if errors.Is(err, gitx.ErrNotProject) {
		// The .git may be gone while the checkout and its links stay. A path
		// that is now another repo's checkout keeps that repo's links.
		if info, statErr := os.Stat(path); statErr == nil && info.IsDir() && !gitx.LooksLikeRepo(path) {
			if err := removeManagedLinks(storeRoot, path); err != nil {
				return err
			}
		}
	}
	if err == nil {
		// Even a bare project with its last linked checkout removed may still
		// have the shared exclude block.
		exclude, err := g.ExcludePath(ctx, path)
		if err != nil {
			return err
		}
		if err := writeExclude(exclude, nil); err != nil {
			return err
		}
	} else if !errors.Is(err, gitx.ErrNotProject) {
		return err
	}
	m.Projects = slices.Delete(m.Projects, idx, idx+1)
	return nil
}

// removeManagedLinks deletes every link into the store under root's agent
// skill directories. An agent directory that is itself a symlink or a file
// belongs to the user and is skipped, so it cannot block the other agents.
func removeManagedLinks(storeRoot, root string) error {
	// PruneLinks also skips a directory it cannot inspect. That would drop
	// the registration with links left behind, so report it for a retry.
	for _, agent := range config.Agents() {
		info, err := os.Lstat(filepath.Join(root, skill.AgentDir(agent)))
		// ENOTDIR: a parent such as .claude is the user's own file.
		if os.IsNotExist(err) || errors.Is(err, syscall.ENOTDIR) || (err == nil && info.Mode()&os.ModeSymlink != 0) {
			continue
		}
		if err != nil {
			return err
		}
	}
	_, issues := skill.PruneLinks(root, nil, func(_, link, _ string) bool { return managedLink(storeRoot, link) })
	failures := make([]error, 0, len(issues))
	for _, issue := range issues {
		failures = append(failures, issue)
	}
	return errors.Join(failures...)
}
