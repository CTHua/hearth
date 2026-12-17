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
	"github.com/CTHua/hearth/internal/dirlock"
	"github.com/CTHua/hearth/internal/gitx"
)

// ProjectActions operates on the current worktree and its shared project selection.
type ProjectActions interface {
	Project() ProjectInfo
	ListSkills(ctx context.Context) ([]ProjectSkillRow, error)
	EnableSkills(names []string) ([]string, error)
	DisableSkills(names []string) ([]string, error)
	Pin(name, commit string) error
	Unpin(name string) error
	SyncWithForce(ctx context.Context, force bool, out Output) (ProjectSyncResult, error)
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
	s := NewProjectToRead(g, wt, file)
	if _, err := loadMachine(s.file); err != nil {
		// A writer may hold the personal file mid-change; say so instead.
		if busy := dirlock.Busy(filepath.Dir(s.file)); busy != nil {
			return nil, busy
		}
		return nil, err
	}
	return s, nil
}

// NewProjectToRead defers loading the personal file to the action, without
// probing the writer lock even if the file cannot be read.
func NewProjectToRead(g *gitx.Git, wt gitx.Worktree, file string) *ProjectService {
	return &ProjectService{git: g, wt: wt, file: file}
}

// Project returns the effective agents from the current personal file.
func (s *ProjectService) Project() ProjectInfo {
	m, err := loadMachine(s.file)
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
	return withLockedMachine(s.file, func(m *config.Machine) ([]string, error) {
		return s.selectSkills(m, names, enable)
	})
}

func (s *ProjectService) selectSkills(m *config.Machine, names []string, enable bool) ([]string, error) {
	p := m.Project(s.wt.Key)
	service := machineSkills(m, p)
	op := "disable"
	change := service.disableSkills
	if enable {
		op = "enable"
		change = service.enableSkills
	}
	if len(names) == 0 {
		return nil, apperr.New(apperr.Usage, "%s takes at least one name", op)
	}
	if containsFold(names, brand.BuiltinSkill) {
		return nil, apperr.New(apperr.Usage, "%s is built-in and cannot be toggled", brand.BuiltinSkill)
	}
	changed, err := change(names)
	if err != nil {
		return nil, machineError(err, s.file)
	}
	// A non-nil result distinguishes an accepted no-op from a rejected
	// selection, even if saving it fails after validation.
	if changed == nil {
		changed = []string{}
	}
	p.Skills = service.home.Personal.Skills
	updateProject(m, p, true)
	return changed, m.Save(s.file)
}

// machineError names the personal file in a diagnostic from a shared catalog action.
func machineError(err error, file string) error {
	var issue *apperr.Error
	if errors.As(err, &issue) {
		copy := *issue
		copy.Message = strings.NewReplacer(brand.TeamFile, file, brand.LocalFile, file).Replace(issue.Message)
		return &copy
	}
	return err
}

// Pin saves an entry override, registering this project if needed.
func (s *ProjectService) Pin(name, commit string) error {
	return s.changePin(name, &commit)
}

// Unpin restores the catalog default for an entry.
func (s *ProjectService) Unpin(name string) error {
	return s.changePin(name, nil)
}

func (s *ProjectService) changePin(name string, commit *string) error {
	return runMachineWrite(s.file, func(m *config.Machine) error {
		if err := setProjectPin(m, m.Project(s.wt.Key), name, commit); err != nil {
			return err
		}
		return m.Save(s.file)
	})
}

// Sync reconciles only this worktree and preserves edited checkouts.
func (s *ProjectService) Sync(ctx context.Context, out Output) (ProjectSyncResult, error) {
	return s.SyncWithForce(ctx, false, out)
}

// SyncWithForce runs the same action for the CLI, which can explicitly replace edited checkouts.
func (s *ProjectService) SyncWithForce(ctx context.Context, force bool, out Output) (ProjectSyncResult, error) {
	result, err := withLockedMachine(s.file, func(m *config.Machine) (ProjectSyncResult, error) {
		return s.sync(ctx, *m, force, out)
	})
	if err != nil && len(result.GeneralErrors) == 0 && len(result.SkillErrors) == 0 {
		return projectFailure(err)
	}
	return result, err
}

func (s *ProjectService) sync(ctx context.Context, m config.Machine, force bool, out Output) (ProjectSyncResult, error) {
	p, registered := m.LookupProject(s.wt.Key)
	result, err := syncProject(ctx, s.git, s.wt, filepath.Dir(s.file), m, p, registered, force)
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
