package cli_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/CTHua/hearth/internal/brand"
	"github.com/CTHua/hearth/internal/config"
	"github.com/CTHua/hearth/internal/gittest"
)

const machineConfig = "config.toml"

// managementRemote is a two-pin catalog with a registered name but no projects.
func managementRemote(t *testing.T) (string, skillRemote) {
	t.Helper()
	home := t.TempDir()
	t.Setenv(brand.HomeEnv, home)
	r := skillRemote{bare: gittest.BareRemote(t, "main"), work: t.TempDir()}
	gittest.Git(t, "", "clone", r.bare, r.work)
	r.pinned = r.commit(t, demoSubdir+"/SKILL.md", skillV1)
	r.newer = r.commit(t, demoSubdir+"/SKILL.md", skillV2)
	r.push(t)
	gittest.Redirect(t, skillHTTPS, r.bare)
	machineRun(t, home, "skill", "add", skillHTTPS, "--subdir", demoSubdir, "--commit", r.pinned).expect(t, exitOK, "")
	return home, r
}

func physicalPath(t *testing.T, path string) string {
	t.Helper()
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		t.Fatal(err)
	}
	return resolved
}

func expectAbsent(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Lstat(path); !os.IsNotExist(err) {
		t.Fatalf("expected %s to be absent, got %v", path, err)
	}
}

func TestProjectPins(t *testing.T) {
	home, r := managementRemote(t)
	group := "toolkit"
	machineRun(t, home, "skill", "add", moreHTTPS, "--name", group, "--subdir", "a", "--subdir", "b",
		"--commit", r.newer).expect(t, exitOK, "")
	main := r.work
	other := t.TempDir()
	gittest.Git(t, other, "init")
	machineRun(t, other, "skill", "enable", group).expect(t, exitOK, "")
	file := at(home, machineConfig)
	before := read(t, file)
	for _, args := range [][]string{
		{"skill", "pin", group, "main"}, {"skill", "pin", group, strings.Repeat("A", 40)},
		{"skill", "pin", "a", r.pinned}, {"skill", "unpin", "unknown"}, {"skill", "pin", group},
	} {
		machineRun(t, main, args...).expect(t, exitBad, "")
	}
	for _, cmd := range [][]string{{"skill", "pin", group, r.pinned}, {"skill", "unpin", group}} {
		machineRun(t, home, cmd...).expect(t, exitBad, "git repo")
	}
	if read(t, file) != before {
		t.Fatal("rejected pins changed the catalog")
	}
	linked := at(t.TempDir(), "linked")
	gittest.Git(t, main, "worktree", "add", "--detach", linked)
	longPin := strings.Repeat("e", 64)
	machineRun(t, linked, "skill", "pin", group, longPin).expect(t, exitOK, "")
	m, err := config.LoadMachine(file)
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Projects) != 2 || len(m.Projects[0].Pins) != 0 || m.Projects[1].Path != physicalPath(t, main) {
		t.Fatal(m.Projects)
	}
	if m.Projects[1].Pins[group] != longPin || len(m.Projects[1].Skills) != 0 || m.Skills[1].Commit != r.newer {
		t.Fatal(m)
	}
	machineRun(t, main, "skill", "unpin", group).expect(t, exitOK, "")
	m, err = config.LoadMachine(file)
	if err != nil || len(m.Projects[1].Pins) != 0 || m.Skills[1].Commit != r.newer {
		t.Fatal(m, err)
	}
}

