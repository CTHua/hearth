package main

import (
	"context"
	"embed"
	"log"
	"sync/atomic"

	"github.com/CTHua/hearth/gui/remote"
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
	application.RegisterEvent[remote.State](remote.EventHostState)
	application.RegisterEvent[remote.JobLine](backend.EventJobLine)
	application.RegisterEvent[remote.JobDone](backend.EventJobDone)
	application.RegisterEvent[application.Void](backend.EventCloseRequested)
}

type DesktopService struct {
	backend *backend.Backend
	hosts   *remote.Manager
	closing atomic.Bool
}

func NewDesktopService(data *backend.Backend, emit func(string, any)) (*DesktopService, func()) {
	hosts := remote.New(data, emit)
	return &DesktopService{backend: data, hosts: hosts}, hosts.Shutdown
}

func (s *DesktopService) ListHosts() backend.Result[[]remote.Host] {
	return backend.Reply(remote.ListHosts())
}

func (s *DesktopService) SaveHost(host remote.Host) backend.Result[[]remote.Host] {
	return backend.Reply(s.hosts.Save(host))
}

func (s *DesktopService) DeleteHost(target string) backend.Result[[]remote.Host] {
	return backend.Reply(s.hosts.Delete(target))
}

func (s *DesktopService) SuggestHosts() backend.Result[[]string] {
	return backend.Reply(remote.Suggestions())
}

func (s *DesktopService) SwitchHost(ctx context.Context, target string) backend.Result[remote.State] {
	return backend.Reply(s.hosts.Switch(ctx, target))
}

func (s *DesktopService) Reconnect(ctx context.Context) backend.Result[remote.State] {
	return backend.Reply(s.hosts.Reconnect(ctx))
}

func (s *DesktopService) HostState() backend.Result[remote.State] {
	return backend.Reply(s.hosts.State(), nil)
}

func (s *DesktopService) PickFolder() backend.Result[string] {
	return remote.Call(context.Background(), s.hosts, "PickFolder", pickFolder)
}

func pickFolder() backend.Result[string] {
	dialog := application.Get().Dialog.OpenFileWithOptions(&application.OpenFileDialogOptions{
		CanChooseDirectories: true,
		Title:                "Open folder",
	})
	return backend.Reply(dialog.PromptForSingleSelection())
}

func (s *DesktopService) OpenFolder(ctx context.Context, path string) backend.Result[backend.FolderSnapshot] {
	return remote.Call(ctx, s.hosts, "OpenFolder", func() backend.Result[backend.FolderSnapshot] {
		return s.backend.OpenFolder(ctx, path)
	}, path)
}

func (s *DesktopService) ReadFolder(ctx context.Context, path string) backend.Result[backend.FolderSnapshot] {
	return remote.Call(ctx, s.hosts, "ReadFolder", func() backend.Result[backend.FolderSnapshot] {
		return s.backend.ReadFolder(ctx, path)
	}, path)
}

func (s *DesktopService) ListFolders(ctx context.Context) backend.Result[backend.FolderList] {
	return remote.Call(ctx, s.hosts, "ListFolders", func() backend.Result[backend.FolderList] {
		return s.backend.ListFolders(ctx)
	})
}

func (s *DesktopService) RemoveRecent(path string) backend.Result[bool] {
	return remote.Call(context.Background(), s.hosts, "RemoveRecent", func() backend.Result[bool] {
		return s.backend.RemoveRecent(path)
	}, path)
}

func (s *DesktopService) ReadMachine(ctx context.Context) backend.Result[backend.MachineSnapshot] {
	return remote.Call(ctx, s.hosts, "ReadMachine", func() backend.Result[backend.MachineSnapshot] {
		return s.backend.ReadMachine(ctx)
	})
}

func (s *DesktopService) SetProtocol(ctx context.Context, path string, protocol string) backend.Result[backend.FolderSnapshot] {
	return remote.Call(ctx, s.hosts, "SetProtocol", func() backend.Result[backend.FolderSnapshot] {
		return s.backend.SetProtocol(ctx, path, protocol)
	}, path, protocol)
}

