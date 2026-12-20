package backend_test

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/CTHua/hearth/internal/backend"
	"github.com/CTHua/hearth/internal/brand"
	"github.com/CTHua/hearth/internal/config"
	"github.com/CTHua/hearth/internal/core"
	"github.com/CTHua/hearth/internal/gittest"
	"github.com/CTHua/hearth/internal/skill"
	"github.com/CTHua/hearth/internal/store"
)

type installedGroup struct {
	name, pin, dir, project string
}

// The two members share one real checkout, so a dirty group produces duplicate diagnostics.
func installGroup(t *testing.T, env environment, name, url string) installedGroup {
	t.Helper()
	ctx := t.Context()
	root := t.TempDir()
	gittest.Git(t, root, "init")
	member := name + "/first-" + name
	pin := skillRemote(t, url, member, name+"/second-"+name)
	b := env.backend
	data(t, b.AddCatalogSkill(ctx, backend.SkillForm{URL: url}))
	project := data(t, b.SetProjectSkills(ctx, root, []string{name}, true)).Project
	if result := awaitSync(t, b, b.StartSyncProject, root, nil); result.Status != "ok" {
		t.Fatal(result)
	}
	rel, err := store.RelPath(url, pin)
	check(t, err)
	dir := filepath.Join(env.machineDir, rel)
	write(t, filepath.Join(dir, member, skill.File), "edited\n")
	return installedGroup{name: name, pin: pin, dir: dir, project: project.Key}
}

func TestSyncAllForceTargetsInFirstSeenOrder(t *testing.T) {
	env := setup(t)
	first := installGroup(t, env, "tools", repoURL)
	done := observeJob(env.backend, nil)
	data(t, env.backend.StartSyncAll(nil))
	preview := receive(t, done)
	if preview.Sync == nil || !slices.Equal(preview.Sync.ForceTargets, []backend.ForceTarget{{Path: first.dir, Action: "replace"}}) {
		t.Fatalf("initial targets: %+v", preview.Sync)
	}
	second := installGroup(t, env, "other", secondURL)
	done = observeJob(env.backend, nil)
	data(t, env.backend.StartSyncAll(nil))
	result := receive(t, done)
	want := []backend.ForceTarget{{Path: first.dir, Action: "replace"}, {Path: second.dir, Action: "replace"}}
	if result.Status != "failed" || result.Sync == nil || result.Machine == nil || !slices.Equal(result.Sync.ForceTargets, want) {
		t.Fatalf("sync all: %+v, targets: %+v", result, result.Sync)
	}
	data(t, env.backend.StartSyncAll(preview.Sync.ForceTargets))
	result = receive(t, done)
	if result.Sync == nil || !result.Sync.PlanChanged || !slices.Equal(result.Sync.ForceTargets, want) {
		t.Fatalf("stale sync-all force plan: %+v", result.Sync)
	}
	for _, group := range []installedGroup{first, second} {
		file := filepath.Join(group.dir, group.name, "first-"+group.name, skill.File)
		if readText(t, file) != "edited\n" {
			t.Fatalf("stale force replaced %s", file)
		}
	}
	data(t, env.backend.StartSyncAll(result.Sync.ForceTargets))
	result = receive(t, done)
	if result.Status != "ok" || len(result.Sync.ForceTargets) != 0 || len(result.Sync.Done) != 2 {
		t.Fatal(result.Sync)
	}
	for _, group := range []installedGroup{first, second} {
		file := filepath.Join(group.dir, group.name, "first-"+group.name, skill.File)
		if readText(t, file) != "Skill instructions\n" {
			t.Fatalf("confirmed force did not restore %s", file)
		}
	}
}

func TestPrunePreviewRechecksCatalogPins(t *testing.T) {
	env := setup(t)
	env.machineDir = filepath.Join(t.TempDir(), "machine: with spaces")
	t.Setenv(brand.HomeEnv, env.machineDir)
	ctx := t.Context()
	b := env.backend
	first := installGroup(t, env, "tools", repoURL)
	second := installGroup(t, env, "other", secondURL)
	for _, group := range []installedGroup{first, second} {
		data(t, b.RemoveProject(ctx, group.project))
		data(t, b.UpdateCatalogSkill(ctx, group.name, pinA))
	}
	check(t, os.WriteFile(filepath.Join(second.dir, "other", "first-other", skill.File), []byte("Skill instructions\n"), testFileMode))
	plan := data(t, b.PrunePreview(ctx))
	if len(plan.Candidates) != 2 {
		t.Fatal(plan)
	}
	file, err := config.MachineFile()
	check(t, err)
	var dryRun strings.Builder
	check(t, core.NewMachine(file).PruneStore(ctx, true, core.Output{Out: &dryRun, Err: io.Discard}))
	var expectedText strings.Builder
	var total int64
	for i, group := range []installedGroup{second, first} {
		row := plan.Candidates[i]
		if row.Path != physical(t, group.dir) || row.Bytes <= 0 || row.Modified != (group == first) {
			t.Fatal(row)
		}
		label := ""
		if row.Modified {
			label = " (modified)"
		}
		fmt.Fprintf(&expectedText, "would remove %s%s: %d bytes\n", row.Path, label, row.Bytes)
		total += row.Bytes
	}
	fmt.Fprintf(&expectedText, "would free %d bytes\n", total)
	if plan.TotalBytes != total || expectedText.String() != dryRun.String() {
		t.Fatalf("plan differs from dry run: %q vs %q", expectedText.String(), dryRun.String())
	}
	data(t, b.UpdateCatalogSkill(ctx, second.name, second.pin))
	previousID := b.JobState().JobID
	done := observeJob(b, nil)
	changed := data(t, b.StartPrune(plan.Candidates))
	if !changed.PlanChanged || changed.JobID != 0 || changed.Plan == nil || b.JobState().JobID != previousID ||
		!slices.Equal(changed.Plan.Candidates, plan.Candidates[1:]) || changed.Plan.TotalBytes != plan.Candidates[1].Bytes {
		t.Fatalf("stale plan: %+v", changed)
	}
	for _, group := range []installedGroup{first, second} {
		_, err := os.Stat(group.dir)
		check(t, err)
	}
	start := data(t, b.StartPrune(changed.Plan.Candidates))
	result := receive(t, done)
	if start.PlanChanged || result.JobID != start.JobID || result.Status != "ok" || result.Machine == nil || result.Plan == nil ||
		!slices.Equal(result.Plan.Candidates, changed.Plan.Candidates) {
		t.Fatal(result)
	}
	if _, err := os.Stat(first.dir); !os.IsNotExist(err) {
		t.Fatalf("reviewed directory still present: %v", err)
	}
	_, err = os.Stat(second.dir)
	check(t, err)
	if left := data(t, b.PrunePreview(ctx)); len(left.Candidates) != 0 || left.TotalBytes != 0 {
		t.Fatal(left)
	}
}
