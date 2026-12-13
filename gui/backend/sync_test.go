package backend_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/CTHua/hearth/gui/backend"
	"github.com/CTHua/hearth/internal/apperr"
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
	const manual = "my changes\n"
	mcpFile := filepath.Join(root, mcp.ClaudeFile)
	write(t, mcpFile, manual)
	result := b.SyncHome(ctx, root, false)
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
	result = b.SyncHome(ctx, root, true)
	if result.Status != "ok" || readText(t, mcpFile) == manual || !slices.Contains(result.Done, backend.SyncItem{Kind: "mcp", Name: mcp.ClaudeFile}) {
		t.Fatal(result)
	}
	link := filepath.Join(subagent.ClaudeDir, "reader.md")
	write(t, mcpFile, manual)
	write(t, filepath.Join(root, link), manual)
	data(t, b.SetAgent(ctx, root, config.AgentClaude, false))
	result = b.SyncHome(ctx, root, false)
	if !slices.Equal(result.ForceTargets, []backend.ForceTarget{{Path: mcp.ClaudeFile, Action: "delete"}, {Path: link, Action: "delete"}}) {
		t.Fatal(result)
	}
	result = b.SyncHome(ctx, root, true)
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
		return b.SyncHome(t.Context(), root, false), nil
	})
	check(t, err)
	if result.Status != "failed" || result.Snapshot == nil || len(result.Failures) != 1 || result.Failures[0].Category != "locked" {
		t.Fatal(result)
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
	result := b.SyncProject(ctx, root, false)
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
	result = b.SyncProject(ctx, root, false)
	if result.Status != "failed" || len(result.Failures) != 2 || result.Snapshot == nil || result.Snapshot.Project == nil ||
		!slices.Equal(result.ForceTargets, []backend.ForceTarget{{Path: dir, Action: "replace"}}) || readText(t, file) != manual {
		t.Fatal(result)
	}
	result = b.SyncProject(ctx, root, true)
	if result.Status != "ok" || readText(t, file) != before || len(result.ForceTargets) != 0 {
		t.Fatal(result)
	}
}
