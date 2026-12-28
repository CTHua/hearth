package core_test

import (
	"errors"
	"io"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/CTHua/hearth/internal/apperr"
	"github.com/CTHua/hearth/internal/brand"
	"github.com/CTHua/hearth/internal/config"
	"github.com/CTHua/hearth/internal/core"
	"github.com/CTHua/hearth/internal/dirlock"
	"github.com/CTHua/hearth/internal/gittest"
	"github.com/CTHua/hearth/internal/skill"
	"github.com/CTHua/hearth/internal/upgrade"
	"github.com/CTHua/hearth/internal/version"
)

var (
	_ core.Actions        = (*core.Service)(nil)
	_ core.MachineActions = (*core.MachineService)(nil)
	_ core.ProjectActions = (*core.ProjectService)(nil)
)

func onlyError[T any](_ T, err error) error {
	return err
}

// checkAction checks the outcome and that the whole action released its lock.
func checkAction(t *testing.T, dir string) func(error) {
	t.Helper()
	return func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		_, err = dirlock.With(dir, func() (struct{}, error) { return struct{}{}, nil })
		if err != nil {
			t.Fatalf("action did not release %s: %v", dir, err)
		}
	}
}

func TestHomeActions(t *testing.T) {
	ctx := t.Context()
	var a core.Actions = newService(t)
	root := a.Home().Root
	check := checkAction(t, root)
	out := core.Output{Out: io.Discard, Err: io.Discard}
	bare := gittest.BareRemote(t, mainBranch)
	gittest.Redirect(t, firstHTTPS, bare)
	gittest.Redirect(t, firstSSH, bare)
	branch := mainBranch
	names := []string{firstSkill}
	check(onlyError(a.AddRepo(ctx, core.AddRepoParams{URL: firstHTTPS, Branch: &branch})))
	check(a.SetProtocol("https"))
	check(onlyError(a.DetectProtocol(ctx)))
	check(onlyError(a.DisableRepos(names)))
	check(onlyError(a.EnableRepos(names)))
	check(onlyError(a.Clone(ctx, names, out)))
	check(onlyError(a.FixRemote(ctx, names, out)))
	check(onlyError(a.ListRepos(ctx)))
	check(onlyError(a.RemoveRepo(firstSkill)))
	pin, next := pinA, pinB
	check(onlyError(a.AddSkill(ctx, core.AddSkillParams{URL: firstHTTPS, Commit: &pin, Subdirs: []string{"."}})))
	check(onlyError(a.UpdateSkill(ctx, firstSkill, &next)))
	check(onlyError(a.EnableSkills(names)))
	check(onlyError(a.DisableSkills(names)))
	check(onlyError(a.ListSkills(ctx)))
	check(onlyError(a.SyncSkills(ctx, out)))
	check(onlyError(a.RemoveSkill(firstSkill)))
	check(a.SetAgents(config.Agents()))
	check(a.SetAgent(config.AgentClaude, false))
	check(a.AddMCP(config.MCP{Name: "docs", Transport: config.TransportStdio, Command: "git"}))
	check(onlyError(a.EnableMCP([]string{"docs"})))
	check(onlyError(a.ListMCP()))
	check(onlyError(a.DisableMCP([]string{"docs"})))
	check(onlyError(a.RemoveMCP("docs")))
	check(onlyError(a.EnableSubagents([]string{"subagent"})))
	check(onlyError(a.ListSubagents()))
	check(onlyError(a.DisableSubagents([]string{"subagent"})))
	check(onlyError(a.Sync(ctx, false, out)))
	check(onlyError(a.TeamChanges(ctx)))
	check(onlyError(upgrade.Run(root, upgrade.Default(), false)))
}

