package backend_test

import (
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/CTHua/hearth/internal/backend"
	"github.com/CTHua/hearth/internal/config"
	"github.com/CTHua/hearth/internal/gittest"
)

const jobTimeout = 20 * time.Second

func receive[T any](t *testing.T, ch <-chan T) T {
	t.Helper()
	select {
	case v := <-ch:
		return v
	case <-time.After(jobTimeout):
		t.Fatal("timed out waiting for job")
		var zero T
		return zero
	}
}

func observeJob(b *backend.Backend, line func(backend.JobLine)) <-chan backend.JobResult {
	done := make(chan backend.JobResult, 1)
	b.SetEmitter(func(name string, payload any) {
		switch name {
		case backend.EventJobLine:
			if line != nil {
				line(payload.(backend.JobLine))
			}
		case backend.EventJobDone:
			done <- payload.(backend.JobResult)
		}
	})
	return done
}

func awaitSync(t *testing.T, b *backend.Backend, start func(string, []backend.ForceTarget) backend.Result[backend.JobStarted], path string, confirmed []backend.ForceTarget) backend.SyncResult {
	t.Helper()
	done := observeJob(b, nil)
	id := data(t, start(path, confirmed)).JobID
	result := receive(t, done)
	if result.JobID != id || result.Sync == nil || result.Status != result.Sync.Status {
		t.Fatalf("sync completion: %+v", result)
	}
	return *result.Sync
}

func assertLocked[T any](t *testing.T, result backend.Result[T]) {
	t.Helper()
	if result.Data != nil || result.Error == nil || result.Error.Category != "locked" {
		t.Fatalf("expected locked, got %+v", result)
	}
}

func TestCloneAllowsReadsAndBlocksEveryWriter(t *testing.T) {
	env := setup(t)
	b := env.backend
	root := homeRepo(t)
	other := homeRepo(t)
	file, err := config.MachineFile()
	check(t, err)
	directory(t, env.machineDir)
	check(t, (&config.Machine{Version: 1, Skills: []config.Skill{groupSkill()}}).Save(file))
	ctx := t.Context()
	gittest.Redirect(t, repoURL, gittest.BareRemote(t, branch))
	gittest.Redirect(t, secondURL, gittest.BareRemote(t, branch))
	data(t, b.SetRepoChoice(ctx, root, "other", true))
	before := files(t, other, env.machineDir)
	blocked := make(chan struct{})
	release := make(chan struct{})
	unblock := sync.OnceFunc(func() { close(release) })
	defer unblock()
	done := observeJob(b, func(line backend.JobLine) {
		if strings.HasPrefix(line.Text, "cloned tools ->") {
			close(blocked)
			<-release
		}
	})
	id := data(t, b.StartClone(root)).JobID
	receive(t, blocked)
	read := make(chan backend.Result[backend.FolderSnapshot], 1)
	go func() { read <- b.ReadFolder(ctx, root) }()
	if data(t, receive(t, read)).Mode != backend.ModeHome {
		t.Fatal("missing Home Repo")
	}
	assertLocked(t, b.StartFixRemote(other, "other"))
	assertLocked(t, b.StartPrune(nil))
	assertLocked(t, b.SetProtocol(ctx, other, "ssh"))
	assertLocked(t, b.SetProjectSkills(ctx, other, []string{"tools"}, true))
	assertLocked(t, b.Upgrade(ctx, other, nil))
	assertLocked(t, b.AddRepo(ctx, other, backend.RepoForm{}))
	assertLocked(t, b.AddSkill(ctx, other, backend.SkillForm{}))
	assertLocked(t, b.UpdateSkill(ctx, other, "tools", pinB))
	assertLocked(t, b.AddCatalogSkill(ctx, backend.SkillForm{}))
	assertLocked(t, b.UpdateCatalogSkill(ctx, "tools", pinB))
	assertLocked(t, b.RemoveRecent(other))
	assertLocked(t, b.OpenFolder(ctx, other))
	if !maps.Equal(files(t, other, env.machineDir), before) {
		t.Fatal("locked write changed another folder or catalog")
	}
	if b.CancelJob(id+1) || !b.CancelJob(id) {
		t.Fatal("cancel did not match the running id")
	}
	state := b.JobState()
	if !state.Running || !state.Cancelling || state.Result != nil || state.Path != root || len(state.Lines) == 0 {
		t.Fatalf("blocked job: %+v", state)
	}
	unblock()
	result := receive(t, done)
	if result.JobID != id || result.Status != "interrupted" || b.CancelJob(id) {
		t.Fatal(result)
	}
	if result.Sync == nil || result.Sync.Status != "interrupted" ||
		!slices.Equal(result.Sync.Done, []backend.SyncItem{{Kind: "repo", Name: "tools"}}) {
		t.Fatalf("cancelled clone keeps per-repo results: %+v", result.Sync)
	}
	_, err = os.Stat(filepath.Join(root, "products", "tools", ".git"))
	check(t, err)
	if _, err := os.Stat(filepath.Join(root, "products", "other")); !os.IsNotExist(err) {
		t.Fatalf("second clone after cancellation: %v", err)
	}
	data(t, b.SetProtocol(ctx, other, "ssh"))
}

