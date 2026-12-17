package cli_test

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/CTHua/hearth/internal/brand"
	"github.com/CTHua/hearth/internal/config"
	"github.com/CTHua/hearth/internal/gittest"
)

const (
	projectExclude = ".git/info/exclude"
	demoStore      = "skills/git.example.invalid/acme/skills@"
)

type personalCheck struct {
	skillRemote
	home string
	dest string
}

func newPersonalCheck(t *testing.T) personalCheck {
	t.Helper()
	home, r := managementRemote(t)
	home = physicalPath(t, home)
	t.Setenv(brand.HomeEnv, home)
	r.work = physicalPath(t, r.work)
	machineRun(t, r.work, "skill", "enable", "demo").expect(t, exitOK, "")
	return personalCheck{skillRemote: r, home: home, dest: at(home, demoStore+r.pinned)}
}

// Include the main checkout's .git even when previewing a linked worktree:
// its shared exclude file lives outside the worktree being checked.
func (p personalCheck) preview(t *testing.T, dir string, code int, flags ...string) string {
	t.Helper()
	trace := at(t.TempDir(), "trace")
	t.Setenv("GIT_TRACE", trace)
	before := map[string]map[string]string{}
	for _, root := range []string{p.home, p.work, dir} {
		if before[root] == nil {
			before[root] = checkTree(t, root)
		}
	}
	got := machineRun(t, dir, append([]string{"sync", "--check"}, flags...)...)
	for root, files := range before {
		assertSameTree(t, files, checkTree(t, root))
	}
	got.expect(t, code, "")
	if got.stderr != "" {
		t.Fatal(got.stderr)
	}
	commands := read(t, trace)
	if !strings.Contains(commands, "rev-parse") || networkGit.MatchString(commands) {
		t.Fatalf("missing git trace or unexpected network command:\n%s", commands)
	}
	return got.stdout
}

func (p personalCheck) golden(t *testing.T, name string, code int, flags ...string) {
	t.Helper()
	first := p.preview(t, p.work, code, flags...)
	// Both temporary directories and the commits made at test time vary.
	normalized := strings.NewReplacer(p.home, "/home", p.work, "/work",
		p.pinned, strings.Repeat("1", 40), p.newer, strings.Repeat("2", 40)).Replace(first)
	golden := filepath.Join(checkDir, "personal-"+name+".golden")
	if *updateChecks {
		mkdir(t, checkDir)
		write(t, golden, normalized)
	}
	if want := read(t, golden); normalized != want {
		t.Fatalf("got:\n%swant:\n%s", normalized, want)
	}
	if code == exitOK {
		return
	}
	for line := range strings.Lines(first) {
		switch strings.Fields(line)[0] {
		case "symlink-blocked", "conflict", "invalid":
			machineRun(t, p.work, append([]string{"sync"}, flags...)...).expect(t, exitFailed, "")
			return
		}
	}
	p.checkAfterSync(t, p.work, first, flags...)
}

func (p personalCheck) checkAfterSync(t *testing.T, dir, first string, flags ...string) {
	t.Helper()
	machineRun(t, dir, append([]string{"sync"}, flags...)...).expect(t, exitOK, "")
	after := p.preview(t, dir, exitOK, "--verbose")
	for line := range strings.Lines(first) {
		fields := strings.Fields(line)
		path := fields[1]
		if fields[0] == "delete" {
			expectAbsent(t, at(dir, path))
		} else if !strings.Contains(after, "unchanged        "+path+"\n") {
			t.Fatalf("%s did not become unchanged after sync:\n%s", path, after)
		}
	}
	if got := p.preview(t, dir, exitOK); got != checkClean {
		t.Fatal(got)
	}
}

