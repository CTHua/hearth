// Package backend builds read-only snapshots for the desktop app.
package backend

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/CTHua/hearth/internal/apperr"
	"github.com/CTHua/hearth/internal/brand"
	"github.com/CTHua/hearth/internal/config"
	"github.com/CTHua/hearth/internal/core"
	"github.com/CTHua/hearth/internal/gitx"
	"github.com/CTHua/hearth/internal/version"
)

const (
	ModeHome         = "home"
	ModeProject      = "project"
	recentFileName   = "gui-recent.json"
	internalCategory = "internal"
)

// Result keeps categorized failures available to the generated TypeScript client.
type Result[T any] struct {
	Data  *T       `json:"data"`
	Error *Problem `json:"error"`
}

func Reply[T any](value T, err error) Result[T] {
	if err != nil {
		p := problem(err)
		return Result[T]{Error: &p}
	}
	return Result[T]{Data: &value}
}

// The UI shows the category on its own, so messages drop the CLI's
// "error [category]" prefix.
func problem(err error) Problem {
	p := Problem{Category: internalCategory, Message: err.Error()}
	var list apperr.List
	var single *apperr.Error
	switch {
	case errors.As(err, &list) && len(list) > 0:
		p.Category = string(list[0].Category)
		lines := make([]string, 0, len(list))
		for _, e := range list {
			lines = append(lines, problemText(e))
		}
		p.Message = strings.Join(lines, "\n")
	case errors.As(err, &single):
		p.Category = string(single.Category)
		p.Message = problemText(single)
	}
	return p
}

func problemText(e *apperr.Error) string {
	if e.Name == "" {
		return e.Message
	}
	return e.Name + ": " + e.Message
}

type Backend struct {
	mu         sync.Mutex
	recentFile string
}

// New accepts a file override so the UI and tests can use separate histories.
func New(recentFile string) (*Backend, error) {
	if recentFile == "" {
		dir, err := os.UserConfigDir()
		if err != nil {
			return nil, err
		}
		recentFile = filepath.Join(dir, brand.Name, recentFileName)
	}
	return &Backend{recentFile: recentFile}, nil
}

func (b *Backend) ReadFolder(ctx context.Context, path string) Result[FolderSnapshot] {
	b.mu.Lock()
	defer b.mu.Unlock()
	return Reply(readFolder(ctx, path))
}

func (b *Backend) OpenFolder(ctx context.Context, path string) Result[FolderSnapshot] {
	b.mu.Lock()
	defer b.mu.Unlock()
	snapshot, err := readFolder(ctx, path)
	if err != nil {
		return Reply(snapshot, err)
	}
	// A broken history file must not keep a valid folder from opening.
	if err := b.remember(path); err != nil {
		p := problem(err)
		snapshot.HistoryProblem = &p
	}
	return Reply(snapshot, nil)
}

func readFolder(ctx context.Context, path string) (FolderSnapshot, error) {
	var snapshot FolderSnapshot
	if path == "" {
		return snapshot, apperr.New(apperr.Usage, "choose a folder")
	}
	path, err := filepath.Abs(path)
	if err != nil {
		return snapshot, err
	}
	root, err := config.FindRoot(path)
	if err == nil {
		home, err := config.Load(root, version.Current())
		if err != nil {
			return snapshot, err
		}
		data := readHome(ctx, core.New(home))
		if err := ctx.Err(); err != nil {
			return snapshot, err
		}
		return FolderSnapshot{Mode: ModeHome, Root: root, Home: &data}, nil
	}
	var outside *config.NoRootError
	if !errors.As(err, &outside) {
		return snapshot, err
	}
	git, err := gitx.New(ctx)
	if err != nil {
		return snapshot, err
	}
	wt, err := git.Project(ctx, path)
	if err != nil {
		return snapshot, err
	}
	file, err := config.MachineFile()
	if err != nil {
		return snapshot, err
	}
	actions, err := core.NewProject(git, wt, file)
	if err != nil {
		return snapshot, err
	}
	project, err := readProject(ctx, actions)
	if err != nil {
		return snapshot, err
	}
	return FolderSnapshot{Mode: ModeProject, Root: wt.Root, Project: &project}, nil
}

// Empty core lists are JSON arrays so consumers can iterate them directly.
func stringsList(values []string) []string {
	return append([]string{}, values...)
}