func (s *DesktopService) SetAgent(ctx context.Context, path string, name string, on bool) backend.Result[backend.FolderSnapshot] {
	return remote.Call(ctx, s.hosts, "SetAgent", func() backend.Result[backend.FolderSnapshot] {
		return s.backend.SetAgent(ctx, path, name, on)
	}, path, name, on)
}

func (s *DesktopService) SetRepoChoice(ctx context.Context, path string, name string, on bool) backend.Result[backend.FolderSnapshot] {
	return remote.Call(ctx, s.hosts, "SetRepoChoice", func() backend.Result[backend.FolderSnapshot] {
		return s.backend.SetRepoChoice(ctx, path, name, on)
	}, path, name, on)
}

func (s *DesktopService) SetRepoChoices(ctx context.Context, path string, names []string, on bool) backend.Result[backend.FolderSnapshot] {
	return remote.Call(ctx, s.hosts, "SetRepoChoices", func() backend.Result[backend.FolderSnapshot] {
		return s.backend.SetRepoChoices(ctx, path, names, on)
	}, path, names, on)
}

func (s *DesktopService) SetSkills(ctx context.Context, path string, names []string, on bool) backend.Result[backend.FolderSnapshot] {
	return remote.Call(ctx, s.hosts, "SetSkills", func() backend.Result[backend.FolderSnapshot] {
		return s.backend.SetSkills(ctx, path, names, on)
	}, path, names, on)
}

func (s *DesktopService) SetMCP(ctx context.Context, path string, name string, on bool) backend.Result[backend.FolderSnapshot] {
	return remote.Call(ctx, s.hosts, "SetMCP", func() backend.Result[backend.FolderSnapshot] {
		return s.backend.SetMCP(ctx, path, name, on)
	}, path, name, on)
}

func (s *DesktopService) SetSubagent(ctx context.Context, path string, name string, on bool) backend.Result[backend.FolderSnapshot] {
	return remote.Call(ctx, s.hosts, "SetSubagent", func() backend.Result[backend.FolderSnapshot] {
		return s.backend.SetSubagent(ctx, path, name, on)
	}, path, name, on)
}

func (s *DesktopService) AddRepo(ctx context.Context, path string, form backend.RepoForm) backend.Result[backend.FolderSnapshot] {
	return remote.Call(ctx, s.hosts, "AddRepo", func() backend.Result[backend.FolderSnapshot] {
		return s.backend.AddRepo(ctx, path, form)
	}, path, form)
}

func (s *DesktopService) RemoveRepo(ctx context.Context, path string, name string) backend.Result[backend.FolderSnapshot] {
	return remote.Call(ctx, s.hosts, "RemoveRepo", func() backend.Result[backend.FolderSnapshot] {
		return s.backend.RemoveRepo(ctx, path, name)
	}, path, name)
}

func (s *DesktopService) DescribeRepo(ctx context.Context, path string, name, description string) backend.Result[backend.FolderSnapshot] {
	return remote.Call(ctx, s.hosts, "DescribeRepo", func() backend.Result[backend.FolderSnapshot] {
		return s.backend.DescribeRepo(ctx, path, name, description)
	}, path, name, description)
}

func (s *DesktopService) AddSkill(ctx context.Context, path string, form backend.SkillForm) backend.Result[backend.FolderSnapshot] {
	return remote.Call(ctx, s.hosts, "AddSkill", func() backend.Result[backend.FolderSnapshot] {
		return s.backend.AddSkill(ctx, path, form)
	}, path, form)
}

func (s *DesktopService) RemoveSkill(ctx context.Context, path string, name string) backend.Result[backend.FolderSnapshot] {
	return remote.Call(ctx, s.hosts, "RemoveSkill", func() backend.Result[backend.FolderSnapshot] {
		return s.backend.RemoveSkill(ctx, path, name)
	}, path, name)
}

