package tui

import (
	"fmt"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/CTHua/hearth/internal/brand"
)

const (
	badgeProject = "PROJECT"
	// projectPin marks a commit that the project pins over the catalog's.
	projectPin   = "%s (project pin)"
	labelProject = "project "
	labelTree    = "worktree "
	labelAgents  = "agents "
	labelNone    = "none"
	labelCounts  = " · %d/%d enabled"
	titleGap     = "  "
	noAgentsHint = "agents = []: sync makes no links; skills can still be turned on or off"
	// nameColumn and groupColumn are the list's columns that give up width
	// when a row would not fit; minNameWidth is the least either keeps.
	nameColumn   = 1
	groupColumn  = 2
	minNameWidth = 8
	// minDetailWidth is the detail kept on screen, where a failed sync's
	// reason shows.
	minDetailWidth = 16
)

// View renders the screen in the alternate buffer.
func (m *ProjectModel) View() tea.View {
	view := tea.NewView(m.render())
	view.AltScreen = true
	view.MouseMode = tea.MouseModeAllMotion
	if m.mouseOff {
		view.MouseMode = tea.MouseModeNone
	}
	return view
}

// render lays out the screen as Model.render does, with the key sheet drawn
// over it, and records in m.layout where it drew what a click can hit.
func (m *ProjectModel) render() string {
	m.layout = layout{}
	if m.quitting {
		return ""
	}
	if m.width < minWidth || m.height < minHeight {
		return tooSmall(m.width, m.height)
	}
	lines := m.screen()
	if m.showKeys {
		screen, place := overlay(lines, keysBox(projectKeySheet), m.width, m.height)
		m.layout.box = place
		return screen
	}
	return strings.Join(lines, lineSeparator)
}

func (m *ProjectModel) screen() []string {
	top := append(m.title(), "")
	footer, helpZones := m.footer()
	b := m.body()
	room := max(1, m.height-len(top)-len(footer))
	start := max(0, b.cursorLine-room+1)
	end := min(len(b.lines), start+room)
	visible := slices.Clone(b.lines[start:end])
	m.layout.list = area{x: 0, y: len(top), width: m.width, height: room}
	for i, item := range b.items {
		if item.line < start || item.line >= end {
			continue
		}
		y := len(top) + item.line - start
		if m.hovering && m.hover.y == y && i != b.cursor {
			visible[item.line-start] = row(item.cells, item.widths, lookHovered, m.width)
		}
		m.layout.add(zone{area: lineArea(0, y, m.width), row: i})
		// The first column is the checkbox; a click on it is space.
		m.layout.add(zone{area: lineArea(firstCellX(), y, lipgloss.Width(item.cells[0].text)), row: i, press: bindingPress(keys.Toggle)})
	}
	lines := append(top, visible...)
	for len(lines) < m.height-len(footer) {
		lines = append(lines, "")
	}
	lines = append(lines, footer...)
	helpY := len(lines) - 1
	for _, z := range helpZones {
		z.area.y = helpY
		m.layout.add(z)
	}
	clip := lipgloss.NewStyle().MaxWidth(m.width)
	for i, line := range lines {
		lines[i] = clip.Render(line)
	}
	return lines
}

// title is the project's key, the worktree when it is another checkout,
// the agents and how many skills are on.
func (m *ProjectModel) title() []string {
	info := m.snap.info
	badge := mineBadge.Render(fmt.Sprintf(" %s ", badgeProject))
	if m.mouseOff {
		badge = warnText.Render(mouseOffLabel) + gutter + badge
	}
	left := gutter + accentBold.Render(brand.Name) + titleGap + muted.Render(labelProject) + info.Key
	lines := []string{spread(left, badge+gutter, m.width)}
	if info.Root != info.Key {
		lines = append(lines, gutter+muted.Render(labelTree)+info.Root)
	}
	if info.Err != nil {
		return lines
	}
	agents := strings.Join(info.Agents, listSep)
	if len(info.Agents) == 0 {
		agents = labelNone
	}
	on := 0
	for _, row := range m.snap.skills {
		if row.Enabled {
			on++
		}
	}
	lines = append(lines, gutter+muted.Render(labelAgents)+agents+muted.Render(fmt.Sprintf(labelCounts, on, len(m.snap.skills))))
	if info.AgentsSet && len(info.Agents) == 0 {
		lines = append(lines, gutter+warnText.Render(symbolWarn+" ")+noAgentsHint)
	}
	return lines
}

// body is the reading problems and the skill list.
func (m *ProjectModel) body() *rows {
	b := &rows{cursor: m.cursor, width: m.width}
	for _, problem := range m.snap.problems {
		b.text(gutter + messageStyle(problem).Render(problem))
	}
	// The built-in row is not part of the catalog, so the hint stays with it.
	if m.catalogEmpty() && m.snap.info.Err == nil {
		b.text(gutter + muted.Render(brand.ProjectEmptyHint))
	}
	if len(m.snap.skills) == 0 {
		return b
	}
	header := []string{"", "SKILL", "GROUP", "COMMIT", "STATUS", "DETAIL"}
	// The first pass measures the full names; the second cuts them to the
	// columns fitNames leaves.
	widths := columnWidths(header, m.skillCells(m.width, m.width))
	fitNames(widths, m.width)
	cells := m.skillCells(widths[nameColumn], widths[groupColumn])
	b.header(header, widths)
	for _, row := range cells {
		b.item(row, widths)
	}
	return b
}

