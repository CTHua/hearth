package core

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/CTHua/hearth/internal/brand"
	"github.com/CTHua/hearth/internal/checkout"
	"github.com/CTHua/hearth/internal/config"
	"github.com/CTHua/hearth/internal/genfile"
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

// projectPlan keeps the selection in attempt order for sync and the path
// decisions for preview. A blocked agent directory or exclude stops both.
type projectPlan struct {
	wt      gitx.Worktree
	home    string
	agents  []string
	force   bool
	wanted  map[string]bool
	paths   []string
	skills  []projectSkill
	items   syncPlan
	blocked error
}

type projectSkill struct {
	item    skill.Item
	problem error
}

// CheckSync previews just this worktree without locking, creating the
// personal home or contacting a remote.
func (s *ProjectService) CheckSync(ctx context.Context, force bool) ([]SyncItem, error) {
	m, err := loadMachine(s.file)
	if err != nil {
		return nil, err
	}
	p, registered := m.LookupProject(s.wt.Key)
	plan, err := planProject(ctx, s.git, s.wt, filepath.Dir(s.file), m, p, registered, force)
	if err != nil {
		return nil, err
	}
	return plan.items.sorted(), nil
}

func blockedPath(root, rel string) genfile.Status {
	if _, symlink := checkout.CheckPath(root, filepath.ToSlash(rel)); symlink {
		return genfile.SymlinkBlocked
	}
	return genfile.Conflict
}

func agentBlock(root string) (SyncItem, error) {
	for _, agent := range config.Agents() {
		if msg := skill.AgentDirProblem(root, agent); msg != "" {
			dir := skill.AgentDir(agent)
			return SyncItem{Path: dir, Status: blockedPath(root, dir)}, errors.New(msg)
		}
	}
	return SyncItem{}, nil
}

func planProject(ctx context.Context, g *gitx.Git, wt gitx.Worktree,
	home string, m config.Machine, p config.Project, registered, force bool,
) (projectPlan, error) {
	plan := projectPlan{
		wt: wt, home: home, agents: m.Agents, force: force,
		wanted: map[string]bool{}, items: syncPlan{},
	}
	if err := ctx.Err(); err != nil {
		return plan, err
	}
	if block, err := agentBlock(wt.Root); err != nil {
		plan.items[block.Path] = block
		plan.blocked = err
		return plan, nil
	}
	names := p.Skills
	if registered && len(m.Agents) > 0 {
		names = slices.Concat(names, []string{brand.BuiltinSkill})
	}
	for _, agent := range m.Agents {
		for _, name := range names {
			rel := filepath.ToSlash(filepath.Join(skill.AgentDir(agent), name))
			// Known limit: every worktree must plan the same lines, because
			// they share one exclude file and each sync rewrites the block.
			// So a path the user keeps under a wanted name, the built-in
			// skill's included, is excluded too and stays out of git status
			// until the conflict sync reports is resolved. Sparing it would
			// need one decision for all worktrees of the repo.
			if !plan.wanted[rel] {
				plan.paths = append(plan.paths, "/"+rel)
				plan.wanted[rel] = true
			}
		}
	}
	status, _, err := planExclude(wt.Exclude, plan.paths)
	if status != "" {
		plan.items[wt.Exclude] = SyncItem{Path: wt.Exclude, Status: status}
	}
	if err != nil {
		plan.blocked = err
		return plan, nil
	}
	if len(m.Agents) > 0 {
		cat := skill.ExternalCatalog(m.Skills)
		checkouts := map[string]store.CheckoutPlan{}
		for _, name := range names {
			if err := ctx.Err(); err != nil {
				return plan, err
			}
			step, err := plan.planSkill(ctx, g, cat, p, name, checkouts)
			if err != nil {
				return plan, err
			}
			plan.skills = append(plan.skills, step)
		}
	}
	// Known limit: ownership is judged on the files as they are now. Sync
	// prunes after it creates links, so a hand-made link that points at a
	// link sync is about to create (for example retired -> demo) is removed
	// by sync but not listed here. Simulating every earlier link change is
	// not worth it for such chains; upgrade if users rely on them.
	for path, status := range skill.PlanPruneLinks(wt.Root, plan.wanted, plan.managed) {
		plan.items[path] = SyncItem{Path: path, Status: status}
	}
	return plan, ctx.Err()
}