func (s *DesktopService) UpdateSkill(ctx context.Context, path string, name, commit string) backend.Result[backend.FolderSnapshot] {
	return remote.Call(ctx, s.hosts, "UpdateSkill", func() backend.Result[backend.FolderSnapshot] {
		return s.backend.UpdateSkill(ctx, path, name, commit)
	}, path, name, commit)
}

func (s *DesktopService) AddMCP(ctx context.Context, path string, form backend.MCPForm) backend.Result[backend.FolderSnapshot] {
	return remote.Call(ctx, s.hosts, "AddMCP", func() backend.Result[backend.FolderSnapshot] {
		return s.backend.AddMCP(ctx, path, form)
	}, path, form)
}

func (s *DesktopService) RemoveMCP(ctx context.Context, path string, name string) backend.Result[backend.FolderSnapshot] {
	return remote.Call(ctx, s.hosts, "RemoveMCP", func() backend.Result[backend.FolderSnapshot] {
		return s.backend.RemoveMCP(ctx, path, name)
	}, path, name)
}

func (s *DesktopService) SetProjectSkills(ctx context.Context, path string, names []string, on bool) backend.Result[backend.FolderSnapshot] {
	return remote.Call(ctx, s.hosts, "SetProjectSkills", func() backend.Result[backend.FolderSnapshot] {
		return s.backend.SetProjectSkills(ctx, path, names, on)
	}, path, names, on)
}

func (s *DesktopService) PinProjectSkill(ctx context.Context, path string, name, commit string) backend.Result[backend.FolderSnapshot] {
	return remote.Call(ctx, s.hosts, "PinProjectSkill", func() backend.Result[backend.FolderSnapshot] {
		return s.backend.PinProjectSkill(ctx, path, name, commit)
	}, path, name, commit)
}

func (s *DesktopService) UnpinProjectSkill(ctx context.Context, path string, name string) backend.Result[backend.FolderSnapshot] {
	return remote.Call(ctx, s.hosts, "UnpinProjectSkill", func() backend.Result[backend.FolderSnapshot] {
		return s.backend.UnpinProjectSkill(ctx, path, name)
	}, path, name)
}

func (s *DesktopService) AddCatalogSkill(ctx context.Context, form backend.SkillForm) backend.Result[backend.MachineSnapshot] {
	return remote.Call(ctx, s.hosts, "AddCatalogSkill", func() backend.Result[backend.MachineSnapshot] {
		return s.backend.AddCatalogSkill(ctx, form)
	}, form)
}

func (s *DesktopService) UpdateCatalogSkill(ctx context.Context, name, commit string) backend.Result[backend.MachineSnapshot] {
	return remote.Call(ctx, s.hosts, "UpdateCatalogSkill", func() backend.Result[backend.MachineSnapshot] {
		return s.backend.UpdateCatalogSkill(ctx, name, commit)
	}, name, commit)
}

func (s *DesktopService) RemoveCatalogSkill(ctx context.Context, name string) backend.Result[backend.MachineSnapshot] {
	return remote.Call(ctx, s.hosts, "RemoveCatalogSkill", func() backend.Result[backend.MachineSnapshot] {
		return s.backend.RemoveCatalogSkill(ctx, name)
	}, name)
}

func (s *DesktopService) RemoveProject(ctx context.Context, path string) backend.Result[backend.MachineSnapshot] {
	return remote.Call(ctx, s.hosts, "RemoveProject", func() backend.Result[backend.MachineSnapshot] {
		return s.backend.RemoveProject(ctx, path)
	}, path)
}

func (s *DesktopService) StartClone(path string) backend.Result[backend.JobStarted] {
	return remote.Call(context.Background(), s.hosts, "StartClone", func() backend.Result[backend.JobStarted] {
		return s.backend.StartClone(path)
	}, path)
}

func (s *DesktopService) StartFixRemote(path, name string) backend.Result[backend.JobStarted] {
	return remote.Call(context.Background(), s.hosts, "StartFixRemote", func() backend.Result[backend.JobStarted] {
		return s.backend.StartFixRemote(path, name)
	}, path, name)
}

