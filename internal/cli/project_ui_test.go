package cli_test

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/CTHua/hearth/internal/apperr"
	"github.com/CTHua/hearth/internal/brand"
	"github.com/CTHua/hearth/internal/cli"
	"github.com/CTHua/hearth/internal/config"
	"github.com/CTHua/hearth/internal/core"
	"github.com/CTHua/hearth/internal/gittest"
)

func personalRepo(t *testing.T) (string, string) {
	t.Helper()
	home := t.TempDir()
	t.Setenv(brand.HomeEnv, home)
	repo := t.TempDir()
	gittest.Git(t, repo, "init")
	return repo, at(home, machineConfig)
}

func forbidProjectUI(t *testing.T) {
	t.Helper()
	cli.StubProjectUI(t, func(context.Context, core.ProjectActions) (bool, error) {
		t.Fatal("unexpected project UI")
		return false, nil
	})
}

func TestProjectUIEntry(t *testing.T) {
	repo, file := personalRepo(t)
	gittest.Git(t, repo, "commit", "--allow-empty", "-m", "first")
	linked := at(t.TempDir(), "linked")
	gittest.Git(t, repo, "worktree", "add", "--detach", linked)
	key := physicalPath(t, repo)
	var opened []string
	cli.StubProjectUI(t, func(ctx context.Context, a core.ProjectActions) (bool, error) {
		info := a.Project()
		if info.Err != nil {
			return false, info.Err
		}
		if info.Key != key {
			t.Fatalf("opened project %q, want %q", info.Key, key)
		}
		if !slices.Equal(info.Agents, config.Agents()) {
			t.Fatalf("default agents: %v", info.Agents)
		}
		rows, err := a.ListSkills(ctx)
		if len(rows) != 0 {
			t.Fatal(rows)
		}
		opened = append(opened, info.Root)
		return false, err
	})
	for _, root := range []string{repo, linked} {
		sub := at(root, "nested")
		mkdir(t, sub)
		for _, dir := range []string{root, sub} {
			runInTerminal(t, "-C", dir).expect(t, exitOK, "")
			runInTerminal(t, "-C", dir, "ui").expect(t, exitOK, "")
		}
		want := slices.Repeat([]string{physicalPath(t, root)}, 4)
		if !slices.Equal(opened, want) {
			t.Fatalf("opened %v, want %v", opened, want)
		}
		opened = nil
	}
	expectAbsent(t, file)
}

func TestProjectUIConfigGate(t *testing.T) {
	repo, file := personalRepo(t)
	forbidProjectUI(t)
	help := run(t, "help")
	for _, contents := range []string{"[broken", "schema_version = 2"} {
		write(t, file, contents)
		runInTerminal(t, "-C", repo).expect(t, exitBad, file)
		runInTerminal(t, "-C", repo, "ui").expect(t, exitBad, file)
		if got := run(t, "-C", repo); got != help {
			t.Fatalf("non-terminal default differs from help: %+v", got)
		}
		run(t, "-C", repo, "ui").expect(t, exitBad, "ui needs a terminal")
	}
}

func expectNoProject(t *testing.T, dir, reason string) {
	t.Helper()
	help := run(t, "help")
	if !strings.Contains(help.stdout, "personal project") {
		t.Fatal("help does not describe the personal project entry")
	}
	hint := fmt.Sprintf("\nno %s here or in any parent directory; run `%s init <dir>` first\n", brand.TeamFile, brand.Name)
	want := result{code: exitOK, stdout: help.stdout + hint}
	if got := runInTerminal(t, "-C", dir); got != want {
		t.Fatalf("terminal default for %s: %+v", dir, got)
	}
	if got := run(t, "-C", dir); got != want {
		t.Fatalf("non-terminal default for %s: %+v", dir, got)
	}
	got := runInTerminal(t, "-C", dir, "ui")
	got.expect(t, exitBad, reason)
	if direct := machineRun(t, dir, "sync"); got != direct {
		t.Fatalf("ui: %+v, sync: %+v", got, direct)
	}
}

func TestProjectUIOutsideWorktree(t *testing.T) {
	repo, file := personalRepo(t)
	forbidProjectUI(t)
	bare := gittest.BareRemote(t, "main")
	gittest.Git(t, repo, "-c", "protocol.file.allow=always", "submodule", "add", bare, "child")
	expectNoProject(t, t.TempDir(), "git repo worktree")
	expectNoProject(t, bare, "git repo worktree")
	expectNoProject(t, at(repo, "child"), "submodule")
	t.Setenv("PATH", t.TempDir())
	expectNoProject(t, repo, "git not found")
	expectAbsent(t, file)
}

func TestProjectUIKeepsHomeEntry(t *testing.T) {
	t.Setenv(brand.HomeEnv, t.TempDir())
	home := newHome(t)
	repo := at(home, "products/app")
	mkdir(t, repo)
	gittest.Git(t, repo, "init")
	forbidProjectUI(t)
	roots := cli.StubUI(t)
	for _, dir := range []string{home, repo} {
		runInTerminal(t, "-C", dir).expect(t, exitOK, "")
		runInTerminal(t, "-C", dir, "ui").expect(t, exitOK, "")
	}
	if !slices.Equal(*roots, slices.Repeat([]string{home}, 4)) {
		t.Fatalf("expected four opens of the Home Repo, got %v", *roots)
	}
}

