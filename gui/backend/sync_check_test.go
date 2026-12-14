package backend_test

import (
	"maps"
	"path/filepath"
	"slices"
	"testing"

	"github.com/CTHua/hearth/gui/backend"
	"github.com/CTHua/hearth/internal/config"
	"github.com/CTHua/hearth/internal/gittest"
	"github.com/CTHua/hearth/internal/mcp"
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

func TestPreviewSyncHomeNeedsTheRoot(t *testing.T) {
	b := setup(t).backend
	root := homeRepo(t)
	result := b.PreviewSyncHome(t.Context(), filepath.Join(root, "subagents"))
	if result.Data != nil || result.Error == nil {
		t.Fatalf("preview below the root: %+v", result)
	}
}
