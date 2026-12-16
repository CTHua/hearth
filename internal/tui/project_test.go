package tui_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/CTHua/hearth/internal/brand"
	"github.com/CTHua/hearth/internal/config"
	"github.com/CTHua/hearth/internal/core"
	"github.com/CTHua/hearth/internal/skill"
	"github.com/CTHua/hearth/internal/tui"
)

const (
	projectKey  = "/work/app"
	projectTree = "/work/app-feature"
	syncedLine  = "synced /work/app: 1 skill(s) for claude"
	invalidWhy  = "subdir missing from the catalog entry"
)

// projectFake stands in for the personal project actions: it records every
// call that changes something, and its rows follow EnableSkills and
// DisableSkills so the screen can show them.
type projectFake struct {
	info   core.ProjectInfo
	skills []core.ProjectSkillRow
	calls  []string
	// syncResult and syncErr are what Sync returns.
	syncResult core.ProjectSyncResult
	syncErr    error
	// unchanged makes EnableSkills and DisableSkills accept the names but
	// report that nothing changed, as when another terminal got there first.
	unchanged bool
	// block makes Sync wait for its context; started is closed once it does.
	block   bool
	started chan struct{}
}

func newProjectFake() *projectFake {
	return &projectFake{
		info: core.ProjectInfo{Key: projectKey, Root: projectKey, Agents: []string{config.AgentClaude}, AgentsSet: true},
		skills: []core.ProjectSkillRow{
			{Name: "pdf", Commit: "0123456789abcdef", State: skill.Disabled},
			{Name: "one", Group: "kit", Commit: "fedcba9876543210", State: skill.Disabled},
			{Name: "two", Group: "kit", Commit: "fedcba9876543210", State: skill.Disabled},
			{Name: "broken", Commit: "1111111111111111", State: skill.SkillInvalid, Invalid: invalidWhy},
		},
		started: make(chan struct{}),
	}
}

func (f *projectFake) Project() core.ProjectInfo { return f.info }

func (f *projectFake) ListSkills(context.Context) ([]core.ProjectSkillRow, error) {
	return slices.Clone(f.skills), nil
}

func (f *projectFake) choose(names []string, on bool) {
	for i := range f.skills {
		if slices.Contains(names, f.skills[i].Name) {
			f.skills[i].Enabled = on
		}
	}
}

func (f *projectFake) EnableSkills(names []string) ([]string, error) {
	f.calls = append(f.calls, fmt.Sprintf("EnableSkills %v", names))
	if f.unchanged {
		return []string{}, nil
	}
	f.choose(names, true)
	return names, nil
}

func (f *projectFake) DisableSkills(names []string) ([]string, error) {
	f.calls = append(f.calls, fmt.Sprintf("DisableSkills %v", names))
	if f.unchanged {
		return []string{}, nil
	}
	f.choose(names, false)
	return names, nil
}

func (f *projectFake) Pin(name, commit string) error {
	f.calls = append(f.calls, "Pin "+name+" "+commit)
	return nil
}

func (f *projectFake) Unpin(name string) error {
	f.calls = append(f.calls, "Unpin "+name)
	return nil
}

func (f *projectFake) SyncWithForce(ctx context.Context, force bool, out core.Output) (core.ProjectSyncResult, error) {
	f.calls = append(f.calls, fmt.Sprintf("SyncWithForce %t", force))
	return f.Sync(ctx, out)
}

func (f *projectFake) Sync(ctx context.Context, out core.Output) (core.ProjectSyncResult, error) {
	f.calls = append(f.calls, "Sync")
	if f.block {
		close(f.started)
		<-ctx.Done()
		return core.ProjectSyncResult{}, ctx.Err()
	}
	if f.syncErr != nil {
		fmt.Fprintln(out.Err, f.syncErr)
		return f.syncResult, f.syncErr
	}
	fmt.Fprintln(out.Out, syncedLine)
	return core.ProjectSyncResult{}, nil
}

