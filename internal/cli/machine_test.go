package cli_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/CTHua/hearth/internal/brand"
	"github.com/CTHua/hearth/internal/config"
	"github.com/CTHua/hearth/internal/gittest"
	"github.com/CTHua/hearth/internal/skill"
)

const (
	claudeBuiltin = ".claude/skills/" + brand.BuiltinSkill
	agentsBuiltin = ".agents/skills/" + brand.BuiltinSkill
	personalDir   = "skills/_builtin/" + brand.BuiltinSkill
	personalFile  = personalDir + "/" + skill.File
	builtinBlock  = brand.GitignoreBegin + "\n/" + agentsBuiltin + "\n/" + claudeBuiltin + "\n" + brand.GitignoreEnd + "\n"
)

func machineRun(t *testing.T, dir string, args ...string) result {
	t.Helper()
	return run(t, append([]string{"-C", dir}, args...)...)
}

func TestPersonalWorktrees(t *testing.T) {
	home := t.TempDir()
	t.Setenv(brand.HomeEnv, home)
	file := filepath.Join(home, "config.toml")
	r := newSkillRemote(t)
	gittest.Redirect(t, skillHTTPS, r.bare)
	outside := t.TempDir()
	for _, args := range [][]string{{"skill", "enable", "demo"}, {"skill", "disable", "demo"}, {"sync"}, {"skill", "sync"}} {
		machineRun(t, outside, args...).expect(t, exitBad, "git repo")
	}
	add := machineRun(t, outside, "skill", "add", skillHTTPS)
	add.expect(t, exitOK, "")
	if !strings.Contains(add.stdout, file) || strings.Contains(add.stdout, "PR") || strings.Contains(read(t, file), "protocol") {
		t.Fatal(add)
	}
	machineRun(t, outside, "skill", "update", "demo", "--commit", r.pinned).expect(t, exitOK, "")
	machineRun(t, outside, "skill", "list").expect(t, exitOK, "")
	main := r.work
	other := filepath.Join(t.TempDir(), "linked")
	gittest.Git(t, main, "worktree", "add", "--detach", other)
	alias := filepath.Join(t.TempDir(), "alias")
	symlink(t, main, alias)
	machineRun(t, alias, "skill", "enable", "demo").expect(t, exitOK, "")
	machineRun(t, other, "skill", "enable", "demo").expect(t, exitOK, "")
	physical, err := filepath.EvalSymlinks(main)
	if err != nil {
		t.Fatal(err)
	}
	cfg := read(t, file)
	if strings.Count(cfg, "[[projects]]") != 1 || !strings.Contains(cfg, physical) {
		t.Fatal(cfg)
	}
	write(t, file, cfg+"\n[projects.pins]\ndemo = \""+r.newer+"\"\n")
	exclude := at(main, ".git/info/exclude")
	prefix := "# keep\r\n# tail"
	write(t, exclude, prefix)
	machineRun(t, main, "sync").expect(t, exitOK, "")
	before := read(t, exclude)
	for _, dir := range []string{claudeDemo, agentsDemo} {
		target, err := os.Readlink(at(main, dir))
		if err != nil {
			t.Fatal(err)
		}
		physicalHome, err := filepath.EvalSymlinks(home)
		if err != nil {
			t.Fatal(err)
		}
		want := filepath.Join(physicalHome, "skills/git.example.invalid/acme/skills@"+r.newer, demoSubdir)
		if target != want || read(t, filepath.Join(target, "SKILL.md")) != skillV2 {
			t.Fatal(target)
		}
	}
	if status := gittest.Git(t, main, "status", "--porcelain"); status != "" {
		t.Fatal(status)
	}
	if err := os.Rename(r.bare, r.bare+".offline"); err != nil {
		t.Fatal(err)
	}
	write(t, at(main, claudeDemo+"/cache"), "cache")
	machineRun(t, other, "skill", "sync").expect(t, exitOK, "")
	if read(t, exclude) != before {
		t.Fatal("exclude changed on repeated sync")
	}
	machineRun(t, main, "skill", "disable", "demo").expect(t, exitOK, "")
	machineRun(t, main, "sync").expect(t, exitOK, "")
	if read(t, exclude) != prefix+"\n"+builtinBlock || gittest.Git(t, other, "status", "--porcelain") == "" {
		t.Fatal("stale worktree link not visible")
	}
	machineRun(t, other, "sync").expect(t, exitOK, "")
	if status := gittest.Git(t, other, "status", "--porcelain"); status != "" {
		t.Fatal(status)
	}
	machineRun(t, main, "skill", "enable", "demo").expect(t, exitOK, "")
	machineRun(t, main, "sync").expect(t, exitOK, "")
	removed := machineRun(t, outside, "skill", "remove", "demo")
	removed.expect(t, exitOK, "")
	if !strings.Contains(removed.stdout, physical) || strings.Contains(read(t, file), "demo") {
		t.Fatal(removed)
	}
	machineRun(t, main, "sync").expect(t, exitOK, "")
	if _, err := os.Lstat(at(main, claudeDemo)); !os.IsNotExist(err) {
		t.Fatal(err)
	}
}

