package cli_test

import (
	"flag"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/CTHua/hearth/internal/brand"
	"github.com/CTHua/hearth/internal/config"
	"github.com/CTHua/hearth/internal/gittest"
	"github.com/CTHua/hearth/internal/mcp"
	"github.com/CTHua/hearth/internal/subagent"
	"github.com/CTHua/hearth/internal/version"
)

const (
	checkClean = "already up to date\n"
	checkDir   = "testdata/sync-check"
	pathColumn = 17 // zero-based
)

var (
	updateChecks = flag.Bool("update", false, "rewrite sync --check golden files")
	checkLine    = regexp.MustCompile(`^(clone|create|update|overwrite|delete|hand-edited|symlink-blocked|conflict|invalid|unchanged) +([^ ]+)(  (hand-edited|protocol detection))?$`)
	networkGit   = regexp.MustCompile(`\bgit (clone|fetch|ls-remote)\b`)
)

// checkTree includes Git metadata, modes and the targets and modes of links.
func checkTree(t *testing.T, home string) map[string]string {
	t.Helper()
	files := tree(t, home)
	for rel, value := range files {
		if strings.HasPrefix(value, "-> ") {
			info, err := os.Lstat(at(home, rel))
			if err != nil {
				t.Fatal(err)
			}
			files[rel] = info.Mode().String() + " " + value
		}
	}
	return files
}

// preview checks the read-only contract on every call, including after sync.
func preview(t *testing.T, home string, code int, flags ...string) string {
	t.Helper()
	trace := filepath.Join(t.TempDir(), "trace")
	t.Setenv("GIT_TRACE", trace)
	before := checkTree(t, home)
	got := machineRun(t, home, append([]string{"sync", "--check"}, flags...)...)
	assertSameTree(t, before, checkTree(t, home))
	got.expect(t, code, "")
	loaded, err := config.Load(home, version.Current())
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSuffix(got.stderr, "\n") != strings.Join(loaded.Warnings, "\n") {
		t.Fatalf("unexpected warning or error: %s", got.stderr)
	}
	commands := read(t, trace)
	if !strings.Contains(commands, "rev-parse") || networkGit.MatchString(commands) {
		t.Fatalf("missing git trace or unexpected network command:\n%s", commands)
	}
	if got.stdout == checkClean {
		if code != exitOK {
			t.Fatal("clean preview failed")
		}
		return got.stdout
	}
	last := ""
	changed := false
	for _, line := range strings.Split(strings.TrimSuffix(got.stdout, "\n"), "\n") {
		fields := checkLine.FindStringSubmatch(line)
		if fields == nil || len(line) <= pathColumn || !strings.HasPrefix(line[pathColumn:], fields[2]) {
			t.Fatalf("bad status or path column: %q", line)
		}
		if fields[2] <= last {
			t.Fatalf("duplicate or out of order: %s follows %s", fields[2], last)
		}
		last = fields[2]
		changed = changed || fields[1] != "unchanged"
	}
	if changed != (code == exitFailed) {
		t.Fatalf("exit %d for:\n%s", code, got.stdout)
	}
	return got.stdout
}

func syncedMCP(t *testing.T) string {
	t.Helper()
	home := mcpHome(t)
	machineRun(t, home, "sync").expect(t, exitOK, "")
	return home
}

func freshCheckHome(t *testing.T) string {
	t.Helper()
	home := mcpHome(t)
	r := newSkillRemote(t)
	gittest.Redirect(t, appHTTPS, gittest.BareRemote(t, "main"))
	gittest.Redirect(t, skillHTTPS, r.bare)
	machineRun(t, home, "repo", "add", appHTTPS, "--branch", "main").expect(t, exitOK, "")
	machineRun(t, home, "skill", "add", skillHTTPS, "--name", "demo",
		"--commit", r.pinned, "--subdir", demoSubdir).expect(t, exitOK, "")
	machineRun(t, home, "skill", "enable", "demo").expect(t, exitOK, "")
	write(t, at(home, subagent.SourceDir+"/reviewer.md"), reviewerSource)
	machineRun(t, home, "subagent", "enable", "reviewer").expect(t, exitOK, "")
	return home
}

