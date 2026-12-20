package backend_test

import (
	"maps"
	"path/filepath"
	"slices"
	"testing"

	"github.com/CTHua/hearth/internal/backend"
	"github.com/CTHua/hearth/internal/config"
	"github.com/CTHua/hearth/internal/dirlock"
	"github.com/CTHua/hearth/internal/gittest"
	"github.com/CTHua/hearth/internal/mcp"
	"github.com/CTHua/hearth/internal/skill"
	"github.com/CTHua/hearth/internal/store"
)

// syncedHome is a Home Repo that has just synced cleanly for Claude and
// Codex, with both MCP servers chosen.
func syncedHome(t *testing.T, b *backend.Backend) string {
	t.Helper()
	root := homeRepo(t)
	ctx := t.Context()
	gittest.Redirect(t, repoURL, gittest.BareRemote(t, branch))
	data(t, b.SetSkills(ctx, root, []string{"first"}, false))
	data(t, b.SetAgent(ctx, root, config.AgentCodex, true))
	data(t, b.SetMCP(ctx, root, "docs", true))
	if result := awaitSync(t, b, b.StartSyncHome, root, nil); result.Status != "ok" {
		t.Fatalf("setup sync: %+v", result)
	}
	return root
}

func TestPreviewSyncHomeAfterSyncIsEmpty(t *testing.T) {
	b := setup(t).backend
	root := syncedHome(t, b)
	preview := data(t, b.PreviewSyncHome(t.Context(), root))
	if len(preview.Items) != 0 || preview.Unchanged == 0 {
		t.Fatalf("preview after sync: %+v", preview)
	}
}

// A hand edit to the Claude file must not hide the Codex change.
func TestPreviewSyncHomeJudgesAgentsSeparately(t *testing.T) {
	b := setup(t).backend
	root := syncedHome(t, b)
	write(t, filepath.Join(root, mcp.ClaudeFile), "my changes\n")
	data(t, b.SetMCP(t.Context(), root, "local", false))
	before := files(t, root)
	preview := data(t, b.PreviewSyncHome(t.Context(), root))
	if after := files(t, root); !maps.Equal(before, after) {
		t.Fatal("preview changed the Home Repo or its state file")
	}
	want := []backend.SyncPreviewItem{
		{Path: mcp.CodexFile, Status: "update"},
		{Path: mcp.ClaudeFile, Status: "hand-edited"},
	}
	if !slices.Equal(preview.Items, want) {
		t.Fatalf("preview: %+v", preview.Items)
	}
}

func TestPreviewSyncHomeWritesNothing(t *testing.T) {
	b := setup(t).backend
	root := homeRepo(t)
	before := files(t, root)
	preview := data(t, b.PreviewSyncHome(t.Context(), root))
	if !slices.Contains(preview.Items, backend.SyncPreviewItem{Path: "products/tools", Status: "clone"}) {
		t.Fatalf("fresh preview: %+v", preview.Items)
	}
	if after := files(t, root); !maps.Equal(before, after) {
		t.Fatal("preview changed the Home Repo")
	}
}

func TestPreviewSyncProject(t *testing.T) {
	env := setup(t)
	b := env.backend
	ctx := t.Context()
	root := t.TempDir()
	gittest.Git(t, root, "init")
	pin := skillRemote(t, repoURL, "group/first", "group/second")
	data(t, b.AddCatalogSkill(ctx, backend.SkillForm{URL: repoURL}))
	data(t, b.SetProjectSkills(ctx, root, []string{"tools"}, true))
	rel, err := store.RelPath(repoURL, pin)
	check(t, err)
	dir := filepath.Join(env.machineDir, rel)

	before := files(t, root, env.machineDir)
	preview := data(t, b.PreviewSyncProject(ctx, root))
	if !slices.Contains(preview.Items, backend.SyncPreviewItem{Path: dir, Status: "clone"}) ||
		!slices.Contains(preview.Items, backend.SyncPreviewItem{Path: ".agents/skills/first", Status: "create"}) {
		t.Fatalf("fresh project preview: %+v", preview.Items)
	}
	if after := files(t, root, env.machineDir); !maps.Equal(before, after) {
		t.Fatal("project preview changed the worktree or the personal home")
	}

	if result := awaitSync(t, b, b.StartSyncProject, root, nil); result.Status != "ok" {
		t.Fatalf("project sync: %+v", result)
	}
	preview = data(t, b.PreviewSyncProject(ctx, root))
	if len(preview.Items) != 0 || preview.Unchanged == 0 {
		t.Fatalf("project preview after sync: %+v", preview)
	}

	write(t, filepath.Join(dir, "group", "first", skill.File), "manually edited tracked file\n")
	preview = data(t, b.PreviewSyncProject(ctx, root))
	want := []backend.SyncPreviewItem{{Path: dir, Status: "conflict", Note: "modified"}}
	if !slices.Equal(preview.Items, want) {
		t.Fatalf("modified store preview: %+v", preview.Items)
	}
}

// A broken personal file under a held lock must report the config error,
// which shows the preview never probes the lock.
func TestPreviewSyncProjectIgnoresTheLock(t *testing.T) {
	env := setup(t)
	root := t.TempDir()
	gittest.Git(t, root, "init")
	file, err := config.MachineFile()
	check(t, err)
	write(t, file, "[broken")
	_, err = dirlock.With(env.machineDir, func() (bool, error) {
		result := env.backend.PreviewSyncProject(t.Context(), root)
		if result.Data != nil || result.Error == nil || result.Error.Category != "config" {
			t.Fatalf("broken personal file under lock: %+v", result.Error)
		}
		return true, nil
	})
	check(t, err)
}

func TestPreviewSyncProjectNeedsAProjectRoot(t *testing.T) {
	b := setup(t).backend
	project := t.TempDir()
	gittest.Git(t, project, "init")
	for _, path := range []string{homeRepo(t), directory(t, filepath.Join(project, "sub"))} {
		if result := b.PreviewSyncProject(t.Context(), path); result.Data != nil || result.Error == nil {
			t.Fatalf("preview of %s: %+v", path, result)
		}
	}
}

func TestPreviewSyncHomeNeedsTheRoot(t *testing.T) {
	b := setup(t).backend
	root := homeRepo(t)
	result := b.PreviewSyncHome(t.Context(), filepath.Join(root, "subagents"))
	if result.Data != nil || result.Error == nil {
		t.Fatalf("preview below the root: %+v", result)
	}
}
