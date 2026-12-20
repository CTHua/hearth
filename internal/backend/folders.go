package backend

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"syscall"

	"github.com/CTHua/hearth/internal/config"
	"github.com/CTHua/hearth/internal/core"
	"github.com/CTHua/hearth/internal/gitx"
)

const (
	maxRecent      = 10
	privateDirMode = 0o700
)

func (b *Backend) recent() ([]string, error) {
	data, err := os.ReadFile(b.recentFile)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var paths []string
	if err := json.Unmarshal(data, &paths); err != nil {
		// Name the file so the user knows what to fix or delete.
		return nil, fmt.Errorf("%s: %w", b.recentFile, err)
	}
	return paths, nil
}

// Replace the history atomically, with a private file even in a shared config directory.
func (b *Backend) saveRecent(paths []string) error {
	data, err := json.Marshal(paths)
	if err != nil {
		return err
	}
	dir := filepath.Dir(b.recentFile)
	if err := os.MkdirAll(dir, privateDirMode); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, "."+filepath.Base(b.recentFile)+".*")
	if err != nil {
		return err
	}
	_, writeErr := tmp.Write(append(data, '\n'))
	err = errors.Join(writeErr, tmp.Close())
	if err == nil {
		err = os.Rename(tmp.Name(), b.recentFile)
	}
	if err != nil {
		return errors.Join(err, os.Remove(tmp.Name()))
	}
	return nil
}

func (b *Backend) remember(path string) error {
	path, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	paths, err := b.recent()
	if err != nil {
		return err
	}
	if len(paths) > 0 && paths[0] == path {
		return nil
	}
	key := folderKey(path)
	paths = slices.DeleteFunc(paths, func(p string) bool { return folderKey(p) == key })
	paths = append([]string{path}, paths...)
	return b.saveRecent(paths[:min(len(paths), maxRecent)])
}

func (b *Backend) RemoveRecent(path string) Result[bool] {
	if err := b.lockWrite(); err != nil {
		return Reply(false, err)
	}
	defer b.unlockWrite()
	path, err := filepath.Abs(path)
	if err != nil {
		return Reply(false, err)
	}
	paths, err := b.recent()
	if err != nil {
		return Reply(false, err)
	}
	key := folderKey(path)
	i := slices.IndexFunc(paths, func(p string) bool { return folderKey(p) == key })
	if i < 0 {
		return Reply(false, nil)
	}
	return Reply(true, b.saveRecent(slices.Delete(paths, i, i+1)))
}

func (b *Backend) ListFolders(ctx context.Context) Result[FolderList] {
	b.mu.Lock()
	defer b.mu.Unlock()
	return Reply(b.listFolders(ctx))
}

// listFolders fails only when the recent list itself cannot be read. Problems
// with registrations are reported next to the rows that could be read.
func (b *Backend) listFolders(ctx context.Context) (FolderList, error) {
	list := FolderList{Folders: []Folder{}, Problems: []Problem{}}
	recent, err := b.recent()
	if err != nil {
		return list, err
	}
	report := func(err error) {
		list.Problems = append(list.Problems, problem(err))
	}
	recentIndex := make(map[string]int, len(recent))
	for _, path := range recent {
		// Keep the selected spelling because Home Repo discovery walks lexical parents.
		recentIndex[folderKey(path)] = len(list.Folders)
		list.Folders = append(list.Folders, Folder{Path: path, Recent: true})
	}
	var projects []config.Project
	file, err := config.MachineFile()
	if err == nil {
		projects, err = core.NewMachine(file).ListProjects()
	}
	if err != nil {
		report(err)
	}
	folders := list.Folders
	for _, p := range projects {
		entries, err := registeredEntries(ctx, p.Path)
		if err != nil {
			report(err)
		}
		for _, entry := range entries {
			i, ok := recentIndex[folderKey(entry.Path)]
			if !ok {
				folders = append(folders, entry)
				continue
			}
			// A recent spelling through a symlink inside a Home Repo would open
			// that Home Repo, so the merged row opens the registered checkout.
			folders[i].Path = entry.Path
			folders[i].Registered = true
			folders[i].Problem = entry.Problem
		}
	}
	for i, folder := range folders {
		info, err := os.Stat(folder.Path)
		if err == nil && info.IsDir() {
			continue
		}
		folders[i].Missing = true
		// One unreadable row must not hide the others, or block removing it.
		if err != nil && !os.IsNotExist(err) && !errors.Is(err, syscall.ENOTDIR) {
			p := problem(err)
			folders[i].Problem = &p
		}
	}
	list.Folders = folders
	return list, nil
}

// registeredEntries lists the checkouts of one registration: the main
// checkout and every linked worktree, since each opens the same project. A
// bare repo key is not a worktree and cannot be opened, so only its
// worktrees are listed. The error covers checkouts that could not be read,
// even when others were.
func registeredEntries(ctx context.Context, key string) ([]Folder, error) {
	var entries []Folder
	git, err := gitx.New(ctx)
	if err != nil {
		return []Folder{{Path: key, Registered: true}}, err
	}
	err = git.VisitWorktrees(ctx, key, func(wt gitx.Worktree) error {
		entries = append(entries, Folder{Path: wt.Root, Registered: true})
		return nil
	})
	if len(entries) == 0 {
		row := Folder{Path: key, Registered: true}
		if errors.Is(err, gitx.ErrNotProject) {
			// A deleted folder already has a Missing badge. An existing
			// directory can instead be a stale registration inside another repo.
			if _, statErr := os.Stat(key); !os.IsNotExist(statErr) {
				p := problem(err)
				row.Problem = &p
			}
			err = nil
		}
		entries = []Folder{row}
	}
	return entries, err
}

// Core stores physical registration paths. Resolve existing parents even when
// a folder was removed, e.g. a recent /var/... and a registered /private/var/....
func folderKey(path string) string {
	dir := path
	for {
		key, err := filepath.EvalSymlinks(dir)
		if err == nil {
			tail, _ := filepath.Rel(dir, path) // Both paths have the same root.
			return filepath.Join(key, tail)
		}
		parent := filepath.Dir(dir)
		if parent == dir || (!os.IsNotExist(err) && !errors.Is(err, syscall.ENOTDIR)) {
			return path
		}
		dir = parent
	}
}
