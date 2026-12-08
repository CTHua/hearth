package cli_test

import (
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"

	"github.com/CTHua/hearth/internal/brand"
	"github.com/CTHua/hearth/internal/gittest"
	"github.com/CTHua/hearth/internal/mcp"
	"github.com/CTHua/hearth/internal/subagent"
)

// treeContents includes paths, bytes and link destinations. Git metadata in
// these small local fixtures is included so personal sync's exclude file is checked too.
func treeContents(t *testing.T, root string) map[string]string {
	t.Helper()
	tree := map[string]string{}
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		switch {
		case entry.IsDir():
			tree[path] = "dir"
		case entry.Type()&os.ModeSymlink != 0:
			target, err := os.Readlink(path)
			if err != nil {
				return err
			}
			tree[path] = "link " + target
		default:
			tree[path] = "file " + read(t, path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return tree
}

func holdingDirectory(t *testing.T, dir string, run func()) {
	t.Helper()
	file, err := os.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := file.Close(); err != nil {
			t.Error(err)
		}
	}()
	if err := syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		t.Fatal(err)
	}
	run()
}

// Each blocked command must preserve both trees and succeed once the writer finishes.
func checkBlockedCommands(t *testing.T, lockDir, work string, commands [][]string) {
	t.Helper()
	roots := []string{lockDir}
	if work != lockDir {
		roots = append(roots, work)
	}
	before := make(map[string]string)
	for _, root := range roots {
		maps.Copy(before, treeContents(t, root))
	}
	holdingDirectory(t, lockDir, func() {
		for _, args := range commands {
			got := machineRun(t, work, args...)
			got.expect(t, exitBad, "error [locked]")
			if !strings.Contains(got.stderr, "another "+brand.Name+" process is running") {
				t.Fatalf("%v: %s", args, got.stderr)
			}
			after := make(map[string]string)
			for _, root := range roots {
				maps.Copy(after, treeContents(t, root))
			}
			if !maps.Equal(before, after) {
				t.Fatalf("blocked %v changed files", args)
			}
		}
	})
	for _, args := range commands {
		machineRun(t, work, args...).expect(t, exitOK, "")
	}
}

func TestHomeCLIWritersRespectLock(t *testing.T) {
	home := mcpHome(t)
	write(t, at(home, subagent.SourceDir+"/reviewer.md"), reviewerSource)
	machineRun(t, home, "subagent", "enable", "reviewer").expect(t, exitOK, "")
	machineRun(t, home, "sync").expect(t, exitOK, "")
	for _, path := range []string{brand.StateFile, mcp.ClaudeFile, mcp.CodexFile, reviewerClaude, reviewerCodex} {
		if read(t, at(home, path)) == "" {
			t.Fatal("empty generated fixture", path)
		}
	}
	machineRun(t, home, "mcp", "disable", "docs", "tracker").expect(t, exitOK, "")
	machineRun(t, home, "subagent", "disable", "reviewer").expect(t, exitOK, "")
	machineRun(t, home, "repo", "add", appHTTPS, "--branch", "main").expect(t, exitOK, "")
	gittest.Redirect(t, appHTTPS, gittest.BareRemote(t, "main"))
	machineRun(t, home, "config", "protocol", "https").expect(t, exitOK, "")
	ignore := gitignorePath(home)
	write(t, ignore, strings.Replace(read(t, ignore), "/products/\n", "/products/ \n", 1))
	checkBlockedCommands(t, home, home, [][]string{
		{"mcp", "enable", "docs"}, {"repo", "describe", "app", "changed"}, {"mcp", "sync"},
		{"subagent", "sync"}, {"sync"}, {"upgrade"},
	})
}

func TestPersonalCLIWritersRespectLock(t *testing.T) {
	home, r := managementRemote(t)
	machineRun(t, r.work, "skill", "enable", "demo").expect(t, exitOK, "")
	machineRun(t, r.work, "sync").expect(t, exitOK, "")
	machineRun(t, r.work, "skill", "disable", "demo").expect(t, exitOK, "")
	checkBlockedCommands(t, home, r.work, [][]string{
		{"skill", "enable", "demo"}, {"skill", "pin", "demo", r.newer}, {"sync", "--all"}, {"store", "prune"},
	})
}

// A writer that finds the files mid-change reports the lock, not the half-done
// state; the config or version error shows once the other writer is gone.
func TestWritersReportLockOverUnloadableConfig(t *testing.T) {
	home := newHome(t)
	future := strings.Replace(read(t, teamFile(home)), "schema_version = 2", "schema_version = 3", 1)
	write(t, teamFile(home), future)
	holdingDirectory(t, home, func() {
		machineRun(t, home, "mcp", "sync").expect(t, exitBad, "error [locked]")
		// Reads never probe the lock and report the file as it is.
		machineRun(t, home, "mcp", "list").expect(t, exitBad, "error [version]")
		machineRun(t, home, "config", "protocol").expect(t, exitBad, "error [version]")
		machineRun(t, home, "config", "protocol", "ssh").expect(t, exitBad, "error [locked]")
	})
	machineRun(t, home, "mcp", "sync").expect(t, exitBad, "error [version]")

	personal, r := managementRemote(t)
	broken := "schema_version = \n"
	write(t, at(personal, machineConfig), broken)
	holdingDirectory(t, personal, func() {
		machineRun(t, r.work, "skill", "pin", "demo", r.newer).expect(t, exitBad, "error [locked]")
	})
	machineRun(t, r.work, "skill", "pin", "demo", r.newer).expect(t, exitBad, "error [config]")
	if read(t, at(personal, machineConfig)) != broken {
		t.Fatal("broken personal file changed")
	}
}