func editedCheckHome(t *testing.T) string {
	t.Helper()
	home := syncedMCP(t)
	write(t, at(home, mcp.ClaudeFile), "manual")
	write(t, at(home, mcp.CodexFile), "manual")
	machineRun(t, home, "config", "agents", "claude").expect(t, exitOK, "")
	return home
}

func blockedCheckHome(t *testing.T) string {
	t.Helper()
	home := mcpHome(t)
	symlink(t, t.TempDir(), at(home, ".codex"))
	return home
}

func movedPinHome(t *testing.T) string {
	t.Helper()
	r := newSkillRemote(t)
	home := skillHome(t, r, r.pinned, bothAgents)
	machineRun(t, home, "sync").expect(t, exitOK, "")
	machineRun(t, home, "skill", "update", "demo", "--commit", r.newer).expect(t, exitOK, "")
	return home
}

func TestSyncCheckGolden(t *testing.T) {
	cases := []struct {
		name  string
		setup func(*testing.T) string
		code  int
		flags []string
	}{
		{"fresh", freshCheckHome, exitFailed, nil},
		{"clean", syncedMCP, exitOK, nil},
		{"verbose", syncedMCP, exitOK, []string{"--verbose"}},
		{"claude", func(t *testing.T) string {
			home := syncedMCP(t)
			removeAll(t, at(home, mcp.ClaudeFile))
			return home
		}, exitFailed, nil},
		{"both", func(t *testing.T) string {
			home := syncedMCP(t)
			machineRun(t, home, "mcp", "disable", "docs").expect(t, exitOK, "")
			return home
		}, exitFailed, nil},
		{"edited", editedCheckHome, exitFailed, nil},
		{"force", editedCheckHome, exitFailed, []string{"--force"}},
		{"symlink", blockedCheckHome, exitFailed, nil},
		{"symlink-force", blockedCheckHome, exitFailed, []string{"--force"}},
		{"pin", movedPinHome, exitFailed, nil},
		{"dirty", func(t *testing.T) string {
			home := movedPinHome(t)
			write(t, at(home, vendorDemo+"/local"), "keep")
			return home
		}, exitFailed, nil},
		{"invalid", func(t *testing.T) string {
			home := subagentHome(t, bothAgents)
			machineRun(t, home, "subagent", "enable", "reviewer").expect(t, exitOK, "")
			machineRun(t, home, "sync").expect(t, exitOK, "")
			write(t, at(home, subagent.SourceDir+"/reviewer.md"), brokenSource)
			return home
		}, exitFailed, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			home := tc.setup(t)
			gittest.Git(t, home, "init", "--quiet")
			first := preview(t, home, tc.code, tc.flags...)
			golden := filepath.Join(checkDir, tc.name+".golden")
			if *updateChecks {
				mkdir(t, checkDir)
				write(t, golden, first)
			}
			if want := read(t, golden); first != want {
				t.Fatalf("got:\n%swant:\n%s", first, want)
			}
			checkAfterSync(t, home, first, tc.flags...)
		})
	}
}

// Only problems from the original plan should survive a real sync.
func checkAfterSync(t *testing.T, home, first string, flags ...string) {
	t.Helper()
	var blocked []string
	for line := range strings.Lines(first) {
		switch strings.Fields(line)[0] {
		case "hand-edited", "symlink-blocked", "conflict", "invalid":
			blocked = append(blocked, line)
		}
	}
	code, want := exitOK, checkClean
	if len(blocked) > 0 {
		code, want = exitFailed, strings.Join(blocked, "")
	}
	args := []string{"sync"}
	for _, flag := range flags {
		if flag == "--force" {
			args = append(args, flag)
		}
	}
	machineRun(t, home, args...).expect(t, code, "")
	if after := preview(t, home, code, args[1:]...); after != want {
		t.Fatalf("after sync:\n%swant:\n%s", after, want)
	}
}

// jul1anodev's case: a hand edit blocks only Claude, even after a choice changes.
func TestSyncCheckIndependentMCPFiles(t *testing.T) {
	home := syncedMCP(t)
	write(t, at(home, mcp.ClaudeFile), "manual")
	const edited = "hand-edited      .mcp.json\n"
	if got := preview(t, home, exitFailed); got != edited {
		t.Fatal(got)
	}
	if got := preview(t, home, exitFailed, "--verbose"); !strings.Contains(got, "unchanged        .codex/config.toml\n") {
		t.Fatal(got)
	}
	machineRun(t, home, "mcp", "disable", "docs").expect(t, exitOK, "")
	got := preview(t, home, exitFailed)
	if got != "update           .codex/config.toml\n"+edited {
		t.Fatal(got)
	}
	checkAfterSync(t, home, got)
}

