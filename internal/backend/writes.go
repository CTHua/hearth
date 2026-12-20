package backend

import (
	"context"
	"errors"

	"github.com/CTHua/hearth/internal/apperr"
	"github.com/CTHua/hearth/internal/config"
	"github.com/CTHua/hearth/internal/core"
)

func openHome(path string) (*core.Service, error) {
	root, err := findRoot(path, true)
	if err != nil {
		return nil, err
	}
	return homeService(root)
}

func openProject(ctx context.Context, path string) (*core.ProjectService, error) {
	if err := outsideHome(path); err != nil {
		return nil, err
	}
	return projectService(ctx, path, true)
}

// outsideHome rejects a path inside a Home Repo, where project actions do not apply.
func outsideHome(path string) error {
	_, err := findRoot(path, true)
	if err == nil {
		return apperr.New(apperr.Usage, "choose a personal project outside a Home Repo")
	}
	var outside *config.NoRootError
	if !errors.As(err, &outside) {
		return err
	}
	return nil
}

func (b *Backend) writeHome(ctx context.Context, path string, change func(*core.Service) error) Result[FolderSnapshot] {
	if err := b.lockWrite(); err != nil {
		return Reply(FolderSnapshot{}, err)
	}
	defer b.unlockWrite()
	s, err := openHome(path)
	if err == nil {
		err = change(s)
	}
	if err != nil {
		return Reply(FolderSnapshot{}, err)
	}
	return afterWrite(readFolder(ctx, path, true))
}

func (b *Backend) writeProject(ctx context.Context, path string, change func(*core.ProjectService) error) Result[FolderSnapshot] {
	if err := b.lockWrite(); err != nil {
		return Reply(FolderSnapshot{}, err)
	}
	defer b.unlockWrite()
	s, err := openProject(ctx, path)
	if err == nil {
		err = change(s)
	}
	if err != nil {
		return Reply(FolderSnapshot{}, err)
	}
	return afterWrite(readFolder(ctx, path, true))
}

func (b *Backend) writeMachine(ctx context.Context, change func(*core.MachineService) error) Result[MachineSnapshot] {
	if err := b.lockWrite(); err != nil {
		return Reply(MachineSnapshot{}, err)
	}
	defer b.unlockWrite()
	s, err := machineService()
	if err == nil {
		err = change(s)
	}
	if err != nil {
		return Reply(MachineSnapshot{}, err)
	}
	return afterWrite(Reply(readMachine(ctx)))
}

type selectionChange func([]string) ([]string, error)

func selectNames(names []string, on bool, enable, disable selectionChange) error {
	change := disable
	if on {
		change = enable
	}
	_, err := change(names)
	return err
}

type skillAdder interface {
	AddSkill(context.Context, core.AddSkillParams) (core.AddSkillResult, error)
}

func addSkill(ctx context.Context, s skillAdder, form SkillForm) error {
	p, err := form.params()
	if err != nil {
		return err
	}
	_, err = s.AddSkill(ctx, p)
	return err
}

func (b *Backend) SetProtocol(ctx context.Context, path string, protocol string) Result[FolderSnapshot] {
	return b.writeHome(ctx, path, func(s *core.Service) error {
		return s.SetProtocol(protocol)
	})
}

func (b *Backend) SetAgent(ctx context.Context, path string, name string, on bool) Result[FolderSnapshot] {
	return b.writeHome(ctx, path, func(s *core.Service) error {
		return s.SetAgent(name, on)
	})
}

func (b *Backend) SetRepoChoice(ctx context.Context, path string, name string, on bool) Result[FolderSnapshot] {
	return b.SetRepoChoices(ctx, path, []string{name}, on)
}

// SetRepoChoices turns several repos on or off with one write. An empty list
// is refused: without a repos key, core would save today's repo names and
// a repo the team adds later would stop being chosen.
func (b *Backend) SetRepoChoices(ctx context.Context, path string, names []string, on bool) Result[FolderSnapshot] {
	return b.writeHome(ctx, path, func(s *core.Service) error {
		if len(names) == 0 {
			return apperr.New(apperr.Usage, msgNoRepoNames)
		}
		return selectNames(names, on, s.EnableRepos, s.DisableRepos)
	})
}

func (b *Backend) SetSkills(ctx context.Context, path string, names []string, on bool) Result[FolderSnapshot] {
	return b.writeHome(ctx, path, func(s *core.Service) error {
		return selectNames(names, on, s.EnableSkills, s.DisableSkills)
	})
}