// catalogEmpty reports whether no row other than the built-in skill's is
// listed.
func (m *ProjectModel) catalogEmpty() bool {
	for _, row := range m.snap.skills {
		if !row.Builtin {
			return false
		}
	}
	return true
}

// fitNames narrows the SKILL and GROUP columns, the wider one first, until
// the checkbox, commit and status columns and minDetailWidth of the detail
// fit in width; neither goes below minNameWidth.
func fitNames(widths []int, width int) {
	used := firstCellX() + minDetailWidth
	for _, w := range widths[:len(widths)-1] {
		used += w + len(columnGap)
	}
	for over := used - width; over > 0; over-- {
		column := nameColumn
		if widths[groupColumn] > widths[nameColumn] {
			column = groupColumn
		}
		if widths[column] <= minNameWidth {
			return
		}
		widths[column]--
	}
}

// groupTitleCut is a title row's text within width: the group's name is
// cut so the member counts stay, unless there is no room for them.
func groupTitleCut(group string, on int, total int, width int) string {
	title := fmt.Sprintf(groupTitle, group, on, total)
	if lipgloss.Width(title) <= width {
		return title
	}
	counts := fmt.Sprintf(groupTitle, "", on, total)
	room := width - lipgloss.Width(counts)
	if room <= lipgloss.Width(ellipsis) {
		return fitWidth(title, width)
	}
	return fitHead(group, room) + counts
}

// skillCells are the list's rows with the names cut to nameWidth and the
// groups to groupWidth.
func (m *ProjectModel) skillCells(nameWidth int, groupWidth int) [][]cell {
	var cells [][]cell
	for _, line := range m.lines() {
		if line.skill < 0 {
			on, total := groupCounts(m.groupMembers(line))
			title := groupTitleCut(line.group, on, total, nameWidth)
			cells = append(cells, []cell{groupBox(on, total), {title, nil}, {"", nil}, {"", nil}, {"", nil}, {"", nil}})
			continue
		}
		row := m.snap.skills[line.skill]
		name := row.Name
		if row.Group != "" {
			name = memberIndent + name
		}
		name = fitWidth(name, nameWidth)
		check := box(row.Enabled)
		if row.Invalid != "" && !row.Enabled {
			check = cell{uncheckedBox, colorDim}
		}
		if row.Builtin {
			check = cell{builtinBox, colorDim}
		}
		commit := cell{shortSHA(row.Commit), colorMuted}
		if row.ProjectPin {
			commit = cell{fmt.Sprintf(projectPin, shortSHA(row.Commit)), colorAccent}
		}
		detail := cell{row.Detail, colorMuted}
		if row.Detail == "" && row.Invalid != "" {
			detail.text = row.Invalid
		}
		if failure := m.snap.failures[row.Name]; failure != "" {
			detail = cell{failure, colorErr}
		}
		cells = append(cells, []cell{check, {name, nil}, {fitWidth(row.Group, groupWidth), colorMuted}, commit, statusCell(string(row.State)), detail})
	}
	return cells
}

// footer is the message area, the rule, the toast and the help line, with
// the zones of the help line's keys; their y is left for screen to set.
func (m *ProjectModel) footer() ([]string, []zone) {
	var lines []string
	toast := ""
	if m.job != nil {
		toast = accent.Render(fmt.Sprintf(msgRunning, m.job.label))
		if m.job.canceling {
			toast = fmt.Sprintf(msgCanceling, m.job.label)
		}
	}
	switch {
	case len(m.messages) == 1:
		toast = messageStyle(m.messages[0]).Render(m.messages[0])
	case len(m.messages) > 1:
		for _, message := range lastMessages(m.messages, m.height) {
			lines = append(lines, gutter+messageStyle(message).Render(message))
		}
	}
	rule := gutter + dim.Render(strings.Repeat(ruleLine, max(0, m.width-2*len(gutter))))
	left := projectKeys
	right := hints(projectCommonKeys) + gutter
	for len(left) > 0 && lipgloss.Width(gutter+hints(left))+minSpread+lipgloss.Width(right) > m.width {
		left = left[:len(left)-1]
	}
	leftText := gutter + hints(left)
	zones := hintZones(left, len(gutter))
	rightX := lipgloss.Width(leftText) + max(minSpread, m.width-lipgloss.Width(leftText)-lipgloss.Width(right))
	zones = append(zones, hintZones(projectCommonKeys, rightX)...)
	return append(lines, rule, gutter+toast, spread(leftText, right, m.width)), zones
}

var _ tea.Model = (*ProjectModel)(nil)