func (plan *projectPlan) managed(_, link, target string) bool {
	_, ok := managedTarget(filepath.Join(plan.home, store.Dir), link, target)
	return ok
}

// A group shares its checkout decision, but each member has its own
// SKILL.md and its own all-or-nothing set of agent links.
func (plan *projectPlan) planSkill(ctx context.Context, g *gitx.Git, cat skill.Catalog, p config.Project,
	name string, checkouts map[string]store.CheckoutPlan,
) (projectSkill, error) {
	if name == brand.BuiltinSkill {
		path, status, problem := store.PlanBuiltin(plan.home)
		plan.items[path] = SyncItem{Path: path, Status: status}
		step := projectSkill{item: skill.Item{Name: name, Source: skill.Builtin}}
		if problem != nil {
			step.problem = fmt.Errorf("%s: %w", name, problem)
			return step, nil
		}
		return step, plan.previewLinks(name, filepath.Dir(path), "")
	}
	item, found := cat.Find(name)
	item.Skill.Commit, _ = effectivePin(item.Skill, p)
	step := projectSkill{item: item}
	if !found || item.Invalid != "" {
		// LoadMachine rejects unknown names before the catalog is built.
		path := name
		if found {
			rel, err := store.RelPath(item.Skill.URL, item.Skill.Commit)
			if err != nil {
				return step, err
			}
			path = filepath.Join(plan.home, rel, item.Subdir)
		}
		plan.items[path] = SyncItem{Path: path, Status: genfile.Invalid}
		step.item.Name = name
		step.problem = fmt.Errorf("invalid skill %s: %s", name, item.Invalid)
		return step, nil
	}
	entry := item.Skill
	decision, seen := checkouts[entry.Name]
	if !seen {
		var err error
		decision, err = store.Plan(ctx, g, plan.home, entry, plan.force)
		if err != nil {
			return step, err
		}
		checkouts[entry.Name] = decision
		row := SyncItem{Path: decision.Path, Status: decision.Status}
		if decision.Modified {
			row.Note = "modified"
		}
		plan.items[row.Path] = row
	}
	if decision.Problem != nil {
		step.problem = fmt.Errorf("%s: %w", name, decision.Problem)
		return step, nil
	}
	// A clone or replacement can only be verified after installation.
	if decision.Status == genfile.Unchanged {
		if issue := skill.VerifySubdir(decision.Path, name, item.Subdir, entry.Commit); issue != nil {
			path := filepath.Join(decision.Path, item.Subdir)
			plan.items[path] = SyncItem{Path: path, Status: genfile.Invalid}
			step.problem = fmt.Errorf("%s: %w", name, issue)
			return step, nil
		}
	}
	return step, plan.previewLinks(name, decision.Path, item.Subdir)
}

func (plan *projectPlan) previewLinks(name, dir, subdir string) error {
	dest, ok := resolveExisting(dir)
	if !ok {
		return fmt.Errorf("cannot resolve checkout %s", dir)
	}
	// A link conflict does not prevent sync from installing the checkout.
	// The destinations are checked again after installation.
	// Known limit: with --force, existing links are resolved through the
	// checkout that sync will replace. If a member there was swapped for a
	// symlink out of the store, its links show as conflict here although
	// sync, linking after the replacement, keeps or creates them.
	links := plan.links(name, filepath.Join(dest, subdir))
	for _, link := range links.items {
		plan.items[link.Path] = link
	}
	return nil
}

// syncProject reconciles one worktree against the shared project selection.
func syncProject(ctx context.Context, g *gitx.Git, wt gitx.Worktree,
	home string, m config.Machine, p config.Project, registered, force bool,
) (ProjectSyncResult, error) {
	plan, err := planProject(ctx, g, wt, home, m, p, registered, force)
	if err != nil {
		return projectFailure(err)
	}
	return plan.apply(ctx, g)
}