func TestSyncCheckDropsRecords(t *testing.T) {
	home := syncedMCP(t)
	for _, tc := range []struct{ agent, file, status string }{
		{"codex", mcp.ClaudeFile, "update           "},
		{"none", mcp.CodexFile, "delete           "},
	} {
		machineRun(t, home, "config", "agents", tc.agent).expect(t, exitOK, "")
		removeAll(t, at(home, tc.file))
		got := preview(t, home, exitFailed)
		if !strings.Contains(got, tc.status+brand.StateFile+"\n") || strings.Contains(got, tc.file) {
			t.Fatal(got)
		}
		checkAfterSync(t, home, got)
	}
}

func TestSyncCheckUnseenGroupMember(t *testing.T) {
	home, remote := groupSyncHome(t, oneDir, twoDir)
	machineRun(t, home, "skill", "disable", "two").expect(t, exitOK, "")
	machineRun(t, home, "sync").expect(t, exitOK, "")

	work := t.TempDir()
	gittest.Git(t, work, "clone", "--quiet", remote.bare, ".")
	gittest.Git(t, work, "rm", twoDir+"/SKILL.md")
	gittest.Git(t, work, "commit", "--quiet", "-m", "remove two")
	gittest.Git(t, work, "push", "--quiet", "origin", "main")
	machineRun(t, home, "skill", "update", "toolkit", "--commit", head(t, work)).expect(t, exitOK, "")
	machineRun(t, home, "skill", "enable", "two").expect(t, exitOK, "")

	got := preview(t, home, exitFailed)
	if !strings.Contains(got, "update           "+vendorKit+"\n") {
		t.Fatal(got)
	}
	if !strings.Contains(got, "create           .claude/skills/two\n") {
		t.Fatal(got)
	}
	machineRun(t, home, "sync").expect(t, exitFailed, "error [skill-invalid] two:")
	expectAbsent(t, at(home, ".claude/skills/two"))
	if got := preview(t, home, exitFailed); got != "invalid          "+vendorKit+"/"+twoDir+"\n" {
		t.Fatal(got)
	}
}

func TestSyncCheckStatePathBlocksBothGenerators(t *testing.T) {
	home := subagentHome(t, bothAgents)
	machineRun(t, home, "subagent", "enable", "reviewer").expect(t, exitOK, "")
	machineRun(t, home, "sync").expect(t, exitOK, "")
	state := at(home, brand.StateFile)
	removeAll(t, state)
	symlink(t, t.TempDir(), state)
	got := preview(t, home, exitFailed, "--force")
	if got != "symlink-blocked  "+brand.StateFile+"\n" {
		t.Fatal(got)
	}
	checkAfterSync(t, home, got, "--force")
	removeAll(t, state)
	mkdir(t, state)
	got = preview(t, home, exitFailed)
	if got != "conflict         "+brand.StateFile+"\n" {
		t.Fatal(got)
	}
	checkAfterSync(t, home, got)
}

func TestSyncCheckSkillLinks(t *testing.T) {
	home := syncedMCP(t)
	mkdir(t, at(home, demoSubdir))
	write(t, at(home, demoSubdir+"/SKILL.md"), skillV1)
	machineRun(t, home, "skill", "enable", "demo").expect(t, exitOK, "")
	symlink(t, "../../skills/old", at(home, agentsDemo))
	symlink(t, t.TempDir(), at(home, claudeDemo))
	symlink(t, "../../skills/retired", at(home, ".claude/skills/retired"))
	write(t, at(home, builtinFile), "old build")
	got := preview(t, home, exitFailed, "--force")
	want := "update           " + agentsDemo + "\n" +
		"conflict         " + claudeDemo + "\n" +
		"delete           .claude/skills/retired\n" +
		"update           " + builtinFile + "\n"
	if got != want {
		t.Fatalf("got:\n%swant:\n%s", got, want)
	}
	checkAfterSync(t, home, got, "--force")
}

