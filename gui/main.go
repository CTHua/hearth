package main

import (
	"context"
	"embed"
	"log"
	"sync/atomic"

	"github.com/CTHua/hearth/internal/backend"
	"github.com/CTHua/hearth/internal/brand"
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

// The frontend build is embedded into the binary. `wails3 task prepare`
// creates a placeholder so a fresh checkout still compiles.
//
//go:embed all:frontend/dist
var assets embed.FS

func init() {
	application.RegisterEvent[backend.JobLine](backend.EventJobLine)
	application.RegisterEvent[backend.JobResult](backend.EventJobDone)
	application.RegisterEvent[application.Void](backend.EventCloseRequested)
}

type DesktopService struct {
	backend *backend.Backend
	closing atomic.Bool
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

func (s *DesktopService) SetRepoChoices(ctx context.Context, path string, names []string, on bool) backend.Result[backend.FolderSnapshot] {
	return s.backend.SetRepoChoices(ctx, path, names, on)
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

func (s *DesktopService) StartClone(path string) backend.Result[backend.JobStarted] {
	return s.backend.StartClone(path)
}

func (s *DesktopService) StartFixRemote(path, name string) backend.Result[backend.JobStarted] {
	return s.backend.StartFixRemote(path, name)
}

func (s *DesktopService) StartDetectProtocol(path string) backend.Result[backend.JobStarted] {
	return s.backend.StartDetectProtocol(path)
}

func (s *DesktopService) StartSyncHome(path string, confirmed []backend.ForceTarget) backend.Result[backend.JobStarted] {
	return s.backend.StartSyncHome(path, confirmed)
}

func (s *DesktopService) StartSyncProject(path string, confirmed []backend.ForceTarget) backend.Result[backend.JobStarted] {
	return s.backend.StartSyncProject(path, confirmed)
}

func (s *DesktopService) StartSyncAll(confirmed []backend.ForceTarget) backend.Result[backend.JobStarted] {
	return s.backend.StartSyncAll(confirmed)
}

func (s *DesktopService) StartPrune(expected []backend.PruneCandidate) backend.Result[backend.JobStarted] {
	return s.backend.StartPrune(expected)
}

func (s *DesktopService) PrunePreview(ctx context.Context) backend.Result[backend.PrunePlan] {
	return s.backend.PrunePreview(ctx)
}

func (s *DesktopService) PreviewSyncHome(ctx context.Context, path string) backend.Result[backend.SyncPreview] {
	return s.backend.PreviewSyncHome(ctx, path)
}

func (s *DesktopService) PreviewSyncProject(ctx context.Context, path string) backend.Result[backend.SyncPreview] {
	return s.backend.PreviewSyncProject(ctx, path)
}

func (s *DesktopService) JobState() backend.JobState {
	return s.backend.JobState()
}

func (s *DesktopService) CancelJob(id uint64) bool {
	return s.backend.CancelJob(id)
}

func (s *DesktopService) CloseWindow() {
	s.closing.Store(true)
	application.Get().Quit()
}

func (s *DesktopService) Upgrade(ctx context.Context, path string, expected []backend.UpgradeChange) backend.Result[backend.UpgradeResult] {
	return s.backend.Upgrade(ctx, path, expected)
}

func main() {
	data, err := backend.New("")
	if err != nil {
		log.Fatal(err)
	}
	service := &DesktopService{backend: data}
	app := application.New(application.Options{
		Name:       brand.Name,
		OnShutdown: data.Shutdown,
		Services:   []application.Service{application.NewService(service)},
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(assets),
		},
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: true,
		},
	})

	data.SetEmitter(func(name string, payload any) {
		app.Event.Emit(name, payload)
	})
	window := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:     brand.Name,
		Width:     1280,
		Height:    780,
		MinWidth:  780,
		MinHeight: 540,
		URL:       "/",
		// The frontend draws the title bar; the traffic lights stay over its
		// left end (see TitleBar.tsx).
		Mac: application.MacWindow{
			TitleBar: application.MacTitleBarHiddenInset,
		},
	})

	// Native application Quit (or Ctrl+C in the dev terminal) stays available
	// if the webview never handles the close request.
	window.RegisterHook(events.Common.WindowClosing, func(event *application.WindowEvent) {
		if service.closing.Load() {
			return
		}
		event.Cancel()
		app.Event.Emit(backend.EventCloseRequested)
	})

	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}
