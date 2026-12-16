package tui

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"github.com/CTHua/hearth/internal/apperr"
	"github.com/CTHua/hearth/internal/core"
)

const (
	msgProjectChanged = "%s: %s (saved; s syncs this worktree)"
	msgProjectInvalid = "cannot enable %s: %s"
	msgSkillsFailed   = "sync: %d skill(s) failed; each reason is on its row"
	msgSyncFailed     = "sync failed"
	verbEnabled       = "enabled"
	verbDisabled      = "disabled"
	// failureSep joins the lines of one skill's failure into its row.
	failureSep = "; "
)

// projectSync is s on the personal project screen, which syncs only the
// current worktree: there are no repos to clone.
var projectSync = key.NewBinding(key.WithKeys(keys.Sync.Keys()...), key.WithHelp(keys.Sync.Help().Key, "sync"))

// projectKeys are the project screen's most used keys, on the left of the
// help line; projectCommonKeys are on its right and always kept.
var projectKeys = []key.Binding{keys.Toggle, projectSync, keys.Copy}

var projectCommonKeys = []key.Binding{keys.Help, keys.Quit}

// projectKeySheet is what ? shows on the project screen: only its keys.
var projectKeySheet = [][]key.Binding{
	{
		heading("keys"), keys.Up, keys.Down,
		labeled(keys.Toggle, "on/off, row or group"), labeled(projectSync, "sync this worktree"),
		labeled(keys.Copy, "copy name or message"), labeled(keys.Mouse, "mouse off/on, to select"),
		keys.Interrupt, labeled(keys.Quit, "quit, syncing changes"),
	},
	{
		heading("mouse"),
		note("click", "row, box, key hint"),
		note("wheel", "move the cursor"),
		note("select", "hold Option (iTerm2) or"),
		note(continued, "Shift (Ghostty, WezTerm)"),
	},
}

// projectSnapshot is what the project screen shows, read after every action.
type projectSnapshot struct {
	info   core.ProjectInfo
	skills []core.ProjectSkillRow
	// problems are reading errors, shown above the list.
	problems []string
	// failures are each skill's reason from the last sync, by name; they
	// last until the state is read again.
	failures map[string]string
}

func loadProject(ctx context.Context, actions core.ProjectActions) projectSnapshot {
	snap := projectSnapshot{info: actions.Project()}
	// Listing reads the same personal file, and would only fail the same way.
	if snap.info.Err != nil {
		snap.problems = reportLines(snap.info.Err)
		return snap
	}
	skills, err := actions.ListSkills(ctx)
	if err != nil {
		snap.problems = reportLines(err)
	}
	snap.skills = skills
	return snap
}

type projectDoneMsg struct {
	// failed is set when the sync returned an error.
	failed bool
	lines  []string
	snap   projectSnapshot
}

// ProjectModel is the Bubble Tea model of the personal project UI: one list
// of the personal catalog's skills, turned on or off for the current
// project and synced into the current worktree.
type ProjectModel struct {
	ctx      context.Context
	actions  core.ProjectActions
	snap     projectSnapshot
	cursor   int
	width    int
	height   int
	showKeys bool
	job      *job
	messages []string
	quitting bool
	// unsynced is set once a skill is turned on or off, and cleared when a
	// sync succeeds.
	unsynced bool
	// syncOnQuit is what the UI left with: q with unsynced choices.
	syncOnQuit bool
	// mouseOff gives the mouse back to the terminal, to select text.
	mouseOff bool
	// hover is where the mouse last moved; hovering is false until it does.
	hover    point
	hovering bool
	// layout is where render last drew what a click can hit.
	layout layout
}

// NewProject returns the personal project UI over actions, already showing
// the current state. The sync stops when ctx is done.
func NewProject(ctx context.Context, actions core.ProjectActions) *ProjectModel {
	return &ProjectModel{ctx: ctx, actions: actions, snap: loadProject(ctx, actions), width: defaultWidth, height: defaultHeight}
}

