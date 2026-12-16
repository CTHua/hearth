package tui_test

import (
	"context"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/CTHua/hearth/internal/brand"
	"github.com/CTHua/hearth/internal/checkout"
	"github.com/CTHua/hearth/internal/config"
	"github.com/CTHua/hearth/internal/core"
	"github.com/CTHua/hearth/internal/gitx"
	"github.com/CTHua/hearth/internal/scaffold"
	"github.com/CTHua/hearth/internal/tui"
	"github.com/CTHua/hearth/internal/version"
)

// Mine rows of groupedRepoFake, counted from the top: 3 protocol rows and
// 2 agent rows come first, then the repo rows in display order.
const (
	protocolRows = 3
	rowCaseTitle = 5
	rowAlpha     = 6
	rowBeta      = 7
	rowRoot      = 8
	rowLabTitle  = 9
	rowSolo      = 10
	// rowFirstSkill is right under the repos: pdf.
	rowFirstSkill = 11
)

// groupedRepo is a repo of groupedRepoFake in team-file order.
type groupedRepo struct {
	name  string
	path  string
	group string
}

// groupedRepos is the order of acceptance 14, plus a group of one: in the
// team file alpha, root1, beta and solo; on screen the case group (alpha,
// beta), root1, then the lab group (solo).
var groupedRepos = []groupedRepo{
	{"alpha", "products/case/alpha", "case"},
	{"root1", "products/root1", ""},
	{"beta", "products/case/beta", "case"},
	{"solo", "products/lab/solo", "lab"},
}

// mineRowFromTop is toMineRow from wherever the cursor is: it first goes
// back to Mine's top row.
func mineRowFromTop(m *tui.Model, index int) {
	press(m, "1")
	for range mineRows {
		press(m, "up")
	}
	toMineRow(m, index)
}

// mineRows is more than groupedRepoFake has on Mine.
const mineRows = 40

func repoURL(name string) string {
	return "https://git.example.invalid/acme/" + name + ".git"
}

// groupedRepoFake is the fake with groupedRepos, every one chosen.
func groupedRepoFake() *fake {
	f := newFake()
	f.home.Team.Repos = nil
	f.repos = nil
	for _, item := range groupedRepos {
		repo := config.Repo{Name: item.name, URL: repoURL(item.name), Path: item.path, Branch: "main"}
		f.home.Team.Repos = append(f.home.Team.Repos, repo)
		f.repos = append(f.repos, core.RepoRow{Repo: repo, Group: item.group, Status: checkout.Status{State: checkout.Missing}, Chosen: true})
	}
	return f
}

// expectOrder checks that each text first shows on a later line than the
// one before it.
func expectOrder(t *testing.T, m *tui.Model, texts ...string) {
	t.Helper()
	last := -1
	for _, text := range texts {
		at := lineIndex(m, text)
		if at <= last {
			t.Fatalf("%q at line %d, not after line %d:\n%s", text, at, last, screen(m))
		}
		last = at
	}
}

func chosenRepos(f *fake) map[string]bool {
	chosen := make(map[string]bool)
	for _, row := range f.repos {
		chosen[row.Repo.Name] = row.Chosen
	}
	return chosen
}

