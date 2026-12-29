package backend_test

import (
	"maps"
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
	"github.com/CTHua/hearth/internal/skill"
	"github.com/CTHua/hearth/internal/store"
	"github.com/CTHua/hearth/internal/version"
)

func TestMineWrites(t *testing.T) {
	b := setup(t).backend
	ctx := t.Context()
	root := homeRepo(t)
	loaded, err := config.Load(root, version.Current())
	check(t, err)
	// This separate core service reloads the personal file after each GUI write.
	actions := core.New(loaded)
	snap := data(t, b.SetProtocol(ctx, root, "ssh"))
	if snap.Home.Mine.Protocol != "ssh" || actions.Home().Personal.Protocol != "ssh" {
		t.Fatal(snap.Home.Mine)
	}
	for _, on := range []bool{true, false} {
		snap = data(t, b.SetAgent(ctx, root, config.AgentCodex, on))
		if slices.Contains(snap.Home.Mine.Agents, config.AgentCodex) != on || slices.Contains(actions.Home().Personal.Agents, config.AgentCodex) != on {
			t.Fatal(snap.Home.Mine.Agents)
		}
		snap = data(t, b.SetRepoChoice(ctx, root, "other", on))
		if snap.Home.Mine.Repos[1].Selected != on || actions.Home().Personal.RepoChosen("other") != on {
			t.Fatal(snap.Home.Mine.Repos)
		}
		snap = data(t, b.SetMCP(ctx, root, "docs", on))
		if snap.Home.Mine.MCP[1].Selected != on || slices.Contains(actions.Home().Personal.MCP, "docs") != on {
			t.Fatal(snap.Home.Mine.MCP)
		}
		snap = data(t, b.SetSubagent(ctx, root, "reader", on))
		if snap.Home.Mine.Subagents[0].Selected != on || slices.Contains(actions.Home().Personal.Subagents, "reader") != on {
			t.Fatal(snap.Home.Mine.Subagents)
		}
		snap = data(t, b.SetSkills(ctx, root, []string{"tools"}, on))
		selected := actions.Home().Personal.Skills
		for _, row := range snap.Home.Mine.Skills {
			if row.Group == "tools" && (row.Selected != on || slices.Contains(selected, row.Name) != on) {
				t.Fatal(row, selected)
			}
		}
	}
	snap = data(t, b.SetSkills(ctx, root, []string{"second"}, true))
	if !slices.Equal(actions.Home().Personal.Skills, []string{"second"}) {
		t.Fatal(snap.Home.Mine.Skills)
	}
}

func TestRepoGroupFormAndDisplayOrder(t *testing.T) {
	b := setup(t).backend
	ctx := t.Context()
	root := homeRepo(t)
	home, err := config.Load(root, version.Current())
	check(t, err)
	home.Team.Repos[0].Path = "products/Case/tools"
	check(t, config.WriteTeam(root, home.Team))
	form := backend.RepoForm{URL: "https://git.example.invalid/acme/extra.git", Group: "case", Branch: branch}
	snap := data(t, b.AddRepo(ctx, root, form)).Home
	mine := snap.Mine.Repos
	team := snap.Team.Repos
	want := []string{"tools", "extra", "other"}
	if len(mine) != len(want) || len(team) != len(want) {
		t.Fatal(mine, team)
	}
	for i, name := range want {
		group := "Case"
		if name == "other" {
			group = ""
		}
		if mine[i].Name != name || team[i].Name != name || mine[i].Group != group || team[i].Group != group {
			t.Fatal(mine[i], team[i])
		}
	}
	if mine[1].Path != "products/case/extra" {
		t.Fatal(mine[1])
	}
	file := filepath.Join(root, brand.TeamFile)
	before := files(t, file)
	form.Path = "products/custom"
	for _, value := range []string{branch, ""} {
		form.Branch = value
		r := b.AddRepo(ctx, root, form)
		if r.Saved || r.Error == nil || r.Error.Category != "usage" || !strings.Contains(r.Error.Message, "--group and --path") {
			t.Fatal(r.Error)
		}
		if !maps.Equal(before, files(t, file)) {
			t.Fatal("conflicting fields changed the team file")
		}
	}
}