func (plan *projectPlan) apply(ctx context.Context, g *gitx.Git) (ProjectSyncResult, error) {
	if plan.blocked != nil {
		return projectFailure(plan.blocked)
	}
	if _, err := agentBlock(plan.wt.Root); err != nil {
		return projectFailure(err)
	}
	if err := writeExclude(plan.wt.Exclude, plan.paths); err != nil {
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
	type installed struct {
		dir string
		err error
	}
	installs := map[string]installed{}
	ensure := func(item skill.Item) (string, error) {
		if item.Source == skill.Builtin {
			return store.EnsureBuiltin(plan.home)
		}
		entry := item.Skill
		cached, ok := installs[entry.Name]
		if !ok {
			cached.dir, cached.err = store.Ensure(ctx, g, plan.home, entry, plan.force)
			installs[entry.Name] = cached
		}
		if cached.err != nil {
			return "", cached.err
		}
		if issue := skill.VerifySubdir(cached.dir, item.Name, item.Subdir, entry.Commit); issue != nil {
			return "", issue
		}
		return filepath.Join(cached.dir, item.Subdir), nil
	}
	for _, step := range plan.skills {
		// A cancelled sync stops before touching another link.
		if err := ctx.Err(); err != nil {
			record("", err)
			return result, errors.Join(failures...)
		}
		item := step.item
		name := item.Name
		if step.problem != nil {
			record(name, step.problem)
			continue
		}
		dest, err := ensure(item)
		if err != nil {
			record(name, fmt.Errorf("%s: %w", name, err))
			continue
		}
		if err := ctx.Err(); err != nil {
			record("", err)
			return result, errors.Join(failures...)
		}
		if err := plan.linkSkill(name, dest); err != nil {
			record(name, err)
		}
	}
	if err := ctx.Err(); err != nil {
		record("", err)
		return result, errors.Join(failures...)
	}
	_, issues := skill.PruneLinks(plan.wt.Root, plan.wanted, plan.managed)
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

type projectLinks struct {
	items   []SyncItem
	problem error
}

// Check all destination agents before changing the first link for this skill.
// On failure only the blocked path belongs in the preview.
func (plan *projectPlan) links(name, target string) projectLinks {
	var links []SyncItem
	for _, agent := range plan.agents {
		dir := skill.AgentDir(agent)
		if msg := skill.AgentDirProblem(plan.wt.Root, agent); msg != "" {
			block := SyncItem{Path: dir, Status: blockedPath(plan.wt.Root, dir)}
			return projectLinks{[]SyncItem{block}, errors.New(msg)}
		}
		rel := filepath.ToSlash(filepath.Join(dir, name))
		path := filepath.Join(plan.wt.Root, rel)
		link := SyncItem{Path: rel, Status: genfile.Conflict}
		_, err := os.Lstat(path)
		switch {
		case os.IsNotExist(err):
			link.Status = genfile.Create
		case err != nil:
			return projectLinks{[]SyncItem{link}, err}
		default:
			current, err := os.Readlink(path)
			if err != nil || !plan.managed(plan.wt.Root, path, current) {
				return projectLinks{[]SyncItem{link}, fmt.Errorf("unmanaged path %s", path)}
			}
			link.Status = genfile.Unchanged
			if current != target {
				link.Status = genfile.Update
			}
		}
		links = append(links, link)
	}
	return projectLinks{items: links}
}

func (plan *projectPlan) linkSkill(name, target string) error {
	links := plan.links(name, target)
	if links.problem != nil {
		return links.problem
	}
	for _, link := range links.items {
		if link.Status == genfile.Unchanged {
			continue
		}
		path := filepath.Join(plan.wt.Root, link.Path)
		if link.Status == genfile.Update {
			if err := os.Remove(path); err != nil {
				return err
			}
		}
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			return err
		}
		if err := os.Symlink(target, path); err != nil {
			return err
		}
	}
	return nil
}
