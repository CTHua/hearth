package mcp_test

import (
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/CTHua/hearth/internal/config"
	"github.com/CTHua/hearth/internal/mcp"
)

func inspectRow(t *testing.T, h *config.Home, name string, state mcp.State, details ...string) {
	t.Helper()
	rows, err := mcp.Inspect(h)
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range rows {
		if row.Name != name {
			continue
		}
		if row.State != state {
			t.Fatalf("%s: want %s, got %+v", name, state, row)
		}
		for _, detail := range details {
			if !strings.Contains(row.Detail, detail) {
				t.Errorf("%s: missing %q in %q", name, detail, row.Detail)
			}
		}
		return
	}
	t.Fatalf("no row for %s: %+v", name, rows)
}

func TestInspectPerServer(t *testing.T) {
	for _, agent := range []string{claude, codex} {
		t.Run(agent, func(t *testing.T) {
			h := home(t, []string{agent}, []string{"dev"})
			h.Team.MCP = slices.Clone(servers)
			for _, server := range h.Team.MCP {
				for _, name := range server.EnvNames() {
					t.Setenv(name, "set")
				}
			}
			h.Team.MCP[0].Command = "sh"
			inspectRow(t, h, "dev", mcp.NotSynced)
			syncHome(t, h, false)
			h.Personal.MCP = []string{"dev", "tracker", "DOCS"}
			inspectRow(t, h, "dev", mcp.OK)
			inspectRow(t, h, "tracker", mcp.NotSynced)
			inspectRow(t, h, "docs", mcp.NotSynced)
			syncHome(t, h, false)
			h.Team.MCP[0].Args = []string{"new argument"}
			inspectRow(t, h, "docs", mcp.NotSynced)
			inspectRow(t, h, "dev", mcp.OK)
			inspectRow(t, h, "tracker", mcp.OK)
			syncHome(t, h, false)
			h.Team.MCP[3].BearerTokenEnv = "NEW_TOKEN"
			t.Setenv("NEW_TOKEN", "set")
			inspectRow(t, h, "tracker", mcp.NotSynced)
			inspectRow(t, h, "docs", mcp.OK)
			inspectRow(t, h, "dev", mcp.OK)
		})
	}
}

func TestInspectEditedAndForeignFiles(t *testing.T) {
	for _, file := range []string{mcp.ClaudeFile, mcp.CodexFile} {
		for _, managed := range []bool{false, true} {
			h := home(t, []string{claude, codex}, []string{"docs", "dev"})
			if managed {
				syncHome(t, h, false)
			}
			write(t, path(h, file), "manual")
			inspectRow(t, h, "docs", mcp.Modified, file)
			if managed {
				inspectRow(t, h, "dev", mcp.Modified, file)
			} else {
				inspectRow(t, h, "dev", mcp.Modified, file, "missing or outdated")
			}
			inspectRow(t, h, "tracker", mcp.Off)
		}
	}
}

func TestInspectSymlinkOnlyAffectsChosenAgent(t *testing.T) {
	for _, recorded := range []bool{false, true} {
		h := home(t, []string{claude}, []string{"dev"})
		if recorded {
			h.Personal.Agents = []string{claude, codex}
		}
		syncHome(t, h, false)
		if recorded {
			if err := os.RemoveAll(path(h, codexDir)); err != nil {
				t.Fatal(err)
			}
		}
		if err := os.Symlink(t.TempDir(), path(h, codexDir)); err != nil {
			t.Fatal(err)
		}
		h.Personal.Agents = []string{claude}
		inspectRow(t, h, "dev", mcp.OK)
		h.Personal.Agents = []string{claude, codex}
		inspectRow(t, h, "dev", mcp.PathConflict, mcp.CodexFile)
		write(t, path(h, mcp.ClaudeFile), "manual")
		inspectRow(t, h, "dev", mcp.PathConflict, mcp.ClaudeFile, mcp.CodexFile)
	}
}

func TestInspectEnvironmentAndFiles(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	t.Setenv("TRACKER_TOKEN", "")
	t.Setenv("TRACKER_WORKSPACE", "set")
	t.Setenv("TRACKER_TEAM", "set")
	t.Setenv("DOCS_TOKEN", "")
	h := home(t, []string{claude}, []string{"tracker", "docs", "dev"})
	inspectRow(t, h, "tracker", mcp.NotSynced, mcp.ClaudeFile, "TRACKER_TOKEN is not set")
	inspectRow(t, h, "docs", mcp.NotSynced, mcp.ClaudeFile, "command npx", "DOCS_TOKEN is not set")
	res := syncHome(t, h, false)
	if strings.Contains(res.stderr, "not-synced") || strings.Contains(res.stderr, mcp.ClaudeFile) {
		t.Fatal(res.stderr)
	}
	inspectRow(t, h, "tracker", mcp.EnvMissing, "TRACKER_TOKEN")
	inspectRow(t, h, "docs", mcp.CommandMissing, "command npx", "DOCS_TOKEN")
	inspectRow(t, h, "dev", mcp.OK)
	h.Personal.Agents = nil
	write(t, path(h, mcp.ClaudeFile), "manual")
	inspectRow(t, h, "tracker", mcp.EnvMissing, "no agent", "TRACKER_TOKEN")
	inspectRow(t, h, "docs", mcp.CommandMissing, "no agent", "command npx", "DOCS_TOKEN")
	inspectRow(t, h, "dev", mcp.OK, "no agent", "nothing is generated")
}
