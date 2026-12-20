package backend_test

import (
	"crypto/sha256"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/CTHua/hearth/internal/backend"
	"github.com/CTHua/hearth/internal/config"
	"github.com/CTHua/hearth/internal/core"
	"github.com/CTHua/hearth/internal/dirlock"
	"github.com/CTHua/hearth/internal/gittest"
	"github.com/CTHua/hearth/internal/version"
)

type fileState struct {
	mode     fs.FileMode
	modified time.Time
	digest   [sha256.Size]byte
	target   string
}

func files(t *testing.T, roots ...string) map[string]fileState {
	t.Helper()
	all := make(map[string]fileState)
	for _, root := range roots {
		err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			info, err := d.Info()
			if err != nil {
				return err
			}
			state := fileState{mode: info.Mode(), modified: info.ModTime()}
			switch {
			case info.Mode().IsRegular():
				content, err := os.ReadFile(path)
				if err != nil {
					return err
				}
				state.digest = sha256.Sum256(content)
			case info.Mode()&fs.ModeSymlink != 0:
				state.target, err = os.Readlink(path)
				if err != nil {
					return err
				}
			}
			all[path] = state
			return nil
		})
		check(t, err)
	}
	return all
}

func TestReadsPreserveFilesWhileWritersHoldLocks(t *testing.T) {
	env := setup(t)
	root := homeRepo(t)
	f := registered(t, env)
	gittest.Redirect(t, repoURL, gittest.BareRemote(t, branch))
	gittest.Git(t, root, "clone", repoURL, "products/tools")
	h, err := config.Load(root, version.Current())
	check(t, err)
	actions := core.New(h)
	out := core.Output{Out: io.Discard, Err: io.Discard}
	_, err = actions.SyncMCP(false, out)
	check(t, err)
	_, err = actions.SyncSubagents(false, out)
	check(t, err)
	write(t, f.wt.Exclude, "local-only\n")
	roots := []string{root, env.machineDir, f.wt.Root, f.wt.Key, f.wt.Exclude}
	before := files(t, roots...)
	_, err = dirlock.With(root, func() (bool, error) {
		return dirlock.With(env.machineDir, func() (bool, error) {
			for _, path := range []string{root, f.wt.Root} {
				data(t, env.backend.OpenFolder(t.Context(), path))
				snap := data(t, env.backend.ReadFolder(t.Context(), path))
				if snap.Home != nil && len(snap.Home.Problems) != 0 {
					t.Fatal(snap.Home.Problems)
				}
			}
			data(t, env.backend.ReadMachine(t.Context()))
			listed(t, env.backend)
			data(t, env.backend.RemoveRecent(root))
			return true, nil
		})
	})
	check(t, err)
	after := files(t, roots...)
	for path, want := range before {
		if got, ok := after[path]; !ok || got != want {
			t.Errorf("changed or removed: %s", path)
		}
	}
	for path := range after {
		if _, ok := before[path]; !ok {
			t.Errorf("created: %s", path)
		}
	}
}

func TestConcurrentReadsAndHistory(t *testing.T) {
	env := setup(t)
	ctx := t.Context()
	root := homeRepo(t)
	f := registered(t, env)
	start := make(chan struct{})
	var group sync.WaitGroup
	run := func(f func() *backend.Problem) {
		group.Go(func() {
			<-start
			if err := f(); err != nil {
				t.Errorf("concurrent call: %+v", err)
			}
		})
	}
	paths := []string{root, filepath.Join(root, "subagents"), f.wt.Key, f.wt.Root}
	for _, path := range paths {
		run(func() *backend.Problem { return env.backend.OpenFolder(ctx, path).Error })
		run(func() *backend.Problem { return env.backend.ReadFolder(ctx, path).Error })
		run(func() *backend.Problem { return env.backend.ListFolders(t.Context()).Error })
		run(func() *backend.Problem { return env.backend.ReadMachine(ctx).Error })
	}
	close(start)
	group.Wait()
	got := make(map[string]bool)
	for _, folder := range listed(t, env.backend) {
		if folder.Recent {
			got[folder.Path] = true
		}
	}
	if !slices.Equal(slices.Sorted(maps.Keys(got)), slices.Sorted(slices.Values(paths))) {
		t.Fatal(got, paths)
	}
}