func (s *DesktopService) StartDetectProtocol(path string) backend.Result[backend.JobStarted] {
	return remote.Call(context.Background(), s.hosts, "StartDetectProtocol", func() backend.Result[backend.JobStarted] {
		return s.backend.StartDetectProtocol(path)
	}, path)
}

func (s *DesktopService) StartSyncHome(path string, confirmed []backend.ForceTarget) backend.Result[backend.JobStarted] {
	return remote.Call(context.Background(), s.hosts, "StartSyncHome", func() backend.Result[backend.JobStarted] {
		return s.backend.StartSyncHome(path, confirmed)
	}, path, confirmed)
}

func (s *DesktopService) StartSyncProject(path string, confirmed []backend.ForceTarget) backend.Result[backend.JobStarted] {
	return remote.Call(context.Background(), s.hosts, "StartSyncProject", func() backend.Result[backend.JobStarted] {
		return s.backend.StartSyncProject(path, confirmed)
	}, path, confirmed)
}

func (s *DesktopService) StartSyncAll(confirmed []backend.ForceTarget) backend.Result[backend.JobStarted] {
	return remote.Call(context.Background(), s.hosts, "StartSyncAll", func() backend.Result[backend.JobStarted] {
		return s.backend.StartSyncAll(confirmed)
	}, confirmed)
}

func (s *DesktopService) StartPrune(expected []backend.PruneCandidate) backend.Result[backend.JobStarted] {
	return remote.Call(context.Background(), s.hosts, "StartPrune", func() backend.Result[backend.JobStarted] {
		return s.backend.StartPrune(expected)
	}, expected)
}

func (s *DesktopService) PrunePreview(ctx context.Context) backend.Result[backend.PrunePlan] {
	return remote.Call(ctx, s.hosts, "PrunePreview", func() backend.Result[backend.PrunePlan] {
		return s.backend.PrunePreview(ctx)
	})
}

func (s *DesktopService) PreviewSyncHome(ctx context.Context, path string) backend.Result[backend.SyncPreview] {
	return remote.Call(ctx, s.hosts, "PreviewSyncHome", func() backend.Result[backend.SyncPreview] {
		return s.backend.PreviewSyncHome(ctx, path)
	}, path)
}

func (s *DesktopService) PreviewSyncProject(ctx context.Context, path string) backend.Result[backend.SyncPreview] {
	return remote.Call(ctx, s.hosts, "PreviewSyncProject", func() backend.Result[backend.SyncPreview] {
		return s.backend.PreviewSyncProject(ctx, path)
	}, path)
}

func (s *DesktopService) JobState() backend.Result[backend.JobState] {
	return remote.Call(context.Background(), s.hosts, "JobState", func() backend.Result[backend.JobState] {
		return backend.Reply(s.backend.JobState(), nil)
	})
}

func (s *DesktopService) CancelJob(id uint64) backend.Result[bool] {
	return remote.Call(context.Background(), s.hosts, "CancelJob", func() backend.Result[bool] {
		return backend.Reply(s.backend.CancelJob(id), nil)
	}, id)
}

func (s *DesktopService) CloseWindow() {
	s.closing.Store(true)
	application.Get().Quit()
}

func (s *DesktopService) Upgrade(ctx context.Context, path string, expected []backend.UpgradeChange) backend.Result[backend.UpgradeResult] {
	return remote.Call(ctx, s.hosts, "Upgrade", func() backend.Result[backend.UpgradeResult] {
		return s.backend.Upgrade(ctx, path, expected)
	}, path, expected)
}

func main() {
	data, err := backend.New("")
	if err != nil {
		log.Fatal(err)
	}
	service, shutdown := NewDesktopService(data, func(name string, payload any) {
		application.Get().Event.Emit(name, payload)
	})
	app := application.New(application.Options{
		Name:       brand.Name,
		OnShutdown: shutdown,
		Services:   []application.Service{application.NewService(service)},
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(assets),
		},
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: true,
		},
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
