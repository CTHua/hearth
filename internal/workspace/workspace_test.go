package workspace_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/CTHua/hearth/internal/apperr"
	"github.com/CTHua/hearth/internal/config"
	"github.com/CTHua/hearth/internal/workspace"
)

func TestCreateUsesTeamRepoOrderAndRelativePaths(t *testing.T) {
	root := t.TempDir()
	home := &config.Home{
		Root: root,
		Team: config.Team{Repos: []config.Repo{
			{Name: "api", Path: "products/api"},
			{Name: "web", Path: "products/team/web"},
		}},
	}

	if err := workspace.Create(home, "team.code-workspace"); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(root, "team.code-workspace"))
	if err != nil {
		t.Fatal(err)
	}
	want := "{\n  \"folders\": [\n    {\n      \"name\": \"api\",\n      \"path\": \"products/api\"\n    },\n    {\n      \"name\": \"web\",\n      \"path\": \"products/team/web\"\n    }\n  ]\n}\n"
	if string(data) != want {
		t.Fatalf("workspace = %q, want %q", data, want)
	}
}

func TestCreateLeavesExistingFileUnchanged(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "team.code-workspace")
	if err := os.WriteFile(path, []byte("custom\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	err := workspace.Create(&config.Home{Root: root}, "team.code-workspace")
	var problem *apperr.Error
	if !errors.As(err, &problem) || problem.Category != apperr.PathConflict {
		t.Fatalf("error = %v, want path-conflict", err)
	}
	data, readErr := os.ReadFile(path)
	if readErr != nil || string(data) != "custom\n" {
		t.Fatalf("existing file changed: %q, %v", data, readErr)
	}
}
