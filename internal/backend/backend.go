// Package backend adapts core actions and builds snapshots for the desktop app.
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
	// Saved means the write succeeded but refreshing its snapshot failed.
	Saved bool `json:"saved"`
}

func afterWrite[T any](refresh Result[T]) Result[T] {
	if refresh.Error != nil {
		return Result[T]{Error: refresh.Error, Saved: true}
	}
	return refresh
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
	if joined, ok := err.(interface{ Unwrap() []error }); ok {
		var lines []string
		for _, child := range joined.Unwrap() {
			part := problem(child)
			if p.Category == internalCategory {
				p.Category = part.Category
			}
			lines = append(lines, part.Message)
		}
		p.Message = strings.Join(lines, "\n")
		return p
	}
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
		// Keep context added by callers, such as the worktree path.
		p.Message = strings.Replace(p.Message, single.Error(), problemText(single), 1)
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
	jobs       jobRunner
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
	b := &Backend{recentFile: recentFile}
	b.jobs.life, b.jobs.stop = context.WithCancel(context.Background())
	return b, nil
}

func (b *Backend) ReadFolder(ctx context.Context, path string) Result[FolderSnapshot] {
	b.mu.Lock()
	defer b.mu.Unlock()
	path, err := expandHome(path)
	if err != nil {
		return Reply(FolderSnapshot{}, err)
	}
	return readFolder(ctx, path, false)
}

func (b *Backend) OpenFolder(ctx context.Context, path string) Result[FolderSnapshot] {
	if err := b.lockWrite(); err != nil {
		return Reply(FolderSnapshot{}, err)
	}
	defer b.unlockWrite()
	path, err := expandHome(path)
	if err != nil {
		return Reply(FolderSnapshot{}, err)
	}
	result := readFolder(ctx, path, false)
	if result.Error != nil {
		return result
	}
	// A broken history file must not keep a valid folder from opening.
	if err := b.remember(path); err != nil {
		p := problem(err)
		result.Data.HistoryProblem = &p
	}
	return result
}

// Expand only user-entered paths. Writes must use the physical root as opened.
func expandHome(path string) (string, error) {
	if path != "~" && !strings.HasPrefix(path, "~/") {
		return path, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, path[1:]), nil
}

func findRoot(path string, exactRoot bool) (string, error) {
	if path == "" {
		return "", apperr.New(apperr.Usage, "choose a folder")
	}
	root, err := config.FindRoot(path)
	if err != nil {
		return root, err
	}
	if exactRoot {
		if err := requireRoot(path, root); err != nil {
			return root, err
		}
	}
	// The UI keeps and resends the physical root, so a symlink retargeted
	// after the folder opened cannot redirect a later write.
	return filepath.EvalSymlinks(root)
}

// Home Repo discovery keeps lexical paths while git reports physical worktree roots.
func requireRoot(path, root string) error {
	abs, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	if folderKey(abs) != folderKey(root) {
		return apperr.New(apperr.Usage, "folder changed since it was opened; refresh")
	}
	return nil
}

func homeService(root string) (*core.Service, error) {
	home, err := config.Load(root, version.Current())
	if err != nil {
		return nil, err
	}
	return core.New(home), nil
}

func projectService(ctx context.Context, path string, exactRoot bool) (*core.ProjectService, error) {
	git, wt, file, err := projectWorktree(ctx, path, exactRoot)
	if err != nil {
		return nil, err
	}
	return core.NewProject(git, wt, file)
}

// projectWorktree resolves the worktree and personal file behind path.
func projectWorktree(ctx context.Context, path string, exactRoot bool) (*gitx.Git, gitx.Worktree, string, error) {
	path, err := filepath.Abs(path)
	if err != nil {
		return nil, gitx.Worktree{}, "", err
	}
	git, err := gitx.New(ctx)
	if err != nil {
		return nil, gitx.Worktree{}, "", err
	}
	wt, err := git.Project(ctx, path)
	if err != nil {
		return nil, gitx.Worktree{}, "", err
	}
	if exactRoot {
		if err := requireRoot(path, wt.Root); err != nil {
			return nil, gitx.Worktree{}, "", err
		}
	}
	file, err := config.MachineFile()
	if err != nil {
		return nil, gitx.Worktree{}, "", err
	}
	return git, wt, file, nil
}

func readFolder(ctx context.Context, path string, exactRoot bool) Result[FolderSnapshot] {
	root, err := findRoot(path, exactRoot)
	if err == nil {
		changes, checkErr := checkUpgrade(root)
		snapshot := FolderSnapshot{Mode: ModeHome, Root: root, UpgradeChanges: changes}
		service, err := homeService(root)
		if err != nil {
			result := Reply(snapshot, err)
			// Keep the original load error alongside the plan that can repair it.
			if len(snapshot.UpgradeChanges) > 0 {
				result.Data = &snapshot
			}
			return result
		}
		if checkErr != nil {
			p := problem(checkErr)
			snapshot.UpgradeProblem = &p
		}
		home := readHome(ctx, service)
		snapshot.Home = &home
		return Reply(snapshot, ctx.Err())
	}
	var outside *config.NoRootError
	if !errors.As(err, &outside) {
		return Reply(FolderSnapshot{}, err)
	}
	service, err := projectService(ctx, path, exactRoot)
	if err != nil {
		return Reply(FolderSnapshot{}, err)
	}
	project, err := readProject(ctx, service)
	return Reply(FolderSnapshot{Mode: ModeProject, Root: project.Root, Project: &project, UpgradeChanges: []UpgradeChange{}}, err)
}

// Empty core lists are JSON arrays so consumers can iterate them directly.
func stringsList(values []string) []string {
	return append([]string{}, values...)
}
