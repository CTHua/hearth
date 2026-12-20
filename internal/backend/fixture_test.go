package backend_test

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/CTHua/hearth/internal/backend"
	"github.com/CTHua/hearth/internal/brand"
	"github.com/CTHua/hearth/internal/config"
	"github.com/CTHua/hearth/internal/core"
	"github.com/CTHua/hearth/internal/gittest"
	"github.com/CTHua/hearth/internal/gitx"
	"github.com/CTHua/hearth/internal/skill"
	"github.com/CTHua/hearth/internal/store"
)

const (
	repoURL      = "https://git.example.invalid/acme/tools.git"
	secondURL    = "https://git.example.invalid/acme/other.git"
	branch       = "main"
	pinA         = "0123456789abcdef0123456789abcdef01234567"
	pinB         = "fedcba9876543210fedcba9876543210fedcba98"
	setVar       = "GUI_TEST_SET"
	unsetVar     = "GUI_TEST_UNSET"
	secret       = "unique-test-value-that-must-stay-in-the-environment"
	testDirMode  = 0o700
	testFileMode = 0o600
)

func TestMain(m *testing.M) {
	gittest.Main(m)
}

func check(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func data[T any](t *testing.T, r backend.Result[T]) T {
	t.Helper()
	raw, err := json.Marshal(r)
	check(t, err)
	if bytes.Contains(raw, []byte(secret)) {
		t.Fatal("response contained an environment variable value")
	}
	if r.Error != nil || r.Data == nil {
		t.Fatalf("unexpected response: %s", raw)
	}
	return *r.Data
}

// Home Repo snapshots report the physical root; temp dirs on macOS sit
// behind the /var symlink.
func physical(t *testing.T, path string) string {
	t.Helper()
	resolved, err := filepath.EvalSymlinks(path)
	check(t, err)
	return resolved
}

func directory(t *testing.T, path string) string {
	t.Helper()
	check(t, os.MkdirAll(path, testDirMode))
	return path
}

func write(t *testing.T, path, content string) {
	t.Helper()
	directory(t, filepath.Dir(path))
	check(t, os.WriteFile(path, []byte(content), testFileMode))
}

// listed returns the sidebar rows and fails the test on any reported problem.
func listed(t *testing.T, b *backend.Backend) []backend.Folder {
	t.Helper()
	list := data(t, b.ListFolders(t.Context()))
	if len(list.Problems) != 0 {
		t.Fatalf("unexpected problems: %+v", list.Problems)
	}
	return list.Folders
}

func client(t *testing.T, recent string) *backend.Backend {
	t.Helper()
	b, err := backend.New(recent)
	check(t, err)
	return b
}

type environment struct {
	backend    *backend.Backend
	machineDir string
	recent     string
}

func setup(t *testing.T) environment {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	machine := filepath.Join(t.TempDir(), "machine")
	t.Setenv(brand.HomeEnv, machine)
	recent := filepath.Join(t.TempDir(), "gui", "recent.json")
	return environment{backend: client(t, recent), machineDir: machine, recent: recent}
}

func groupSkill() config.Skill {
	return config.Skill{Name: "tools", URL: repoURL, Commit: pinA, Subdirs: []string{"group/first", "group/second"}}
}

func homeRepo(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	gittest.Git(t, root, "init")
	team := config.NewTeam()
	check(t, config.WriteTeam(root, team))
	gittest.Git(t, root, "add", brand.TeamFile)
	gittest.Git(t, root, "commit", "-qm", "initial team")
	team.Repos = []config.Repo{
		{Name: "tools", URL: repoURL, Branch: branch, Path: "products/tools"},
		{Name: "other", URL: secondURL, Branch: branch, Path: "products/other"},
	}
	team.Skills = []config.Skill{groupSkill()}
	team.MCP = []config.MCP{
		{Name: "local", Transport: config.TransportStdio, Command: "git", Args: []string{"version"}, EnvVars: []string{setVar, unsetVar}},
		{Name: "docs", Transport: config.TransportHTTP, URL: "https://example.invalid/mcp", BearerTokenEnv: setVar},
	}
	check(t, config.WriteTeam(root, team))
	check(t, config.WritePersonal(root, config.Personal{
		SchemaVersion: config.PersonalSchemaVersion, Protocol: "https", Agents: []string{config.AgentClaude},
		Repos: []string{"tools"}, Skills: []string{"first"}, MCP: []string{"local"}, Subagents: []string{"reader"},
	}))
	write(t, filepath.Join(root, "subagents", "reader.md"), "---\nname: reader\ndescription: Reads files\n---\nRead files.\n")
	t.Setenv(setVar, secret)
	gittest.Unsetenv(t, unsetVar)
	return root
}

type projectFixture struct {
	file    string
	wt      gitx.Worktree
	actions core.ProjectActions
}

func registered(t *testing.T, env environment) projectFixture {
	t.Helper()
	ctx := t.Context()
	main := t.TempDir()
	gittest.Git(t, main, "init")
	gittest.Git(t, main, "commit", "--allow-empty", "-qm", "init")
	path := filepath.Join(t.TempDir(), "linked")
	gittest.Git(t, main, "worktree", "add", "--detach", path)
	g, err := gitx.New(ctx)
	check(t, err)
	wt, err := g.Project(ctx, path)
	check(t, err)
	file, err := config.MachineFile()
	check(t, err)
	directory(t, env.machineDir)
	m := config.Machine{
		Version: 1, Agents: []string{config.AgentCodex}, AgentsSet: true, Skills: []config.Skill{groupSkill()},
		Projects: []config.Project{{Path: wt.Key, Skills: []string{"first"}, Pins: map[string]string{"tools": pinB}}},
	}
	check(t, m.Save(file))
	for _, pin := range []string{pinA, pinB} {
		rel, err := store.RelPath(repoURL, pin)
		check(t, err)
		for _, member := range groupSkill().Subdirs {
			write(t, filepath.Join(env.machineDir, rel, member, skill.File), "A skill")
		}
	}
	rel, err := store.RelPath(repoURL, pinB)
	check(t, err)
	links := directory(t, filepath.Join(wt.Root, skill.AgentDir(config.AgentCodex)))
	check(t, os.Symlink(filepath.Join(env.machineDir, rel, "group", "first"), filepath.Join(links, "first")))
	actions, err := core.NewProject(g, wt, file)
	check(t, err)
	return projectFixture{file: file, wt: wt, actions: actions}
}
