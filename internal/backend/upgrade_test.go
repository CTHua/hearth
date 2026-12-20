package backend_test

import (
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/CTHua/hearth/internal/backend"
	"github.com/CTHua/hearth/internal/brand"
	"github.com/CTHua/hearth/internal/config"
	"github.com/CTHua/hearth/internal/gitx"
	"github.com/CTHua/hearth/internal/scaffold"
	"github.com/CTHua/hearth/internal/upgrade"
	"github.com/CTHua/hearth/internal/version"
)

func readText(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	check(t, err)
	return string(raw)
}

func TestUpgradeCheckAndApply(t *testing.T) {
	b := setup(t).backend
	ctx := t.Context()
	root := t.TempDir()
	git, err := gitx.New(ctx)
	check(t, err)
	check(t, scaffold.Init(ctx, git, root))
	file := filepath.Join(root, "AGENTS.md")
	stale := strings.Replace(readText(t, file), brand.AgentsBegin, brand.AgentsBegin+"\nstale", 1)
	write(t, file, stale)
	snapshot := data(t, b.ReadFolder(ctx, root))
	if len(snapshot.UpgradeChanges) != 1 || snapshot.UpgradeChanges[0].File != "AGENTS.md" || readText(t, file) != stale {
		t.Fatal(snapshot)
	}
	team := config.NewTeam()
	team.SchemaVersion = 1
	check(t, config.WriteTeam(root, team))
	plan, err := upgrade.Run(root, upgrade.Default(), true)
	check(t, err)
	var want []backend.UpgradeChange
	for _, change := range plan {
		want = append(want, backend.UpgradeChange{File: change.File, Detail: change.Detail})
	}
	_, loadErr := config.Load(root, version.Current())
	if loadErr == nil {
		t.Fatal("old schema loaded before upgrade")
	}
	loadProblem := backend.Reply(backend.FolderSnapshot{}, loadErr).Error
	for _, read := range []backend.Result[backend.FolderSnapshot]{b.OpenFolder(ctx, root), b.ReadFolder(ctx, root)} {
		if read.Error == nil || *read.Error != *loadProblem || read.Data == nil || read.Data.Home != nil ||
			!slices.Equal(read.Data.UpgradeChanges, want) || read.Data.Root != physical(t, root) {
			t.Fatalf("upgrade check: data=%+v error=%+v want=%+v", read.Data, read.Error, want)
		}
	}
	before := files(t, root)
	wrongDetail := slices.Clone(want)
	wrongDetail[0].Detail = "different migration"
	for _, expected := range [][]backend.UpgradeChange{snapshot.UpgradeChanges, wrongDetail} {
		proposal := data(t, b.Upgrade(ctx, root, expected))
		if !proposal.PlanChanged || !slices.Equal(proposal.Changes, want) || !maps.Equal(files(t, root), before) {
			t.Fatalf("changed plan: %+v", proposal)
		}
	}
	slices.Reverse(want)
	upgraded := data(t, b.Upgrade(ctx, root, want))
	if upgraded.PlanChanged || upgraded.Snapshot.Home == nil || !upgraded.TeamFileChanged || len(upgraded.Snapshot.UpgradeChanges) != 0 ||
		upgraded.CommitHint != "commit AGENTS.md, "+brand.TeamFile+" and open a PR" {
		t.Fatal(upgraded)
	}
	loaded, err := config.Load(root, version.Current())
	check(t, err)
	if loaded.Team.SchemaVersion != config.TeamSchemaVersion || data(t, b.ReadFolder(ctx, root)).Home == nil {
		t.Fatal(loaded.Team)
	}
	if again := data(t, b.Upgrade(ctx, root, nil)); again.PlanChanged || again.TeamFileChanged || again.CommitHint != "" {
		t.Fatal(again)
	}
}

func TestUpgradeCheckProblem(t *testing.T) {
	b := setup(t).backend
	ctx := t.Context()
	root := t.TempDir()
	git, err := gitx.New(ctx)
	check(t, err)
	check(t, scaffold.Init(ctx, git, root))
	file := filepath.Join(root, "AGENTS.md")
	write(t, file, strings.Replace(readText(t, file), brand.AgentsEnd, "", 1))
	snapshot := data(t, b.ReadFolder(ctx, root))
	p := snapshot.UpgradeProblem
	if snapshot.Home == nil || snapshot.UpgradeChanges == nil || len(snapshot.UpgradeChanges) != 0 ||
		p == nil || p.Category != "config" || !strings.Contains(p.Message, "AGENTS.md") || !strings.Contains(p.Message, brand.AgentsEnd) {
		t.Fatalf("broken marker: %+v, problem: %+v", snapshot, p)
	}

	team := config.NewTeam()
	team.SchemaVersion = 1
	check(t, config.WriteTeam(root, team))
	_, loadErr := config.Load(root, version.Current())
	want := backend.Reply(backend.FolderSnapshot{}, loadErr).Error
	result := b.ReadFolder(ctx, root)
	if result.Data != nil || result.Error == nil || want == nil || *result.Error != *want {
		t.Fatalf("unreadable config: %+v, want %+v", result.Error, want)
	}
}