func TestPersonalStoreRepair(t *testing.T) {
	home := t.TempDir()
	t.Setenv(brand.HomeEnv, home)
	r := newSkillRemote(t)
	gittest.Redirect(t, skillHTTPS, r.bare)
	run := func(args ...string) result { return machineRun(t, r.work, args...) }
	run("skill", "add", skillHTTPS, "--subdir", demoSubdir).expect(t, exitOK, "")
	run("skill", "enable", "demo").expect(t, exitOK, "")
	run("sync").expect(t, exitOK, "")
	dest := at(home, "skills/git.example.invalid/acme/skills@"+r.newer)
	doc := at(dest, demoSubdir+"/SKILL.md")
	for _, damage := range []func(){
		func() { write(t, doc, "edited") },
		func() {
			if err := os.Remove(doc); err != nil {
				t.Fatal(err)
			}
		},
		func() { gittest.Git(t, dest, "checkout", "--detach", r.pinned) },
		func() { gittest.Git(t, dest, "checkout", "main") },
	} {
		damage()
		before := linkTargets(t, r.work)
		run("skill", "sync").expect(t, exitFailed, "modified checkout")
		if after := linkTargets(t, r.work); after != before {
			t.Fatalf("failed sync changed links: %v -> %v", before, after)
		}
		run("sync", "--force").expect(t, exitOK, "")
		if read(t, doc) != skillV2 || !isDetached(t, dest) {
			t.Fatal(dest)
		}
	}
	if err := os.RemoveAll(dest); err != nil {
		t.Fatal(err)
	}
	write(t, dest, "not a checkout")
	run("sync", "--force").expect(t, exitFailed, "not a store checkout")
	if read(t, dest) != "not a checkout" {
		t.Fatal(dest)
	}
	if err := os.Remove(dest); err != nil {
		t.Fatal(err)
	}
	mkdir(t, at(dest, ".git"))
	write(t, at(dest, "note"), "mine")
	run("sync", "--force").expect(t, exitFailed, "not a store checkout")
	if read(t, at(dest, "note")) != "mine" {
		t.Fatal(dest)
	}
	if err := os.RemoveAll(dest); err != nil {
		t.Fatal(err)
	}
	run("sync").expect(t, exitOK, "")
	link := at(r.work, claudeDemo)
	if err := os.Remove(link); err != nil {
		t.Fatal(err)
	}
	write(t, link, "mine")
	run("skill", "sync", "--force").expect(t, exitFailed, "unmanaged")
	if read(t, link) != "mine" {
		t.Fatal(link)
	}
	if err := os.RemoveAll(dest); err != nil {
		t.Fatal(err)
	}
	run("skill", "disable", "demo").expect(t, exitOK, "")
	run("sync").expect(t, exitOK, "")
	if read(t, link) != "mine" {
		t.Fatal(link)
	}
	if _, err := os.Lstat(at(r.work, agentsDemo)); !os.IsNotExist(err) {
		t.Fatal("link to a deleted checkout was kept")
	}
	// A link through a dangling symlink inside the store leads somewhere
	// unknown, so it is not ours to remove.
	alias := at(home, "skills/alias")
	symlink(t, at(t.TempDir(), "gone"), alias)
	through := at(r.work, agentsDemo)
	symlink(t, alias, through)
	dots := at(r.work, ".claude/skills/dots")
	// Joined by hand: filepath.Join would clean the parent segment away.
	symlink(t, alias+"/../dots", dots)
	run("sync").expect(t, exitOK, "")
	if _, err := os.Lstat(through); err != nil {
		t.Fatal("removed a link whose target is unknown")
	}
	if _, err := os.Lstat(dots); err != nil {
		t.Fatal("removed a link whose target has a parent segment")
	}
}