// RunProject shows the personal project UI until the user quits. It
// reports what SyncOnQuit reports: whether the caller should sync now that
// the UI is gone.
func RunProject(ctx context.Context, actions core.ProjectActions) (bool, error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	model := NewProject(ctx, actions)
	_, err := tea.NewProgram(model).Run()
	return model.Finish(err)
}

// Finish is what RunProject returns once the program ended with err:
// SyncOnQuit after a clean end, and no sync after an interrupt or a failure.
func (m *ProjectModel) Finish(err error) (bool, error) {
	if errors.Is(err, tea.ErrInterrupted) {
		return false, context.Canceled
	}
	if err != nil {
		return false, err
	}
	return m.SyncOnQuit(), nil
}

// SyncOnQuit reports whether the user left with q after turning a skill on
// or off that no successful sync has followed; leaving with ctrl+c never
// asks for a sync.
func (m *ProjectModel) SyncOnQuit() bool {
	return m.syncOnQuit
}

// Init starts nothing: NewProject already loaded the state.
func (m *ProjectModel) Init() tea.Cmd {
	return nil
}

// Update handles one message.
func (m *ProjectModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
	case projectDoneMsg:
		m.job = nil
		if !msg.failed {
			m.unsynced = false
		}
		m.snap = msg.snap
		m.messages = msg.lines
		m.clampCursor()
	case tea.KeyPressMsg:
		return m, m.key(msg)
	case tea.MouseMsg:
		return m, m.mouse(msg)
	}
	return m, nil
}

func (m *ProjectModel) key(msg tea.KeyPressMsg) tea.Cmd {
	if key.Matches(msg, keys.Interrupt) {
		return m.interrupt()
	}
	if m.showKeys {
		m.showKeys = !key.Matches(msg, keys.Help, keys.Cancel)
		return nil
	}
	switch {
	case key.Matches(msg, keys.Help):
		m.showKeys = true
	case key.Matches(msg, keys.Copy):
		return m.copy()
	case key.Matches(msg, keys.Mouse):
		m.toggleMouse()
	case key.Matches(msg, keys.Quit):
		if m.busy() {
			return nil
		}
		m.quitting = true
		m.syncOnQuit = m.unsynced
		return tea.Quit
	case key.Matches(msg, keys.Up):
		m.move(-1)
	case key.Matches(msg, keys.Down):
		m.move(1)
	case key.Matches(msg, projectSync):
		return m.sync()
	case key.Matches(msg, keys.Toggle):
		m.toggle()
	}
	return nil
}

// interrupt cancels the running sync and stays on screen until it ends;
// with nothing running it leaves the UI without a sync.
func (m *ProjectModel) interrupt() tea.Cmd {
	if m.job == nil {
		m.quitting = true
		m.syncOnQuit = false
		return tea.Quit
	}
	m.job.cancel()
	m.job.canceling = true
	m.messages = []string{fmt.Sprintf(msgCanceling, m.job.label)}
	return nil
}

// busy reports, and tells the user, that the sync is running and nothing
// else may call core.
func (m *ProjectModel) busy() bool {
	if m.job == nil {
		return false
	}
	m.messages = []string{fmt.Sprintf(msgBusy, m.job.label)}
	return true
}

// lines are the list's rows, with a title row before each group.
func (m *ProjectModel) lines() []skillLine {
	groups := make([]string, 0, len(m.snap.skills))
	for _, row := range m.snap.skills {
		groups = append(groups, row.Group)
	}
	return groupLines(groups)
}

// groupMembers are the skills of a title row's group.
func (m *ProjectModel) groupMembers(line skillLine) []member {
	members := make([]member, 0, len(line.members))
	for _, i := range line.members {
		row := m.snap.skills[i]
		members = append(members, member{name: row.Name, enabled: row.Enabled, invalid: row.Invalid != ""})
	}
	return members
}