func TestSetRepoChoicesFromImplicitAll(t *testing.T) {
	b := setup(t).backend
	ctx := t.Context()
	root := homeRepo(t)
	home, err := config.Load(root, version.Current())
	check(t, err)
	home.Personal.Repos = nil
	check(t, config.WritePersonal(root, home.Personal))
	data(t, b.AddRepo(ctx, root, backend.RepoForm{URL: "https://git.example.invalid/acme/extra.git", Branch: branch}))
	actions := core.New(home)
	file := filepath.Join(root, brand.LocalFile)
	for _, on := range []bool{false, true} {
		before := files(t, file)
		r := b.SetRepoChoices(ctx, root, []string{"tools", "unknown"}, on)
		if r.Saved || r.Error == nil || r.Error.Category != "usage" || !maps.Equal(before, files(t, file)) {
			t.Fatalf("invalid batch: %+v", r)
		}
		rows := data(t, b.SetRepoChoices(ctx, root, []string{"tools", "other"}, on)).Home.Mine.Repos
		if rows[0].Selected != on || rows[1].Selected != on || !rows[2].Selected {
			t.Fatal(rows)
		}
		want := []string{"extra"}
		if on {
			want = append(want, "tools", "other")
		}
		if got := actions.Home().Personal.Repos; !slices.Equal(got, want) {
			t.Fatalf("saved choices %v, want %v", got, want)
		}
	}
}

// Without a repos key every repo is chosen, including ones added later. An
// empty batch must not turn that into a list of today's names.
func TestSetRepoChoicesRefusesEmptyBatch(t *testing.T) {
	b := setup(t).backend
	ctx := t.Context()
	root := homeRepo(t)
	home, err := config.Load(root, version.Current())
	check(t, err)
	home.Personal.Repos = nil
	check(t, config.WritePersonal(root, home.Personal))
	file := filepath.Join(root, brand.LocalFile)
	before := files(t, file)
	for _, on := range []bool{false, true} {
		for _, names := range [][]string{nil, {}} {
			r := b.SetRepoChoices(ctx, root, names, on)
			if r.Saved || r.Error == nil || r.Error.Category != "usage" || r.Error.Message != "no repo names given" {
				t.Fatalf("empty batch (on=%v): %+v", on, r)
			}
			if !maps.Equal(before, files(t, file)) {
				t.Fatalf("empty batch (on=%v) changed the personal file", on)
			}
		}
	}
}

func TestFormErrors(t *testing.T) {
	b := setup(t).backend
	ctx := t.Context()
	root := homeRepo(t)
	wantURL := "the URL is required"
	for _, tc := range []struct {
		result  backend.Result[backend.FolderSnapshot]
		message string
	}{
		{b.AddRepo(ctx, root, backend.RepoForm{URL: " "}), wantURL},
		{b.AddSkill(ctx, root, backend.SkillForm{URL: " "}), wantURL},
		{b.AddMCP(ctx, root, backend.MCPForm{}), "fill command for a stdio server or URL for an http one"},
		{b.AddMCP(ctx, root, backend.MCPForm{URL: repoURL, Command: "git"}), "fill command for a stdio server or URL for an http one, not both"},
		{b.AddMCP(ctx, root, backend.MCPForm{URL: repoURL, Env: " TOKEN "}), "env vars are for stdio servers; give an http server's token with `" + brand.Name + " mcp add --url`"},
	} {
		if tc.result.Saved || tc.result.Error == nil || tc.result.Error.Category != "usage" || tc.result.Error.Message != tc.message {
			t.Fatalf("got %+v, want %q", tc.result.Error, tc.message)
		}
	}
}

// The same real commit can be discovered, pinned and installed offline.
func skillRemote(t *testing.T, url string, members ...string) string {
	t.Helper()
	remote := gittest.BareRemote(t, branch)
	seed := t.TempDir()
	gittest.Git(t, "", "clone", "-q", remote, seed)
	for _, member := range members {
		write(t, filepath.Join(seed, member, skill.File), "Skill instructions\n")
	}
	gittest.Git(t, seed, "add", ".")
	gittest.Git(t, seed, "commit", "-qm", "add skills")
	gittest.Git(t, seed, "push", "-q", "origin", branch)
	gittest.Redirect(t, url, remote)
	return strings.TrimSpace(gittest.Git(t, seed, "rev-parse", "HEAD"))
}