func TestManagementHomeMode(t *testing.T) {
	personal := t.TempDir()
	t.Setenv(brand.HomeEnv, personal)
	home := newHome(t)
	// Invalid Home Repo config detects even a read through the Home Repo loader.
	write(t, teamFile(home), "[broken")
	write(t, localFile(home), "[broken local")
	mkdir(t, at(home, vendorDemo))
	sentinel := at(home, vendorDemo+"/keep")
	write(t, sentinel, "keep")
	for _, args := range [][]string{
		{"skill", "pin", "demo", "abc"}, {"skill", "unpin", "demo"}, {"sync", "--all"}, {"skill", "sync", "--all"},
	} {
		machineRun(t, home, args...).expect(t, exitBad, "usage")
	}
	for _, sub := range []string{"project", "store"} {
		r := machineRun(t, home, sub, "list")
		r.expect(t, exitOK, "")
		if r.stdout != "" {
			t.Fatalf("expected empty list, got %q", r.stdout)
		}
	}
	machineRun(t, home, "store", "prune").expect(t, exitOK, "")
	machineRun(t, home, "project", "remove", home).expect(t, exitBad, "not registered")
	expectAbsent(t, at(personal, machineConfig))
	if read(t, teamFile(home)) != "[broken" || read(t, localFile(home)) != "[broken local" || read(t, sentinel) != "keep" {
		t.Fatal("changed a Home Repo file")
	}
}

func TestSyncAllWorktrees(t *testing.T) {
	home, r := managementRemote(t)
	missing := t.TempDir()
	ordinary := t.TempDir()
	for _, dir := range []string{missing, ordinary, r.work} {
		gittest.Git(t, dir, "init")
		machineRun(t, dir, "skill", "enable", "demo").expect(t, exitOK, "")
	}
	if err := os.RemoveAll(missing); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(at(ordinary, ".git")); err != nil {
		t.Fatal(err)
	}
	linked := at(t.TempDir(), "linked tree")
	gittest.Git(t, r.work, "worktree", "add", "--detach", linked)
	bare := gittest.BareRemote(t, "main")
	bareLinked := at(t.TempDir(), "bare-linked")
	gittest.Git(t, bare, "worktree", "add", "--detach", bareLinked)
	machineRun(t, bareLinked, "skill", "enable", "demo").expect(t, exitOK, "")
	// A failure in the main worktree must leave both later worktrees usable.
	conflict := at(r.work, claudeDemo)
	mkdir(t, filepath.Dir(conflict))
	write(t, conflict, "mine")
	all := machineRun(t, home, "sync", "--all")
	all.expect(t, exitFailed, "unmanaged")
	if strings.Count(all.stderr, "warning:") != 2 {
		t.Fatal(all.stderr)
	}
	for _, dir := range []string{linked, bareLinked} {
		if read(t, at(dir, agentsDemo+"/SKILL.md")) != skillV1 {
			t.Fatal(dir)
		}
	}
	expectAbsent(t, at(bare, agentsDemo))
	if read(t, conflict) != "mine" {
		t.Fatal("overwrote conflict")
	}
	if err := os.Remove(conflict); err != nil {
		t.Fatal(err)
	}
	write(t, at(linked, claudeDemo+"/SKILL.md"), "edit")
	machineRun(t, home, "skill", "sync", "--force", "--all").expect(t, exitOK, "warning:")
	for _, dir := range []string{r.work, linked, bareLinked} {
		if read(t, at(dir, claudeDemo+"/SKILL.md")) != skillV1 {
			t.Fatalf("force did not restore %s", dir)
		}
	}
}

