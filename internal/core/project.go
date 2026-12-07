package core

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/CTHua/hearth/internal/apperr"
	"github.com/CTHua/hearth/internal/brand"
	"github.com/CTHua/hearth/internal/config"
	"github.com/CTHua/hearth/internal/gitx"
)

// ProjectActions operates on the current worktree and its shared project selection.
type ProjectActions interface {
	Project() ProjectInfo
	ListSkills(ctx context.Context) ([]ProjectSkillRow, error)
	EnableSkills(names []string) ([]string, error)
	DisableSkills(names []string) ([]string, error)
	Sync(ctx context.Context, out Output) (ProjectSyncResult, error)
}

// ProjectInfo describes the shared project and the current checkout. Err is set
// if the personal file could not be reloaded; Key and Root are still available.
type ProjectInfo struct {
	Key       string
	Root      string
	Agents    []string
	AgentsSet bool
	Err       error
}

// ProjectService reloads the personal file for every action.
type ProjectService struct {
	git  *gitx.Git
	wt   gitx.Worktree
	file string
}

var _ ProjectActions = (*ProjectService)(nil)

// NewProject checks the personal file before opening actions for wt.
func NewProject(g *gitx.Git, wt gitx.Worktree, file string) (*ProjectService, error) {
	s := &ProjectService{git: g, wt: wt, file: file}
	if _, err := s.load(); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *ProjectService) load() (config.Machine, error) {
	m, err := config.LoadMachine(s.file)
	if err != nil {
		return m, fmt.Errorf("%s: %w", s.file, err)
	}
	return m, nil
}

// Project returns the effective agents from the current personal file.
func (s *ProjectService) Project() ProjectInfo {
	m, err := s.load()
	info := ProjectInfo{Key: s.wt.Key, Root: s.wt.Root, Err: err}
	if err == nil {
		info.Agents = m.Agents
		info.AgentsSet = m.AgentsSet
	}
	return info
}

// EnableSkills saves the selection, registering the project on its first choice.
func (s *ProjectService) EnableSkills(names []string) ([]string, error) {
	return s.changeSkills(names, true)
}

// DisableSkills removes the selected names or group members.
func (s *ProjectService) DisableSkills(names []string) ([]string, error) {
	return s.changeSkills(names, false)
}

func (s *ProjectService) changeSkills(names []string, enable bool) ([]string, error) {
	m, err := s.load()
	if err != nil {
		return nil, err
	}
	p := m.Project(s.wt.Key)
	service := MachineSkills(&m, p)
	op := "disable"
	change := service.DisableSkills
	if enable {
		op = "enable"
		change = service.EnableSkills
	}
	if len(names) == 0 {
		return nil, fmt.Errorf("%s takes at least one name", op)
	}
	changed, err := change(names)
	if err != nil {
		return nil, MachineError(err, s.file)
	}
	// A non-nil result distinguishes an accepted no-op from a rejected
	// selection, even if saving it fails after validation.
	if changed == nil {
		changed = []string{}
	}
	p.Skills = service.home.Personal.Skills
	updateProject(&m, p, true)
	return changed, m.Save(s.file)
}

// MachineError names the personal file in a diagnostic from a shared catalog action.
func MachineError(err error, file string) error {
	var issue *apperr.Error
	if errors.As(err, &issue) {
		copy := *issue
		copy.Message = strings.NewReplacer(brand.TeamFile, file, brand.LocalFile, file).Replace(issue.Message)
		return &copy
	}
	return err
}

// Sync reconciles only this worktree and preserves edited checkouts.
func (s *ProjectService) Sync(ctx context.Context, out Output) (ProjectSyncResult, error) {
	return s.SyncWithForce(ctx, false, out)
}

// SyncWithForce runs the same action for the CLI, which can explicitly replace edited checkouts.
func (s *ProjectService) SyncWithForce(ctx context.Context, force bool, out Output) (ProjectSyncResult, error) {
	m, err := s.load()
	if err != nil {
		return projectFailure(err)
	}
	p := m.Project(s.wt.Key)
	result, err := SyncProject(ctx, s.git, s.wt, filepath.Dir(s.file), m, p, force)
	if err != nil {
		if _, writeErr := fmt.Fprintln(out.Err, err); writeErr != nil {
			result.GeneralErrors = append(result.GeneralErrors, writeErr)
			return result, errors.Join(err, writeErr)
		}
		if ctx.Err() != nil {
			return result, ctx.Err()
		}
		return result, apperr.Exit(apperr.ExitFailed)
	}
	agents := strings.Join(m.Agents, listSep)
	if len(m.Agents) == 0 {
		agents = "none"
	}
	_, err = fmt.Fprintf(out.Out, "synced %s: %d skill(s) for %s\n", s.wt.Root, len(p.Skills), agents)
	if err != nil {
		return projectFailure(err)
	}
	if err := ctx.Err(); err != nil {
		return projectFailure(err)
	}
	return result, nil
}
