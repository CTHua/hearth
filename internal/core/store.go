package core

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/CTHua/hearth/internal/config"
	"github.com/CTHua/hearth/internal/gitx"
	"github.com/CTHua/hearth/internal/skill"
	"github.com/CTHua/hearth/internal/store"
)

// StoreRow reports usage by distinct projects. The catalog can retain a
// version even when a project has never chosen it.
type StoreRow struct {
	store.Version
	Projects   int
	CatalogPin bool
}

// Keep original-case paths distinct on case-sensitive volumes. On macOS a
// catalog URL or a link can spell the same directory with different casing.
type storeIndex map[string][]*StoreRow

func (index storeIndex) find(path string) (*StoreRow, error) {
	for _, row := range index[strings.ToLower(path)] {
		if row.Path == path {
			return row, nil
		}
		info, err := os.Stat(path)
		if os.IsNotExist(err) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		actual, err := os.Stat(row.Path)
		if err != nil {
			return nil, err
		}
		if os.SameFile(info, actual) {
			return row, nil
		}
	}
	return nil, nil
}

func (index storeIndex) pinned(home, url, commit string) (*StoreRow, error) {
	rel, err := store.RelPath(url, commit)
	if err != nil {
		return nil, err
	}
	return index.find(filepath.Join(home, rel))
}

// ListStore counts the catalog pins, project overrides and enabled skills,
// and links still present in each worktree, even for a disabled agent.
func ListStore(ctx context.Context, g *gitx.Git, home string, m config.Machine) ([]StoreRow, error) {
	versions, err := store.Versions(ctx, home)
	if err != nil || len(versions) == 0 {
		return nil, err
	}
	home, err = filepath.EvalSymlinks(home)
	if err != nil {
		return nil, err
	}
	rows := make([]StoreRow, len(versions))
	byPath := make(storeIndex, len(versions))
	for i, version := range versions {
		rows[i].Version = version
		key := strings.ToLower(version.Path)
		byPath[key] = append(byPath[key], &rows[i])
	}
	team := config.Team{Skills: m.Skills}
	catalog := skill.ExternalCatalog(m.Skills)
	defaults := make(map[string]*StoreRow)
	for _, entry := range m.Skills {
		row, err := byPath.pinned(home, entry.URL, entry.Commit)
		if err != nil {
			return nil, err
		}
		if row != nil {
			row.CatalogPin = true
			defaults[entry.Name] = row
		}
	}
	for _, p := range m.Projects {
		used := make(map[*StoreRow]bool)
		for name, pin := range p.Pins {
			entry, _ := team.FindSkill(name) // LoadMachine validated each pin key.
			row, err := byPath.pinned(home, entry.URL, pin)
			if err != nil {
				return nil, err
			}
			if row != nil {
				used[row] = true
			}
		}
		for _, name := range p.Skills {
			item, ok := catalog.Find(name)
			if row := defaults[item.Skill.Name]; ok && row != nil && p.Pins[item.Skill.Name] == "" {
				used[row] = true
			}
		}
		err := g.VisitWorktrees(ctx, p.Path, func(wt gitx.Worktree) error {
			return linkedVersions(wt.Root, byPath, used)
		})
		if errors.Is(err, gitx.ErrNotProject) {
			// A former checkout may still have links even if its .git is gone.
			err = linkedVersions(p.Path, byPath, used)
		}
		if err != nil {
			return nil, err
		}
		for row := range used {
			row.Projects++
		}
	}
	return rows, nil
}

func linkedVersions(root string, versions storeIndex, used map[*StoreRow]bool) error {
	for _, agent := range config.Agents() {
		dir := filepath.Join(root, skill.AgentDir(agent))
		entries, err := os.ReadDir(dir)
		if os.IsNotExist(err) || errors.Is(err, syscall.ENOTDIR) {
			continue
		}
		if err != nil {
			return err
		}
		for _, entry := range entries {
			if entry.Type()&os.ModeSymlink == 0 {
				continue
			}
			link := filepath.Join(dir, entry.Name())
			target, err := os.Readlink(link)
			if err != nil {
				return err
			}
			if !filepath.IsAbs(target) {
				// Keep parent segments for EvalSymlinks to resolve in order.
				target = dir + string(filepath.Separator) + target
			}
			// A subdir may have been removed or replaced with a symlink. The
			// link still needs the checkout it names, as well as its final target.
			if filepath.Clean(target) == target {
				if err := markLinkedVersion(target, versions, used); err != nil {
					return err
				}
			}
			resolved, err := filepath.EvalSymlinks(link)
			if os.IsNotExist(err) {
				continue
			}
			if err != nil {
				return err
			}
			if err := markLinkedVersion(resolved, versions, used); err != nil {
				return err
			}
		}
	}
	return nil
}

func markLinkedVersion(target string, versions storeIndex, used map[*StoreRow]bool) error {
	for path := target; filepath.Dir(path) != path; path = filepath.Dir(path) {
		row, err := versions.find(path)
		if err != nil {
			return err
		}
		if row != nil {
			used[row] = true
			break
		}
	}
	return nil
}

// PruneStore checks all references before removing the first checkout.
// Each candidate and its tracked state are printed before deletion.
func PruneStore(ctx context.Context, g *gitx.Git, home string, m config.Machine, dryRun bool, out Output) error {
	rows, err := ListStore(ctx, g, home, m)
	if err != nil {
		return err
	}
	var total int64
	for _, row := range rows {
		if row.CatalogPin || row.Projects != 0 {
			continue
		}
		modified, err := row.Modified(ctx, g)
		if err != nil {
			return err
		}
		label := ""
		if modified {
			label = " (modified)"
		}
		verb := "removing"
		if dryRun {
			verb = "would remove"
		}
		if _, err := fmt.Fprintf(out.Out, "%s %s%s: %d bytes\n", verb, row.Path, label, row.Bytes); err != nil {
			return err
		}
		if !dryRun {
			if err := row.Remove(); err != nil {
				return err
			}
		}
		total += row.Bytes
	}
	if dryRun {
		_, err = fmt.Fprintf(out.Out, "would free %d bytes\n", total)
	} else {
		_, err = fmt.Fprintf(out.Out, "freed %d bytes\n", total)
	}
	return err
}
