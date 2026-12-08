package core

import (
	"context"
	"os"
	"path/filepath"

	"github.com/CTHua/hearth/internal/apperr"
	"github.com/CTHua/hearth/internal/config"
	"github.com/CTHua/hearth/internal/dirlock"
	"github.com/CTHua/hearth/internal/giturl"
	"github.com/CTHua/hearth/internal/gitx"
	"github.com/CTHua/hearth/internal/skill"
)

// MachineActions manages the personal catalog, registered projects and shared store.
// None of the actions requires the caller to open a project first.
type MachineActions interface {
	AddSkill(ctx context.Context, params AddSkillParams) (AddSkillResult, error)
	UpdateSkill(ctx context.Context, name string, commit *string) (UpdateSkillResult, error)
	RemoveSkill(name string) ([]string, error)
	ListSkills(ctx context.Context, dir string) ([]CatalogSkillRow, error)
	ListProjects() ([]config.Project, error)
	RemoveProject(ctx context.Context, dir string, path *string) (string, error)
	ListStore(ctx context.Context) ([]StoreRow, error)
	PruneStore(ctx context.Context, dryRun bool, out Output) error
	SyncAllProjects(ctx context.Context, force bool, out Output) error
}

var _ MachineActions = (*MachineService)(nil)

// MachineService loads one machine-wide config file for each action.
type MachineService struct {
	file string
}

// NewMachine opens actions for file without requiring git or creating the directory.
func NewMachine(file string) *MachineService {
	return &MachineService{file: file}
}

func loadMachine(file string) (config.Machine, error) {
	m, err := config.LoadMachine(file)
	if err != nil {
		return m, apperr.New(apperr.Config, "%s: %v", file, err)
	}
	return m, nil
}

// withLockedMachine covers the entire action, including generated files and checkouts.
func withLockedMachine[T any](file string, action func(*config.Machine) (T, error)) (T, error) {
	const personalDirMode = 0o700
	dir := filepath.Dir(file)
	var zero T
	if err := os.MkdirAll(dir, personalDirMode); err != nil {
		return zero, apperr.New(apperr.Config, "%s: %v", file, err)
	}
	return dirlock.With(dir, func() (T, error) {
		m, err := loadMachine(file)
		if err != nil {
			return zero, err
		}
		return action(&m)
	})
}

func runMachineWrite(file string, action func(*config.Machine) error) error {
	_, err := withLockedMachine(file, func(m *config.Machine) (struct{}, error) {
		return struct{}{}, action(m)
	})
	return err
}

// AddSkill adds a personal catalog entry or extends an existing group.
func (s *MachineService) AddSkill(ctx context.Context, params AddSkillParams) (AddSkillResult, error) {
	return withLockedMachine(s.file, func(m *config.Machine) (AddSkillResult, error) {
		if _, err := giturl.StoreKey(params.URL); err != nil {
			return AddSkillResult{}, apperr.New(apperr.Usage, "%v", err)
		}
		result, err := machineSkills(m, config.Project{}).addSkill(ctx, params)
		if err != nil {
			return result, machineError(err, s.file)
		}
		return result, m.Save(s.file)
	})
}

// UpdateSkill changes the catalog pin without affecting project overrides.
func (s *MachineService) UpdateSkill(ctx context.Context, name string, commit *string) (UpdateSkillResult, error) {
	return withLockedMachine(s.file, func(m *config.Machine) (UpdateSkillResult, error) {
		result, err := machineSkills(m, config.Project{}).updateSkill(ctx, name, commit)
		if err != nil {
			return UpdateSkillResult{}, machineError(err, s.file)
		}
		if result.Unchanged {
			return result, nil
		}
		return result, m.Save(s.file)
	})
}

// RemoveSkill removes an entry or member and returns affected project paths.
func (s *MachineService) RemoveSkill(name string) ([]string, error) {
	return withLockedMachine(s.file, func(m *config.Machine) ([]string, error) {
		affected, err := machineSkills(m, config.Project{}).removeProjectSkill(name)
		if err != nil {
			return nil, machineError(err, s.file)
		}
		// An empty slice distinguishes an accepted removal from a rejected one.
		if affected == nil {
			affected = []string{}
		}
		return affected, m.Save(s.file)
	})
}

