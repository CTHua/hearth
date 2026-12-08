package core

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/CTHua/hearth/internal/config"
	"github.com/CTHua/hearth/internal/gitx"
	"github.com/CTHua/hearth/internal/skill"
	"github.com/CTHua/hearth/internal/store"
)

// ProjectSyncResult keeps failures for individual skill rows and for the worktree as a whole.
type ProjectSyncResult struct {
	SkillErrors   map[string]error
	GeneralErrors []error
}

func projectFailure(err error) (ProjectSyncResult, error) {
	return ProjectSyncResult{GeneralErrors: []error{err}}, err
}

// syncProject reconciles one worktree against the shared project selection.
func syncProject(ctx context.Context, g *gitx.Git, wt gitx.Worktree,
	home string, m config.Machine, p config.Project, force bool,
) (ProjectSyncResult, error) {
	if err := ctx.Err(); err != nil {
		return projectFailure(err)
	}
	for _, agent := range config.Agents() {
		if msg := skill.AgentDirProblem(wt.Root, agent); msg != "" {
			return projectFailure(errors.New(msg))
		}
	}
	wanted := map[string]bool{}
	var paths []string
	for _, agent := range m.Agents {
		for _, name := range p.Skills {
			rel := filepath.Join(skill.AgentDir(agent), name)
			if !wanted[rel] {
				paths = append(paths, "/"+rel)
				wanted[rel] = true
			}
		}
	}
	if err := writeExclude(wt.Exclude, paths); err != nil {
		return projectFailure(err)
	}
	result := ProjectSyncResult{SkillErrors: make(map[string]error)}
	// Keep the CLI transcript in attempt order, including cleanup failures.
	var failures []error
	record := func(name string, err error) {
		failures = append(failures, err)
		if name == "" {
			result.GeneralErrors = append(result.GeneralErrors, err)
		} else {
			result.SkillErrors[name] = errors.Join(result.SkillErrors[name], err)
		}
	}
	root := filepath.Join(home, store.Dir)
	type installed struct {
		dir string
		err error
	}
	installs := map[string]installed{}
	cat := skill.ExternalCatalog(m.Skills)
	for _, name := range p.Skills {
		if len(m.Agents) == 0 {
			break
		}
		// A cancelled sync stops before touching another link.
		if err := ctx.Err(); err != nil {
			record("", err)
			return result, errors.Join(failures...)
		}
		item, ok := cat.Find(name)
		if !ok || item.Invalid != "" {
			record(name, fmt.Errorf("invalid skill %s: %s", name, item.Invalid))
			continue
		}
		entry := item.Skill
		if pin, ok := p.Pins[entry.Name]; ok {
			entry.Commit = pin
		}
		cached, ok := installs[entry.Name]
		if !ok {
			cached.dir, cached.err = store.Ensure(ctx, g, home, entry, force)
			installs[entry.Name] = cached
		}
		dest, err := cached.dir, cached.err
		if err == nil {
			if issue := skill.VerifySubdir(dest, item.Name, item.Subdir, entry.Commit); issue != nil {
				err = issue
			}
		}
		if err != nil {
			record(name, fmt.Errorf("%s: %w", name, err))
			continue
		}
		if err := ctx.Err(); err != nil {
			record("", err)
			return result, errors.Join(failures...)
		}
		if err := linkProjectSkill(root, wt.Root, m.Agents, name, filepath.Join(dest, item.Subdir)); err != nil {
			record(name, err)
		}
	}
	if err := ctx.Err(); err != nil {
		record("", err)
		return result, errors.Join(failures...)
	}
	_, issues := skill.PruneLinks(wt.Root, wanted, func(_, link, _ string) bool { return managedLink(root, link) })
	for _, issue := range issues {
		record(issue.Name, issue)
	}
	return result, errors.Join(failures...)
}

// managedLink reports whether path is a symlink into the store at root. A
// link whose target no longer exists is judged by its written target, so a
// link left behind by a deleted checkout can still be removed.
func managedLink(root, path string) bool {
	target, err := os.Readlink(path)
	if err != nil {
		return false
	}
	_, managed := managedTarget(root, path, target)
	return managed
}

// managedTarget resolves the link for both status and sync, including a missing checkout.
func managedTarget(root, path, target string) (string, bool) {
	// A target with ".." may leave the store through a symlink before the
	// ".." applies, and cleaning the path would hide that. Links made here
	// never contain one.
	if slices.Contains(strings.Split(filepath.ToSlash(target), "/"), "..") {
		return "", false
	}
	if !filepath.IsAbs(target) {
		target = filepath.Join(filepath.Dir(path), target)
	}
	target, known := resolveExisting(target)
	if !known {
		return "", false
	}
	root, known = resolveExisting(root)
	if !known {
		return "", false
	}
	rel, err := filepath.Rel(root, target)
	return target, err == nil && rel != "." && filepath.IsLocal(rel)
}

// resolveExisting resolves the symlinks of the longest existing prefix of
// path and keeps the missing rest as written. It reports false when a
// component exists but cannot be resolved, such as a dangling symlink:
// where that one leads is unknown.
func resolveExisting(path string) (string, bool) {
	resolved, err := filepath.EvalSymlinks(path)
	if err == nil {
		return resolved, true
	}
	if !os.IsNotExist(err) {
		return "", false
	}
	path = strings.TrimRight(path, string(filepath.Separator))
	if _, err := os.Lstat(path); !os.IsNotExist(err) {
		return "", false
	}
	// Split preserves "alias/.." in an existing prefix; Dir would clean it
	// and could pick another project when the final component is missing.
	parent, name := filepath.Split(path)
	if parent == "" || name == "" || name == ".." {
		return "", false
	}
	resolved, ok := resolveExisting(parent)
	if !ok {
		return "", false
	}
	return filepath.Join(resolved, name), true
}

// Check all destination agents before changing the first link for this skill.
func linkProjectSkill(root, worktree string, agents []string, name, target string) error {
	type change struct {
		path    string
		replace bool
	}
	var changes []change
	for _, agent := range agents {
		path := filepath.Join(worktree, skill.AgentDir(agent), name)
		_, err := os.Lstat(path)
		if os.IsNotExist(err) {
			changes = append(changes, change{path: path})
			continue
		}
		if err != nil {
			return err
		}
		if !managedLink(root, path) {
			return fmt.Errorf("unmanaged path %s", path)
		}
		current, err := os.Readlink(path)
		if err != nil {
			return err
		}
		if current != target {
			changes = append(changes, change{path: path, replace: true})
		}
	}
	for _, c := range changes {
		if c.replace {
			if err := os.Remove(c.path); err != nil {
				return err
			}
		}
		if err := os.MkdirAll(filepath.Dir(c.path), 0755); err != nil {
			return err
		}
		if err := os.Symlink(target, c.path); err != nil {
			return err
		}
	}
	return nil
}