// Acceptance 14 and 15: Mine puts a group's members together under a
// title row at the place of its first member, and leaves ungrouped repos
// as they were.
func TestMineGroupsReposUnderTitleRows(t *testing.T) {
	f := groupedRepoFake()
	f.repos[2].Chosen = false
	m := tallModel(f)
	expectOrder(t, m, "REPO", "case (1/2)", "products/case/alpha", "products/case/beta", "products/root1", "lab (1/1)", "products/lab/solo", "SKILL")
	title := lines(m)[lineIndex(m, "case (1/2)")]
	if !strings.Contains(title, "[-]  case (1/2)") {
		t.Errorf("case title row: %q", title)
	}
	// Members are indented under their title; root1 is not in a group.
	for text, want := range map[string]string{
		"products/case/alpha": "[✓]    alpha ",
		"products/case/beta":  "[ ]    beta ",
		"products/lab/solo":   "[✓]    solo ",
		"products/root1":      "[✓]  root1 ",
	} {
		if line := lines(m)[lineIndex(m, text)]; !strings.Contains(line, want) {
			t.Errorf("%s row lacks %q: %q", text, want, line)
		}
	}
	// A folder of one repo still gets its title row.
	if line := lines(m)[lineIndex(m, "lab (1/1)")]; !strings.Contains(line, "[✓]  lab (1/1)") {
		t.Errorf("lab title row: %q", line)
	}
	// Every index on Mine follows the screen: the cursor, space, copy and
	// the first skill under the repos.
	for row, want := range map[int]string{rowCaseTitle: "case (1/2)", rowAlpha: "products/case/alpha", rowBeta: "products/case/beta", rowRoot: "products/root1", rowLabTitle: "lab (1/1)", rowSolo: "products/lab/solo", rowFirstSkill: "pdf"} {
		mineRowFromTop(m, row)
		if line := cursorRow(t, m); !strings.Contains(line, want) {
			t.Errorf("row %d: the cursor is on %q, want %q", row, line, want)
		}
	}
	mineRowFromTop(m, rowBeta)
	expectClipboard(t, press(m, "y"), repoURL("beta"))
	press(m, "space")
	expectCalls(t, f, "EnableRepos [beta]")
	mineRowFromTop(m, rowRoot)
	press(m, "space")
	expectCalls(t, f, "DisableRepos [root1]")
	mineRowFromTop(m, rowFirstSkill)
	press(m, "space")
	expectCalls(t, f, "EnableSkills [pdf]")
}

// Acceptance 16: space on a title row chooses the members that are not
// chosen, or, when all are, stops choosing them, in one write each.
func TestSpaceOnRepoGroupTitleTogglesTheGroup(t *testing.T) {
	f := groupedRepoFake()
	f.repos[0].Chosen = false
	m := tallModel(f)
	toMineRow(m, rowCaseTitle)
	press(m, "space")
	expectCalls(t, f, "EnableRepos [alpha]")
	expectScreen(t, m, "case (2/2)", "enabled: alpha (saved to "+brand.LocalFile+")")
	press(m, "space")
	expectCalls(t, f, "DisableRepos [alpha beta]")
	expectScreen(t, m, "case (0/2)", "disabled: alpha, beta (saved to "+brand.LocalFile+")")
	press(m, "space")
	expectCalls(t, f, "EnableRepos [alpha beta]")
	want := map[string]bool{"alpha": true, "beta": true, "root1": true, "solo": true}
	if got := chosenRepos(f); !maps.Equal(got, want) {
		t.Errorf("choices %v, want %v", got, want)
	}
	// The lab group is one repo; its title turns only that one off.
	mineRowFromTop(m, rowLabTitle)
	press(m, "space")
	expectCalls(t, f, "DisableRepos [solo]")
	want["solo"] = false
	if got := chosenRepos(f); !maps.Equal(got, want) {
		t.Errorf("choices %v, want %v", got, want)
	}
	// A click on the title's checkbox is space on it.
	_, y := find(t, m, 1, "case (2/2)")
	x, _ := find(t, m, y, "[✓]")
	click(m, x+1, y)
	expectCalls(t, f, "DisableRepos [alpha beta]")
	if !isQuit(press(m, "q")) {
		t.Fatal("q did not quit")
	}
	if !m.SyncOnQuit() {
		t.Error("q after a group choice did not ask for a sync")
	}
}

// Acceptance 14 and 17: the team Repos tab shows the same order, with the
// group titles as plain lines the cursor passes over.
func TestReposTabGroupsAndSkipsTitles(t *testing.T) {
	f := groupedRepoFake()
	m := tallModel(f)
	press(m, "2")
	expectOrder(t, m, "NAME", "case", "alpha", "beta", "root1", "lab", "solo")
	expectRow(t, m, `^\s+case$`)
	expectRow(t, m, `^\s+lab$`)
	// The bar, the change mark and the gap come before every name; a
	// member's name is indented further.
	expectRow(t, m, `^\s{8}alpha\s+main`)
	expectRow(t, m, `^\s{6}root1\s+main`)
	for _, step := range []struct {
		key  string
		want string
	}{
		{"", "alpha"}, {"down", "beta"}, {"down", "root1"}, {"down", "solo"}, {"down", "solo"},
		{"up", "root1"}, {"up", "beta"}, {"up", "alpha"}, {"up", "alpha"},
	} {
		if step.key != "" {
			press(m, step.key)
		}
		if row := cursorRow(t, m); !strings.Contains(row, step.want+" ") {
			t.Fatalf("after %q the cursor is on %q, want %s", step.key, row, step.want)
		}
	}
}