func TestShutdownWaitsForInterruptedSync(t *testing.T) {
	b := setup(t).backend
	root := homeRepo(t)
	gittest.Redirect(t, repoURL, gittest.BareRemote(t, branch))
	blocked := make(chan struct{})
	release := make(chan struct{})
	unblock := sync.OnceFunc(func() { close(release) })
	defer unblock()
	done := observeJob(b, func(line backend.JobLine) {
		if strings.HasPrefix(line.Text, "cloned tools ->") {
			close(blocked)
			<-release
		}
	})
	data(t, b.StartSyncHome(root, nil))
	receive(t, blocked)
	stopped := make(chan struct{})
	go func() {
		b.Shutdown()
		close(stopped)
	}()
	deadline := time.After(jobTimeout)
	for !b.JobState().Cancelling {
		select {
		case <-deadline:
			t.Fatal("shutdown did not cancel the job")
		default:
			runtime.Gosched()
		}
	}
	select {
	case <-stopped:
		t.Fatal("shutdown returned while sync was inside its output writer")
	default:
	}
	unblock()
	receive(t, stopped)
	if result := receive(t, done); result.Status != "interrupted" || result.Sync == nil || result.Sync.Status != result.Status || b.JobState().Running {
		t.Fatal(result)
	}
	if next := b.StartClone(root); next.Error == nil {
		t.Fatal("job accepted after shutdown")
	}
}

func TestJobLineEventsAndHistory(t *testing.T) {
	b := setup(t).backend
	root := homeRepo(t)
	gittest.Redirect(t, repoURL, gittest.BareRemote(t, branch))
	// Local git's post-checkout output goes through the real clone stderr writer.
	// Use a shell fixture so neither progress formatting nor chunk sizes depend on git.
	template := t.TempDir()
	hook := filepath.Join(template, "hooks", "post-checkout")
	write(t, hook, `#!/bin/sh
printf 'progress 1\rprogress 2\rprogress 3\r\n'
i=0
while [ "$i" -lt 5010 ]; do
  printf 'row %s\n' "$i"
  i=$((i+1))
done
printf 'unterminated'
`)
	check(t, os.Chmod(hook, testDirMode))
	t.Setenv("GIT_TEMPLATE_DIR", template)
	var lines []backend.JobLine
	var progress []backend.JobLine
	done := observeJob(b, func(line backend.JobLine) {
		lines = append(lines, line)
		if line.Text == "progress 3" {
			progress = b.JobState().Lines
		}
	})
	id := data(t, b.StartClone(root)).JobID
	result := receive(t, done)
	if result.JobID != id || result.Status != "ok" || result.Folder == nil {
		t.Fatal(result)
	}
	var history []backend.JobLine
	for _, line := range lines {
		if line.JobID != id {
			t.Fatal(line)
		}
		if line.Seq == uint64(len(history)) && len(history) > 0 {
			history[len(history)-1] = line
		} else if line.Seq == uint64(len(history)+1) {
			history = append(history, line)
		} else {
			t.Fatalf("sequence after %d lines: %+v", len(history), line)
		}
	}
	i := slices.IndexFunc(lines, func(l backend.JobLine) bool { return l.Text == "progress 1" })
	if i < 0 || len(lines) < i+5014 {
		t.Fatalf("missing fixture output in %d events", len(lines))
	}
	if len(progress) != i+1 || progress[i] != lines[i+2] {
		t.Fatalf("snapshot during CR overwrite: %+v", progress)
	}
	for n, line := range lines[i : i+3] {
		if line.Seq != lines[i].Seq || line.Stream != "stderr" || line.Text != "progress "+strconv.Itoa(n+1) {
			t.Fatal(line)
		}
	}
	for n, line := range lines[i+3 : i+3+5010] {
		if line.Stream != "stderr" || line.Text != "row "+strconv.Itoa(n) {
			t.Fatal(line)
		}
	}
	if line := lines[i+3+5010]; line.Stream != "stdout" || line.Text != "cloned tools -> products/tools (main)" {
		t.Fatal(line)
	}
	if line := lines[len(lines)-1]; line.Stream != "stderr" || line.Text != "unterminated" {
		t.Fatal(line)
	}
	state := b.JobState()
	if state.Running || state.Cancelling || !state.Truncated || state.Result == nil || state.Result.Status != result.Status ||
		len(state.Lines) != 5000 || !slices.Equal(state.Lines, history[len(history)-5000:]) {
		t.Fatalf("retained %d of %d lines, truncated=%v", len(state.Lines), len(history), state.Truncated)
	}
}