func TestPersonalSyncCheckGolden(t *testing.T) {
	t.Run("fresh", func(t *testing.T) {
		p := newPersonalCheck(t)
		removeAll(t, at(p.work, projectExclude))
		p.golden(t, "fresh", exitFailed)
		p.golden(t, "clean", exitOK)
		p.golden(t, "verbose", exitOK, "--verbose")
	})
	t.Run("disable", func(t *testing.T) {
		p := newPersonalCheck(t)
		machineRun(t, p.work, "sync").expect(t, exitOK, "")
		machineRun(t, p.work, "skill", "disable", "demo").expect(t, exitOK, "")
		p.golden(t, "disable", exitFailed)
	})
	t.Run("pin", func(t *testing.T) {
		p := newPersonalCheck(t)
		machineRun(t, p.work, "sync").expect(t, exitOK, "")
		machineRun(t, p.work, "skill", "pin", "demo", p.newer).expect(t, exitOK, "")
		p.golden(t, "pin", exitFailed)
	})
	t.Run("modified", func(t *testing.T) {
		p := newPersonalCheck(t)
		machineRun(t, p.work, "sync").expect(t, exitOK, "")
		removeAll(t, at(p.dest, demoSubdir+"/SKILL.md"))
		removeAll(t, at(p.work, agentsDemo))
		p.golden(t, "modified", exitFailed)
		p.golden(t, "force", exitFailed, "--force")
	})
	t.Run("untracked", func(t *testing.T) {
		p := newPersonalCheck(t)
		machineRun(t, p.work, "sync").expect(t, exitOK, "")
		write(t, at(p.dest, "local"), "keep")
		p.golden(t, "untracked", exitOK)
		p.golden(t, "untracked-force", exitOK, "--force")
	})
	t.Run("managed", func(t *testing.T) {
		p := newPersonalCheck(t)
		machineRun(t, p.work, "sync").expect(t, exitOK, "")
		removeAll(t, at(p.work, claudeDemo))
		other := at(p.home, demoStore+p.newer)
		gittest.Git(t, p.home, "clone", "--quiet", p.bare, other)
		gittest.Git(t, other, "checkout", "--detach", p.newer)
		symlink(t, at(other, demoSubdir), at(p.work, claudeDemo))
		symlink(t, at(other, demoSubdir), at(p.work, ".agents/skills/retired"))
		p.golden(t, "managed", exitFailed)
	})
	t.Run("link-conflict", func(t *testing.T) {
		p := newPersonalCheck(t)
		mkdir(t, at(p.work, ".agents/skills"))
		write(t, at(p.work, agentsDemo), "mine")
		p.golden(t, "link-conflict", exitFailed)
		expectAbsent(t, at(p.work, claudeDemo))
	})
	t.Run("agent-symlink", func(t *testing.T) {
		p := newPersonalCheck(t)
		symlink(t, t.TempDir(), at(p.work, ".claude/skills"))
		p.golden(t, "agent-symlink", exitFailed)
	})
	t.Run("exclude-conflict", func(t *testing.T) {
		p := newPersonalCheck(t)
		write(t, at(p.work, projectExclude), brand.GitignoreBegin)
		p.golden(t, "exclude-conflict", exitFailed)
	})
	t.Run("invalid", func(t *testing.T) {
		p := newPersonalCheck(t)
		machineRun(t, p.work, "skill", "remove", "demo").expect(t, exitOK, "")
		machineRun(t, p.work, "skill", "add", skillHTTPS, "--name", "kit",
			"--subdir", demoSubdir, "--subdir", "skills/missing", "--commit", p.pinned).expect(t, exitOK, "")
		machineRun(t, p.work, "skill", "enable", "kit").expect(t, exitOK, "")
		first := p.preview(t, p.work, exitFailed)
		if strings.Count(first, "clone ") != 1 || !strings.Contains(first, "create           .claude/skills/missing\n") {
			t.Fatal(first)
		}
		machineRun(t, p.work, "sync").expect(t, exitFailed, "SKILL.md")
		p.golden(t, "invalid", exitFailed)
	})
	t.Run("no-agents", func(t *testing.T) {
		p := newPersonalCheck(t)
		machineRun(t, p.work, "sync").expect(t, exitOK, "")
		file := at(p.home, machineConfig)
		m, err := config.LoadMachine(file)
		if err != nil {
			t.Fatal(err)
		}
		m.Agents = []string{}
		if err := m.Save(file); err != nil {
			t.Fatal(err)
		}
		removeAll(t, p.dest)
		p.golden(t, "no-agents", exitFailed)
	})
}