func TestMachineAndProjectActions(t *testing.T) {
	f := newProjectFixture(t)
	dir := filepath.Dir(f.file)
	outside := t.TempDir()
	t.Chdir(outside)
	var a core.MachineActions = core.NewMachine(f.file)
	ctx := t.Context()
	check := checkAction(t, dir)
	out := core.Output{Out: io.Discard, Err: io.Discard}
	check(onlyError(a.ListSkills(ctx, outside)))
	pin, next := pinA, pinB
	check(onlyError(a.AddSkill(ctx, core.AddSkillParams{URL: firstHTTPS, Commit: &pin, Subdirs: []string{"."}})))
	check(onlyError(a.UpdateSkill(ctx, firstSkill, &next)))
	if info := f.actions.Project(); info.Err != nil || info.Key != f.wt.Key {
		t.Fatal(info)
	}
	check(f.actions.Pin(firstSkill, pin))
	p := f.load(t).Project(f.wt.Key)
	if p.Pins[firstSkill] != pin {
		t.Fatal(p)
	}
	for _, pair := range [][2]string{{"unknown", pin}, {firstSkill, "main"}} {
		before := readProjectFile(t, f.file)
		err := f.actions.Pin(pair[0], pair[1])
		var issue *apperr.Error
		if !errors.As(err, &issue) || issue.Category != apperr.Usage || readProjectFile(t, f.file) != before {
			t.Fatalf("rejected pin %v: %v, file %s", pair, err, readProjectFile(t, f.file))
		}
	}
	check(onlyError(f.actions.EnableSkills([]string{firstSkill})))
	rows, err := f.actions.ListSkills(ctx)
	if err != nil || len(rows) != 2 || !rows[0].Enabled || rows[0].Commit != pin {
		t.Fatalf("project rows: %+v, %v", rows, err)
	}
	expectBuiltinRow(t, rows[1], skill.NotInstalled)
	check(onlyError(f.actions.DisableSkills([]string{firstSkill})))
	check(f.actions.Unpin(firstSkill))
	check(onlyError(f.actions.Sync(ctx, out)))
	check(onlyError(f.actions.SyncWithForce(ctx, true, out)))
	check(a.SyncAllProjects(ctx, false, out))
	check(onlyError(a.ListStore(ctx)))
	check(a.PruneStore(ctx, false, out))
	check(onlyError(a.RemoveSkill(firstSkill)))
	t.Run("list projects without git", func(t *testing.T) {
		t.Setenv("PATH", t.TempDir())
		projects, err := a.ListProjects()
		if err != nil || len(projects) != 1 || projects[0].Path != f.wt.Key {
			t.Fatalf("projects: %+v, %v", projects, err)
		}
	})
	check(onlyError(a.RemoveProject(ctx, outside, &f.wt.Key)))
}

func TestHomeWritesMergeExternalChanges(t *testing.T) {
	s := newService(t)
	root := s.Home().Root
	writeFile(t, filepath.Join(root, brand.TeamFile), teamHeader+serverM+repoA)
	writeFile(t, filepath.Join(root, brand.LocalFile), "schema_version = 3\nskills = [\"chosen\"]\n")
	if _, err := s.EnableMCP([]string{"m"}); err != nil {
		t.Fatal(err)
	}
	// Change the team file again after the MCP action has reloaded it.
	writeFile(t, filepath.Join(root, brand.TeamFile), teamHeader+serverM+repoB)
	addRepo(t, s, firstHTTPS)
	h, err := config.Load(root, version.Current())
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(h.Personal.Skills, []string{"chosen"}) || !slices.Equal(h.Personal.MCP, []string{"m"}) {
		t.Fatal(h.Personal)
	}
	if !slices.Equal(h.Team.Names(), []string{"b", firstSkill}) {
		t.Fatal(h.Team.Names())
	}
}