func TestTeamWrites(t *testing.T) {
	b := setup(t).backend
	root := homeRepo(t)
	ctx := t.Context()
	const url = "https://git.example.invalid/acme/extra.git"
	pin := skillRemote(t, url, "members/alpha", "members/beta")
	snap := data(t, b.AddRepo(ctx, root, backend.RepoForm{URL: url}))
	repo := snap.Home.Team.Repos[len(snap.Home.Team.Repos)-1]
	if repo.Name != "extra" || repo.Branch != branch {
		t.Fatal(repo)
	}
	snap = data(t, b.DescribeRepo(ctx, root, repo.Name, "New description"))
	if snap.Home.Team.Repos[len(snap.Home.Team.Repos)-1].Description != "New description" {
		t.Fatal(snap.Home.Team.Repos)
	}
	rejected := b.DescribeRepo(ctx, root, repo.Name, "multiple\nlines")
	if rejected.Error == nil || rejected.Error.Category != "usage" || !strings.Contains(rejected.Error.Message, "one line") {
		t.Fatal(rejected.Error)
	}
	snap = data(t, b.DescribeRepo(ctx, root, repo.Name, ""))
	if snap.Home.Team.Repos[len(snap.Home.Team.Repos)-1].Description != "" {
		t.Fatal(snap.Home.Team.Repos)
	}
	checkout := filepath.Join(root, "products", repo.Name)
	gittest.Git(t, root, "clone", url, checkout)
	snap = data(t, b.RemoveRepo(ctx, root, repo.Name))
	if slices.ContainsFunc(snap.Home.Team.Repos, func(row backend.TeamRepo) bool { return row.Name == repo.Name }) ||
		strings.TrimSpace(gittest.Git(t, checkout, "rev-parse", "HEAD")) != pin {
		t.Fatal(snap.Home.Team.Repos)
	}

	snap = data(t, b.AddSkill(ctx, root, backend.SkillForm{URL: url, Name: "extras"}))
	if group := snap.Home.Team.Skills[1]; group.Commit != pin || group.MemberCount != 2 || group.Name != "extras" {
		t.Fatal(group)
	}
	snap = data(t, b.UpdateSkill(ctx, root, "extras", pinB))
	if snap.Home.Team.Skills[1].Commit != pinB {
		t.Fatal(snap.Home.Team.Skills)
	}
	snap = data(t, b.RemoveSkill(ctx, root, "extras/alpha"))
	if snap.Home.Team.Skills[1].MemberCount != 1 || !slices.ContainsFunc(snap.Home.Mine.Skills, func(row backend.MineSkill) bool {
		return row.Group == "extras" && row.Name == "beta"
	}) {
		t.Fatal(snap.Home.Team.Skills, snap.Home.Mine.Skills)
	}
	snap = data(t, b.RemoveSkill(ctx, root, "extras"))
	if len(snap.Home.Team.Skills) != 1 {
		t.Fatal(snap.Home.Team.Skills)
	}
	snap = data(t, b.AddMCP(ctx, root, backend.MCPForm{Name: "added", Command: " git   version ", Env: " ONE, , TWO "}))
	server := snap.Home.Team.MCP[len(snap.Home.Team.MCP)-1]
	if server.Name != "added" || server.Command != "git" || !slices.Equal(server.Args, []string{"version"}) || !slices.Equal(server.EnvNames, []string{"ONE", "TWO"}) {
		t.Fatal(server)
	}
	if after := data(t, b.RemoveMCP(ctx, root, "added")); len(after.Home.Team.MCP) != len(snap.Home.Team.MCP)-1 {
		t.Fatal(after.Home.Team.MCP)
	}
}

