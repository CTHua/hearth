package backend_test

import (
	"maps"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/CTHua/hearth/internal/backend"
	"github.com/CTHua/hearth/internal/brand"
	"github.com/CTHua/hearth/internal/config"
	"github.com/CTHua/hearth/internal/core"
	"github.com/CTHua/hearth/internal/gittest"
)

func TestPersonalAndMachineSnapshots(t *testing.T) {
	env := setup(t)
	f := registered(t, env)
	ctx := t.Context()
	sub := directory(t, filepath.Join(f.wt.Root, "sub"))
	// The launch directory and the selected worktree both have an override.
	t.Chdir(sub)
	for _, path := range []string{f.wt.Root, sub} {
		s := data(t, env.backend.OpenFolder(ctx, path))
		if s.Mode != backend.ModeProject || s.Root != f.wt.Root || s.Project == nil || s.Home != nil {
			t.Fatalf("%s: %+v", path, s)
		}
		p := s.Project
		info := f.actions.Project()
		check(t, info.Err)
		if p.Root != info.Root || p.Key != info.Key || p.AgentsSet != info.AgentsSet ||
			!slices.Equal(p.Agents, info.Agents) || p.EmptyHint != "" {
			t.Fatalf("project info: %+v, %+v", p, info)
		}
		rows, err := f.actions.ListSkills(ctx)
		check(t, err)
		// The catalog's rows, then the built-in skill's.
		if len(rows) != len(p.Skills) || len(rows) != len(groupSkill().Subdirs)+1 {
			t.Fatal(p.Skills, rows)
		}
		last := len(rows) - 1
		for i, row := range rows[:last] {
			want := backend.ProjectSkill{
				Name: row.Name, Builtin: row.Builtin, Group: row.Group, Enabled: row.Enabled, Commit: row.Commit, ProjectPin: row.ProjectPin,
				Status: string(row.State), Detail: row.Detail, Invalid: row.Invalid,
			}
			if p.Skills[i] != want || want.Commit != pinB || !want.ProjectPin || want.Builtin {
				t.Fatal(p.Skills[i], want)
			}
		}
		row := rows[last]
		builtin := backend.ProjectSkill{
			Name: brand.BuiltinSkill, Builtin: true, Enabled: row.Enabled,
			Status: string(row.State), Detail: row.Detail,
		}
		if p.Skills[last] != builtin || !row.Builtin {
			t.Fatal(p.Skills[last], row)
		}
	}
	ordinary := t.TempDir()
	actions := core.NewMachine(f.file)
	catalog, err := actions.ListSkills(ctx, ordinary)
	check(t, err)
	projects, err := actions.ListProjects()
	check(t, err)
	versions, err := actions.ListStore(ctx)
	check(t, err)
	for _, dir := range []string{sub, ordinary} {
		t.Chdir(dir)
		if dir == ordinary && env.backend.OpenFolder(ctx, dir).Error == nil {
			t.Fatal("opened a plain directory")
		}
		s := data(t, env.backend.ReadMachine(ctx))
		if len(s.Catalog) != len(catalog) || len(s.Projects) != len(projects) || len(s.Store) != len(versions) || len(s.Store) == 0 {
			t.Fatal(s)
		}
		for i, row := range catalog {
			want := backend.CatalogSkill{Name: row.Name, Group: row.Group, Commit: row.Commit, Enabled: row.Enabled}
			if s.Catalog[i] != want || want.Commit != pinA || want.Enabled {
				t.Fatal(s.Catalog[i], want)
			}
		}
		for i, p := range projects {
			got := s.Projects[i]
			if got.Path != p.Path || !slices.Equal(got.Skills, p.Skills) || !maps.Equal(got.Pins, p.Pins) {
				t.Fatal(got, p)
			}
		}
		for i, v := range versions {
			want := backend.StoreVersion{Path: v.Path, Bytes: v.Bytes, Projects: v.Projects, CatalogPin: v.CatalogPin}
			if s.Store[i] != want {
				t.Fatal(s.Store[i], want)
			}
		}
	}
}

func TestEmptyCatalogKeepsHintWithBuiltinRow(t *testing.T) {
	env := setup(t)
	f := registered(t, env)
	m := config.Machine{Version: 1, Agents: []string{config.AgentCodex}, AgentsSet: true, Projects: []config.Project{{Path: f.wt.Key}}}
	check(t, m.Save(f.file))
	p := data(t, env.backend.ReadFolder(t.Context(), f.wt.Root)).Project
	if p == nil || p.EmptyHint != brand.ProjectEmptyHint || len(p.Skills) != 1 {
		t.Fatal(p)
	}
	if got := p.Skills[0]; got.Name != brand.BuiltinSkill || !got.Builtin || !got.Enabled || got.Commit != "" || got.ProjectPin {
		t.Fatal(got)
	}
}

func TestMissingMachineHome(t *testing.T) {
	env := setup(t)
	ctx := t.Context()
	dir := t.TempDir()
	gittest.Git(t, dir, "init")
	p := data(t, env.backend.ReadFolder(ctx, dir)).Project
	if p == nil || p.EmptyHint != brand.ProjectEmptyHint || p.Skills == nil || len(p.Skills) != 0 {
		t.Fatal(p)
	}
	m := data(t, env.backend.ReadMachine(ctx))
	if m.Catalog == nil || m.Store == nil || m.Projects == nil || len(m.Catalog)+len(m.Store)+len(m.Projects) != 0 {
		t.Fatal(m)
	}
	if folders := listed(t, env.backend); folders == nil || len(folders) != 0 {
		t.Fatal(folders)
	}
	for _, path := range []string{env.machineDir, env.recent} {
		if _, err := os.Lstat(path); !os.IsNotExist(err) {
			t.Fatalf("read created %s: %v", path, err)
		}
	}
}