var _ core.ProjectActions = (*projectFake)(nil)

func newProjectModel(f *projectFake) *tui.ProjectModel {
	return tui.NewProject(context.Background(), f)
}

// pressProject sends each key and returns the command of the last one.
func pressProject(m *tui.ProjectModel, names ...string) tea.Cmd {
	var cmd tea.Cmd
	for _, name := range names {
		_, cmd = m.Update(keyMsg(name))
	}
	return cmd
}

func projectScreen(m *tui.ProjectModel) string {
	return ansiCodes.ReplaceAllString(m.View().Content, "")
}

func projectLines(m *tui.ProjectModel) []string {
	return strings.Split(projectScreen(m), "\n")
}

func expectProjectScreen(t *testing.T, m *tui.ProjectModel, wants ...string) {
	t.Helper()
	text := projectScreen(m)
	for _, want := range wants {
		if !strings.Contains(text, want) {
			t.Errorf("screen lacks %q:\n%s", want, text)
		}
	}
}

func expectProjectCalls(t *testing.T, f *projectFake, want ...string) {
	t.Helper()
	if !slices.Equal(f.calls, want) {
		t.Errorf("calls:\n%s\nwant:\n%s", strings.Join(f.calls, "\n"), strings.Join(want, "\n"))
	}
	f.calls = nil
}

// projectLine is the screen line that holds every one of texts.
func projectLine(t *testing.T, m *tui.ProjectModel, texts ...string) (string, int) {
	t.Helper()
	for y, line := range projectLines(m) {
		found := true
		for _, text := range texts {
			found = found && strings.Contains(line, text)
		}
		if found {
			return line, y
		}
	}
	t.Fatalf("no line holds %q:\n%s", texts, projectScreen(m))
	return "", 0
}

func projectCursorRow(t *testing.T, m *tui.ProjectModel) string {
	t.Helper()
	line, _ := projectLine(t, m, "▌")
	return line
}

func runProjectJob(t *testing.T, m *tui.ProjectModel, cmd tea.Cmd) {
	t.Helper()
	if cmd == nil {
		t.Fatal("no background command")
	}
	m.Update(cmd())
}

func TestProjectTogglesSkillsAndGroups(t *testing.T) {
	f := newProjectFake()
	m := newProjectModel(f)
	expectProjectScreen(t, m, "kit (0/2)", "  one", "  two", "0/4 enabled")
	pressProject(m, "space")
	expectProjectCalls(t, f, "EnableSkills [pdf]")
	expectProjectScreen(t, m, "enabled: pdf", "1/4 enabled")
	// The title row turns the whole group on, then off, as on Mine.
	pressProject(m, "down")
	if row := projectCursorRow(t, m); !strings.Contains(row, "kit (0/2)") {
		t.Fatalf("cursor on %q", row)
	}
	pressProject(m, "space")
	expectProjectCalls(t, f, "EnableSkills [one two]")
	expectProjectScreen(t, m, "kit (2/2)")
	pressProject(m, "space")
	expectProjectCalls(t, f, "DisableSkills [one two]")
	// With one member on, the title turns the rest on.
	pressProject(m, "down", "space")
	expectProjectCalls(t, f, "EnableSkills [one]")
	expectProjectScreen(t, m, "kit (1/2)", "[-]")
	pressProject(m, "up", "space")
	expectProjectCalls(t, f, "EnableSkills [two]")
	// enter is not a toggle here.
	pressProject(m, "enter")
	expectProjectCalls(t, f)
}

