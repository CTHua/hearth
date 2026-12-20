package backend_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/CTHua/hearth/internal/backend"
	"github.com/CTHua/hearth/internal/brand"
	"github.com/CTHua/hearth/internal/config"
	"github.com/CTHua/hearth/internal/gittest"
)

func TestRecentFolders(t *testing.T) {
	const capacity = 10
	env := setup(t)
	root := t.TempDir()
	check(t, config.WriteTeam(root, config.NewTeam()))
	var newestFirst []string
	for i := range capacity + 1 {
		path := directory(t, filepath.Join(root, fmt.Sprint(i)))
		data(t, env.backend.OpenFolder(t.Context(), path))
		newestFirst = append([]string{path}, newestFirst...)
	}
	want := slices.Clone(newestFirst[:capacity])
	checkOrder := func(b *backend.Backend) {
		t.Helper()
		folders := listed(t, b)
		var paths []string
		for _, f := range folders {
			if !f.Recent || f.Registered {
				t.Fatalf("unexpected flags: %+v", f)
			}
			paths = append(paths, f.Path)
		}
		if !slices.Equal(paths, want) {
			t.Fatalf("got %v, want %v", paths, want)
		}
	}
	checkOrder(env.backend)
	moved := want[capacity-1]
	data(t, env.backend.OpenFolder(t.Context(), moved))
	want = append([]string{moved}, want[:capacity-1]...)
	checkOrder(client(t, env.recent))
	check(t, os.Remove(moved))
	if !listed(t, env.backend)[0].Missing {
		t.Fatal("deleted folder still present on disk")
	}
	if !data(t, env.backend.RemoveRecent(moved)) || data(t, env.backend.RemoveRecent(moved)) {
		t.Fatal("incorrect removal result")
	}
	want = want[1:]
	checkOrder(client(t, env.recent))
}

func TestRegisteredAndRecentFolders(t *testing.T) {
	env := setup(t)
	f := registered(t, env)
	gone, err := filepath.EvalSymlinks(directory(t, filepath.Join(t.TempDir(), "removed")))
	check(t, err)
	m, err := config.LoadMachine(f.file)
	check(t, err)
	m.Projects = append(m.Projects, config.Project{Path: gone})
	check(t, m.Save(f.file))
	check(t, os.Remove(gone))
	data(t, env.backend.OpenFolder(t.Context(), f.wt.Key))
	// Each checkout of a registration is its own row: the main checkout and its linked worktree.
	want := []backend.Folder{
		{Path: f.wt.Key, Recent: true, Registered: true},
		{Path: f.wt.Root, Registered: true},
		{Path: gone, Missing: true, Registered: true},
	}
	if got := listed(t, env.backend); !slices.Equal(got, want) {
		t.Fatal(got, want)
	}
	data(t, env.backend.RemoveRecent(f.wt.Key))
	want[0].Recent = false
	if got := listed(t, env.backend); !slices.Equal(got, want) {
		t.Fatal(got, want)
	}
}

func TestDefaultHistoryAndReadFailure(t *testing.T) {
	setup(t)
	configDir, err := os.UserConfigDir()
	check(t, err)
	path := filepath.Join(configDir, brand.Name, "gui-recent.json")
	root := t.TempDir()
	check(t, config.WriteTeam(root, config.NewTeam()))
	b := client(t, "")
	data(t, b.OpenFolder(t.Context(), root))
	raw, err := os.ReadFile(path)
	check(t, err)
	if len(raw) == 0 {
		t.Fatal("empty history on disk")
	}
	const invalidJSON = "not JSON"
	write(t, path, invalidJSON)
	// A broken history file still lets the folder open, with a warning.
	opened := data(t, b.OpenFolder(t.Context(), root))
	if opened.Mode != backend.ModeHome || opened.HistoryProblem == nil || opened.HistoryProblem.Message == "" {
		t.Fatalf("history error: %+v", opened)
	}
	raw, err = os.ReadFile(path)
	check(t, err)
	if string(raw) != invalidJSON {
		t.Fatal("a failed update overwrote history")
	}
}