func TestMachineAndProjectWrites(t *testing.T) {
	b := setup(t).backend
	ctx := t.Context()
	main := t.TempDir()
	gittest.Git(t, main, "init")
	gittest.Git(t, main, "commit", "--allow-empty", "-qm", "init")
	linked := filepath.Join(t.TempDir(), "linked")
	gittest.Git(t, main, "worktree", "add", "--detach", linked)
	pin := skillRemote(t, repoURL, "lib/first", "lib/second")
	machine := data(t, b.AddCatalogSkill(ctx, backend.SkillForm{URL: repoURL}))
	if len(machine.Catalog) != 2 || machine.Catalog[0].Group != "tools" || machine.Catalog[0].Commit != pin {
		t.Fatal(machine.Catalog)
	}
	if rows := listed(t, b); len(rows) != 0 {
		t.Fatal(rows)
	}
	p := data(t, b.SetProjectSkills(ctx, linked, []string{"tools"}, true)).Project
	// The catalog's two rows, then the built-in skill's.
	if len(p.Skills) != 3 || !p.Skills[0].Enabled || !p.Skills[1].Enabled {
		t.Fatal(p.Skills)
	}
	if builtin := p.Skills[2]; builtin.Name != brand.BuiltinSkill || !builtin.Builtin || builtin.Commit != "" || builtin.ProjectPin {
		t.Fatal(builtin)
	}
	if !slices.Contains(listed(t, b), backend.Folder{Path: p.Root, Registered: true}) {
		t.Fatal("first write did not register the linked worktree")
	}
	p = data(t, b.SetProjectSkills(ctx, linked, []string{"first"}, false)).Project
	if p.Skills[0].Enabled || !p.Skills[1].Enabled {
		t.Fatal(p.Skills)
	}
	p = data(t, b.PinProjectSkill(ctx, linked, "tools", pinA)).Project
	if p.Skills[0].Commit != pinA || !p.Skills[1].ProjectPin {
		t.Fatal(p.Skills)
	}
	machine = data(t, b.UpdateCatalogSkill(ctx, "tools", pinB))
	if machine.Catalog[0].Commit != pinB || machine.Projects[0].Pins["tools"] != pinA {
		t.Fatal(machine)
	}
	p = data(t, b.UnpinProjectSkill(ctx, linked, "tools")).Project
	if p.Skills[1].ProjectPin || p.Skills[1].Commit != pinB {
		t.Fatal(p.Skills)
	}
	machine = data(t, b.RemoveProject(ctx, p.Key))
	if len(machine.Projects) != 0 || len(listed(t, b)) != 0 {
		t.Fatal(machine.Projects)
	}
	_, err := os.Stat(linked)
	check(t, err)
	machine = data(t, b.RemoveCatalogSkill(ctx, "tools"))
	if len(machine.Catalog) != 0 {
		t.Fatal(machine.Catalog)
	}
}

func TestConcurrentHomeChoices(t *testing.T) {
	b := setup(t).backend
	ctx := t.Context()
	root := homeRepo(t)
	start := make(chan struct{})
	results := make(chan backend.Result[backend.FolderSnapshot], 2)
	for _, choose := range []func() backend.Result[backend.FolderSnapshot]{
		func() backend.Result[backend.FolderSnapshot] { return b.SetRepoChoice(ctx, root, "other", true) },
		func() backend.Result[backend.FolderSnapshot] { return b.SetMCP(ctx, root, "docs", true) },
	} {
		go func() {
			<-start
			results <- choose()
		}()
	}
	close(start)
	data(t, <-results)
	data(t, <-results)
	snap := data(t, b.ReadFolder(ctx, root))
	if !snap.Home.Mine.Repos[1].Selected || !snap.Home.Mine.MCP[1].Selected {
		t.Fatal(snap.Home.Mine)
	}
}

const staleFolderMessage = "folder changed since it was opened; refresh"

func checkStaleSync(t *testing.T, result backend.SyncResult) {
	t.Helper()
	if result.Status != "failed" || result.Snapshot != nil || len(result.Failures) != 1 ||
		result.Failures[0].Category != "usage" || result.Failures[0].Message != staleFolderMessage {
		t.Fatalf("sync of stale folder: %+v", result)
	}
}

func TestStaleHomeRoot(t *testing.T) {
	b := setup(t).backend
	ctx := t.Context()
	parent := t.TempDir()
	team := config.NewTeam()
	check(t, config.WriteTeam(parent, team))
	nested := directory(t, filepath.Join(parent, "nested"))
	check(t, config.WriteTeam(nested, team))
	root := data(t, b.OpenFolder(ctx, nested)).Root
	check(t, os.Remove(filepath.Join(nested, brand.TeamFile)))
	if got := data(t, b.ReadFolder(ctx, nested)).Root; got != physical(t, parent) {
		t.Fatalf("read root = %q, want %q", got, parent)
	}
	before := files(t, parent)
	want := backend.Problem{Category: "usage", Message: staleFolderMessage}
	write := b.SetProtocol(ctx, root, "ssh")
	if write.Saved || write.Error == nil || *write.Error != want {
		t.Fatalf("write: %+v", write)
	}
	checkStaleSync(t, awaitSync(t, b, b.StartSyncHome, root, nil))
	upgrade := b.Upgrade(ctx, root, nil)
	if upgrade.Saved || upgrade.Error == nil || *upgrade.Error != want {
		t.Fatalf("upgrade: %+v", upgrade)
	}
	if !maps.Equal(before, files(t, parent)) {
		t.Fatal("parent files changed")
	}
}

