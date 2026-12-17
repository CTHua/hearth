package cli_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/CTHua/hearth/internal/gittest"
)

func TestStorePruneAcrossPinUpdate(t *testing.T) {
	home, r := managementRemote(t)
	linked := at(t.TempDir(), "linked")
	gittest.Git(t, r.work, "worktree", "add", "--detach", linked)
	machineRun(t, r.work, "skill", "enable", "demo").expect(t, exitOK, "")
	machineRun(t, home, "sync", "--all").expect(t, exitOK, "")
	old := filepath.Dir(filepath.Dir(physicalPath(t, at(linked, claudeDemo))))
	machineRun(t, home, "skill", "update", "demo", "--commit", r.newer).expect(t, exitOK, "")
	machineRun(t, r.work, "sync").expect(t, exitOK, "")

	t.Run("unsynced worktree retains old checkout", func(t *testing.T) {
		list := machineRun(t, home, "store", "list")
		list.expect(t, exitOK, "")
		if strings.Count(list.stdout, "1 project(s)") != 2 || !strings.Contains(list.stdout, old) {
			t.Fatal(list.stdout)
		}
		result := machineRun(t, home, "store", "prune")
		result.expect(t, exitOK, "")
		if strings.Contains(result.stdout, old) || read(t, at(linked, claudeDemo+"/SKILL.md")) != skillV1 {
			t.Fatal(result.stdout)
		}
	})

	t.Run("both worktrees synced release old checkout", func(t *testing.T) {
		machineRun(t, linked, "sync").expect(t, exitOK, "")
		result := machineRun(t, home, "store", "prune")
		result.expect(t, exitOK, "")
		if !strings.Contains(result.stdout, old) {
			t.Fatal(result.stdout)
		}
		expectAbsent(t, old)
		for _, dir := range []string{linked, r.work} {
			if read(t, at(dir, agentsDemo+"/SKILL.md")) != skillV2 {
				t.Fatal(dir)
			}
		}
	})
}

func TestStoreProjectAndCatalogPins(t *testing.T) {
	home, r := managementRemote(t)
	machineRun(t, r.work, "skill", "enable", "demo").expect(t, exitOK, "")
	machineRun(t, r.work, "sync").expect(t, exitOK, "")
	machineRun(t, r.work, "skill", "pin", "demo", r.newer).expect(t, exitOK, "")
	machineRun(t, r.work, "sync").expect(t, exitOK, "")
	second := t.TempDir()
	gittest.Git(t, second, "init")
	machineRun(t, second, "skill", "pin", "demo", r.newer).expect(t, exitOK, "")
	for _, step := range []struct {
		drop bool
		want string
	}{
		{false, "2 project(s)"}, {true, "1 project(s)"},
	} {
		if step.drop {
			machineRun(t, r.work, "project", "remove").expect(t, exitOK, "")
		}
		list := machineRun(t, home, "store", "list")
		list.expect(t, exitOK, "")
		lines := strings.Split(strings.TrimSpace(list.stdout), "\n")
		if len(lines) != 2 {
			t.Fatal(lines)
		}
		for _, line := range lines {
			switch {
			case strings.Contains(line, r.pinned) && strings.HasSuffix(line, "0 project(s)"):
			case strings.Contains(line, r.newer) && strings.HasSuffix(line, step.want):
			default:
				t.Fatalf("unexpected references in %s", line)
			}
		}
		prune := machineRun(t, home, "store", "prune")
		prune.expect(t, exitOK, "")
		if prune.stdout != "freed 0 bytes\n" {
			t.Fatal(prune.stdout)
		}
	}
}

