package backend_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/CTHua/hearth/internal/backend"
	"github.com/CTHua/hearth/internal/brand"
	"github.com/CTHua/hearth/internal/config"
	"github.com/CTHua/hearth/internal/core"
	"github.com/CTHua/hearth/internal/gittest"
	"github.com/CTHua/hearth/internal/version"
)

func TestHomeSnapshot(t *testing.T) {
	env := setup(t)
	root := homeRepo(t)
	ctx := t.Context()
	for _, path := range []string{root, filepath.Join(root, "subagents")} {
		s := data(t, env.backend.OpenFolder(ctx, path))
		if s.Mode != backend.ModeHome || s.Root != physical(t, root) || s.Home == nil || s.Project != nil {
			t.Fatalf("mode for %s: %+v", path, s)
		}
	}
	s := data(t, env.backend.ReadFolder(ctx, root)).Home
	if len(s.Problems) != 0 {
		t.Fatal(s.Problems)
	}
	loaded, err := config.Load(root, version.Current())
	check(t, err)
	actions := core.New(loaded)
	h := actions.Home()
	mine := s.Mine
	if mine.Protocol != h.Personal.Protocol || !slices.Equal(mine.Agents, h.Personal.Agents) ||
		!slices.Equal(mine.AvailableAgents, config.Agents()) || !slices.Equal(mine.Warnings, h.Warnings) || len(h.Warnings) == 0 {
		t.Fatalf("personal settings and warnings: %+v", mine)
	}
	repos, err := actions.ListRepos(ctx)
	check(t, err)
	if len(mine.Repos) != len(repos) || len(s.Team.Repos) != len(repos) {
		t.Fatal(mine.Repos, s.Team.Repos)
	}
	for i, row := range repos {
		got := mine.Repos[i]
		if got.Name != row.Repo.Name || got.Path != row.Repo.Path || got.Status != row.StatusLabel() ||
			got.Selected != h.Personal.RepoChosen(row.Repo.Name) {
			t.Fatal(got, row)
		}
		want := backend.TeamRepo{Name: row.Repo.Name, Branch: row.Repo.Branch, Status: row.StatusLabel(), Detail: row.Status.Detail}
		if s.Team.Repos[i] != want {
			t.Fatal(s.Team.Repos[i], want)
		}
	}
	skills, err := actions.ListSkills(ctx)
	check(t, err)
	if len(mine.Skills) != len(skills) {
		t.Fatal(mine.Skills, skills)
	}
	for i, row := range skills {
		want := backend.MineSkill{
			Name: row.Name, Source: string(row.Source), Group: row.Group, Invalid: row.Invalid,
			Selected: row.Enabled, Status: string(row.State), Detail: row.Detail,
		}
		if mine.Skills[i] != want {
			t.Fatal(mine.Skills[i], want)
		}
	}
	entry := groupSkill()
	group := backend.TeamSkill{Name: entry.Name, Commit: entry.Commit, URL: entry.URL, MemberCount: len(entry.Subdirs)}
	if !slices.Equal(s.Team.Skills, []backend.TeamSkill{group}) {
		t.Fatal(s.Team.Skills)
	}
	servers, err := actions.ListMCP()
	check(t, err)
	if len(mine.MCP) != len(servers) || len(s.Team.MCP) != len(h.Team.MCP) {
		t.Fatal(mine.MCP, s.Team.MCP)
	}
	for i, row := range servers {
		got := mine.MCP[i]
		wantState := []string{"not-synced", "off"}[i]
		if got.Name != row.Name || got.Selected != row.Enabled || got.Status != wantState ||
			!slices.Equal(got.Warnings, row.Warnings()) || got.Detail != row.Detail {
			t.Fatal(got, row)
		}
		def := h.Team.MCP[i]
		team := s.Team.MCP[i]
		if team.Name != def.Name || team.Transport != def.Transport || team.Command != def.Command || team.URL != def.URL ||
			!slices.Equal(team.Args, def.Args) || !slices.Equal(team.EnvNames, def.EnvNames()) {
			t.Fatal(team, def)
		}
	}
	if !strings.Contains(mine.MCP[0].Detail, unsetVar) || !strings.Contains(mine.MCP[0].Detail, ".mcp.json") ||
		len(mine.MCP[0].Warnings) != 1 || !strings.Contains(mine.MCP[0].Warnings[0], unsetVar) ||
		!slices.Equal(s.Team.MCP[0].EnvNames, []string{setVar, unsetVar}) {
		t.Fatal(mine.MCP, s.Team.MCP)
	}
	agents, err := actions.ListSubagents()
	check(t, err)
	if len(agents) == 0 || len(mine.Subagents) != len(agents) {
		t.Fatal(mine.Subagents, agents)
	}
	for i, row := range agents {
		got := mine.Subagents[i]
		if got.Name != row.Name || got.Selected != row.Enabled || got.Status != string(row.State) || got.Detail != row.FullDetail() {
			t.Fatal(got, row)
		}
	}
	changes, err := actions.TeamChanges(ctx)
	check(t, err)
	if len(changes) == 0 || len(s.Changes) != len(changes) {
		t.Fatal(s.Changes, changes)
	}
	for i, row := range changes {
		want := backend.TeamChange{Table: string(row.Table), Name: row.Name, Kind: string(row.Kind)}
		if s.Changes[i] != want {
			t.Fatal(s.Changes[i], want)
		}
	}
}

func TestFolderErrors(t *testing.T) {
	env := setup(t)
	root := t.TempDir()
	ctx := t.Context()
	expect := func(path, category string, fragments ...string) {
		t.Helper()
		r := env.backend.OpenFolder(ctx, path)
		if r.Data != nil || r.Error == nil || r.Error.Category != category {
			t.Fatalf("%s: %+v", path, r)
		}
		// The category is shown separately, so the CLI prefix must not repeat it.
		if strings.Contains(r.Error.Message, "["+category+"]") {
			t.Fatalf("message repeats the category: %q", r.Error.Message)
		}
		for _, part := range fragments {
			if !strings.Contains(r.Error.Message, part) {
				t.Fatalf("%q missing in %q", part, r.Error.Message)
			}
		}
	}
	expect(root, "usage")
	expect(filepath.Join(root, "missing"), "usage")
	gittest.Git(t, root, "init")
	gittest.Redirect(t, repoURL, gittest.BareRemote(t, branch))
	gittest.Git(t, root, "submodule", "add", repoURL, "child")
	expect(filepath.Join(root, "child"), "usage", "submodules")
	write(t, filepath.Join(root, brand.TeamFile), "[[broken")
	expect(root, "config", brand.TeamFile)
	team := config.NewTeam()
	team.SchemaVersion++
	check(t, config.WriteTeam(root, team))
	expect(root, "version", brand.TeamFile)
	write(t, filepath.Join(root, brand.LocalFile), "schema_version = \"three\"\n")
	expect(root, "version", brand.TeamFile, brand.LocalFile, "must be an integer")
	if _, err := os.Stat(env.recent); !os.IsNotExist(err) {
		t.Fatalf("failed open changed history: %v", err)
	}
}