func TestRecentAliasOfDeletedRegistration(t *testing.T) {
	env := setup(t)
	project := directory(t, filepath.Join(t.TempDir(), "project"))
	gittest.Git(t, project, "init")
	alias := filepath.Join(t.TempDir(), "parent")
	check(t, os.Symlink(filepath.Dir(project), alias))
	aliasPath := filepath.Join(alias, filepath.Base(project))
	file, err := config.MachineFile()
	check(t, err)
	m := config.Machine{Version: 1, Projects: []config.Project{{Path: project}}}
	check(t, m.Save(file))
	data(t, env.backend.OpenFolder(t.Context(), project))
	data(t, env.backend.OpenFolder(t.Context(), aliasPath))
	registeredPath := listed(t, env.backend)[0].Path
	check(t, os.RemoveAll(project))
	// The merged row uses the registered path, which is what opens the project.
	want := []backend.Folder{{Path: registeredPath, Registered: true, Recent: true, Missing: true}}
	if got := listed(t, env.backend); !slices.Equal(got, want) {
		t.Fatal(got, want)
	}
	if !data(t, env.backend.RemoveRecent(project)) {
		t.Fatal("missing folder could not be removed through its original path")
	}
}

func saveProjects(t *testing.T, env environment, paths ...string) {
	t.Helper()
	file, err := config.MachineFile()
	check(t, err)
	directory(t, env.machineDir)
	m := config.Machine{Version: 1}
	for _, path := range paths {
		m.Projects = append(m.Projects, config.Project{Path: path})
	}
	check(t, m.Save(file))
}

func TestRegisteredBareRepoListsItsWorktree(t *testing.T) {
	env := setup(t)
	seed := t.TempDir()
	gittest.Git(t, seed, "init")
	gittest.Git(t, seed, "commit", "--allow-empty", "-qm", "init")
	bare := filepath.Join(t.TempDir(), "repo.git")
	gittest.Git(t, seed, "clone", "-q", "--bare", seed, bare)
	linked := filepath.Join(t.TempDir(), "linked")
	gittest.Git(t, bare, "worktree", "add", "-q", "--detach", linked)
	physicalBare, err := filepath.EvalSymlinks(bare)
	check(t, err)
	physicalLinked, err := filepath.EvalSymlinks(linked)
	check(t, err)
	saveProjects(t, env, physicalBare)
	folders := listed(t, env.backend)
	want := []backend.Folder{{Path: physicalLinked, Registered: true}}
	if !slices.Equal(folders, want) {
		t.Fatal(folders, want)
	}
	opened := data(t, env.backend.OpenFolder(t.Context(), folders[0].Path))
	if opened.Mode != backend.ModeProject {
		t.Fatalf("worktree of a bare repo: %+v", opened)
	}
}

func TestUnreadableRecentKeepsOtherRows(t *testing.T) {
	env := setup(t)
	parent := directory(t, filepath.Join(t.TempDir(), "locked"))
	hidden := directory(t, filepath.Join(parent, "home"))
	check(t, config.WriteTeam(hidden, config.NewTeam()))
	visible := t.TempDir()
	check(t, config.WriteTeam(visible, config.NewTeam()))
	data(t, env.backend.OpenFolder(t.Context(), hidden))
	data(t, env.backend.OpenFolder(t.Context(), visible))
	check(t, os.Chmod(parent, 0))
	t.Cleanup(func() { check(t, os.Chmod(parent, testDirMode)) })
	folders := listed(t, env.backend)
	if len(folders) != 2 || folders[0].Path != visible || folders[0].Missing {
		t.Fatalf("readable row: %+v", folders)
	}
	if !folders[1].Missing || folders[1].Problem == nil {
		t.Fatalf("unreadable row: %+v", folders[1])
	}
	if !data(t, env.backend.RemoveRecent(hidden)) {
		t.Fatal("unreadable row could not be removed")
	}
}

func lockDir(t *testing.T, dir string) {
	t.Helper()
	check(t, os.Chmod(dir, 0))
	t.Cleanup(func() { check(t, os.Chmod(dir, testDirMode)) })
}

func TestUnreadableRegistrationKeepsRecentRows(t *testing.T) {
	env := setup(t)
	parent := directory(t, filepath.Join(t.TempDir(), "locked"))
	project := directory(t, filepath.Join(parent, "project"))
	gittest.Git(t, project, "init")
	physical, err := filepath.EvalSymlinks(project)
	check(t, err)
	saveProjects(t, env, physical)
	visible := t.TempDir()
	check(t, config.WriteTeam(visible, config.NewTeam()))
	data(t, env.backend.OpenFolder(t.Context(), physical))
	data(t, env.backend.OpenFolder(t.Context(), visible))
	lockDir(t, parent)
	list := data(t, env.backend.ListFolders(t.Context()))
	if len(list.Folders) != 2 || list.Folders[0].Path != visible || list.Folders[0].Missing {
		t.Fatalf("recent rows: %+v", list.Folders)
	}
	if len(list.Problems) == 0 {
		t.Fatal("the unreadable registration was not reported")
	}
}