func TestStorePruneSizeAndModifiedFiles(t *testing.T) {
	home, r := managementRemote(t)
	machineRun(t, r.work, "skill", "enable", "demo").expect(t, exitOK, "")
	machineRun(t, r.work, "sync").expect(t, exitOK, "")
	dir := filepath.Dir(filepath.Dir(physicalPath(t, at(r.work, agentsDemo))))
	machineRun(t, r.work, "project", "remove").expect(t, exitOK, "")
	machineRun(t, home, "skill", "remove", "demo").expect(t, exitOK, "")
	write(t, at(dir, demoSubdir+"/SKILL.md"), "modified")
	write(t, at(dir, "untracked"), "untracked")
	write(t, at(dir, ".git/info/exclude"), "ignored\n")
	write(t, at(dir, "ignored"), "generated")
	foreign := at(t.TempDir(), "keep")
	write(t, foreign, "keep")
	symlink(t, foreign, at(dir, "foreign"))
	size := unreferencedSize(t, home, dir)
	const extra = "untracked cache data"
	write(t, at(dir, "extra"), extra)
	withExtra := unreferencedSize(t, home, dir)
	if withExtra-size != int64(len(extra)) {
		t.Fatalf("added %d bytes but store size changed from %d to %d", len(extra), size, withExtra)
	}
	size = withExtra
	for _, dry := range []bool{true, false} {
		args := []string{"store", "prune"}
		if dry {
			args = append(args, "--dry-run")
		}
		result := machineRun(t, home, args...)
		result.expect(t, exitOK, "")
		if !strings.Contains(result.stdout, fmt.Sprintf("%s (modified): %d bytes", dir, size)) {
			t.Fatal(result.stdout)
		}
		if dry && read(t, at(dir, "untracked")) != "untracked" {
			t.Fatal("dry run changed the checkout")
		}
		if !dry && !strings.Contains(result.stdout, fmt.Sprintf("freed %d bytes", size)) {
			t.Fatal(result.stdout)
		}
	}
	expectAbsent(t, at(home, "skills/git.example.invalid"))
	if read(t, foreign) != "keep" {
		t.Fatal("followed a symlink while pruning")
	}
	if list := machineRun(t, home, "store", "list"); list.code != exitOK || list.stdout != "" {
		t.Fatal(list)
	}
}

func unreferencedSize(t *testing.T, home, path string) int64 {
	t.Helper()
	list := machineRun(t, home, "store", "list")
	list.expect(t, exitOK, "")
	cols := strings.Split(strings.TrimSpace(list.stdout), "\t")
	if len(cols) != 3 || cols[0] != path || cols[2] != "0 project(s)" {
		t.Fatal(cols)
	}
	size, err := strconv.ParseInt(strings.TrimSuffix(cols[1], " bytes"), 10, 64)
	if err != nil || size <= 0 {
		t.Fatal(cols, err)
	}
	return size
}

func TestStorePruneRequiresCompleteReferences(t *testing.T) {
	home, r := managementRemote(t)
	machineRun(t, r.work, "skill", "enable", "demo").expect(t, exitOK, "")
	machineRun(t, r.work, "sync").expect(t, exitOK, "")
	link := at(r.work, agentsDemo)
	storePath := physicalPath(t, link)
	machineRun(t, home, "skill", "remove", "demo").expect(t, exitOK, "")
	machineRun(t, r.work, "sync").expect(t, exitOK, "")
	// An unreadable link chain elsewhere must stop deletion when usage is unknown.
	cycle := at(r.work, ".claude/skills/cycle")
	symlink(t, cycle, cycle)
	if got := machineRun(t, home, "store", "prune"); got.code == exitOK {
		t.Fatal(got)
	}
	if read(t, at(storePath, "SKILL.md")) != skillV1 {
		t.Fatal(storePath)
	}
}

func TestStorePinDirectoryCase(t *testing.T) {
	home, r := managementRemote(t)
	machineRun(t, r.work, "skill", "enable", "demo").expect(t, exitOK, "")
	machineRun(t, r.work, "sync").expect(t, exitOK, "")
	dir := filepath.Dir(filepath.Dir(physicalPath(t, at(r.work, agentsDemo))))
	machineRun(t, r.work, "project", "remove").expect(t, exitOK, "")
	file := at(home, machineConfig)
	write(t, file, strings.Replace(read(t, file), "/acme/", "/ACME/", 1))
	_, err := os.Stat(strings.Replace(dir, "/acme/", "/ACME/", 1))
	prune := machineRun(t, home, "store", "prune")
	prune.expect(t, exitOK, "")
	switch {
	case err == nil:
		if prune.stdout != "freed 0 bytes\n" || read(t, at(dir, demoSubdir+"/SKILL.md")) != skillV1 {
			t.Fatal("lost catalog pin on case-insensitive filesystem")
		}
	case os.IsNotExist(err):
		expectAbsent(t, dir)
	default:
		t.Fatal(err)
	}
}

func TestStoreIgnoresBuiltin(t *testing.T) {
	p := newPersonalCheck(t)
	machineRun(t, p.work, "sync").expect(t, exitOK, "")
	machineRun(t, p.work, "project", "remove").expect(t, exitOK, "")
	file := at(p.home, personalFile)
	before := read(t, file)
	for _, args := range [][]string{{"store", "list"}, {"store", "prune", "--dry-run"}, {"store", "prune"}} {
		got := machineRun(t, p.home, args...)
		got.expect(t, exitOK, "")
		if strings.Contains(got.stdout, "_builtin") || read(t, file) != before {
			t.Fatalf("%v included or changed the built-in skill: %s", args, got.stdout)
		}
	}
}