// Acceptance 17: the keys and a click act on the repo the cursor shows,
// also for repos whose place on screen differs from the team file.
func TestReposTabKeysActOnTheShownRepo(t *testing.T) {
	f := groupedRepoFake()
	m := tallModel(f)
	press(m, "2", "down")
	if row := cursorRow(t, m); !strings.Contains(row, "beta ") {
		t.Fatalf("the cursor is on %q, want beta", row)
	}
	expectClipboard(t, press(m, "y"), repoURL("beta"))
	finish(t, m, press(m, "f"))
	expectCalls(t, f, "FixRemote [beta]")
	press(m, "d", "d")
	expectCalls(t, f, "RemoveRepo beta")
	// A click on a title line selects nothing.
	_, y := find(t, m, 1, "lab")
	click(m, 10, y)
	if row := cursorRow(t, m); !strings.Contains(row, "beta ") {
		t.Errorf("a click on a title moved the cursor to %q", row)
	}
	// root1 is second in the team file but third on screen.
	_, y = find(t, m, 1, "root1")
	click(m, 10, y)
	if row := cursorRow(t, m); !strings.Contains(row, "root1 ") {
		t.Fatalf("the click put the cursor on %q, want root1", row)
	}
	expectClipboard(t, press(m, "y"), repoURL("root1"))
	press(m, "d", "d")
	expectCalls(t, f, "RemoveRepo root1")
	_, y = find(t, m, 1, "solo")
	click(m, 10, y)
	finish(t, m, press(m, "f"))
	expectCalls(t, f, "FixRemote [solo]")
}

// Acceptance 18: the Group field and the Path hint it gives.
func TestRepoFormHasGroupAndPathHint(t *testing.T) {
	m := newModel(newFake())
	press(m, "2", "a")
	expectScreen(t, m, "Group", "optional folder under products")
	typeText(m, newURL)
	expectScreen(t, m, "products/new")
	press(m, "tab", "tab", "tab", "tab", "tab")
	typeText(m, "client/case")
	expectScreen(t, m, "products/client/case/new")
	press(m, "shift+tab", "shift+tab", "shift+tab", "shift+tab")
	typeText(m, "api")
	expectScreen(t, m, "products/client/case/api")
}

// realHome is a new Home Repo over the real core.
func realHome(t *testing.T) (string, *core.Service) {
	t.Helper()
	ctx := context.Background()
	g, err := gitx.New(ctx)
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(t.TempDir(), "home")
	if err := scaffold.Init(ctx, g, dir); err != nil {
		t.Fatal(err)
	}
	home, err := config.Load(dir, version.Current())
	if err != nil {
		t.Fatal(err)
	}
	return dir, core.New(home)
}