func (b *Backend) SetMCP(ctx context.Context, path string, name string, on bool) Result[FolderSnapshot] {
	return b.writeHome(ctx, path, func(s *core.Service) error {
		return selectNames([]string{name}, on, s.EnableMCP, s.DisableMCP)
	})
}

func (b *Backend) SetSubagent(ctx context.Context, path string, name string, on bool) Result[FolderSnapshot] {
	return b.writeHome(ctx, path, func(s *core.Service) error {
		return selectNames([]string{name}, on, s.EnableSubagents, s.DisableSubagents)
	})
}

func (b *Backend) AddRepo(ctx context.Context, path string, form RepoForm) Result[FolderSnapshot] {
	return b.writeHome(ctx, path, func(s *core.Service) error {
		p, err := form.params()
		if err != nil {
			return err
		}
		_, err = s.AddRepo(ctx, p)
		return err
	})
}

func (b *Backend) RemoveRepo(ctx context.Context, path string, name string) Result[FolderSnapshot] {
	return b.writeHome(ctx, path, func(s *core.Service) error {
		_, err := s.RemoveRepo(name)
		return err
	})
}

func (b *Backend) DescribeRepo(ctx context.Context, path string, name, description string) Result[FolderSnapshot] {
	return b.writeHome(ctx, path, func(s *core.Service) error {
		_, err := s.DescribeRepo(name, description)
		return err
	})
}

func (b *Backend) AddSkill(ctx context.Context, path string, form SkillForm) Result[FolderSnapshot] {
	return b.writeHome(ctx, path, func(s *core.Service) error {
		return addSkill(ctx, s, form)
	})
}

func (b *Backend) RemoveSkill(ctx context.Context, path string, name string) Result[FolderSnapshot] {
	return b.writeHome(ctx, path, func(s *core.Service) error {
		_, err := s.RemoveSkill(name)
		return err
	})
}

func (b *Backend) UpdateSkill(ctx context.Context, path string, name, commit string) Result[FolderSnapshot] {
	return b.writeHome(ctx, path, func(s *core.Service) error {
		_, err := s.UpdateSkill(ctx, name, optional(commit))
		return err
	})
}

func (b *Backend) AddMCP(ctx context.Context, path string, form MCPForm) Result[FolderSnapshot] {
	return b.writeHome(ctx, path, func(s *core.Service) error {
		server, err := form.server()
		if err != nil {
			return err
		}
		return s.AddMCP(server)
	})
}

func (b *Backend) RemoveMCP(ctx context.Context, path string, name string) Result[FolderSnapshot] {
	return b.writeHome(ctx, path, func(s *core.Service) error {
		_, err := s.RemoveMCP(name)
		return err
	})
}

func (b *Backend) SetProjectSkills(ctx context.Context, path string, names []string, on bool) Result[FolderSnapshot] {
	return b.writeProject(ctx, path, func(s *core.ProjectService) error {
		return selectNames(names, on, s.EnableSkills, s.DisableSkills)
	})
}

func (b *Backend) PinProjectSkill(ctx context.Context, path string, name, commit string) Result[FolderSnapshot] {
	return b.writeProject(ctx, path, func(s *core.ProjectService) error {
		return s.Pin(name, commit)
	})
}

func (b *Backend) UnpinProjectSkill(ctx context.Context, path string, name string) Result[FolderSnapshot] {
	return b.writeProject(ctx, path, func(s *core.ProjectService) error {
		return s.Unpin(name)
	})
}

func (b *Backend) AddCatalogSkill(ctx context.Context, form SkillForm) Result[MachineSnapshot] {
	return b.writeMachine(ctx, func(s *core.MachineService) error {
		return addSkill(ctx, s, form)
	})
}

func (b *Backend) UpdateCatalogSkill(ctx context.Context, name, commit string) Result[MachineSnapshot] {
	return b.writeMachine(ctx, func(s *core.MachineService) error {
		_, err := s.UpdateSkill(ctx, name, optional(commit))
		return err
	})
}

func (b *Backend) RemoveCatalogSkill(ctx context.Context, name string) Result[MachineSnapshot] {
	return b.writeMachine(ctx, func(s *core.MachineService) error {
		_, err := s.RemoveSkill(name)
		return err
	})
}

func (b *Backend) RemoveProject(ctx context.Context, path string) Result[MachineSnapshot] {
	return b.writeMachine(ctx, func(s *core.MachineService) error {
		if path == "" {
			return apperr.New(apperr.Usage, "choose a registered project")
		}
		_, err := s.RemoveProject(ctx, "", &path)
		return err
	})
}
