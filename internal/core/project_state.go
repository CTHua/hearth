package core

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"github.com/CTHua/hearth/internal/brand"
	"github.com/CTHua/hearth/internal/checkout"
	"github.com/CTHua/hearth/internal/config"
	"github.com/CTHua/hearth/internal/genfile"
	"github.com/CTHua/hearth/internal/skill"
	"github.com/CTHua/hearth/internal/store"
)

// ProjectSkillRow describes a catalog member at its effective pin or the built-in skill.
type ProjectSkillRow struct {
	Name       string
	Builtin    bool
	Group      string
	Commit     string
	ProjectPin bool
	Enabled    bool
	State      skill.State
	Detail     string
	// Invalid explains why the catalog refuses to enable this name.
	Invalid string
}

// ListSkills inspects links and store paths in catalog order without starting git.
func (s *ProjectService) ListSkills(ctx context.Context) ([]ProjectSkillRow, error) {
	m, err := loadMachine(s.file)
	if err != nil {
		return nil, err
	}
	p, registered := m.LookupProject(s.wt.Key)
	home := filepath.Dir(s.file)
	storeRoot := filepath.Join(home, store.Dir)
	chosen := chosenSkills(p)
	var rows []ProjectSkillRow
	for _, item := range skill.ExternalCatalog(m.Skills).Items() {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		commit, pinned := effectivePin(item.Skill, p)
		row := ProjectSkillRow{
			Name: item.Name, Group: item.Group, Invalid: item.Invalid, State: skill.OK,
			Commit: commit, ProjectPin: pinned, Enabled: chosen[item.Name],
		}
		if !row.Enabled {
			row.State = skill.Disabled
		}
		if row.Invalid != "" {
			row.note(skill.SkillInvalid, row.Invalid)
		}
		rel, err := store.RelPath(item.Skill.URL, row.Commit)
		if err != nil {
			return nil, err
		}
		path := filepath.Join(home, rel)
		if row.Enabled && len(m.Agents) > 0 {
			row.inspectCheckout(home, rel, item)
		}
		row.inspectLinks(s.wt.Root, storeRoot, filepath.Join(path, item.Subdir), m.Agents)
		rows = append(rows, row)
	}
	if registered {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		rows = append(rows, s.builtinRow(home, m.Agents))
	}
	return rows, nil
}

func (s *ProjectService) builtinRow(home string, agents []string) ProjectSkillRow {
	row := ProjectSkillRow{Name: brand.BuiltinSkill, Builtin: true, Enabled: len(agents) > 0, State: skill.OK}
	if !row.Enabled {
		row.State = skill.Disabled
		return row
	}
	path, status, problem := store.PlanBuiltin(home)
	if problem != nil {
		row.note(skill.LinkConflict, problem.Error())
		return row
	}
	switch status {
	case genfile.Create:
		row.note(skill.NotInstalled, path+" is missing")
	case genfile.Update:
		row.note(skill.NotInstalled, path+" differs from this build")
	}
	row.inspectLinks(s.wt.Root, filepath.Join(home, store.Dir), filepath.Dir(path), agents)
	return row
}

func chosenSkills(p config.Project) map[string]bool {
	chosen := make(map[string]bool, len(p.Skills))
	for _, name := range p.Skills {
		chosen[name] = true
	}
	return chosen
}

func effectivePin(entry config.Skill, p config.Project) (string, bool) {
	if commit, ok := p.Pins[entry.Name]; ok {
		return commit, true
	}
	return entry.Commit, false
}

func (r *ProjectSkillRow) note(state skill.State, detail string) {
	if projectWorse(state, r.State) {
		r.State = state
		r.Detail = detail
	}
}

// projectWorse is the shared severity order with one change for personal
// projects: an invalid skill outranks a link conflict. Invalid is the cause
// that keeps the skill off even after the conflicting file is moved away.
func projectWorse(state, current skill.State) bool {
	if state == skill.SkillInvalid || current == skill.SkillInvalid {
		return state == skill.SkillInvalid && current != skill.SkillInvalid
	}
	return state.WorseThan(current)
}

func (r *ProjectSkillRow) inspectCheckout(home, rel string, item skill.Item) {
	if issue := checkout.PathProblem(home, rel); issue != "" {
		r.note(skill.SkillInvalid, issue)
		return
	}
	path := filepath.Join(home, rel)
	info, err := os.Stat(path)
	switch {
	case os.IsNotExist(err):
		r.note(skill.NotInstalled, fmt.Sprintf("checkout %s is missing", path))
	case err != nil:
		r.note(skill.SkillInvalid, err.Error())
	case !info.IsDir():
		r.note(skill.SkillInvalid, fmt.Sprintf("%s is not a directory", path))
	default:
		if issue := skill.VerifySubdir(path, item.Name, item.Subdir, r.Commit); issue != nil {
			r.note(skill.SkillInvalid, issue.Message)
		}
	}
}

func (r *ProjectSkillRow) inspectLinks(worktree, storeRoot, expected string, agents []string) {
	for _, agent := range config.Agents() {
		r.inspectLink(worktree, storeRoot, expected, agent, slices.Contains(agents, agent))
	}
}

func (r *ProjectSkillRow) inspectLink(worktree, storeRoot, expected, agent string, selected bool) {
	if issue := skill.AgentDirProblem(worktree, agent); issue != "" {
		if selected {
			r.note(skill.LinkConflict, issue)
		}
		return
	}
	path := filepath.Join(worktree, skill.AgentDir(agent), r.Name)
	info, err := os.Lstat(path)
	if os.IsNotExist(err) {
		if selected && r.Enabled {
			r.note(skill.LinkMissing, fmt.Sprintf("%s is missing", path))
		}
		return
	}
	if err != nil {
		r.note(skill.LinkConflict, err.Error())
		return
	}
	if info.Mode()&os.ModeSymlink == 0 {
		if selected {
			r.note(skill.LinkConflict, fmt.Sprintf("unmanaged path %s", path))
		}
		return
	}
	dest, err := os.Readlink(path)
	if err != nil {
		r.note(skill.LinkConflict, err.Error())
		return
	}
	target, managed := managedTarget(storeRoot, path, dest)
	if !managed {
		if selected {
			r.note(skill.LinkConflict, fmt.Sprintf("%s points to an unmanaged target: %s", path, dest))
		}
		return
	}
	if !selected || !r.Enabled {
		r.note(skill.LinkStale, fmt.Sprintf("%s still points to %s", path, dest))
		return
	}
	if want, ok := resolveExisting(expected); !ok || target != want {
		r.note(skill.LinkStale, fmt.Sprintf("%s points to %s, expected %s", path, dest, expected))
	}
}
