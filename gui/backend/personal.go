package backend

import (
	"context"
	"os"
	"path/filepath"

	"github.com/CTHua/hearth/internal/brand"
	"github.com/CTHua/hearth/internal/config"
	"github.com/CTHua/hearth/internal/core"
)

func readProject(ctx context.Context, actions core.ProjectActions) (ProjectSnapshot, error) {
	info := actions.Project()
	if info.Err != nil {
		return ProjectSnapshot{}, info.Err
	}
	rows, err := actions.ListSkills(ctx)
	if err != nil {
		return ProjectSnapshot{}, err
	}
	snap := ProjectSnapshot{
		Key: info.Key, Root: info.Root, Agents: stringsList(info.Agents), AgentsSet: info.AgentsSet,
		Skills: make([]ProjectSkill, 0, len(rows)),
	}
	// The built-in skill's row is not part of the catalog the hint is about.
	catalog := 0
	for _, row := range rows {
		snap.Skills = append(snap.Skills, ProjectSkill{
			Name: row.Name, Builtin: row.Builtin, Group: row.Group, Commit: row.Commit, ProjectPin: row.ProjectPin,
			Enabled: row.Enabled, Status: string(row.State), Detail: row.Detail, Invalid: row.Invalid,
		})
		if !row.Builtin {
			catalog++
		}
	}
	if catalog == 0 {
		snap.EmptyHint = brand.ProjectEmptyHint
	}
	return snap, nil
}

func (b *Backend) ReadMachine(ctx context.Context) Result[MachineSnapshot] {
	b.mu.Lock()
	defer b.mu.Unlock()
	return Reply(readMachine(ctx))
}

func readMachine(ctx context.Context) (MachineSnapshot, error) {
	snap := MachineSnapshot{Catalog: []CatalogSkill{}, Projects: []RegisteredProject{}, Store: []StoreVersion{}}
	file, err := config.MachineFile()
	if err != nil {
		return snap, err
	}
	if _, err := os.Stat(filepath.Dir(file)); os.IsNotExist(err) {
		return snap, nil
	} else if err != nil {
		return snap, err
	}
	actions := core.NewMachine(file)
	// On both supported platforms the device directory is outside personal worktrees,
	// including when the app or the machine config lives inside a registered project.
	catalog, err := actions.ListSkills(ctx, filepath.Dir(os.DevNull))
	if err != nil {
		return snap, err
	}
	for _, row := range catalog {
		snap.Catalog = append(snap.Catalog, CatalogSkill{
			Name: row.Name, Group: row.Group, Commit: row.Commit, Enabled: row.Enabled,
		})
	}
	projects, err := actions.ListProjects()
	if err != nil {
		return snap, err
	}
	for _, p := range projects {
		pins := p.Pins
		if pins == nil {
			pins = map[string]string{}
		}
		snap.Projects = append(snap.Projects, RegisteredProject{Path: p.Path, Skills: stringsList(p.Skills), Pins: pins})
	}
	versions, err := actions.ListStore(ctx)
	if err != nil {
		return snap, err
	}
	for _, v := range versions {
		snap.Store = append(snap.Store, StoreVersion{Path: v.Path, Bytes: v.Bytes, Projects: v.Projects, CatalogPin: v.CatalogPin})
	}
	return snap, nil
}