func TestProjectInvalidSkillCannotBeEnabled(t *testing.T) {
	f := newProjectFake()
	m := newProjectModel(f)
	pressProject(m, "down", "down", "down", "down", "space")
	expectProjectCalls(t, f)
	expectProjectScreen(t, m, "cannot enable broken: "+invalidWhy)
	// One already chosen can still be turned off.
	f.skills[3].Enabled = true
	m = newProjectModel(f)
	pressProject(m, "down", "down", "down", "down", "space")
	expectProjectCalls(t, f, "DisableSkills [broken]")
	// A group whose members are all invalid cannot be turned on.
	f.skills[1].Invalid = invalidWhy
	f.skills[2].Invalid = invalidWhy
	m = newProjectModel(f)
	pressProject(m, "down", "space")
	expectProjectCalls(t, f)
	expectProjectScreen(t, m, "no skill of group kit can be turned on")
}

func TestProjectEmptyListShowsHowToAdd(t *testing.T) {
	f := newProjectFake()
	f.skills = nil
	m := newProjectModel(f)
	expectProjectScreen(t, m, brand.ProjectEmptyHint, "0/0 enabled")
	pressProject(m, "space")
	expectProjectCalls(t, f)
	if !isQuit(pressProject(m, "q")) || m.SyncOnQuit() {
		t.Error("q on an empty list did not quit without a sync")
	}
}

func TestProjectBuiltinRow(t *testing.T) {
	const missingWhy = "claude: link missing"
	f := newProjectFake()
	f.skills = append(f.skills, core.ProjectSkillRow{Name: brand.BuiltinSkill, Builtin: true, Enabled: true, State: skill.LinkMissing, Detail: missingWhy})
	m := newProjectModel(f)
	m.Update(tea.WindowSizeMsg{Width: 120, Height: 24})
	line, _ := projectLine(t, m, "[■]", brand.BuiltinSkill)
	for _, want := range []string{string(skill.LinkMissing), missingWhy} {
		if !strings.Contains(line, want) {
			t.Errorf("built-in row %q lacks %q", line, want)
		}
	}
	// It has no commit: its COMMIT cell, between that header and the next, is blank.
	header, _ := projectLine(t, m, "COMMIT", "STATUS")
	from := lipgloss.Width(header[:strings.Index(header, "COMMIT")])
	to := lipgloss.Width(header[:strings.Index(header, "STATUS")])
	if cell := string([]rune(line)[from:to]); strings.TrimSpace(cell) != "" {
		t.Errorf("built-in row shows a commit %q:\n%s", cell, projectScreen(m))
	}
	if strings.Contains(projectScreen(m), brand.ProjectEmptyHint) {
		t.Error("the empty hint showed with a catalog")
	}
	const cannotToggle = "the built-in skill is installed whenever an agent is chosen; it cannot be toggled"
	// space writes nothing.
	pressProject(m, "down", "down", "down", "down", "down")
	if row := projectCursorRow(t, m); !strings.Contains(row, brand.BuiltinSkill) {
		t.Fatalf("cursor on %q", row)
	}
	pressProject(m, "space")
	expectProjectCalls(t, f)
	expectProjectScreen(t, m, cannotToggle)
	if pressProject(m, "q"); m.SyncOnQuit() {
		t.Error("space on the built-in row left a change to sync")
	}
	// Neither does a click on its box. A fresh screen has no message yet, so
	// the one shown afterwards comes from the click.
	m = newProjectModel(f)
	m.Update(tea.WindowSizeMsg{Width: 120, Height: 24})
	line, y := projectLine(t, m, "[■]", brand.BuiltinSkill)
	if strings.Contains(projectScreen(m), cannotToggle) {
		t.Fatal("a fresh screen already shows the message")
	}
	x := lipgloss.Width(line[:strings.Index(line, "[■]")])
	m.Update(tea.MouseClickMsg{X: x + 1, Y: y, Button: tea.MouseLeft})
	expectProjectCalls(t, f)
	expectProjectScreen(t, m, cannotToggle)
	if pressProject(m, "q"); m.SyncOnQuit() {
		t.Error("a click on the built-in row left a change to sync")
	}
	// A failed sync's reason stays on its row like the others'.
	f.syncResult = core.ProjectSyncResult{SkillErrors: map[string]error{brand.BuiltinSkill: errors.New("reason-builtin")}}
	f.syncErr = f.syncResult.SkillErrors[brand.BuiltinSkill]
	m = newProjectModel(f)
	m.Update(tea.WindowSizeMsg{Width: 120, Height: 24})
	runProjectJob(t, m, pressProject(m, "s"))
	projectLine(t, m, "[■]", brand.BuiltinSkill, "reason-builtin")
	expectProjectScreen(t, m, "1 skill(s) failed")
}