// linkTargets returns the written target of both agents' demo links.
func linkTargets(t *testing.T, work string) [2]string {
	t.Helper()
	var targets [2]string
	for i, link := range []string{claudeDemo, agentsDemo} {
		target, err := os.Readlink(at(work, link))
		if err != nil {
			t.Fatal(err)
		}
		targets[i] = target
	}
	return targets
}

func TestPersonalValidation(t *testing.T) {
	home := t.TempDir()
	t.Setenv(brand.HomeEnv, home)
	file := at(home, "config.toml")
	project := fmt.Sprintf("[[projects]]\npath = %q\n", home)
	for _, c := range []struct{ text, want string }{
		{"schema_version=2", "schema_version"}, {"schema_version=1\nunknown=true", "unknown"},
		{"schema_version=1\n[[projects]]\npath='relative'", "absolute"},
		{"schema_version=1\n" + project + "skills=['missing']", "missing"},
		{"schema_version=1\n" + project + "[projects.pins]\nmissing='abc'", "missing"},
		{"schema_version=1\n[[skills]]\nname='a'\nurl='https://git.example.invalid/acme/a.git'\ncommit='" +
			strings.Repeat("1", 40) + "'\nsubdir=''\nsubdirs=['x']", "not both"},
	} {
		write(t, file, c.text)
		machineRun(t, home, "skill", "list").expect(t, exitBad, c.want)
	}
	for _, args := range [][]string{{"skill", "enable", "demo"}, {"skill", "disable", "demo"}, {"sync"}} {
		machineRun(t, home, args...).expect(t, exitBad, "git repo")
	}
}

func TestPersonalModeFlags(t *testing.T) {
	t.Setenv(brand.HomeEnv, t.TempDir())
	home := newHome(t)
	child := at(home, "nested")
	mkdir(t, child)
	gittest.Git(t, child, "init")
	machineRun(t, child, "skill", "sync", "--force").expect(t, exitBad, "flag")
}

