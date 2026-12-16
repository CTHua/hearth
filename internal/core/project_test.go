package core_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/CTHua/hearth/internal/brand"
	"github.com/CTHua/hearth/internal/config"
	"github.com/CTHua/hearth/internal/core"
	"github.com/CTHua/hearth/internal/gittest"
	"github.com/CTHua/hearth/internal/gitx"
	"github.com/CTHua/hearth/internal/skill"
	"github.com/CTHua/hearth/internal/store"
)

const (
	pinA       = "0123456789abcdef0123456789abcdef01234567"
	pinB       = "fedcba9876543210fedcba9876543210fedcba98"
	firstSkill = "first"
)

type projectFixture struct {
	actions core.ProjectActions
	wt      gitx.Worktree
	file    string
}

func newProjectFixture(t *testing.T) projectFixture {
	t.Helper()
	t.Setenv(brand.HomeEnv, t.TempDir())
	file, err := config.MachineFile()
	if err != nil {
		t.Fatal(err)
	}
	repo := t.TempDir()
	gittest.Git(t, repo, "init")
	g, err := gitx.New(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	wt, err := g.Project(t.Context(), repo)
	if err != nil {
		t.Fatal(err)
	}
	actions, err := core.NewProject(g, wt, file)
	if err != nil {
		t.Fatal(err)
	}
	return projectFixture{actions: actions, wt: wt, file: file}
}

func (f projectFixture) load(t *testing.T) config.Machine {
	t.Helper()
	m, err := config.LoadMachine(f.file)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func (f projectFixture) save(t *testing.T, m config.Machine) {
	t.Helper()
	if err := m.Save(f.file); err != nil {
		t.Fatal(err)
	}
}

func (f projectFixture) rows(t *testing.T) []core.ProjectSkillRow {
	t.Helper()
	rows, err := f.actions.ListSkills(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return rows
}

func (f projectFixture) expectState(t *testing.T, want skill.State) {
	t.Helper()
	rows := f.rows(t)
	count := 1
	if _, registered := f.load(t).LookupProject(f.wt.Key); registered {
		count++
	}
	if len(rows) != count {
		t.Fatalf("got %d rows, want %d", len(rows), count)
	}
	if rows[0].State != want {
		t.Fatalf("row %+v, want state %s", rows[0], want)
	}
	if want != skill.OK && want != skill.Disabled && rows[0].Detail == "" {
		t.Fatalf("missing detail for %s", want)
	}
}

func singleEntry() config.Skill {
	return config.Skill{Name: firstSkill, URL: firstHTTPS, Commit: pinA, Subdir: config.RootSubdir}
}

func (f projectFixture) toggle(t *testing.T, name string, enabled bool) []string {
	t.Helper()
	change := f.actions.DisableSkills
	if enabled {
		change = f.actions.EnableSkills
	}
	names, err := change([]string{name})
	if err != nil {
		t.Fatal(err)
	}
	return names
}

func (f projectFixture) target(t *testing.T, commit string) string {
	t.Helper()
	rel, err := store.RelPath(firstHTTPS, commit)
	if err != nil {
		t.Fatal(err)
	}
	return filepath.Join(filepath.Dir(f.file), rel)
}

func projectDir(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(path, 0o755); err != nil {
		t.Fatal(err)
	}
}

func (f projectFixture) link(t *testing.T, agent, target string) {
	t.Helper()
	dir := filepath.Join(f.wt.Root, skill.AgentDir(agent))
	projectDir(t, dir)
	if err := os.Symlink(target, filepath.Join(dir, firstSkill)); err != nil {
		t.Fatal(err)
	}
}

func TestProjectSkillStates(t *testing.T) {
	f := newProjectFixture(t)
	m := f.load(t)
	m.Skills = []config.Skill{singleEntry()}
	f.save(t, m)
	// Inspection works with no git on PATH and does not install missing assets.
	t.Setenv("PATH", t.TempDir())
	f.expectState(t, skill.Disabled)
	f.toggle(t, firstSkill, true)
	f.expectState(t, skill.NotInstalled)
	checkout := f.target(t, pinA)
	for _, path := range []string{checkout, filepath.Join(f.wt.Root, skill.AgentDir(config.AgentClaude))} {
		if _, err := os.Lstat(path); !os.IsNotExist(err) {
			t.Fatalf("inspection created %s: %v", path, err)
		}
	}
	projectDir(t, checkout)
	writeFile(t, filepath.Join(checkout, skill.File), "first")
	f.expectState(t, skill.LinkMissing)
	for _, agent := range config.Agents() {
		f.link(t, agent, checkout)
	}
	f.expectState(t, skill.OK)
	m = f.load(t)
	m.Projects[0].Pins = map[string]string{firstSkill: pinB}
	f.save(t, m)
	f.expectState(t, skill.LinkStale) // B is not installed; both links still point to A.
	if !f.rows(t)[0].ProjectPin {
		t.Fatal("expected project pin")
	}
	if got := f.rows(t)[0].Commit; got != pinB {
		t.Fatalf("effective commit %s, want %s", got, pinB)
	}
	m.Projects[0].Pins = nil
	f.save(t, m)
	f.toggle(t, firstSkill, false)
	f.expectState(t, skill.LinkStale)
}

// The spec's order: invalid outranks a conflict, which outranks a missing link.
func TestProjectStatePriority(t *testing.T) {
	f := newProjectFixture(t)
	m := f.load(t)
	m.Skills = []config.Skill{singleEntry()}
	f.save(t, m)
	f.toggle(t, firstSkill, true)
	dir := filepath.Join(f.wt.Root, skill.AgentDir(config.AgentClaude))
	projectDir(t, dir)
	writeFile(t, filepath.Join(dir, firstSkill), "user file")
	f.expectState(t, skill.LinkConflict) // Codex lacks a link.
	m = f.load(t)
	group := config.Skill{Name: "tools", URL: secondHTTPS, Commit: pinA, Subdirs: []string{"group/first", "group/last"}}
	m.Skills = append(m.Skills, group)
	f.save(t, m)
	rows := f.rows(t)
	if rows[0].State != skill.SkillInvalid {
		t.Fatalf("got %s for duplicate with a conflict", rows[0].State)
	}
	if rows[0].Invalid == "" {
		t.Fatal("missing duplicate name reason")
	}
	if err := os.Remove(filepath.Join(dir, firstSkill)); err != nil {
		t.Fatal(err)
	}
	f.toggle(t, firstSkill, false)
	rows = f.rows(t)
	if rows[0].State != skill.SkillInvalid {
		t.Fatalf("got %s for unchecked duplicate", rows[0].State)
	}
	before := readProjectFile(t, f.file)
	if _, err := f.actions.EnableSkills([]string{firstSkill}); err == nil {
		t.Fatal("enabled invalid catalog member")
	}
	if got := readProjectFile(t, f.file); got != before {
		t.Fatal("refused toggle rewrote the file")
	}
}

// cancelAfterFirstCheck lets the sync pass its first cancellation check and
// then reports cancellation, as when ctrl+c arrives during the sync.
type cancelAfterFirstCheck struct {
	context.Context
	checks int
}

func (c *cancelAfterFirstCheck) Err() error {
	c.checks++
	if c.checks > 1 {
		return context.Canceled
	}
	return nil
}

func TestProjectCancelledSyncKeepsLinks(t *testing.T) {
	f := newProjectFixture(t)
	m := f.load(t)
	second := config.Skill{Name: "second", URL: secondHTTPS, Commit: pinA, Subdir: config.RootSubdir}
	m.Skills = []config.Skill{singleEntry(), second}
	f.save(t, m)
	checkout := f.target(t, pinA)
	for _, agent := range config.Agents() {
		f.link(t, agent, checkout)
	}
	// The first skill is turned off and an uninstalled one on: a full sync
	// would remove the first skill's links.
	f.toggle(t, "second", true)
	ctx := &cancelAfterFirstCheck{Context: t.Context()}

	_, err := f.actions.Sync(ctx, core.Output{Out: io.Discard, Err: io.Discard})

	if !errors.Is(err, context.Canceled) {
		t.Fatalf("got %v, want cancellation", err)
	}
	for _, agent := range config.Agents() {
		link := filepath.Join(f.wt.Root, skill.AgentDir(agent), firstSkill)
		if _, err := os.Lstat(link); err != nil {
			t.Fatalf("cancelled sync removed %s: %v", link, err)
		}
	}
}

func TestProjectEmptyAgents(t *testing.T) {
	f := newProjectFixture(t)
	info := f.actions.Project()
	if info.Err != nil {
		t.Fatal(info.Err)
	}
	if info.AgentsSet {
		t.Fatal("missing file has explicit agents")
	}
	if !slices.Equal(info.Agents, config.Agents()) {
		t.Fatalf("default agents %v", info.Agents)
	}
	m := f.load(t)
	m.Agents = []string{}
	m.Skills = []config.Skill{singleEntry()}
	f.save(t, m)
	f.toggle(t, firstSkill, true)
	info = f.actions.Project()
	if !info.AgentsSet {
		t.Fatal("explicit empty agents lost")
	}
	if len(info.Agents) != 0 {
		t.Fatalf("agents %v", info.Agents)
	}
	f.expectState(t, skill.OK)
	f.link(t, config.AgentClaude, f.target(t, pinA))
	f.expectState(t, skill.LinkStale)
}

func readProjectFile(t *testing.T, file string) string {
	t.Helper()
	b, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestProjectChoicesReloadPersonalFile(t *testing.T) {
	f := newProjectFixture(t)
	m := f.load(t)
	group := config.Skill{Name: "tools", URL: secondHTTPS, Commit: pinA, Subdirs: []string{"a/one", "b/two"}}
	m.Skills = []config.Skill{group}
	f.save(t, m)
	// An independent writer adds another entry and a project while the UI is open.
	m.Skills = append(m.Skills, singleEntry())
	other := config.Project{Path: t.TempDir(), Skills: []string{firstSkill}, Pins: map[string]string{firstSkill: pinB}}
	m.Projects = []config.Project{other}
	f.save(t, m)
	before := f.load(t)
	want := []string{"one", "two"}
	if got := f.toggle(t, "tools", true); !slices.Equal(got, want) {
		t.Fatalf("enabled %v, want %v", got, want)
	}
	m = f.load(t)
	if !reflect.DeepEqual(m.Skills, before.Skills) {
		t.Fatal("enable lost externally edited catalog")
	}
	if !reflect.DeepEqual(m.Projects[0], before.Projects[0]) {
		t.Fatal("enable changed other project's selection or pins")
	}
	if got := m.Project(f.wt.Key).Skills; !slices.Equal(got, want) {
		t.Fatalf("registered selection %v, want %v", got, want)
	}
	m.Projects[1].Pins = map[string]string{group.Name: pinB}
	f.save(t, m)
	rows := f.rows(t)
	if len(rows) != len(want)+2 {
		t.Fatalf("got %d project rows", len(rows))
	}
	expectBuiltinRow(t, rows[len(rows)-1], skill.NotInstalled)
	for i, name := range want {
		expectCatalogRow(t, rows[i], name, group.Name, pinB, true, true)
	}
	expectCatalogRow(t, rows[len(want)], firstSkill, "", pinA, false, false)
	if got := f.toggle(t, group.Name, false); !slices.Equal(got, want) {
		t.Fatalf("disabled %v, want %v", got, want)
	}
	project := f.load(t).Project(f.wt.Key)
	if len(project.Skills) != 0 {
		t.Fatalf("remaining skills %v", project.Skills)
	}
	if project.Pins[group.Name] != pinB {
		t.Fatal("disable lost externally edited group pin")
	}
}

func expectCatalogRow(t *testing.T, row core.ProjectSkillRow, name, group, commit string, enabled, pinned bool) {
	t.Helper()
	if row.Name != name {
		t.Fatalf("row name %q, want %q", row.Name, name)
	}
	if row.Group != group {
		t.Fatalf("%s group %q, want %q", name, row.Group, group)
	}
	if row.Commit != commit {
		t.Fatalf("%s commit %q, want %q", name, row.Commit, commit)
	}
	if row.Enabled != enabled {
		t.Fatalf("%s enabled %t, want %t", name, row.Enabled, enabled)
	}
	if row.ProjectPin != pinned {
		t.Fatalf("%s project pin %t, want %t", name, row.ProjectPin, pinned)
	}
}

func TestProjectSyncSeparatesFailures(t *testing.T) {
	f := newProjectFixture(t)
	remote := gittest.BareRemote(t, mainBranch)
	gittest.Redirect(t, firstHTTPS, remote)
	entry := singleEntry()
	entry.Commit = strings.TrimSpace(gittest.Git(t, remote, "rev-parse", "HEAD"))
	entry.Subdir = ""
	const members = 10 // More failures than the UI message area's eight lines.
	for i := range members {
		entry.Subdirs = append(entry.Subdirs, fmt.Sprintf("missing-%d", i))
	}
	m := f.load(t)
	m.Skills = []config.Skill{entry}
	f.save(t, m)
	f.toggle(t, entry.Name, true)
	out := core.Output{Out: io.Discard, Err: io.Discard}
	result, err := f.actions.Sync(t.Context(), out)
	if err == nil {
		t.Fatal("expected missing members to fail")
	}
	if len(result.GeneralErrors) != 0 {
		t.Fatal(result.GeneralErrors)
	}
	for _, name := range entry.Subdirs {
		issue := result.SkillErrors[name]
		if issue == nil {
			t.Fatalf("missing failure for %s", name)
		}
		if !strings.Contains(issue.Error(), skill.File) {
			t.Fatalf("%s: %v", name, issue)
		}
	}
	target := f.target(t, entry.Commit)
	gittest.Git(t, target, "checkout", "-b", "edited")
	result, err = f.actions.Sync(t.Context(), out)
	if err == nil {
		t.Fatal("expected modified checkout to fail")
	}
	for _, name := range entry.Subdirs {
		issue := result.SkillErrors[name]
		if issue == nil || !strings.Contains(issue.Error(), "--force") {
			t.Fatalf("%s has no repair hint: %v", name, issue)
		}
	}
	writeFile(t, f.wt.Exclude, brand.GitignoreBegin)
	result, err = f.actions.Sync(t.Context(), out)
	if err == nil {
		t.Fatal("expected malformed exclude to fail")
	}
	if len(result.SkillErrors) != 0 {
		t.Fatal(result.SkillErrors)
	}
	if len(result.GeneralErrors) != 1 {
		t.Fatal(result.GeneralErrors)
	}
	if !strings.Contains(result.GeneralErrors[0].Error(), "marker") {
		t.Fatal(result.GeneralErrors)
	}
}

func TestProjectActionsRejectBrokenReload(t *testing.T) {
	f := newProjectFixture(t)
	const broken = "[broken"
	writeFile(t, f.file, broken)
	if info := f.actions.Project(); info.Err == nil {
		t.Fatal("project info hid the reload failure")
	}
	if _, err := f.actions.ListSkills(t.Context()); err == nil {
		t.Fatal("listed a broken personal file")
	}
	if _, err := f.actions.EnableSkills([]string{firstSkill}); err == nil {
		t.Fatal("enabled using a broken personal file")
	}
	if _, err := f.actions.DisableSkills([]string{firstSkill}); err == nil {
		t.Fatal("disabled using a broken personal file")
	}
	out := core.Output{Out: io.Discard, Err: io.Discard}
	result, err := f.actions.Sync(t.Context(), out)
	if err == nil {
		t.Fatal("synced using a broken personal file")
	}
	if len(result.GeneralErrors) != 1 {
		t.Fatalf("missing reload failure in sync result: %+v", result)
	}
	if got := readProjectFile(t, f.file); got != broken {
		t.Fatal("an action overwrote the broken personal file")
	}
}

func expectBuiltinRow(t *testing.T, row core.ProjectSkillRow, state skill.State) {
	t.Helper()
	if !row.Builtin || row.Name != brand.BuiltinSkill || row.Group != "" || row.Commit != "" || row.ProjectPin || row.Invalid != "" {
		t.Fatalf("unexpected built-in row: %+v", row)
	}
	if row.Enabled != (state != skill.Disabled) || row.State != state {
		t.Fatalf("row %+v, want state %s", row, state)
	}
	if (row.Detail == "") != (state == skill.OK || state == skill.Disabled) {
		t.Fatalf("unexpected detail for %s: %q", state, row.Detail)
	}
}

func TestProjectBuiltinStates(t *testing.T) {
	f := newProjectFixture(t)
	m := f.load(t)
	m.Projects = []config.Project{{Path: t.TempDir()}}
	f.save(t, m)
	if rows := f.rows(t); len(rows) != 0 {
		t.Fatal(rows)
	}
	m.Projects = append(m.Projects, config.Project{Path: f.wt.Key})
	f.save(t, m)
	check := func(state skill.State) {
		t.Helper()
		rows := f.rows(t)
		if len(rows) != 1 {
			t.Fatal(rows)
		}
		expectBuiltinRow(t, rows[0], state)
	}
	check(skill.NotInstalled)
	home := filepath.Dir(f.file)
	target, err := store.EnsureBuiltin(home)
	if err != nil {
		t.Fatal(err)
	}
	check(skill.LinkMissing)
	out := core.Output{Out: io.Discard, Err: io.Discard}
	if _, err := f.actions.Sync(t.Context(), out); err != nil {
		t.Fatal(err)
	}
	check(skill.OK)
	file := filepath.Join(target, skill.File)
	writeFile(t, file, "old build")
	check(skill.NotInstalled)
	writeFile(t, file, skill.PersonalBuiltin())
	link := filepath.Join(f.wt.Root, skill.AgentDir(config.AgentClaude), brand.BuiltinSkill)
	if err := os.Remove(link); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(f.target(t, pinA), link); err != nil {
		t.Fatal(err)
	}
	check(skill.LinkStale)
	if err := os.Remove(link); err != nil {
		t.Fatal(err)
	}
	writeFile(t, link, "mine")
	check(skill.LinkConflict)
	result, err := f.actions.Sync(t.Context(), out)
	if err == nil || result.SkillErrors[brand.BuiltinSkill] == nil || len(result.GeneralErrors) != 0 {
		t.Fatalf("expected a built-in link failure, got %+v, %v", result, err)
	}
	m.Agents = []string{}
	f.save(t, m)
	check(skill.Disabled)
}