func TestHomeReadsReloadIndependently(t *testing.T) {
	s := newService(t)
	path := filepath.Join(s.Home().Root, brand.TeamFile)
	writeFile(t, path, teamHeader+repoA)
	rows, err := s.ListRepos(t.Context())
	if err != nil || len(rows) != 1 || rows[0].Repo.Name != "a" {
		t.Fatal(rows, err)
	}
	writeFile(t, path, teamHeader+serverM)
	servers, err := s.ListMCP()
	if err != nil || len(servers) != 1 || servers[0].Name != "m" {
		t.Fatal(servers, err)
	}
	writeFile(t, path, teamHeader+repoB)
	if got := s.Home().Team.Names(); !slices.Equal(got, []string{"b"}) {
		t.Fatal(got)
	}
}

func TestHomeRejectsBrokenReload(t *testing.T) {
	previous := version.Version
	version.Version = config.MinVersion
	t.Cleanup(func() { version.Version = previous })
	s := newService(t)
	addRepo(t, s, firstHTTPS)
	if err := s.SetProtocol("ssh"); err != nil {
		t.Fatal(err)
	}
	last := s.Home()
	team := filepath.Join(last.Root, brand.TeamFile)
	local := filepath.Join(last.Root, brand.LocalFile)
	original := readProjectFile(t, local)
	for _, tc := range []struct {
		text string
		want apperr.Category
	}{
		{"[broken", apperr.Config},
		{strings.Replace(teamHeader, "= 2", "= 99", 1), apperr.Version},
		{strings.Replace(teamHeader, config.MinVersion, "99.0.0", 1), apperr.Version},
	} {
		writeFile(t, team, tc.text)
		for _, err := range []error{onlyError(s.ListMCP()), s.SetProtocol("https")} {
			var problems apperr.List
			if !errors.As(err, &problems) || len(problems) != 1 || problems[0].Category != tc.want {
				t.Fatalf("got %v, want %s", err, tc.want)
			}
		}
		if !reflect.DeepEqual(s.Home(), last) {
			t.Fatal("lost the last good snapshot")
		}
		if readProjectFile(t, team) != tc.text || readProjectFile(t, local) != original {
			t.Fatal("failed reload changed the snapshot or the files")
		}
	}
}

func TestSetAgentPreservesExternalChoice(t *testing.T) {
	s := newService(t)
	if err := s.SetAgents([]string{config.AgentClaude}); err != nil {
		t.Fatal(err)
	}
	h := s.Home()
	if err := config.WritePersonal(h.Root, h.Personal.WithAgents(config.Agents())); err != nil {
		t.Fatal(err)
	}
	if err := s.SetAgent(config.AgentClaude, false); err != nil {
		t.Fatal(err)
	}
	got, err := config.Load(h.Root, version.Current())
	if err != nil || !slices.Equal(got.Personal.Agents, []string{config.AgentCodex}) {
		t.Fatalf("after toggle: %+v, %v", got, err)
	}
}

func TestListMCPAfterSync(t *testing.T) {
	s := newService(t)
	check := checkAction(t, s.Home().Root)
	check(s.SetAgents(config.Agents()))
	check(s.AddMCP(config.MCP{Name: "docs", Transport: config.TransportStdio, Command: "git"}))
	check(onlyError(s.EnableMCP([]string{"docs"})))
	expect := func(state string) {
		t.Helper()
		rows, err := s.ListMCP()
		check(err)
		if len(rows) != 1 || string(rows[0].State) != state {
			t.Fatalf("want %s: %+v", state, rows)
		}
	}
	expect("not-synced")
	result, err := s.Sync(t.Context(), false, core.Output{Out: io.Discard, Err: io.Discard})
	check(err)
	if len(result.MCP.Warned) > 0 || len(result.MCP.Failed) > 0 {
		t.Fatal(result.MCP)
	}
	expect("ok")
	writeFile(t, filepath.Join(s.Home().Root, brand.StateFile), "not json")
	if rows, err := s.ListMCP(); err == nil || len(rows) != 0 {
		t.Fatalf("corrupt state: %+v, %v", rows, err)
	}
}