func TestPersonalGroupAndConflicts(t *testing.T) {
	home := t.TempDir()
	t.Setenv(brand.HomeEnv, home)
	repo := t.TempDir()
	gittest.Git(t, repo, "init")
	r := newGroupRemote(t, threeSkills)
	gittest.Redirect(t, toolkitHTTPS, r.bare)
	run := func(args ...string) result { return machineRun(t, repo, args...) }
	run("skill", "add", toolkitHTTPS).expect(t, exitOK, "")
	run("skill", "enable", "unknown").expect(t, exitBad, "unknown")
	run("skill", "enable", "toolkit").expect(t, exitOK, "")
	dir := at(repo, ".claude/skills")
	mkdir(t, dir)
	foreign := at(dir, "one")
	symlink(t, t.TempDir(), foreign)
	mkdir(t, at(dir, "keep"))
	run("sync", "--force").expect(t, exitFailed, "unmanaged")
	for _, name := range []string{"two", "three"} {
		if _, err := os.Readlink(at(dir, name)); err != nil {
			t.Fatal(err)
		}
	}
	run("skill", "remove", "toolkit/three").expect(t, exitOK, "")
	run("skill", "disable", "toolkit").expect(t, exitOK, "")
	run("sync").expect(t, exitOK, "")
	for _, path := range []string{foreign, at(dir, "keep")} {
		if _, err := os.Lstat(path); err != nil {
			t.Fatal(err)
		}
	}
	run("skill", "enable", "two").expect(t, exitOK, "")
	run("skill", "add", moreHTTPS, "--name", "second", "--commit", r.commit, "--subdir", "x/two", "--subdir", "y/four").expect(t, exitOK, "")
	run("skill", "enable", "two").expect(t, exitBad, "two")
	run("skill", "remove", "second/two").expect(t, exitOK, "")
	if !strings.Contains(read(t, at(home, "config.toml")), `skills = ["two"]`) {
		t.Fatal("removing second/two dropped the choice toolkit still provides")
	}
}

func TestPersonalStorePaths(t *testing.T) {
	home := t.TempDir()
	t.Setenv(brand.HomeEnv, home)
	r := newSkillRemote(t)
	gittest.Redirect(t, skillHTTPS, r.bare)
	run := func(args ...string) result { return machineRun(t, r.work, args...) }
	for _, tail := range []string{"a//repo", "a/../repo", "a/./repo", "a/.git"} {
		run("skill", "add", "https://git.example.invalid/"+tail, "--subdir", ".", "--commit", r.newer).expect(t, exitBad, "")
	}
	run("skill", "add", skillHTTPS, "--subdir", demoSubdir).expect(t, exitOK, "")
	run("skill", "enable", "demo").expect(t, exitOK, "")
	run("sync").expect(t, exitOK, "")
	file := at(home, "config.toml")
	text := strings.ReplaceAll(read(t, file), skillHTTPS, skillSSH)
	write(t, file, text)
	run("sync").expect(t, exitOK, "") // SSH has no redirect, so a clone would fail.
	write(t, file, strings.ReplaceAll(text, demoSubdir, "missing"))
	run("sync").expect(t, exitFailed, "SKILL.md")
	missingPin := strings.ReplaceAll(text, r.newer, strings.Repeat("1", 40))
	write(t, file, strings.ReplaceAll(missingPin, skillSSH, skillHTTPS))
	run("sync").expect(t, exitFailed, "not found")
	entries, err := os.ReadDir(at(home, "skills/git.example.invalid/acme"))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != "skills@"+r.newer {
		t.Fatal(entries)
	}
	write(t, file, strings.ReplaceAll(text, "acme/skills.git", "acme/.git"))
	run("skill", "list").expect(t, exitBad, "path")
}

func TestPersonalSyncPreflight(t *testing.T) {
	home := t.TempDir()
	t.Setenv(brand.HomeEnv, home)
	r := newSkillRemote(t)
	gittest.Redirect(t, skillHTTPS, r.bare)
	repo := r.work
	machineRun(t, repo, "skill", "add", skillHTTPS, "--subdir", demoSubdir).expect(t, exitOK, "")
	machineRun(t, repo, "skill", "enable", "demo").expect(t, exitOK, "")
	exclude := at(repo, ".git/info/exclude")
	for _, text := range []string{brand.GitignoreBegin, brand.GitignoreEnd, strings.Repeat(brand.GitignoreBegin+"\n"+brand.GitignoreEnd+"\n", 2)} {
		write(t, exclude, text)
		machineRun(t, repo, "sync").expect(t, exitFailed, "marker")
		if read(t, exclude) != text {
			t.Fatal("changed malformed exclude")
		}
	}
	write(t, exclude, "keep")
	for _, dir := range []string{".claude", ".agents", ".claude/skills", ".agents/skills"} {
		path := at(repo, dir)
		mkdir(t, filepath.Dir(path))
		symlink(t, t.TempDir(), path)
		outside, err := os.Readlink(path)
		if err != nil {
			t.Fatal(err)
		}
		machineRun(t, repo, "sync", "--force").expect(t, exitFailed, "symlink")
		if read(t, exclude) != "keep" {
			t.Fatal("changed exclude")
		}
		if _, err := os.Lstat(at(home, "skills")); !os.IsNotExist(err) {
			t.Fatal("installed a checkout before the symlink check")
		}
		if entries, err := os.ReadDir(outside); err != nil || len(entries) != 0 {
			t.Fatal("wrote through the symlink", entries, err)
		}
		for _, link := range []string{claudeDemo, agentsDemo} {
			if _, err := os.Lstat(at(repo, link)); !os.IsNotExist(err) && !strings.HasPrefix(link, dir) {
				t.Fatal("created a link despite the symlink", link)
			}
		}
		if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
	}
}