func (m *ProjectModel) move(delta int) {
	m.cursor += delta
	m.clampCursor()
}

func (m *ProjectModel) clampCursor() {
	m.cursor = max(0, min(m.cursor, len(m.lines())-1))
}

// selected is the cursor row, or false when the list is empty.
func (m *ProjectModel) selected() (skillLine, bool) {
	lines := m.lines()
	m.clampCursor()
	if len(lines) == 0 {
		return skillLine{}, false
	}
	return lines[m.cursor], true
}

// toggle turns the cursor row's skill on or off; on a group's title row it
// turns the group on or off as Mine does.
func (m *ProjectModel) toggle() {
	line, ok := m.selected()
	if !ok {
		m.messages = []string{msgNothing}
		return
	}
	if line.skill < 0 {
		off, on := groupChange(m.groupMembers(line))
		if len(off) == 0 && len(on) == 0 {
			m.messages = []string{fmt.Sprintf(msgGroupInvalid, line.group)}
			return
		}
		if m.busy() {
			return
		}
		if len(off) > 0 {
			m.change(off, true)
			return
		}
		m.change(on, false)
		return
	}
	row := m.snap.skills[line.skill]
	if row.Builtin {
		m.messages = []string{msgBuiltin}
		return
	}
	// core would only refuse it, and the row already says why.
	if row.Invalid != "" && !row.Enabled {
		m.messages = []string{fmt.Sprintf(msgProjectInvalid, row.Name, row.Invalid)}
		return
	}
	if m.busy() {
		return
	}
	m.change([]string{row.Name}, !row.Enabled)
}

// change saves names as on or off and reads the state again; once a change
// is saved, quitting with q syncs until a sync succeeds.
func (m *ProjectModel) change(names []string, enable bool) {
	verb := verbDisabled
	act := m.actions.DisableSkills
	if enable {
		verb = verbEnabled
		act = m.actions.EnableSkills
	}
	changed, err := act(names)
	// A save that changed nothing, as when another terminal already made
	// the same change, leaves nothing new to sync.
	if err == nil && len(changed) > 0 {
		m.unsynced = true
	}
	m.messages = outcome(nil, onSuccess([]string{fmt.Sprintf(msgProjectChanged, verb, core.LabelList(changed))}, err), false, err)
	m.snap = loadProject(m.ctx, m.actions)
	m.clampCursor()
}

// sync runs Sync in the background with its own cancel. The state is read
// again in the same goroutine, so only one goroutine ever calls core.
func (m *ProjectModel) sync() tea.Cmd {
	if m.busy() {
		return nil
	}
	ctx, cancel := context.WithCancel(m.ctx)
	m.job = &job{label: jobSync, cancel: cancel}
	m.messages = []string{fmt.Sprintf(msgRunning, jobSync)}
	parent := m.ctx
	actions := m.actions
	return func() tea.Msg {
		var out bytes.Buffer
		var errw bytes.Buffer
		result, err := actions.Sync(ctx, core.Output{Out: &out, Err: &errw})
		cancel()
		snap := loadProject(parent, actions)
		lines := syncOutcome(&snap, result, splitLines(out.String()), err)
		return projectDoneMsg{failed: err != nil, lines: lines, snap: snap}
	}
}

