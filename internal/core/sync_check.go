package core

import (
	"cmp"
	"context"
	"maps"
	"slices"

	"github.com/CTHua/hearth/internal/brand"
	"github.com/CTHua/hearth/internal/checkout"
	"github.com/CTHua/hearth/internal/genfile"
	"github.com/CTHua/hearth/internal/mcp"
	"github.com/CTHua/hearth/internal/skill"
	"github.com/CTHua/hearth/internal/subagent"
)

// SyncItem describes a path relative to the Home Repo or worktree.
// Personal store and shared exclude paths are absolute.
type SyncItem struct {
	Path   string
	Status genfile.Status
	Note   string
}

type syncPlan map[string]SyncItem

// CheckSync previews Sync without locking the directory or contacting a
// remote. A concurrent writer may change the files during this snapshot.
func (s *Service) CheckSync(ctx context.Context, force bool) ([]SyncItem, error) {
	home, err := s.reload()
	if err != nil {
		return nil, err
	}
	plan := syncPlan{}
	missing := s.missingRepos()
	for _, repo := range missing {
		status := genfile.Clone
		if problem, symlink := checkout.CheckPath(home.Root, repo.Path); symlink {
			status = genfile.SymlinkBlocked
		} else if problem != "" {
			status = genfile.Conflict
		}
		plan[repo.Path] = SyncItem{Path: repo.Path, Status: status}
	}
	git, cat, err := s.skillTools(ctx)
	if err != nil {
		return nil, err
	}
	if home.Personal.Protocol == "" {
		// Sync settles the protocol before checking if a pin mismatch
		// can be repaired without losing local changes.
		urls, err := skill.CloneURLs(ctx, git, home, cat)
		if err != nil {
			return nil, err
		}
		if len(missing) > 0 || len(urls) > 0 {
			plan[brand.LocalFile] = SyncItem{Path: brand.LocalFile, Status: genfile.Update, Note: "protocol detection"}
		}
	}
	skills, err := skill.Plan(ctx, git, home, cat)
	if err != nil {
		return nil, err
	}
	for path, status := range skills {
		plan[path] = SyncItem{Path: path, Status: status}
	}
	servers, err := mcp.Plan(home, force)
	if err != nil {
		return nil, err
	}
	agents, err := subagent.Plan(home, force)
	if err != nil {
		return nil, err
	}
	plan.addGenerated(servers, agents)
	return plan.sorted(), nil
}

func (plan syncPlan) sorted() []SyncItem {
	return slices.SortedFunc(maps.Values(plan), func(a, b SyncItem) int {
		return cmp.Compare(a.Path, b.Path)
	})
}

// addGenerated accounts for both owners of the shared state file. A
// missing, retired output has no path to delete, only a record to drop.
func (plan syncPlan) addGenerated(servers, agents genfile.Plan) {
	records := map[string]string{}
	maps.Copy(records, servers.State.Files)
	dropped := false
	for _, files := range [][]genfile.File{servers.Files, agents.Files} {
		for _, f := range files {
			switch f.Status {
			case genfile.DropRecord:
				delete(records, f.Path)
				dropped = true
				continue
			case genfile.Delete:
				delete(records, f.Path)
			case genfile.Create, genfile.Update, genfile.Overwrite:
				records[f.Path] = ""
			}
			item := SyncItem{Path: f.Path, Status: f.Status}
			if f.Status == genfile.Delete && f.Edited {
				item.Note = string(genfile.HandEdited)
			}
			plan[f.Path] = item
		}
	}
	if dropped {
		status := genfile.Update
		if len(records) == 0 {
			status = genfile.Delete
		}
		plan[brand.StateFile] = SyncItem{Path: brand.StateFile, Status: status}
	}
}