func TestSyncCheckDuringLock(t *testing.T) {
	const childHome = "TEST_SYNC_CHECK_HOME"
	if home := os.Getenv(childHome); home != "" {
		if got := preview(t, home, exitOK); got != checkClean {
			t.Fatal(got)
		}
		return
	}
	home := syncedMCP(t)
	holdingDirectory(t, home, func() {
		machineRun(t, home, "sync").expect(t, exitBad, "error [locked]")
		cmd := exec.Command(os.Args[0], "-test.run=^TestSyncCheckDuringLock$")
		cmd.Env = append(os.Environ(), childHome+"="+home)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("check while locked: %v\n%s", err, out)
		}
	})
}

func TestSyncCheckErrorsAndHelp(t *testing.T) {
	home := newHome(t)
	for _, args := range [][]string{
		{"sync", "--check", "foo"}, {"sync", "--verbose"}, {"mcp", "sync", "--check"},
		{"skill", "sync", "--check"}, {"subagent", "sync", "--check"},
	} {
		machineRun(t, home, args...).expect(t, exitBad, "error [usage]")
	}
	outside := t.TempDir()
	gotOutside := machineRun(t, outside, "sync", "--check")
	gotOutside.expect(t, exitBad, "error [usage]")
	if want := machineRun(t, outside, "sync").stderr; gotOutside.stderr != want {
		t.Fatalf("outside a worktree: %q, want %q", gotOutside.stderr, want)
	}
	repo, _ := personalRepo(t)
	for _, dir := range []string{home, outside, repo} {
		got := machineRun(t, dir, "sync", "--check", "--all")
		got.expect(t, exitBad, "error [usage]")
		if !strings.Contains(got.stderr, "--all") || !strings.Contains(got.stderr, "--check") {
			t.Fatal(got.stderr)
		}
	}
	for _, dir := range []string{home, outside} {
		for _, args := range [][]string{{"help"}, {"sync", "--help"}} {
			got := machineRun(t, dir, args...)
			got.expect(t, exitOK, "")
			if !strings.Contains(got.stdout, "--check") || !strings.Contains(got.stdout, "--verbose") {
				t.Fatal(got.stdout)
			}
			if args[0] == "help" && !strings.Contains(got.stdout, "sync --check") {
				t.Fatal(got.stdout)
			}
		}
	}
	mkdir(t, at(home, brand.StateDir))
	write(t, at(home, brand.StateFile), "{broken")
	machineRun(t, home, "sync", "--check").expect(t, exitBad, "error [config] "+brand.StateFile)
	broken := newHome(t)
	write(t, localFile(broken), "[broken")
	got := machineRun(t, broken, "sync", "--check")
	got.expect(t, exitBad, "error [config]")
	if !strings.Contains(got.stderr, brand.LocalFile) {
		t.Fatal(got.stderr)
	}
}

// A subagents/ that is in the way fails only the subagent part of sync, so
// the preview keeps listing what the other parts would change.
func TestSyncCheckSourceDirBlocked(t *testing.T) {
	home := syncedMCP(t)
	machineRun(t, home, "mcp", "disable", "docs").expect(t, exitOK, "")
	removeAll(t, at(home, subagent.SourceDir))
	symlink(t, t.TempDir(), at(home, subagent.SourceDir))
	blocked := "symlink-blocked  " + subagent.SourceDir + "\n"
	got := preview(t, home, exitFailed)
	if got != "update           .codex/config.toml\nupdate           .mcp.json\n"+blocked {
		t.Fatal(got)
	}
	machineRun(t, home, "sync").expect(t, exitBad, "error [path-conflict]")
	if got := preview(t, home, exitFailed); got != blocked {
		t.Fatal(got)
	}
}

// Stray links named by hand stay one field on one line.
func TestSyncCheckQuotesOddPaths(t *testing.T) {
	home := syncedMCP(t)
	symlink(t, "../../skills/retired", at(home, ".claude/skills/old demo"))
	symlink(t, "../../skills/retired", at(home, ".claude/skills/old\ndemo"))
	got := preview(t, home, exitFailed)
	want := `delete           ".claude/skills/old\ndemo"` + "\n" +
		`delete           ".claude/skills/old\x20demo"` + "\n"
	if got != want {
		t.Fatalf("got:\n%swant:\n%s", got, want)
	}
	checkAfterSync(t, home, got)
}