// syncOutcome puts each failed skill's reason on its row and returns the
// message lines: the summary on success; on failure the errors that belong
// to no row, then a count of the failed rows last, so the message area,
// which keeps only the last lines, never hides that rows failed. The
// transcript on stderr is not shown: it repeats the rows' reasons.
func syncOutcome(snap *projectSnapshot, result core.ProjectSyncResult, summary []string, err error) []string {
	if err == nil {
		if len(summary) == 0 {
			return []string{fmt.Sprintf(msgDone, jobSync)}
		}
		return summary
	}
	listed := make(map[string]bool, len(snap.skills))
	for _, row := range snap.skills {
		listed[row.Name] = true
	}
	var lines []string
	for _, general := range result.GeneralErrors {
		lines = append(lines, reportLines(general)...)
	}
	names := make([]string, 0, len(result.SkillErrors))
	for name := range result.SkillErrors {
		names = append(names, name)
	}
	slices.Sort(names)
	snap.failures = make(map[string]string, len(names))
	for _, name := range names {
		failure := result.SkillErrors[name]
		if !listed[name] {
			lines = append(lines, reportLines(failure)...)
			continue
		}
		snap.failures[name] = strings.Join(splitLines(failure.Error()), failureSep)
	}
	if errors.Is(err, context.Canceled) {
		lines = append(lines, reportLines(err)...)
	}
	if len(snap.failures) > 0 {
		lines = append(lines, reportLines(apperr.New(apperr.Env, msgSkillsFailed, len(snap.failures)))...)
	}
	if len(lines) == 0 {
		lines = append(reportLines(err), msgSyncFailed)
	}
	return lines
}

// toggleMouse gives the mouse to the terminal or takes it back.
func (m *ProjectModel) toggleMouse() {
	m.mouseOff = !m.mouseOff
	m.hovering = false
	if m.mouseOff {
		m.messages = []string{msgMouseOff}
		return
	}
	m.messages = []string{msgMouseOn}
}

// copy sends the cursor row's message, else its name, else the messages on
// screen, to the clipboard.
func (m *ProjectModel) copy() tea.Cmd {
	text := m.rowText()
	if text == "" {
		text = strings.Join(m.messages, lineSeparator)
	}
	if text == "" {
		m.messages = []string{msgNothingToCopy}
		return nil
	}
	var cmd tea.Cmd
	m.messages, cmd = sendToClipboard(text)
	return cmd
}

// rowText is the cursor row's failure or detail, or its name when it has
// neither; a title row's is its group.
func (m *ProjectModel) rowText() string {
	line, ok := m.selected()
	if !ok {
		return ""
	}
	if line.skill < 0 {
		return line.group
	}
	row := m.snap.skills[line.skill]
	if failure := m.snap.failures[row.Name]; failure != "" {
		return failure
	}
	if row.Detail != "" {
		return row.Detail
	}
	if row.Invalid != "" {
		return row.Invalid
	}
	return row.Name
}

// mouse handles a click, the wheel and motion; a click does what the key
// it stands for does.
func (m *ProjectModel) mouse(msg tea.MouseMsg) tea.Cmd {
	if m.mouseOff {
		return nil
	}
	mouse := msg.Mouse()
	at := point{x: mouse.X, y: mouse.Y}
	switch msg.(type) {
	case tea.MouseMotionMsg:
		m.hover = at
		m.hovering = true
	case tea.MouseWheelMsg:
		// Drawn again so the layout is that of the current state.
		m.render()
		if m.showKeys || !m.layout.list.contains(at) {
			return nil
		}
		switch mouse.Button {
		case tea.MouseWheelUp:
			m.move(-1)
		case tea.MouseWheelDown:
			m.move(1)
		}
	case tea.MouseClickMsg:
		if mouse.Button != tea.MouseLeft {
			return nil
		}
		return m.click(at)
	}
	return nil
}

// click acts on the zone under the mouse; with the key sheet open, a click
// outside it is esc and one inside does nothing.
func (m *ProjectModel) click(at point) tea.Cmd {
	m.render()
	if m.showKeys {
		if m.layout.box.contains(at) {
			return nil
		}
		return m.key(pressOf(keys.Cancel.Keys()[0]))
	}
	z, found := m.layout.at(at)
	if !found {
		return nil
	}
	if z.row != noRow {
		m.cursor = z.row
	}
	if z.press == nil {
		return nil
	}
	return m.key(*z.press)
}