func loadHome(t *testing.T, dir string) *config.Home {
	t.Helper()
	home, err := config.Load(dir, version.Current())
	if err != nil {
		t.Fatal(err)
	}
	return home
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// fillRepo fills the repo form in field order (URL, Name, Path, Branch,
// Description, Group) and submits it.
func fillRepo(m *tui.Model, values ...string) {
	press(m, "2", "a")
	for i, value := range values {
		if i > 0 {
			press(m, "tab")
		}
		typeText(m, value)
	}
	press(m, "enter")
}

// Acceptance 18 against the real core: Group alone adds the repo under
// products/<group>/, as `repo add --group` does.
func TestRepoFormGroupAddsUnderTheGroup(t *testing.T) {
	dir, service := realHome(t)
	m := tui.New(context.Background(), service)
	fillRepo(m, newURL, "", "", "main", "", "case")
	expectScreen(t, m, "added new -> products/case/new (main)")
	fillRepo(m, newURL, "api", "", "main", "", "case")
	expectScreen(t, m, "added api -> products/case/api (main)")
	team := loadHome(t, dir).Team
	for name, want := range map[string]string{"new": "products/case/new", "api": "products/case/api"} {
		if repo, found := team.Find(name); !found || repo.Path != want {
			t.Errorf("%s: %+v, want path %s", name, repo, want)
		}
	}
}

// Acceptance 18: Group with Path is core's usage error, shown the way a bad
// path is: the form closes, the error is in the message area, and nothing
// is written, with a branch or without one.
func TestRepoFormGroupWithPathShowsCoreError(t *testing.T) {
	for _, branch := range []string{"main", ""} {
		t.Run("branch="+branch, func(t *testing.T) {
			dir, service := realHome(t)
			teamFile := filepath.Join(dir, brand.TeamFile)
			before := readFile(t, teamFile)
			m := tui.New(context.Background(), service)
			press(m, "2", "a")
			typeText(m, newURL)
			press(m, "tab", "tab")
			typeText(m, "products/elsewhere/new")
			press(m, "tab")
			typeText(m, branch)
			press(m, "tab", "tab")
			typeText(m, "case")
			cmd := press(m, "enter")
			if branch == "" {
				finish(t, m, cmd)
			} else if cmd != nil {
				t.Fatal("a repo add with a branch ran in the background")
			}
			expectScreen(t, m, "--group and --path cannot be used together")
			if text := screen(m); strings.Contains(text, "Add repo") || strings.Contains(text, "added ") {
				t.Errorf("the form stayed open or reported an add:\n%s", text)
			}
			if after := readFile(t, teamFile); after != before {
				t.Errorf("%s changed:\n%s", brand.TeamFile, after)
			}
		})
	}
}

// Acceptance 16 against the real core: the personal file keeps repo names,
// and other repos keep their choice.
func TestRepoGroupTitleWritesRepoNames(t *testing.T) {
	dir, service := realHome(t)
	ctx := context.Background()
	branch := "main"
	for _, item := range groupedRepos {
		name := item.name
		params := core.AddRepoParams{URL: repoURL(item.name), Name: &name, Branch: &branch}
		if item.group != "" {
			group := item.group
			params.Group = &group
		}
		if _, err := service.AddRepo(ctx, params); err != nil {
			t.Fatal(err)
		}
	}
	m := tui.New(ctx, service)
	m.Update(tea.WindowSizeMsg{Width: 80, Height: 50})
	toMineRow(m, protocolRows+len(config.Agents()))
	if row := cursorRow(t, m); !strings.Contains(row, "case (2/2)") {
		t.Fatalf("the cursor is on %q, want the case title", row)
	}
	press(m, "space")
	if got := loadHome(t, dir).Personal.Repos; !slices.Equal(got, []string{"root1", "solo"}) {
		t.Errorf("repos after turning case off: %q", got)
	}
	press(m, "space")
	got := slices.Sorted(slices.Values(loadHome(t, dir).Personal.Repos))
	if !slices.Equal(got, []string{"alpha", "beta", "root1", "solo"}) {
		t.Errorf("repos after turning case on: %q", got)
	}
	press(m, "q")
	if !m.SyncOnQuit() {
		t.Error("q after a group choice did not ask for a sync")
	}
}

// A group's title is the whole folder under products/, often much longer
// than a repo name. It runs across the row instead of widening the name
// column, which would push STATUS off an 80-column terminal.
func TestMineLongRepoGroupTitleKeepsStatusOnScreen(t *testing.T) {
	const (
		group  = "client/platform-integrations"
		status = "missing"
		width  = 80
	)
	f := newFake()
	repo := config.Repo{Name: "api", URL: repoURL("api"), Path: "products/" + group + "/api", Branch: "main"}
	f.home.Team.Repos = []config.Repo{repo}
	f.repos = []core.RepoRow{{Repo: repo, Group: group, Status: checkout.Status{State: checkout.Missing}, Chosen: true}}
	m := newModel(f)
	m.Update(tea.WindowSizeMsg{Width: width, Height: 50})
	title := lineIndex(m, group+" (1/1)")
	member := lineIndex(m, repo.Path)
	if title < 0 || member != title+1 {
		t.Fatalf("title at line %d, member at line %d:\n%s", title, member, screen(m))
	}
	line := lines(m)[member]
	at := strings.Index(line, status)
	if at < 0 || lipgloss.Width(line[:at])+len(status) > width {
		t.Errorf("the member's status is off the %d-column screen: %q", width, line)
	}
	// The title row is still a row: the cursor rests on it and space switches the group.
	toMineRow(m, protocolRows+len(config.Agents()))
	if row := cursorRow(t, m); !strings.Contains(row, group+" (1/1)") {
		t.Fatalf("the cursor is on %q, want the group title", row)
	}
	press(m, "space")
	expectCalls(t, f, "DisableRepos [api]")
}