func TestPersonalBareWorktree(t *testing.T) {
	home := t.TempDir()
	t.Setenv(brand.HomeEnv, home)
	bare := gittest.BareRemote(t, "main")
	repo := at(t.TempDir(), "linked")
	gittest.Git(t, bare, "worktree", "add", "--detach", repo)
	machineRun(t, bare, "sync").expect(t, exitBad, "git repo")
	machineRun(t, repo, "skill", "add", skillSSH, "--subdir", ".", "--commit", strings.Repeat("a", 40)).expect(t, exitOK, "")
	machineRun(t, repo, "skill", "enable", "skills").expect(t, exitOK, "")
	key, err := filepath.EvalSymlinks(bare)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(read(t, at(home, "config.toml")), key) {
		t.Fatal("missing bare project key")
	}
}

func TestPersonalAgentsAndIgnoredFiles(t *testing.T) {
	home := t.TempDir()
	t.Setenv(brand.HomeEnv, home)
	r := newSkillRemote(t)
	gittest.Redirect(t, skillHTTPS, r.bare)
	run := func(args ...string) result { return machineRun(t, r.work, args...) }
	run("skill", "add", skillHTTPS, "--subdir", demoSubdir).expect(t, exitOK, "")
	run("skill", "enable", "demo").expect(t, exitOK, "")
	file := at(home, "config.toml")
	text := read(t, file)
	var lines []string
	for _, line := range strings.Split(text, "\n") {
		if !strings.HasPrefix(line, "agents =") {
			lines = append(lines, line)
		}
	}
	without := strings.Join(lines, "\n")
	write(t, file, without)
	run("sync").expect(t, exitOK, "")
	dest := at(home, "skills/git.example.invalid/acme/skills@"+r.newer)
	write(t, at(dest, ".git/info/exclude"), "cache\n")
	write(t, at(dest, "cache"), "generated")
	if err := os.Rename(r.bare, r.bare+".offline"); err != nil {
		t.Fatal(err)
	}
	run("sync").expect(t, exitOK, "")
	write(t, file, "agents = []\n"+without)
	run("sync").expect(t, exitOK, "")
	for _, link := range []string{claudeDemo, agentsDemo} {
		if _, err := os.Lstat(at(r.work, link)); !os.IsNotExist(err) {
			t.Fatal(link, err)
		}
	}
}

func TestPersonalSubmodule(t *testing.T) {
	home := t.TempDir()
	t.Setenv(brand.HomeEnv, home)
	repo := t.TempDir()
	gittest.Git(t, repo, "init")
	bare := gittest.BareRemote(t, "main")
	gittest.Git(t, repo, "-c", "protocol.file.allow=always", "submodule", "add", bare, "child")
	machineRun(t, at(repo, "child"), "skill", "enable", "demo").expect(t, exitBad, "submodule")
	if _, err := os.Stat(at(home, "config.toml")); !os.IsNotExist(err) {
		t.Fatal(err)
	}
}

