package cli_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/CTHua/hearth/internal/gittest"
)

// expectNoProjects checks that project list prints nothing.
func expectNoProjects(t *testing.T, home string) {
	t.Helper()
	list := machineRun(t, home, "project", "list")
	if list.code != exitOK || list.stdout != "" {
		t.Fatal(list)
	}
}

// removeAll deletes path and everything under it.
func removeAll(t *testing.T, path string) {
	t.Helper()
	if err := os.RemoveAll(path); err != nil {
		t.Fatal(err)
	}
}

func TestRemoveProjectWithoutGit(t *testing.T) {
	home, _ := managementRemote(t)
	project := t.TempDir()
	gittest.Git(t, project, "init")
	machineRun(t, project, "skill", "enable", "demo").expect(t, exitOK, "")
	machineRun(t, project, "sync").expect(t, exitOK, "")
	keep := at(project, ".agents/skills/keep")
	write(t, keep, "mine")
	// The checkout stays, but it is no longer a git repo.
	removeAll(t, at(project, ".git"))

	machineRun(t, home, "project", "remove", project).expect(t, exitOK, "")

	expectAbsent(t, at(project, claudeDemo))
	expectAbsent(t, at(project, agentsDemo))
	if read(t, keep) != "mine" {
		t.Fatal("removed the user's file")
	}
	expectNoProjects(t, home)
}

func TestRemoveProjectSkipsUserAgentDir(t *testing.T) {
	home, _ := managementRemote(t)
	project := t.TempDir()
	gittest.Git(t, project, "init")
	machineRun(t, project, "skill", "enable", "demo").expect(t, exitOK, "")
	machineRun(t, project, "sync").expect(t, exitOK, "")
	// The user replaces the Claude skills directory with a link of their own.
	userSkills := t.TempDir()
	write(t, at(userSkills, "note"), "mine")
	removeAll(t, at(project, ".claude/skills"))
	symlink(t, userSkills, at(project, ".claude/skills"))

	machineRun(t, project, "project", "remove").expect(t, exitOK, "")

	expectAbsent(t, at(project, agentsDemo))
	if got, err := os.Readlink(at(project, ".claude/skills")); err != nil || got != userSkills {
		t.Fatal(got, err)
	}
	if read(t, at(userSkills, "note")) != "mine" {
		t.Fatal("changed the user's directory")
	}
	expectNoProjects(t, home)
}

func TestRemoveProjectSkipsUserAgentFile(t *testing.T) {
	home, _ := managementRemote(t)
	project := t.TempDir()
	gittest.Git(t, project, "init")
	machineRun(t, project, "skill", "enable", "demo").expect(t, exitOK, "")
	machineRun(t, project, "sync").expect(t, exitOK, "")
	// The user replaces the whole .claude directory with a file.
	claude := at(project, ".claude")
	removeAll(t, claude)
	write(t, claude, "mine")

	machineRun(t, project, "project", "remove").expect(t, exitOK, "")

	expectAbsent(t, at(project, agentsDemo))
	if read(t, claude) != "mine" {
		t.Fatal("changed the user's file")
	}
	expectNoProjects(t, home)
}

func TestSyncAllSkipsOrdinaryDirWithHead(t *testing.T) {
	home, r := managementRemote(t)
	ordinary := t.TempDir()
	gittest.Git(t, ordinary, "init")
	machineRun(t, ordinary, "skill", "enable", "demo").expect(t, exitOK, "")
	machineRun(t, r.work, "skill", "enable", "demo").expect(t, exitOK, "")
	removeAll(t, at(ordinary, ".git"))
	// Files that happen to share the names of a bare repo's metadata.
	for _, name := range []string{"HEAD", "objects", "refs"} {
		write(t, at(ordinary, name), "notes")
	}

	all := machineRun(t, home, "sync", "--all")

	all.expect(t, exitOK, "warning:")
	if !strings.Contains(all.stderr, ordinary) {
		t.Fatal(all.stderr)
	}
	if read(t, at(r.work, agentsDemo+"/SKILL.md")) != skillV1 {
		t.Fatal("the other project was not synced")
	}
}

func TestRemoveProjectKeepsAnotherRepoLinks(t *testing.T) {
	home, r := managementRemote(t)
	old := at(t.TempDir(), "old")
	mkdir(t, old)
	gittest.Git(t, old, "init")
	machineRun(t, old, "skill", "enable", "demo").expect(t, exitOK, "")
	// The registered repo moves away and another repo's worktree takes its path.
	removeAll(t, old)
	machineRun(t, r.work, "skill", "enable", "demo").expect(t, exitOK, "")
	gittest.Git(t, r.work, "worktree", "add", "--detach", old)
	machineRun(t, old, "sync").expect(t, exitOK, "")

	machineRun(t, home, "project", "remove", old).expect(t, exitOK, "")

	if read(t, at(old, agentsDemo+"/SKILL.md")) != skillV1 {
		t.Fatal("removed links of the repo now at the old path")
	}
	list := machineRun(t, home, "project", "list")
	if list.code != exitOK || list.stdout != physicalPath(t, r.work)+"\t1 skill(s)\n" {
		t.Fatal(list)
	}
}

func TestRemoveProjectUnreadableAgentDir(t *testing.T) {
	home, _ := managementRemote(t)
	project := t.TempDir()
	gittest.Git(t, project, "init")
	machineRun(t, project, "skill", "enable", "demo").expect(t, exitOK, "")
	machineRun(t, project, "sync").expect(t, exitOK, "")
	claude := at(project, ".claude")
	if err := os.Chmod(claude, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(claude, 0o755) })
	if _, err := os.Lstat(at(project, ".claude/skills")); err == nil {
		t.Skip("permissions are not enforced for this user")
	}

	got := machineRun(t, home, "project", "remove", project)

	if got.code == exitOK {
		t.Fatal("removed the registration with links it could not check")
	}
	if err := os.Chmod(claude, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(at(project, claudeDemo)); err != nil {
		t.Fatal(err)
	}
	machineRun(t, home, "project", "remove", project).expect(t, exitOK, "")
	expectAbsent(t, at(project, claudeDemo))
	expectNoProjects(t, home)
}

func TestRemoveProjectOtherCase(t *testing.T) {
	home, _ := managementRemote(t)
	project := at(t.TempDir(), "Demo")
	mkdir(t, project)
	gittest.Git(t, project, "init")
	machineRun(t, project, "skill", "enable", "demo").expect(t, exitOK, "")
	other := filepath.Join(filepath.Dir(project), "demo")
	if _, err := os.Stat(other); err != nil {
		t.Skip("case-sensitive file system")
	}

	machineRun(t, home, "project", "remove", other).expect(t, exitOK, "")

	expectNoProjects(t, home)
}
