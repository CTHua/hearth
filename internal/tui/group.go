package tui

// skillLine is one row of a skill list that shows groups: the title row of
// a group, or one skill, which may be a member of the group above it. Mine
// and the personal project screen share it, and Mine's repo rows and the
// team Repos tab use it the same way, with skill indexing the repo list.
type skillLine struct {
	// group is set on a title row.
	group string
	// members are the indexes in the skill list of a group's skills.
	members []int
	// skill is the index in the skill list of a skill row; -1 on a title row.
	skill int
}

// groupLines puts a title row before the members of each group, given the
// group of every skill in list order; the rows of one group are next to
// each other in catalog order.
func groupLines(groups []string) []skillLine {
	var lines []skillLine
	// title is the index in lines of the current group's title row.
	title := -1
	for i, group := range groups {
		switch {
		case group == "":
			title = -1
		case title < 0 || lines[title].group != group:
			lines = append(lines, skillLine{group: group, skill: -1})
			title = len(lines) - 1
		}
		if title >= 0 {
			lines[title].members = append(lines[title].members, i)
		}
		lines = append(lines, skillLine{skill: i})
	}
	return lines
}

// member is what a group's title row needs to know of one of its skills.
type member struct {
	name    string
	enabled bool
	// invalid is set when the skill cannot be chosen.
	invalid bool
}

// groupCounts are how many members of a group are enabled, and how many it
// has.
func groupCounts(members []member) (int, int) {
	on := 0
	for _, item := range members {
		if item.enabled {
			on++
		}
	}
	return on, len(members)
}

// groupChange is what space on a group's title row changes: every member
// that is off and can be chosen is turned on; when none is left to turn on,
// every enabled member is turned off. Both are empty when no member can be
// turned on and none is on.
func groupChange(members []member) ([]string, []string) {
	var off []string
	var on []string
	for _, item := range members {
		switch {
		case item.enabled:
			on = append(on, item.name)
		case !item.invalid:
			off = append(off, item.name)
		}
	}
	if len(off) > 0 {
		return off, nil
	}
	return nil, on
}

// groupBox is a title row's checkbox: on when every member is, partial
// when only some are.
func groupBox(on int, total int) cell {
	if on > 0 && on < total {
		return cell{partialBox, colorWarn}
	}
	return box(on == total)
}
