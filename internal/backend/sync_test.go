package backend_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/CTHua/hearth/internal/apperr"
	"github.com/CTHua/hearth/internal/backend"
	"github.com/CTHua/hearth/internal/config"
	"github.com/CTHua/hearth/internal/dirlock"
	"github.com/CTHua/hearth/internal/gittest"
	"github.com/CTHua/hearth/internal/mcp"
	"github.com/CTHua/hearth/internal/skill"
	"github.com/CTHua/hearth/internal/store"
	"github.com/CTHua/hearth/internal/subagent"
)

func TestHomeSyncKeepsCloneAndModifiedFiles(t *testing.T) {
	b := setup(t).backend
	root := homeRepo(t)
	ctx := t.Context()
	gittest.Redirect(t, repoURL, gittest.BareRemote(t, branch))
	data(t, b.SetSkills(ctx, root, []string{"first"}, false))
	data(t, b.SetAgent(ctx, root, config.AgentCodex, true))
	const manual = "my changes\n"
	mcpFile := filepath.Join(root, mcp.ClaudeFile)
	write(t, mcpFile, manual)
	result := awaitSync(t, b, b.StartSyncHome, root, nil)
	if result.Status != "partial" || !slices.Contains(result.Done, backend.SyncItem{Kind: "repo", Name: "tools"}) || result.Snapshot == nil || result.Snapshot.Home == nil {
		t.Fatalf("partial result: %+v", result)
	}
	if len(result.Failures) != 1 || result.Failures[0].Name != mcp.ClaudeFile ||
		result.Failures[0].Category != string(apperr.GeneratedModified) || !strings.Contains(result.Failures[0].Message, "not overwritten") {
		t.Fatal(result.Failures)
	}
	if !slices.Equal(result.ForceTargets, []backend.ForceTarget{{Path: mcp.ClaudeFile, Action: "overwrite"}}) {
		t.Fatal(result.ForceTargets)
	}
	if readText(t, mcpFile) != manual || result.Snapshot.Home.Mine.Repos[0].Status != "ok" {
		t.Fatal("ordinary sync overwrote the manual edit or missed the checkout")
	}
	codexFile := filepath.Join(root, mcp.CodexFile)
	codexBefore := readText(t, codexFile)
	write(t, codexFile, manual)
	result = awaitSync(t, b, b.StartSyncHome, root, result.ForceTargets)
	want := []backend.ForceTarget{{Path: mcp.ClaudeFile, Action: "overwrite"}, {Path: mcp.CodexFile, Action: "overwrite"}}
	if !result.PlanChanged || result.Forced || !slices.Equal(result.ForceTargets, want) || readText(t, mcpFile) != manual || readText(t, codexFile) != manual {
		t.Fatalf("stale force plan: %+v", result)
	}
	slices.Reverse(result.ForceTargets)
	result = awaitSync(t, b, b.StartSyncHome, root, result.ForceTargets)
	if result.Status != "ok" || readText(t, mcpFile) == manual || !slices.Contains(result.Done, backend.SyncItem{Kind: "mcp", Name: mcp.ClaudeFile}) {
		t.Fatal(result)
	}
	if result.PlanChanged || !result.Forced || readText(t, codexFile) != codexBefore {
		t.Fatalf("confirmed force plan: %+v", result)
	}
	link := filepath.Join(subagent.ClaudeDir, "reader.md")
	write(t, mcpFile, manual)
	write(t, filepath.Join(root, link), manual)
	data(t, b.SetAgent(ctx, root, config.AgentClaude, false))
	result = awaitSync(t, b, b.StartSyncHome, root, nil)
	if !slices.Equal(result.ForceTargets, []backend.ForceTarget{{Path: mcp.ClaudeFile, Action: "delete"}, {Path: link, Action: "delete"}}) {
		t.Fatal(result)
	}
	result = awaitSync(t, b, b.StartSyncHome, root, result.ForceTargets)
	if result.Status != "ok" {
		t.Fatal(result)
	}
	for _, rel := range []string{mcp.ClaudeFile, link} {
		if _, err := os.Lstat(filepath.Join(root, rel)); !os.IsNotExist(err) {
			t.Fatalf("force delete %s: %v", rel, err)
		}
	}
}

func TestHomeSyncLocked(t *testing.T) {
	b := setup(t).backend
	root := homeRepo(t)
	result, err := dirlock.With(root, func() (backend.SyncResult, error) {
		return awaitSync(t, b, b.StartSyncHome, root, nil), nil
	})
	check(t, err)
	if result.Status != "failed" || result.Snapshot == nil || len(result.Failures) != 1 || result.Failures[0].Category != "locked" {
		t.Fatal(result)
	}
}