func TestRemoveProjectWorktrees(t *testing.T) {
	home, r := managementRemote(t)
	linked := at(t.TempDir(), "linked")
	gittest.Git(t, r.work, "worktree", "add", "--detach", linked)
	alias := at(home, "alias")
	symlink(t, at(r.work, demoSubdir), alias)
	exclude := at(r.work, ".git/info/exclude")
	write(t, exclude, "# keep\n")
	machineRun(t, r.work, "skill", "enable", "demo").expect(t, exitOK, "")
	machineRun(t, home, "sync", "--all").expect(t, exitOK, "")
	list := machineRun(t, home, "project", "list")
	list.expect(t, exitOK, "")
	if list.stdout != physicalPath(t, r.work)+"\t1 skill(s)\n" {
		t.Fatal(list.stdout)
	}
	foreign := at(linked, ".claude/skills/foreign")
	symlink(t, home, foreign)
	keep := at(r.work, ".agents/skills/keep")
	write(t, keep, "mine")
	checkout := physicalPath(t, at(r.work, agentsDemo))
	machineRun(t, home, "project", "remove", "alias/../..").expect(t, exitOK, "")
	for _, dir := range []string{r.work, linked} {
		for _, link := range []string{claudeDemo, agentsDemo} {
			expectAbsent(t, at(dir, link))
		}
	}
	if read(t, exclude) != "# keep\n" || read(t, keep) != "mine" || read(t, at(checkout, "SKILL.md")) != skillV1 {
		t.Fatal("unexpected cleanup")
	}
	if got, err := os.Readlink(foreign); err != nil || got != home {
		t.Fatal(got, err)
	}
	machineRun(t, linked, "project", "remove").expect(t, exitBad, "not registered")
	machineRun(t, linked, "skill", "enable", "demo").expect(t, exitOK, "")
	machineRun(t, linked, "project", "remove").expect(t, exitOK, "")
	missing := t.TempDir()
	gittest.Git(t, missing, "init")
	machineRun(t, missing, "skill", "pin", "demo", r.newer).expect(t, exitOK, "")
	if err := os.RemoveAll(missing); err != nil {
		t.Fatal(err)
	}
	machineRun(t, home, "project", "remove", missing).expect(t, exitOK, "")
	if got := machineRun(t, home, "project", "list"); got.code != exitOK || got.stdout != "" {
		t.Fatal(got)
	}
}

func TestRemoveMissingProjectThroughAlias(t *testing.T) {
	home, r := managementRemote(t)
	missing := at(r.work, "lost")
	keep := at(home, "lost")
	for _, path := range []string{missing, keep} {
		mkdir(t, path)
		gittest.Git(t, path, "init")
		machineRun(t, path, "skill", "pin", "demo", r.pinned).expect(t, exitOK, "")
	}
	if err := os.RemoveAll(missing); err != nil {
		t.Fatal(err)
	}
	symlink(t, at(r.work, "skills"), at(home, "alias"))
	machineRun(t, home, "project", "remove", "alias/../lost").expect(t, exitOK, "")
	list := machineRun(t, home, "project", "list")
	list.expect(t, exitOK, "")
	if list.stdout != physicalPath(t, keep)+"\t0 skill(s)\n" {
		t.Fatal(list.stdout)
	}
}

func TestPersonalBuiltinWorktrees(t *testing.T) {
	p := newPersonalCheck(t)
	linked := at(t.TempDir(), "linked")
	skipped := at(newHome(t), "nested")
	for _, path := range []string{linked, skipped} {
		gittest.Git(t, p.work, "worktree", "add", "--detach", path)
	}
	other := t.TempDir()
	gittest.Git(t, other, "init")
	machineRun(t, other, "skill", "pin", "demo", p.newer).expect(t, exitOK, "")
	exclude := at(p.work, projectExclude)
	before := read(t, exclude)
	machineRun(t, p.home, "sync", "--all").expect(t, exitOK, "skipping "+physicalPath(t, skipped)+" inside Home Repo")
	for _, work := range []string{p.work, linked, other} {
		expectBuiltinLinks(t, p.home, work)
	}
	for _, link := range []string{claudeBuiltin, agentsBuiltin} {
		expectAbsent(t, at(skipped, link))
	}
	machineRun(t, p.home, "project", "remove", p.work).expect(t, exitOK, "")
	for _, work := range []string{p.work, linked} {
		expectAbsent(t, at(work, claudeBuiltin))
		expectAbsent(t, at(work, agentsBuiltin))
	}
	if read(t, exclude) != before {
		t.Fatal("project remove left an exclude block")
	}
	expectBuiltinLinks(t, p.home, other)
}