// The candidate is a version no pin or link keeps, so a prune that ran before
// taking the lock would have removed it.
func TestStorePruneKeepsCandidateWhileLocked(t *testing.T) {
	home, r := managementRemote(t)
	machineRun(t, r.work, "skill", "enable", "demo").expect(t, exitOK, "")
	machineRun(t, r.work, "skill", "pin", "demo", r.newer).expect(t, exitOK, "")
	machineRun(t, r.work, "sync").expect(t, exitOK, "")
	unused := filepath.Dir(filepath.Dir(physicalPath(t, at(r.work, claudeDemo))))
	machineRun(t, r.work, "skill", "unpin", "demo").expect(t, exitOK, "")
	machineRun(t, r.work, "sync").expect(t, exitOK, "")
	if !strings.Contains(unused, r.newer) {
		t.Fatalf("candidate %s is not the unpinned version", unused)
	}
	before := treeContents(t, unused)
	holdingDirectory(t, home, func() {
		machineRun(t, home, "store", "prune").expect(t, exitBad, "error [locked]")
	})
	if !maps.Equal(before, treeContents(t, unused)) {
		t.Fatal("blocked prune changed the unused checkout")
	}
	result := machineRun(t, home, "store", "prune")
	result.expect(t, exitOK, "")
	expectAbsent(t, unused)
}

func TestCLIReadsDuringWriteLock(t *testing.T) {
	home := newHome(t)
	personal := t.TempDir()
	t.Setenv(brand.HomeEnv, personal)
	holdingDirectory(t, home, func() {
		for _, args := range [][]string{{"repo", "list"}, {"skill", "list"}, {"doctor"}, {"upgrade", "--check"}} {
			machineRun(t, home, args...).expect(t, exitOK, "")
		}
	})
	holdingDirectory(t, personal, func() {
		machineRun(t, personal, "skill", "list").expect(t, exitOK, "")
		machineRun(t, personal, "store", "prune", "--dry-run").expect(t, exitOK, "")
	})
}

func TestCLIDirectoryLockLeavesOnlyExpectedFiles(t *testing.T) {
	home := newHome(t)
	before := treeContents(t, home)
	machineRun(t, home, "config", "protocol", "ssh").expect(t, exitOK, "")
	after := treeContents(t, home)
	delete(after, localFile(home))
	if !maps.Equal(before, after) {
		t.Fatal("a personal choice changed other Home Repo paths")
	}
	root := t.TempDir()
	dir := at(root, "personal")
	t.Setenv(brand.HomeEnv, dir)
	machineRun(t, root, "skill", "list").expect(t, exitOK, "")
	expectAbsent(t, dir)
	pin := strings.Repeat("a", 40)
	machineRun(t, root, "skill", "add", skillHTTPS, "--subdir", demoSubdir, "--commit", pin).expect(t, exitOK, "")
	info, err := os.Stat(dir)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o700 {
		t.Fatalf("personal directory mode %v", info.Mode())
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 1 || entries[0].Name() != machineConfig {
		t.Fatalf("personal directory: %v, %v", entries, err)
	}
}

func TestPersonalListShowsProjectPinAndSelection(t *testing.T) {
	_, r := managementRemote(t)
	machineRun(t, r.work, "skill", "enable", "demo").expect(t, exitOK, "")
	machineRun(t, r.work, "skill", "pin", "demo", r.newer).expect(t, exitOK, "")
	for _, tc := range []struct {
		dir, pin, enabled string
	}{{r.work, r.newer, "yes"}, {t.TempDir(), r.pinned, "no"}} {
		result := machineRun(t, tc.dir, "skill", "list")
		result.expect(t, exitOK, "")
		lines := strings.Split(strings.TrimSpace(result.stdout), "\n")
		if len(lines) != 2 || !slices.Equal(strings.Fields(lines[0]), []string{"NAME", "GROUP", "COMMIT", "ENABLED"}) {
			t.Fatal(result.stdout)
		}
		fields := strings.Fields(lines[1])
		if len(fields) != 4 || fields[0] != "demo" || fields[2] != tc.pin || fields[3] != tc.enabled {
			t.Fatal(result.stdout)
		}
	}
}

func TestPersonalCLIErrorCategories(t *testing.T) {
	dir := t.TempDir()
	t.Setenv(brand.HomeEnv, dir)
	cases := [][]string{{"skill", "enable"}, {"sync", "extra"}, {"skill", "update"}, {"skill", "enable", "x"}}
	for _, args := range cases {
		result := machineRun(t, dir, args...)
		result.expect(t, exitBad, "error [usage]")
		if strings.Contains(result.stderr, "error [env]") {
			t.Fatalf("%v: %s", args, result.stderr)
		}
	}
	file := at(dir, machineConfig)
	write(t, file, "[broken")
	for _, args := range [][]string{{"skill", "list"}, {"project", "list"}, {"store", "prune"}} {
		result := machineRun(t, dir, args...)
		result.expect(t, exitBad, "error [config]")
		if !strings.Contains(result.stderr, file) {
			t.Fatalf("%v: %s", args, result.stderr)
		}
	}
}