func TestHomeForceSummaryIncludesBothPasses(t *testing.T) {
	b := setup(t).backend
	root := homeRepo(t)
	ctx := t.Context()
	// The expected warnings must not depend on which agents this machine has.
	bin := t.TempDir()
	for _, agent := range []string{config.AgentClaude, config.AgentCodex} {
		write(t, filepath.Join(bin, agent), "#!/bin/sh\n")
		check(t, os.Chmod(filepath.Join(bin, agent), 0o755))
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	gittest.Redirect(t, repoURL, gittest.BareRemote(t, branch))
	data(t, b.SetRepoChoice(ctx, root, "tools", false))
	data(t, b.SetSkills(ctx, root, []string{"first"}, false))
	write(t, filepath.Join(root, mcp.ClaudeFile), "my changes\n")
	preview := awaitSync(t, b, b.StartSyncHome, root, nil)
	if !slices.Equal(preview.ForceTargets, []backend.ForceTarget{{Path: mcp.ClaudeFile, Action: "overwrite"}}) {
		t.Fatal(preview)
	}
	data(t, b.SetRepoChoice(ctx, root, "tools", true))
	data(t, b.SetAgent(ctx, root, config.AgentCodex, true))
	result := awaitSync(t, b, b.StartSyncHome, root, preview.ForceTargets)
	if result.Status != "ok" || len(result.Failures) != 0 || len(result.ForceTargets) != 0 {
		t.Fatal(result)
	}
	for _, item := range []backend.SyncItem{
		{Kind: "repo", Name: "tools"},
		{Kind: "mcp", Name: mcp.CodexFile},
		{Kind: "mcp", Name: mcp.ClaudeFile},
	} {
		if !slices.Contains(result.Done, item) || slices.Contains(result.Skipped, item) {
			t.Fatalf("%+v should only be in Done: %+v", item, result)
		}
	}
	if !slices.Equal(result.Warnings, []string{"local (env-missing)"}) {
		t.Fatal(result.Warnings)
	}
	reader := backend.SyncItem{Kind: "subagent", Name: filepath.Join(subagent.ClaudeDir, "reader.md")}
	if !slices.Equal(result.Skipped, []backend.SyncItem{reader}) {
		t.Fatal(result.Skipped)
	}
}

func TestProjectSyncModifiedStore(t *testing.T) {
	env := setup(t)
	b := env.backend
	root := t.TempDir()
	ctx := t.Context()
	gittest.Git(t, root, "init")
	pin := skillRemote(t, repoURL, "group/first", "group/second")
	data(t, b.AddCatalogSkill(ctx, backend.SkillForm{URL: repoURL}))
	data(t, b.SetProjectSkills(ctx, root, []string{"tools"}, true))
	result := awaitSync(t, b, b.StartSyncProject, root, nil)
	if result.Status != "ok" || !slices.Equal(result.Done, []backend.SyncItem{{Kind: "skill", Name: "first"}, {Kind: "skill", Name: "second"}}) {
		t.Fatal(result)
	}
	rel, err := store.RelPath(repoURL, pin)
	check(t, err)
	dir := filepath.Join(env.machineDir, rel)
	file := filepath.Join(dir, "group", "first", skill.File)
	before := readText(t, file)
	const manual = "manually edited tracked file\n"
	write(t, file, manual)
	result = awaitSync(t, b, b.StartSyncProject, root, nil)
	if result.Status != "failed" || len(result.Failures) != 2 || result.Snapshot == nil || result.Snapshot.Project == nil ||
		!slices.Equal(result.ForceTargets, []backend.ForceTarget{{Path: dir, Action: "replace"}}) || readText(t, file) != manual {
		t.Fatal(result)
	}
	stale := []backend.ForceTarget{{Path: dir, Action: "delete"}}
	changed := awaitSync(t, b, b.StartSyncProject, root, stale)
	if !changed.PlanChanged || !slices.Equal(changed.ForceTargets, result.ForceTargets) || readText(t, file) != manual {
		t.Fatalf("stale project force plan: %+v", changed)
	}
	result = awaitSync(t, b, b.StartSyncProject, root, result.ForceTargets)
	if result.Status != "ok" || readText(t, file) != before || len(result.ForceTargets) != 0 {
		t.Fatal(result)
	}
}

func TestSyncAllKeepsWorktreeAndSkillFailures(t *testing.T) {
	env := setup(t)
	main := directory(t, filepath.Join(t.TempDir(), "main: checkout"))
	gittest.Git(t, main, "init")
	gittest.Git(t, main, "commit", "--allow-empty", "-qm", "initial")
	linked := filepath.Join(t.TempDir(), "linked")
	gittest.Git(t, main, "worktree", "add", "--detach", linked)
	entry := groupSkill()
	entry.Subdirs = append(entry.Subdirs, "group/usable")
	entry.Commit = skillRemote(t, repoURL, "group/usable")
	for _, root := range []string{main, linked} {
		write(t, filepath.Join(root, skill.AgentDir(config.AgentCodex), "usable"), "my file")
	}
	machine := config.Machine{
		Version: 1, AgentsSet: true, Agents: []string{config.AgentCodex},
		Skills:   []config.Skill{entry},
		Projects: []config.Project{{Path: physical(t, main), Skills: []string{"first", "second", "usable"}}},
	}
	file, err := config.MachineFile()
	check(t, err)
	directory(t, env.machineDir)
	check(t, machine.Save(file))

	done := observeJob(env.backend, nil)
	data(t, env.backend.StartSyncAll(nil))
	result := receive(t, done)
	if result.Status != "failed" || result.Sync == nil || len(result.Sync.Failures) != 6 {
		t.Fatalf("sync all: %+v", result.Sync)
	}
	for _, root := range []string{physical(t, main), physical(t, linked)} {
		unmanaged := backend.SyncFailure{
			Name: root, Category: "internal",
			Message: "unmanaged path " + filepath.Join(root, skill.AgentDir(config.AgentCodex), "usable"),
		}
		if !slices.Contains(result.Sync.Failures, unmanaged) {
			t.Fatalf("missing %+v in %+v", unmanaged, result.Sync.Failures)
		}
		for _, name := range []string{"first", "second"} {
			want := backend.SyncFailure{
				Name: root + ": " + name, Category: string(apperr.SkillInvalid),
				Message: "no " + skill.File + " in subdir \"group/" + name + "\" at " + entry.Commit,
			}
			if !slices.Contains(result.Sync.Failures, want) {
				t.Fatalf("missing %+v in %+v", want, result.Sync.Failures)
			}
		}
	}
}

func TestPersonalForceBlockedByBrokenIndex(t *testing.T) {
	env := setup(t)
	b := env.backend
	main := directory(t, filepath.Join(t.TempDir(), "main: checkout"))
	gittest.Git(t, main, "init")
	gittest.Git(t, main, "commit", "--allow-empty", "-qm", "initial")
	linked := filepath.Join(t.TempDir(), "linked")
	gittest.Git(t, main, "worktree", "add", "--detach", linked)

	docs := config.Skill{Name: "guides", URL: secondURL, Subdirs: []string{"docs", "warning"}, Commit: skillRemote(t, secondURL, "docs", "warning")}
	tools := config.Skill{Name: "tools", URL: repoURL, Subdir: "tools", Commit: skillRemote(t, repoURL, "tools")}
	machine := config.Machine{
		Version: 1, AgentsSet: true, Agents: []string{config.AgentCodex},
		Skills:   []config.Skill{docs, tools},
		Projects: []config.Project{{Path: physical(t, main), Skills: []string{"docs", tools.Name, "warning"}}},
	}
	configFile, err := config.MachineFile()
	check(t, err)
	directory(t, env.machineDir)
	check(t, machine.Save(configFile))
	if result := awaitSync(t, b, b.StartSyncProject, main, nil); result.Status != "ok" {
		t.Fatal(result)
	}
	toolsPath, err := store.RelPath(tools.URL, tools.Commit)
	check(t, err)
	toolsDir := filepath.Join(env.machineDir, toolsPath)
	docsPath, err := store.RelPath(docs.URL, docs.Commit)
	check(t, err)
	docsDir := filepath.Join(env.machineDir, docsPath)
	edit := filepath.Join(toolsDir, tools.Subdir, skill.File)
	marker := filepath.Join(docsDir, "local-only")
	const manual = "keep this file\n"
	write(t, edit, manual)
	write(t, marker, manual)
	write(t, filepath.Join(docsDir, ".git", "index"), "broken index")
	if root := strings.TrimSpace(gittest.Git(t, docsDir, "rev-parse", "--show-toplevel")); root != physical(t, docsDir) {
		t.Fatalf("broken checkout has root %q", root)
	}

	checkBlocked := func(t *testing.T, result backend.SyncResult) {
		t.Helper()
		if result.Status != "failed" || !result.ForceBlocked || result.ForceBlockedReason == "" ||
			!slices.Equal(result.ForceTargets, []backend.ForceTarget{{Path: toolsDir, Action: "replace"}}) {
			t.Fatalf("expected blocked force: %+v", result)
		}
		if readText(t, edit) != manual || readText(t, marker) != manual {
			t.Fatal("sync replaced a checkout")
		}
	}
	t.Run("project", func(t *testing.T) {
		preview := awaitSync(t, b, b.StartSyncProject, main, nil)
		checkBlocked(t, preview)
		checkBlocked(t, awaitSync(t, b, b.StartSyncProject, main, preview.ForceTargets))
	})
	t.Run("all", func(t *testing.T) {
		done := observeJob(b, nil)
		var confirmed []backend.ForceTarget
		for range 2 {
			data(t, b.StartSyncAll(confirmed))
			job := receive(t, done)
			if job.Sync == nil {
				t.Fatal(job)
			}
			checkBlocked(t, *job.Sync)
			for _, root := range []string{physical(t, main), physical(t, linked)} {
				for _, skill := range docs.Subdirs {
					name := root + ": " + skill
					if !slices.ContainsFunc(job.Sync.Failures, func(f backend.SyncFailure) bool {
						return f.Name == name && f.Category == "internal" && strings.HasPrefix(f.Message, "git ") && strings.Contains(f.Message, "index")
					}) {
						t.Fatalf("missing git index failure for %q: %+v", name, job.Sync.Failures)
					}
				}
			}
			confirmed = job.Sync.ForceTargets
		}
	})
}