func TestPersonalSyncCheckDuringLock(t *testing.T) {
	const childWork = "TEST_PERSONAL_CHECK_WORK"
	if work := os.Getenv(childWork); work != "" {
		file := at(os.Getenv(brand.HomeEnv), machineConfig)
		if read(t, file) == "[broken" {
			machineRun(t, work, "sync", "--check").expect(t, exitBad, "error [config] "+file)
		} else {
			got := machineRun(t, work, "sync", "--check")
			got.expect(t, exitFailed, "")
			if got.stderr != "" || !strings.Contains(got.stdout, "create           "+agentsDemo+"\n") {
				t.Fatal(got)
			}
		}
		return
	}
	p := newPersonalCheck(t)
	holdingDirectory(t, p.home, func() {
		check := func() {
			machineRun(t, p.work, "sync").expect(t, exitBad, "error [locked]")
			cmd := exec.Command(os.Args[0], "-test.run=^TestPersonalSyncCheckDuringLock$")
			cmd.Env = append(os.Environ(), childWork+"="+p.work)
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("check while locked: %v\n%s", err, out)
			}
		}
		check()
		write(t, at(p.home, machineConfig), "[broken")
		check()
	})
}

func TestPersonalSyncCheckMissingHome(t *testing.T) {
	work, _ := personalRepo(t)
	home := at(t.TempDir(), "missing")
	t.Setenv(brand.HomeEnv, home)
	removeAll(t, at(work, projectExclude))
	before := checkTree(t, work)
	got := machineRun(t, work, "sync", "--check", "--force", "--verbose")
	got.expect(t, exitOK, "")
	if got.stdout != checkClean {
		t.Fatal(got)
	}
	expectAbsent(t, home)
	assertSameTree(t, before, checkTree(t, work))
}

func TestPersonalSyncCheckLinkedWorktree(t *testing.T) {
	p := newPersonalCheck(t)
	linked := at(t.TempDir(), "linked")
	gittest.Git(t, p.work, "worktree", "add", "--detach", linked)
	write(t, at(p.work, projectExclude), "# keep")
	first := p.preview(t, linked, exitFailed, "--verbose", "--force")
	if !strings.Contains(first, "update           "+at(p.work, projectExclude)+"\n") {
		t.Fatal(first)
	}
	p.checkAfterSync(t, linked, first, "--force")
	expectAbsent(t, at(p.work, agentsDemo))
}

func TestPersonalSyncCheckBlockedPaths(t *testing.T) {
	p := newPersonalCheck(t)
	exclude := at(p.work, projectExclude)
	removeAll(t, exclude)
	mkdir(t, exclude)
	if got := p.preview(t, p.work, exitFailed); got != "conflict         "+exclude+"\n" {
		t.Fatal(got)
	}
	removeAll(t, exclude)
	write(t, at(p.work, ".agents"), "keep")
	if got := p.preview(t, p.work, exitFailed); got != "conflict         .agents/skills\n" {
		t.Fatal(got)
	}
	removeAll(t, at(p.work, ".agents"))
	mkdir(t, p.dest)
	builtin := "create           " + agentsBuiltin + "\ncreate           " + claudeBuiltin + "\n" +
		"create           " + at(p.home, personalFile) + "\n"
	for _, flags := range [][]string{nil, {"--force"}} {
		got := p.preview(t, p.work, exitFailed, flags...)
		if got != builtin+"conflict         "+p.dest+"\ncreate           "+exclude+"\n" {
			t.Fatal(got)
		}
	}
	removeAll(t, p.dest)
	symlink(t, t.TempDir(), p.dest)
	got := p.preview(t, p.work, exitFailed, "--force")
	if got != builtin+"symlink-blocked  "+p.dest+"\ncreate           "+exclude+"\n" {
		t.Fatal(got)
	}
}