func TestBareRepoReportsEveryBrokenWorktree(t *testing.T) {
	env := setup(t)
	seed := t.TempDir()
	gittest.Git(t, seed, "init")
	gittest.Git(t, seed, "commit", "--allow-empty", "-qm", "init")
	bare := filepath.Join(t.TempDir(), "repo.git")
	gittest.Git(t, seed, "clone", "-q", "--bare", seed, bare)
	good := filepath.Join(t.TempDir(), "good")
	gittest.Git(t, bare, "worktree", "add", "-q", "--detach", good)
	parent := directory(t, filepath.Join(t.TempDir(), "locked"))
	bad := filepath.Join(parent, "bad")
	gittest.Git(t, bare, "worktree", "add", "-q", "--detach", bad)
	physicalBare, err := filepath.EvalSymlinks(bare)
	check(t, err)
	physicalGood, err := filepath.EvalSymlinks(good)
	check(t, err)
	saveProjects(t, env, physicalBare)
	broken := filepath.Join(t.TempDir(), "missing-git")
	gittest.Git(t, bare, "worktree", "add", "-q", "--detach", broken)
	check(t, os.Remove(filepath.Join(broken, ".git")))
	lockDir(t, parent)
	list := data(t, env.backend.ListFolders(t.Context()))
	want := []backend.Folder{{Path: physicalGood, Registered: true}}
	if !slices.Equal(list.Folders, want) {
		t.Fatal(list.Folders, want)
	}
	if len(list.Problems) != 1 || !strings.Contains(list.Problems[0].Message, bad) || !strings.Contains(list.Problems[0].Message, broken) {
		t.Fatalf("problems: %+v", list.Problems)
	}
}

func TestRecentSymlinkInHomeRepoOpensRegisteredProject(t *testing.T) {
	env := setup(t)
	project := t.TempDir()
	gittest.Git(t, project, "init")
	physical, err := filepath.EvalSymlinks(project)
	check(t, err)
	saveProjects(t, env, physical)
	home := t.TempDir()
	check(t, config.WriteTeam(home, config.NewTeam()))
	link := filepath.Join(home, "tools")
	check(t, os.Symlink(project, link))
	if got := data(t, env.backend.OpenFolder(t.Context(), link)); got.Mode != backend.ModeHome {
		t.Fatalf("the symlink itself sits in the Home Repo: %+v", got)
	}
	folders := listed(t, env.backend)
	want := []backend.Folder{{Path: physical, Recent: true, Registered: true}}
	if !slices.Equal(folders, want) {
		t.Fatal(folders, want)
	}
	if got := data(t, env.backend.OpenFolder(t.Context(), folders[0].Path)); got.Mode != backend.ModeProject {
		t.Fatalf("merged row: %+v", got)
	}
}

func TestRegisteredNestedRepoLosesGit(t *testing.T) {
	env := setup(t)
	parent := t.TempDir()
	nested := directory(t, filepath.Join(parent, "nested"))
	gittest.Git(t, parent, "init")
	gittest.Git(t, nested, "init")
	physical, err := filepath.EvalSymlinks(nested)
	check(t, err)
	saveProjects(t, env, physical)
	data(t, env.backend.OpenFolder(t.Context(), nested))
	check(t, os.RemoveAll(filepath.Join(nested, ".git")))
	list := data(t, env.backend.ListFolders(t.Context()))
	if len(list.Folders) != 1 {
		t.Fatal(list)
	}
	row := list.Folders[0]
	if !row.Registered || row.Missing || row.Path != physical || row.Problem == nil || !strings.Contains(row.Problem.Message, physical) {
		t.Fatal(row)
	}
}

func TestHomeFolderPaths(t *testing.T) {
	b := setup(t).backend
	home := os.Getenv("HOME")
	child := directory(t, filepath.Join(home, "x"))
	check(t, config.WriteTeam(home, config.NewTeam()))
	check(t, config.WriteTeam(child, config.NewTeam()))
	for path, want := range map[string]string{"~": home, "~/": home, "~/x": child} {
		for _, read := range []func(context.Context, string) backend.Result[backend.FolderSnapshot]{b.ReadFolder, b.OpenFolder} {
			if got := data(t, read(t.Context(), path)).Root; got != physical(t, want) {
				t.Fatalf("%s opened %q", path, got)
			}
		}
		if got := listed(t, b)[0].Path; got != want {
			t.Fatalf("remembered %q, want %q", got, want)
		}
	}
	if b.SetProtocol(t.Context(), "~/x", "ssh").Error == nil {
		t.Fatal("write expanded a home-relative path")
	}
}
