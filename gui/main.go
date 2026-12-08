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