func TestRetargetedHomeSymlink(t *testing.T) {
	b := setup(t).backend
	ctx := t.Context()
	team := config.NewTeam()
	team.Repos = []config.Repo{{Name: "api", URL: repoURL, Branch: branch, Path: "products/api"}}
	first := t.TempDir()
	check(t, config.WriteTeam(first, team))
	second := t.TempDir()
	check(t, config.WriteTeam(second, team))
	link := filepath.Join(t.TempDir(), "current")
	check(t, os.Symlink(first, link))
	root := data(t, b.OpenFolder(ctx, link)).Root
	if root != physical(t, first) {
		t.Fatalf("root = %q, want %q", root, first)
	}
	check(t, os.Remove(link))
	check(t, os.Symlink(second, link))
	before := files(t, second)
	data(t, b.RemoveRepo(ctx, root, "api"))
	if !maps.Equal(before, files(t, second)) {
		t.Fatal("retargeted Home Repo changed")
	}
	if left := data(t, b.ReadFolder(ctx, first)).Home.Team.Repos; len(left) != 0 {
		t.Fatalf("first Home Repo repos = %+v", left)
	}
}

func TestStaleProjectRoot(t *testing.T) {
	env := setup(t)
	b := env.backend
	ctx := t.Context()
	parent := t.TempDir()
	gittest.Git(t, parent, "init")
	nested := directory(t, filepath.Join(parent, "nested"))
	gittest.Git(t, nested, "init")
	directory(t, env.machineDir)
	file, err := config.MachineFile()
	check(t, err)
	machine := config.Machine{Version: 1, Skills: []config.Skill{groupSkill()}}
	check(t, machine.Save(file))
	root := data(t, b.OpenFolder(ctx, nested)).Root
	check(t, os.RemoveAll(filepath.Join(nested, ".git")))
	want := backend.Problem{Category: "usage", Message: staleFolderMessage}
	write := b.SetProjectSkills(ctx, root, []string{"first"}, true)
	if write.Saved || write.Error == nil || *write.Error != want {
		t.Fatalf("project write: %+v", write)
	}
	checkStaleSync(t, awaitSync(t, b, b.StartSyncProject, root, nil))
	if projects := data(t, b.ReadMachine(ctx)).Projects; len(projects) != 0 {
		t.Fatal(projects)
	}
}

func TestMachineWriteSavedWhenRefreshFails(t *testing.T) {
	env := setup(t)
	b := env.backend
	ctx := t.Context()
	directory(t, env.machineDir)
	check(t, os.Symlink(t.TempDir(), filepath.Join(env.machineDir, store.Dir)))
	pin := skillRemote(t, repoURL, "lib/first")
	result := b.AddCatalogSkill(ctx, backend.SkillForm{URL: repoURL})
	refresh := b.ReadMachine(ctx)
	if !result.Saved || result.Data != nil || result.Error == nil || refresh.Error == nil || *result.Error != *refresh.Error {
		t.Fatalf("write: %+v, refresh error: %+v", result, refresh.Error)
	}
	file, err := config.MachineFile()
	check(t, err)
	machine, err := config.LoadMachine(file)
	check(t, err)
	if len(machine.Skills) != 1 || machine.Skills[0].URL != repoURL || machine.Skills[0].Commit != pin {
		t.Fatal(machine.Skills)
	}
}

func TestMCPCommandQuotesAndBackslashes(t *testing.T) {
	b := setup(t).backend
	ctx := t.Context()
	root := homeRepo(t)
	file := filepath.Join(root, brand.TeamFile)
	before := readText(t, file)
	const want = "quotes are not supported here; add a server whose arguments have spaces or quotes with `" + brand.Name + " mcp add <name> -- <command> [args...]`"
	for _, quote := range `"'“”‘’` {
		form := backend.MCPForm{Name: "tools", Command: "tool a" + string(quote) + "b"}
		res := b.AddMCP(ctx, root, form)
		if res.Saved || res.Error == nil || res.Error.Category != "usage" || res.Error.Message != want {
			t.Fatalf("quote %q: %+v", quote, res)
		}
		if readText(t, file) != before {
			t.Fatalf("quote %q changed %s", quote, brand.TeamFile)
		}
	}
	data(t, b.AddMCP(ctx, root, backend.MCPForm{Name: "tools", Command: `tool C:\dir\ --verbose`}))
	home, err := config.Load(root, version.Current())
	check(t, err)
	server, found := home.Team.FindMCP("tools")
	if !found || server.Command != "tool" || !slices.Equal(server.Args, []string{`C:\dir\`, "--verbose"}) {
		t.Fatalf("written server: %+v", server)
	}
}
