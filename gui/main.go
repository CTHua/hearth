package main

import (
	"context"
	"embed"
	"log"

	"github.com/CTHua/hearth/gui/backend"
	"github.com/CTHua/hearth/internal/brand"
	"github.com/wailsapp/wails/v3/pkg/application"
)

// The frontend build is embedded into the binary. `wails3 task prepare`
// creates a placeholder so a fresh checkout still compiles.
//
//go:embed all:frontend/dist
var assets embed.FS

type DesktopService struct {
	backend *backend.Backend
}

func (s *DesktopService) PickFolder() backend.Result[string] {
	dialog := application.Get().Dialog.OpenFileWithOptions(&application.OpenFileDialogOptions{
		CanChooseDirectories: true,
		Title:                "Open folder",
	})
	return backend.Reply(dialog.PromptForSingleSelection())
}

func (s *DesktopService) OpenFolder(ctx context.Context, path string) backend.Result[backend.FolderSnapshot] {
	return s.backend.OpenFolder(ctx, path)
}

func (s *DesktopService) ReadFolder(ctx context.Context, path string) backend.Result[backend.FolderSnapshot] {
	return s.backend.ReadFolder(ctx, path)
}

func (s *DesktopService) ListFolders(ctx context.Context) backend.Result[backend.FolderList] {
	return s.backend.ListFolders(ctx)
}

func (s *DesktopService) RemoveRecent(path string) backend.Result[bool] {
	return s.backend.RemoveRecent(path)
}

func (s *DesktopService) ReadMachine(ctx context.Context) backend.Result[backend.MachineSnapshot] {
	return s.backend.ReadMachine(ctx)
}

func (s *DesktopService) SetProtocol(ctx context.Context, path string, protocol string) backend.Result[backend.FolderSnapshot] {
	return s.backend.SetProtocol(ctx, path, protocol)
}

func (s *DesktopService) SetAgent(ctx context.Context, path string, name string, on bool) backend.Result[backend.FolderSnapshot] {
	return s.backend.SetAgent(ctx, path, name, on)
}

func (s *DesktopService) SetRepoChoice(ctx context.Context, path string, name string, on bool) backend.Result[backend.FolderSnapshot] {
	return s.backend.SetRepoChoice(ctx, path, name, on)
}

func (s *DesktopService) SetSkills(ctx context.Context, path string, names []string, on bool) backend.Result[backend.FolderSnapshot] {
	return s.backend.SetSkills(ctx, path, names, on)
}

func (s *DesktopService) SetMCP(ctx context.Context, path string, name string, on bool) backend.Result[backend.FolderSnapshot] {
	return s.backend.SetMCP(ctx, path, name, on)
}

func (s *DesktopService) SetSubagent(ctx context.Context, path string, name string, on bool) backend.Result[backend.FolderSnapshot] {
	return s.backend.SetSubagent(ctx, path, name, on)
}

func (s *DesktopService) AddRepo(ctx context.Context, path string, form backend.RepoForm) backend.Result[backend.FolderSnapshot] {
	return s.backend.AddRepo(ctx, path, form)
}

func (s *DesktopService) RemoveRepo(ctx context.Context, path string, name string) backend.Result[backend.FolderSnapshot] {
	return s.backend.RemoveRepo(ctx, path, name)
}

func (s *DesktopService) DescribeRepo(ctx context.Context, path string, name, description string) backend.Result[backend.FolderSnapshot] {
	return s.backend.DescribeRepo(ctx, path, name, description)
}

func (s *DesktopService) AddSkill(ctx context.Context, path string, form backend.SkillForm) backend.Result[backend.FolderSnapshot] {
	return s.backend.AddSkill(ctx, path, form)
}

func (s *DesktopService) RemoveSkill(ctx context.Context, path string, name string) backend.Result[backend.FolderSnapshot] {
	return s.backend.RemoveSkill(ctx, path, name)
}

func (s *DesktopService) UpdateSkill(ctx context.Context, path string, name, commit string) backend.Result[backend.FolderSnapshot] {
	return s.backend.UpdateSkill(ctx, path, name, commit)
}

func (s *DesktopService) AddMCP(ctx context.Context, path string, form backend.MCPForm) backend.Result[backend.FolderSnapshot] {
	return s.backend.AddMCP(ctx, path, form)
}

func (s *DesktopService) RemoveMCP(ctx context.Context, path string, name string) backend.Result[backend.FolderSnapshot] {
	return s.backend.RemoveMCP(ctx, path, name)
}

func (s *DesktopService) SetProjectSkills(ctx context.Context, path string, names []string, on bool) backend.Result[backend.FolderSnapshot] {
	return s.backend.SetProjectSkills(ctx, path, names, on)
}

func (s *DesktopService) PinProjectSkill(ctx context.Context, path string, name, commit string) backend.Result[backend.FolderSnapshot] {
	return s.backend.PinProjectSkill(ctx, path, name, commit)
}

func (s *DesktopService) UnpinProjectSkill(ctx context.Context, path string, name string) backend.Result[backend.FolderSnapshot] {
	return s.backend.UnpinProjectSkill(ctx, path, name)
}

func (s *DesktopService) AddCatalogSkill(ctx context.Context, form backend.SkillForm) backend.Result[backend.MachineSnapshot] {
	return s.backend.AddCatalogSkill(ctx, form)
}

func (s *DesktopService) UpdateCatalogSkill(ctx context.Context, name, commit string) backend.Result[backend.MachineSnapshot] {
	return s.backend.UpdateCatalogSkill(ctx, name, commit)
}

func (s *DesktopService) RemoveCatalogSkill(ctx context.Context, name string) backend.Result[backend.MachineSnapshot] {
	return s.backend.RemoveCatalogSkill(ctx, name)
}

func (s *DesktopService) RemoveProject(ctx context.Context, path string) backend.Result[backend.MachineSnapshot] {
	return s.backend.RemoveProject(ctx, path)
}

func (s *DesktopService) SyncHome(ctx context.Context, path string, force bool) backend.SyncResult {
	return s.backend.SyncHome(ctx, path, force)
}

func (s *DesktopService) SyncProject(ctx context.Context, path string, force bool) backend.SyncResult {
	return s.backend.SyncProject(ctx, path, force)
}

func (s *DesktopService) Upgrade(ctx context.Context, path string, expected []backend.UpgradeChange) backend.Result[backend.UpgradeResult] {
	return s.backend.Upgrade(ctx, path, expected)
}

func main() {
	data, err := backend.New("")
	if err != nil {
		log.Fatal(err)
	}
	app := application.New(application.Options{
		Name:     brand.Name,
		Services: []application.Service{application.NewService(&DesktopService{backend: data})},
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(assets),
		},
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: true,
		},
	})

	app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:  brand.Name,
		Width:  1100,
		Height: 720,
		URL:    "/",
	})

	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}