func TestProjectEmptyCatalogKeepsHintWithBuiltinRow(t *testing.T) {
	f := newProjectFake()
	f.skills = []core.ProjectSkillRow{{Name: brand.BuiltinSkill, Builtin: true, Enabled: true, State: skill.OK}}
	m := newProjectModel(f)
	m.Update(tea.WindowSizeMsg{Width: 120, Height: 24})
	expectProjectScreen(t, m, brand.ProjectEmptyHint)
	projectLine(t, m, "[■]", brand.BuiltinSkill, string(skill.OK))
	pressProject(m, "space")
	expectProjectCalls(t, f)
	expectProjectScreen(t, m, "cannot be toggled")
}

func TestProjectTitle(t *testing.T) {
	f := newProjectFake()
	f.skills[0].ProjectPin = true
	f.skills[0].Enabled = true
	f.info.Agents = []string{config.AgentClaude, config.AgentCodex}
	m := newProjectModel(f)
	expectProjectScreen(t, m, "project "+projectKey, "agents claude, codex · 1/4 enabled", "0123456 (project pin)", "COMMIT", "GROUP", "STATUS", "fedcba9")
	if strings.Contains(projectScreen(m), "worktree ") {
		t.Error("the worktree was listed although it is the project's main checkout")
	}
	if strings.Contains(projectScreen(m), "fedcba9 (project pin)") {
		t.Error("a catalog commit was marked as a project pin")
	}
	f.info.Root = projectTree
	f.info.Agents = nil
	m = newProjectModel(f)
	expectProjectScreen(t, m, "worktree "+projectTree, "agents none", "agents = []: sync makes no links")
	f.info.Err = errors.New("config.toml: schema_version 9 is not supported")
	m = newProjectModel(f)
	expectProjectScreen(t, m, "schema_version 9 is not supported")
}

func TestProjectSyncClearsUnsynced(t *testing.T) {
	f := newProjectFake()
	m := newProjectModel(f)
	pressProject(m, "space")
	cmd := pressProject(m, "s")
	expectProjectScreen(t, m, "running: sync")
	runProjectJob(t, m, cmd)
	expectProjectCalls(t, f, "EnableSkills [pdf]", "Sync")
	expectProjectScreen(t, m, syncedLine)
	if !isQuit(pressProject(m, "q")) {
		t.Fatal("q did not quit")
	}
	if m.SyncOnQuit() {
		t.Error("q after a successful sync asked for another")
	}
}

func TestProjectQuitSyncsOnlyUnsyncedChanges(t *testing.T) {
	m := newProjectModel(newProjectFake())
	if !isQuit(pressProject(m, "q")) || m.SyncOnQuit() {
		t.Error("q without a change asked for a sync")
	}
	m = newProjectModel(newProjectFake())
	pressProject(m, "space")
	if !isQuit(pressProject(m, "q")) || !m.SyncOnQuit() {
		t.Error("q after a change did not ask for a sync")
	}
	if sync, err := m.Finish(nil); !sync || err != nil {
		t.Errorf("Finish = %v, %v", sync, err)
	}
	m = newProjectModel(newProjectFake())
	pressProject(m, "space")
	if !isQuit(pressProject(m, "ctrl+c")) || m.SyncOnQuit() {
		t.Error("ctrl+c after a change asked for a sync")
	}
	// A failed sync leaves the change unsynced.
	f := newProjectFake()
	f.syncErr = errors.New("exclude: permission denied")
	f.syncResult = core.ProjectSyncResult{GeneralErrors: []error{f.syncErr}}
	m = newProjectModel(f)
	pressProject(m, "space")
	runProjectJob(t, m, pressProject(m, "s"))
	if !isQuit(pressProject(m, "q")) || !m.SyncOnQuit() {
		t.Error("q after a failed sync did not ask for a sync")
	}
}