func expectBuiltinLinks(t *testing.T, home, work string) {
	t.Helper()
	want := at(physicalPath(t, home), personalDir)
	if read(t, at(want, skill.File)) != skill.PersonalBuiltin() {
		t.Fatal("unexpected built-in content")
	}
	for _, link := range []string{claudeBuiltin, agentsBuiltin} {
		if got, err := os.Readlink(at(work, link)); err != nil || got != want {
			t.Fatalf("%s points to %q, want %q: %v", link, got, want, err)
		}
	}
}

func TestPersonalBuiltinSelection(t *testing.T) {
	p := newPersonalCheck(t)
	run := func(args ...string) result { return machineRun(t, p.work, args...) }
	file := at(p.home, machineConfig)
	before := read(t, file)
	for _, op := range []string{"enable", "disable"} {
		run("skill", op, brand.BuiltinSkill).expect(t, exitBad, "built-in and cannot be toggled")
		if read(t, file) != before {
			t.Fatal("refused toggle changed the config")
		}
	}
	list := run("skill", "list")
	list.expect(t, exitOK, "")
	if strings.Contains(list.stdout, brand.BuiltinSkill) {
		t.Fatal(list.stdout)
	}
	run("sync").expect(t, exitOK, "")
	expectBuiltinLinks(t, p.home, p.work)
	run("skill", "disable", "demo").expect(t, exitOK, "")
	got := run("sync")
	got.expect(t, exitOK, "")
	if !strings.Contains(got.stdout, "0 skill(s)") {
		t.Fatal(got.stdout)
	}
	for _, link := range []string{agentsDemo, claudeDemo} {
		expectAbsent(t, at(p.work, link))
	}
	expectBuiltinLinks(t, p.home, p.work)
	exclude := at(p.work, projectExclude)
	if text := read(t, exclude); !strings.HasSuffix(text, builtinBlock) {
		t.Fatal(text)
	}
}

func TestPersonalBuiltinAgents(t *testing.T) {
	home, r := managementRemote(t)
	run := func(args ...string) result { return machineRun(t, r.work, args...) }
	run("skill", "pin", "demo", r.newer).expect(t, exitOK, "")
	file := at(home, machineConfig)
	exclude := at(r.work, projectExclude)
	before := read(t, exclude)
	m, err := config.LoadMachine(file)
	if err != nil {
		t.Fatal(err)
	}
	syncAgents := func(agents ...string) {
		t.Helper()
		m.Agents = append([]string{}, agents...)
		if err := m.Save(file); err != nil {
			t.Fatal(err)
		}
		run("sync").expect(t, exitOK, "")
	}
	syncAgents()
	expectAbsent(t, at(home, "skills/_builtin"))
	syncAgents(config.Agents()...)
	expectBuiltinLinks(t, home, r.work)
	syncAgents(config.AgentClaude)
	expectAbsent(t, at(r.work, agentsBuiltin))
	if read(t, at(r.work, claudeBuiltin+"/"+skill.File)) != skill.PersonalBuiltin() {
		t.Fatal("missing Claude skill")
	}
	if text := read(t, exclude); text != before+brand.GitignoreBegin+"\n/"+claudeBuiltin+"\n"+brand.GitignoreEnd+"\n" {
		t.Fatal(text)
	}
	syncAgents(config.Agents()...)
	expectBuiltinLinks(t, home, r.work)
	syncAgents()
	for _, link := range []string{claudeBuiltin, agentsBuiltin} {
		expectAbsent(t, at(r.work, link))
	}
	if read(t, exclude) != before || read(t, at(home, personalFile)) != skill.PersonalBuiltin() {
		t.Fatal("unexpected cleanup with no agents")
	}
}