func TestPersonalSyncCheckUnregistered(t *testing.T) {
	p := newPersonalCheck(t)
	work := t.TempDir()
	gittest.Git(t, work, "init")
	symlink(t, p.dest, at(work, agentsDemo))
	symlink(t, p.dest+"/../other", at(work, claudeDemo))
	write(t, at(work, projectExclude), brand.GitignoreBegin+"\n/old\n"+brand.GitignoreEnd+"\n")
	first := p.preview(t, work, exitFailed)
	if first != "delete           "+agentsDemo+"\nupdate           "+at(physicalPath(t, work), projectExclude)+"\n" {
		t.Fatal(first)
	}
	p.checkAfterSync(t, work, first)
}

func TestPersonalSyncCheckInvalidCatalog(t *testing.T) {
	p := newPersonalCheck(t)
	machineRun(t, p.work, "skill", "remove", "demo").expect(t, exitOK, "")
	machineRun(t, p.work, "skill", "add", skillHTTPS, "--name", "kit",
		"--subdir", demoSubdir, "--subdir", "skills/extra", "--commit", p.pinned).expect(t, exitOK, "")
	machineRun(t, p.work, "skill", "enable", "demo").expect(t, exitOK, "")
	machineRun(t, p.work, "sync").expect(t, exitOK, "")
	machineRun(t, p.work, "skill", "add", moreHTTPS, "--name", "second",
		"--subdir", "x/demo", "--subdir", "x/other", "--commit", p.newer).expect(t, exitOK, "")
	if got := p.preview(t, p.work, exitFailed); got != "invalid          "+at(p.dest, demoSubdir)+"\n" {
		t.Fatal(got)
	}
}

func TestPersonalBuiltinRepair(t *testing.T) {
	p := newPersonalCheck(t)
	machineRun(t, p.work, "sync").expect(t, exitOK, "")
	file := at(p.home, personalFile)
	for _, status := range []string{"update", "create"} {
		if status == "update" {
			write(t, file, "old build")
		} else {
			removeAll(t, file)
		}
		first := p.preview(t, p.work, exitFailed)
		if first != status+"           "+file+"\n" {
			t.Fatal(first)
		}
		p.checkAfterSync(t, p.work, first)
		expectBuiltinLinks(t, p.home, p.work)
	}
}

func TestPersonalBuiltinBlockedPaths(t *testing.T) {
	for _, rel := range []string{"skills/_builtin", personalDir, personalFile} {
		for _, status := range []string{"symlink-blocked", "conflict"} {
			t.Run(rel+"/"+status, func(t *testing.T) {
				p := newPersonalCheck(t)
				path := at(p.home, rel)
				outside := t.TempDir()
				mkdir(t, filepath.Dir(path))
				switch {
				case status == "symlink-blocked":
					dest := outside
					if rel == personalFile {
						dest = at(outside, "mine")
						write(t, dest, "keep")
					}
					symlink(t, dest, path)
				case rel == personalFile:
					mkdir(t, path)
				default:
					write(t, path, "keep")
				}
				before := checkTree(t, outside)
				blocked := checkTree(t, path)
				preview := p.preview(t, p.work, exitFailed)
				if !strings.Contains(preview, fmt.Sprintf("%-*s%s\n", pathColumn, status, at(p.home, personalFile))) {
					t.Fatal(preview)
				}
				for _, args := range [][]string{{"sync"}, {"sync", "--force"}} {
					machineRun(t, p.work, args...).expect(t, exitFailed, brand.BuiltinSkill)
					assertSameTree(t, blocked, checkTree(t, path))
					assertSameTree(t, before, checkTree(t, outside))
					expectAbsent(t, at(p.work, claudeBuiltin))
					expectAbsent(t, at(p.work, agentsBuiltin))
					linkTargets(t, p.work)
				}
			})
		}
	}
}