func TestProjectUnchangedSaveLeavesNothingToSync(t *testing.T) {
	f := newProjectFake()
	f.unchanged = true
	m := newProjectModel(f)
	pressProject(m, "space")
	expectProjectCalls(t, f, "EnableSkills [pdf]")
	if !isQuit(pressProject(m, "q")) || m.SyncOnQuit() {
		t.Error("q after a save that changed nothing asked for a sync")
	}
}

func TestProjectLongGroupKeepsStatusAndReason(t *testing.T) {
	f := newProjectFake()
	group := strings.Repeat("g", 32)
	f.skills = []core.ProjectSkillRow{
		{Name: "one", Group: group, Commit: "fedcba9876543210", Enabled: true, State: skill.NotInstalled},
		{Name: "two", Group: group, Commit: "fedcba9876543210", State: skill.Disabled},
	}
	failure := errors.New("one: reason-one")
	f.syncResult = core.ProjectSyncResult{SkillErrors: map[string]error{"one": failure}}
	f.syncErr = failure
	m := newProjectModel(f)
	m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	runProjectJob(t, m, pressProject(m, "s"))
	// The cursor starts on the title row; one is the row under it.
	pressProject(m, "down")
	row := projectCursorRow(t, m)
	for _, want := range []string{"one", "not-installed", "reason-one"} {
		if !strings.Contains(row, want) {
			t.Errorf("the cursor row lacks %q: %q", want, row)
		}
	}
	projectLine(t, m, "two", "disabled")
	for i, line := range strings.Split(m.View().Content, "\n") {
		if width := lipgloss.Width(line); width > 80 {
			t.Errorf("line %d is %d wide", i, width)
		}
	}
}

func TestProjectSyncFailuresStayOnTheirRows(t *testing.T) {
	f := newProjectFake()
	f.skills = nil
	failures := map[string]error{}
	const failed = 10
	for i := range failed {
		name := fmt.Sprintf("s%02d", i)
		f.skills = append(f.skills, core.ProjectSkillRow{Name: name, Commit: "abc", Enabled: true, State: skill.NotInstalled})
		failures[name] = fmt.Errorf("%s: reason-%02d", name, i)
	}
	general := errors.New("exclude: permission denied")
	f.syncResult = core.ProjectSyncResult{SkillErrors: failures, GeneralErrors: []error{general}}
	f.syncErr = errors.Join(general, failures["s00"])
	m := newProjectModel(f)
	m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	runProjectJob(t, m, pressProject(m, "s"))
	projectLine(t, m, "s00", "reason-00")
	projectLine(t, m, "s09", "reason-09")
	expectProjectScreen(t, m, "exclude: permission denied", "10 skill(s) failed")
	// The reasons last until the next sync.
	f.syncErr = nil
	runProjectJob(t, m, pressProject(m, "s"))
	if strings.Contains(projectScreen(m), "reason-") {
		t.Errorf("the reasons outlived a successful sync:\n%s", projectScreen(m))
	}
}