func TestProjectUIReadOnlyQuit(t *testing.T) {
	repo, file := personalRepo(t)
	const contents = "# keep original formatting\nschema_version=1\n"
	write(t, file, contents)
	cli.StubProjectUI(t, func(ctx context.Context, actions core.ProjectActions) (bool, error) {
		if info := actions.Project(); info.Err != nil {
			return false, info.Err
		}
		_, err := actions.ListSkills(ctx)
		return false, err
	})
	if got := runInTerminal(t, "-C", repo); got != (result{code: exitOK}) {
		t.Fatalf("quit with no changes: %+v", got)
	}
	if got := read(t, file); got != contents {
		t.Fatalf("viewing rewrote personal file: %q", got)
	}
}

func TestProjectUIChoiceMatchesCLI(t *testing.T) {
	home, r := managementRemote(t)
	file := at(home, machineConfig)
	for _, op := range []string{"enable", "disable"} {
		before := read(t, file)
		machineRun(t, r.work, "skill", op, "demo").expect(t, exitOK, "")
		want := read(t, file)
		write(t, file, before)
		cli.StubProjectUI(t, func(_ context.Context, a core.ProjectActions) (bool, error) {
			change := a.EnableSkills
			if op == "disable" {
				change = a.DisableSkills
			}
			_, err := change([]string{"demo"})
			return false, err
		})
		if got := runInTerminal(t, "-C", r.work, "ui"); got != (result{code: exitOK}) {
			t.Fatalf("quit without sync after %s: %+v", op, got)
		}
		if got := read(t, file); got != want {
			t.Fatalf("%s via project actions: %q, CLI: %q", op, got, want)
		}
		expectAbsent(t, at(r.work, claudeDemo))
	}
}

func TestProjectUIRequestedSyncMatchesCLI(t *testing.T) {
	home, r := managementRemote(t)
	file := at(home, machineConfig)
	cli.StubProjectUI(t, func(_ context.Context, a core.ProjectActions) (bool, error) {
		_, err := a.EnableSkills([]string{"demo"})
		return true, err
	})
	got := runInTerminal(t, "-C", r.work, "ui")
	got.expect(t, exitOK, "")
	links := linkTargets(t, r.work)
	exclude := at(r.work, ".git/info/exclude")
	afterUI := read(t, exclude)
	if !strings.Contains(afterUI, "/"+claudeDemo) {
		t.Fatal(afterUI)
	}
	if direct := machineRun(t, r.work, "sync"); got != direct {
		t.Fatalf("post-UI sync: %+v, direct: %+v", got, direct)
	}
	if got := linkTargets(t, r.work); got != links {
		t.Fatalf("links after direct sync %v, after UI %v", got, links)
	}
	if direct := read(t, exclude); afterUI != direct {
		t.Fatalf("exclude after UI %q, direct %q", afterUI, direct)
	}
	write(t, filepath.Join(links[0], "SKILL.md"), "edited")
	got = runInTerminal(t, "-C", r.work)
	got.expect(t, exitFailed, "--force")
	if direct := machineRun(t, r.work, "sync"); got != direct {
		t.Fatalf("failed post-UI sync: %+v, direct: %+v", got, direct)
	}
	cli.StubProjectUI(t, func(context.Context, core.ProjectActions) (bool, error) {
		write(t, file, "[broken")
		return true, nil
	})
	got = runInTerminal(t, "-C", r.work)
	got.expect(t, exitBad, file)
	if direct := machineRun(t, r.work, "sync"); got != direct {
		t.Fatalf("post-UI config error: %+v, direct: %+v", got, direct)
	}
}

func TestProjectUIAlreadySyncedQuit(t *testing.T) {
	_, r := managementRemote(t)
	cli.StubProjectUI(t, func(ctx context.Context, a core.ProjectActions) (bool, error) {
		if _, err := a.EnableSkills([]string{"demo"}); err != nil {
			return false, err
		}
		_, err := a.Sync(ctx, core.Output{Out: io.Discard, Err: io.Discard})
		return false, err
	})
	if got := runInTerminal(t, "-C", r.work, "ui"); got != (result{code: exitOK}) {
		t.Fatalf("unexpected post-UI output after in-UI sync: %+v", got)
	}
	if status := gittest.Git(t, r.work, "status", "--porcelain"); status != "" {
		t.Fatal(status)
	}
	linkTargets(t, r.work)
}

// stopAfterOutput interrupts a command once the sync starts writing its transcript.
type stopAfterOutput struct {
	bytes.Buffer
	cancel context.CancelFunc
}

func (w *stopAfterOutput) Write(p []byte) (int, error) {
	w.cancel()
	return w.Buffer.Write(p)
}

func interruptedCommand(t *testing.T, repo string, args ...string) result {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	out := stopAfterOutput{cancel: cancel}
	var errw bytes.Buffer
	code := cli.Run(ctx, append([]string{"-C", repo}, args...), &out, &errw, true)
	return result{code: code, stdout: out.String(), stderr: errw.String()}
}

func TestProjectUIInterruptedQuit(t *testing.T) {
	repo, _ := personalRepo(t)
	cli.StubProjectUI(t, func(context.Context, core.ProjectActions) (bool, error) {
		return true, nil
	})
	got := interruptedCommand(t, repo, "ui")
	got.expect(t, apperr.ExitInterrupted, "interrupted")
	if direct := interruptedCommand(t, repo, "sync"); got != direct {
		t.Fatalf("post-UI interruption: %+v, direct: %+v", got, direct)
	}
	cli.StubProjectUI(t, func(context.Context, core.ProjectActions) (bool, error) {
		return false, context.Canceled
	})
	got = runInTerminal(t, "-C", repo)
	got.expect(t, apperr.ExitInterrupted, "interrupted")
	if got.stdout != "" {
		t.Fatalf("interrupted UI ran sync: %s", got.stdout)
	}
}