func TestPersonalBuiltinUnregistered(t *testing.T) {
	work, _ := personalRepo(t)
	home := at(t.TempDir(), "missing")
	t.Setenv(brand.HomeEnv, home)
	exclude := at(work, projectExclude)
	before := read(t, exclude)
	machineRun(t, work, "sync").expect(t, exitOK, "")
	if info, err := os.Stat(home); err != nil || !info.IsDir() {
		t.Fatal(info, err)
	}
	expectAbsent(t, at(home, "skills/_builtin"))
	expectAbsent(t, at(work, claudeBuiltin))
	expectAbsent(t, at(work, agentsBuiltin))
	if read(t, exclude) != before {
		t.Fatal("changed exclude for an unregistered project")
	}
}

func TestPersonalBuiltinLinkConflicts(t *testing.T) {
	for _, kind := range []string{"file", "directory", "symlink"} {
		t.Run(kind, func(t *testing.T) {
			p := newPersonalCheck(t)
			path := at(p.work, claudeBuiltin)
			mkdir(t, filepath.Dir(path))
			switch kind {
			case "file":
				write(t, path, "mine")
			case "directory":
				mkdir(t, path)
				write(t, at(path, skill.File), "mine")
			case "symlink":
				symlink(t, t.TempDir(), path)
			}
			before := checkTree(t, path)
			for _, args := range [][]string{{"sync"}, {"sync", "--force"}} {
				machineRun(t, p.work, args...).expect(t, exitFailed, "unmanaged path "+path)
				assertSameTree(t, before, checkTree(t, path))
				expectAbsent(t, at(p.work, agentsBuiltin))
				linkTargets(t, p.work)
			}
			removeAll(t, path)
			machineRun(t, p.work, "sync").expect(t, exitOK, "")
			expectBuiltinLinks(t, p.home, p.work)
			if text := read(t, at(p.work, projectExclude)); !strings.Contains(text, "/"+claudeBuiltin+"\n") {
				t.Fatal(text)
			}
		})
	}
}

// Every worktree of a repo shares one exclude file, so the block must come out
// the same whichever worktree synced last, even when one of them keeps its own
// path under the built-in skill's name.
func TestPersonalBuiltinConflictSharedExclude(t *testing.T) {
	var blocks []string
	for _, order := range []string{"conflict first", "clean first", "all"} {
		t.Run(order, func(t *testing.T) {
			p := newPersonalCheck(t)
			clean := at(t.TempDir(), "linked")
			gittest.Git(t, p.work, "worktree", "add", "--detach", clean)
			mine := at(p.work, claudeBuiltin)
			mkdir(t, filepath.Dir(mine))
			write(t, mine, "mine")
			syncConflict := func() {
				machineRun(t, p.work, "sync").expect(t, exitFailed, "unmanaged path "+mine)
			}
			syncClean := func() {
				machineRun(t, clean, "sync").expect(t, exitOK, "")
			}
			syncAll := func() {
				machineRun(t, p.home, "sync", "--all").expect(t, exitFailed, "unmanaged path "+mine)
			}
			steps := map[string][]func(){
				"conflict first": {syncConflict, syncClean},
				"clean first":    {syncClean, syncConflict},
				"all":            {syncAll},
			}[order]
			exclude := at(p.work, projectExclude)
			for _, step := range steps {
				step()
				_, block, found := strings.Cut(read(t, exclude), brand.GitignoreBegin)
				if !found || !strings.Contains(block, "/"+claudeBuiltin+"\n") {
					t.Fatalf("exclude block misses the built-in skill:\n%s", block)
				}
				blocks = append(blocks, block)
			}
			expectBuiltinLinks(t, p.home, clean)
			if status := gittest.Git(t, clean, "status", "--porcelain"); status != "" {
				t.Fatal(status)
			}
			if read(t, mine) != "mine" {
				t.Fatal("sync changed the user's file")
			}
		})
	}
	for _, block := range blocks {
		if block != blocks[0] {
			t.Fatalf("exclude block depends on the sync order:\n%s\n%s", blocks[0], block)
		}
	}
}