func TestProjectRunsOneSyncAtATime(t *testing.T) {
	f := newProjectFake()
	f.block = true
	m := newProjectModel(f)
	cmd := pressProject(m, "s")
	done := make(chan tea.Msg)
	go func() { done <- cmd() }()
	<-f.started
	if again := pressProject(m, "s"); again != nil {
		t.Error("s started a second sync")
	}
	pressProject(m, "space", "down", "space")
	expectProjectScreen(t, m, "busy: sync is running")
	if isQuit(pressProject(m, "q")) {
		t.Fatal("q quit while the sync ran")
	}
	if isQuit(pressProject(m, "ctrl+c")) {
		t.Fatal("ctrl+c quit while the sync ran")
	}
	expectProjectScreen(t, m, "canceling sync")
	m.Update(<-done)
	expectProjectCalls(t, f, "Sync")
	expectProjectScreen(t, m, "interrupted")
	if !isQuit(pressProject(m, "ctrl+c")) || m.SyncOnQuit() {
		t.Error("ctrl+c with nothing running did not quit without a sync")
	}
}

func TestProjectKeySheetListsOnlyItsKeys(t *testing.T) {
	m := newProjectModel(newProjectFake())
	pressProject(m, "?")
	expectProjectScreen(t, m, "KEYS", "sync this worktree", "on/off, row or group", "MOUSE")
	text := projectScreen(m)
	for _, absent := range []string{"clone chosen", "go to tab", "choose protocol", "remove"} {
		if strings.Contains(text, absent) {
			t.Errorf("the key sheet lists %q:\n%s", absent, text)
		}
	}
	pressProject(m, "?")
	if strings.Contains(projectScreen(m), "sync this worktree") {
		t.Error("? did not close the key sheet")
	}
}

func TestProjectMouse(t *testing.T) {
	f := newProjectFake()
	m := newProjectModel(f)
	_, y := projectLine(t, m, "  two")
	x := strings.Index(projectLines(m)[y], "two")
	click := func(x int, y int) tea.Cmd {
		_, cmd := m.Update(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
		return cmd
	}
	click(x, y)
	expectProjectCalls(t, f)
	if row := projectCursorRow(t, m); !strings.Contains(row, "two") {
		t.Errorf("the click selected %q", row)
	}
	// A click on the checkbox is space.
	_, y = projectLine(t, m, "pdf")
	x = strings.Index(projectLines(m)[y], "[ ]")
	click(x+1, y)
	expectProjectCalls(t, f, "EnableSkills [pdf]")
	// A click on a help line key is that key.
	y = len(projectLines(m)) - 1
	help := projectLines(m)[y]
	x = lipgloss.Width(help[:strings.Index(help, "s sync")])
	runProjectJob(t, m, click(x+1, y))
	expectProjectCalls(t, f, "Sync")
	pressProject(m, "m")
	expectProjectScreen(t, m, "mouse off")
	click(x+1, y)
	expectProjectCalls(t, f)
}

func TestProjectCopy(t *testing.T) {
	f := newProjectFake()
	f.skills[0].Detail = "checkout /store/pdf is missing"
	m := newProjectModel(f)
	if cmd := pressProject(m, "y"); cmd == nil {
		t.Fatal("y sent nothing")
	}
	expectProjectScreen(t, m, `sent "checkout /store/pdf is missing" to the clipboard`)
	pressProject(m, "down", "down", "y")
	expectProjectScreen(t, m, `sent "one" to the clipboard`)
}

func TestProjectViewFitsTerminal(t *testing.T) {
	f := newProjectFake()
	long := strings.Repeat("very-long-detail-", 10)
	f.info.Root = projectTree + long
	f.skills[0].Detail = long
	for _, size := range [][2]int{{80, 24}, {100, 30}, {200, 50}} {
		m := newProjectModel(f)
		m.Update(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
		for _, keys := range [][]string{nil, {"?"}, {"esc", "space"}} {
			pressProject(m, keys...)
			lines := strings.Split(m.View().Content, "\n")
			if len(lines) > size[1] {
				t.Errorf("%dx%d after %v has %d lines", size[0], size[1], keys, len(lines))
			}
			for i, line := range lines {
				if width := lipgloss.Width(line); width > size[0] {
					t.Errorf("%dx%d after %v line %d is %d wide", size[0], size[1], keys, i, width)
				}
			}
		}
	}
}