func TestCloneReportsEachRepo(t *testing.T) {
	b := setup(t).backend
	root := homeRepo(t)
	gittest.Redirect(t, repoURL, gittest.BareRemote(t, branch))
	data(t, b.SetRepoChoice(t.Context(), root, "other", true))
	// A file where the checkout should go fails this repo without a remote.
	write(t, filepath.Join(root, "products", "other"), "not a checkout")
	done := observeJob(b, nil)
	wantFailure := func(result backend.JobResult) {
		t.Helper()
		failures := result.Sync.Failures
		if len(failures) != 1 || failures[0].Name != "other" || failures[0].Category != "path-conflict" || failures[0].Message == "" {
			t.Fatalf("failures: %+v", failures)
		}
	}
	data(t, b.StartClone(root))
	first := receive(t, done)
	if first.Status != "partial" || first.Sync == nil || first.Sync.Status != "partial" ||
		!slices.Equal(first.Sync.Done, []backend.SyncItem{{Kind: "repo", Name: "tools"}}) {
		t.Fatalf("first clone: %+v %+v", first, first.Sync)
	}
	wantFailure(first)
	data(t, b.StartClone(root))
	second := receive(t, done)
	if second.Status != "failed" || len(second.Sync.Done) != 0 ||
		!slices.Equal(second.Sync.Skipped, []backend.SyncItem{{Kind: "repo", Name: "tools"}}) {
		t.Fatalf("second clone: %+v %+v", second, second.Sync)
	}
	wantFailure(second)
}

func TestDetectAndFixRemote(t *testing.T) {
	b := setup(t).backend
	root := homeRepo(t)
	gittest.Redirect(t, repoURL, gittest.BareRemote(t, branch))
	done := observeJob(b, nil)
	data(t, b.StartDetectProtocol(root))
	result := receive(t, done)
	lines := b.JobState().Lines
	if result.Protocol != "https" || result.Status != "ok" || result.Folder.Home.Mine.Protocol != result.Protocol || len(lines) != 2 ||
		lines[0].Text != "Detecting protocol" || lines[1].Text != "Detected protocol: https" {
		t.Fatal(result, lines)
	}
	data(t, b.StartClone(root))
	if cloned := receive(t, done); cloned.Status != "ok" {
		t.Fatal(cloned)
	}
	dir := filepath.Join(root, "products", "tools")
	gittest.Git(t, dir, "remote", "set-url", "origin", "git@git.example.invalid:acme/tools.git")
	data(t, b.StartFixRemote(root, "tools"))
	result = receive(t, done)
	if result.Status != "ok" || result.Folder == nil || strings.TrimSpace(gittest.Git(t, dir, "config", "remote.origin.url")) != repoURL {
		t.Fatalf("fix: %+v", result)
	}
}