// CatalogSkillRow gives a catalog member's effective pin and selection without inspecting its checkout.
type CatalogSkillRow struct {
	Name    string
	Group   string
	Commit  string
	Enabled bool
}

// ListSkills lists the catalog with the choices and effective pins for dir.
// Outside a personal worktree it lists catalog defaults.
func (s *MachineService) ListSkills(ctx context.Context, dir string) ([]CatalogSkillRow, error) {
	git, err := gitx.New(ctx)
	if err != nil {
		return nil, err
	}
	wt, projectErr := git.Project(ctx, dir)
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	m, err := loadMachine(s.file)
	if err != nil {
		return nil, err
	}
	// Listing is available even when Git cannot inspect this worktree. Use
	// its registration if Git resolved the key before the lookup failed.
	var p config.Project
	if projectErr == nil || wt.Key != "" {
		p = m.Project(wt.Key)
	}
	chosen := chosenSkills(p)
	var rows []CatalogSkillRow
	for _, item := range skill.ExternalCatalog(m.Skills).Items() {
		commit, _ := effectivePin(item.Skill, p)
		rows = append(rows, CatalogSkillRow{
			Name: item.Name, Group: item.Group, Commit: commit, Enabled: chosen[item.Name],
		})
	}
	return rows, nil
}

// ListProjects lists registrations in file order without starting git.
func (s *MachineService) ListProjects() ([]config.Project, error) {
	m, err := loadMachine(s.file)
	if err != nil {
		return nil, err
	}
	return m.Projects, nil
}

// RemoveProject cleans the registered worktrees, unregisters the project and
// returns the path used in the removal. A nil path selects the current project.
func (s *MachineService) RemoveProject(ctx context.Context, dir string, path *string) (string, error) {
	return withLockedMachine(s.file, func(m *config.Machine) (string, error) {
		git, err := gitx.New(ctx)
		if err != nil {
			return "", err
		}
		key, err := projectKey(ctx, git, dir, path)
		if err != nil {
			return "", err
		}
		if err := removeProject(ctx, git, filepath.Dir(s.file), m, key); err != nil {
			return "", err
		}
		return key, m.Save(s.file)
	})
}

func projectKey(ctx context.Context, git *gitx.Git, dir string, path *string) (string, error) {
	if path == nil {
		wt, err := git.Project(ctx, dir)
		return wt.Key, err
	}
	if filepath.IsAbs(*path) {
		return *path, nil
	}
	// Preserve ".." until the project lookup resolves preceding symlinks.
	if !filepath.IsAbs(dir) {
		cwd, err := os.Getwd()
		if err != nil {
			return "", err
		}
		dir = cwd + string(filepath.Separator) + dir
	}
	return dir + string(filepath.Separator) + *path, nil
}

// ListStore reports installed versions and the projects that retain them.
func (s *MachineService) ListStore(ctx context.Context) ([]StoreRow, error) {
	m, err := loadMachine(s.file)
	if err != nil {
		return nil, err
	}
	git, err := gitx.New(ctx)
	if err != nil {
		return nil, err
	}
	return listStore(ctx, git, filepath.Dir(s.file), m)
}

// PruneStore removes unused versions, or lists candidates without locking on a dry run.
func (s *MachineService) PruneStore(ctx context.Context, dryRun bool, out Output) error {
	prune := func(m *config.Machine) error {
		git, err := gitx.New(ctx)
		if err != nil {
			return err
		}
		return pruneStore(ctx, git, filepath.Dir(s.file), *m, dryRun, out)
	}
	if dryRun {
		m, err := loadMachine(s.file)
		if err != nil {
			return err
		}
		return prune(&m)
	}
	return runMachineWrite(s.file, prune)
}

// SyncAllProjects reconciles all registered worktrees under one directory lock.
func (s *MachineService) SyncAllProjects(ctx context.Context, force bool, out Output) error {
	return runMachineWrite(s.file, func(m *config.Machine) error {
		git, err := gitx.New(ctx)
		if err != nil {
			return err
		}
		return syncAllProjects(ctx, git, filepath.Dir(s.file), *m, force, out)
	})
}
