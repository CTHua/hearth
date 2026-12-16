package store

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"

	"github.com/CTHua/hearth/internal/checkout"
	"github.com/CTHua/hearth/internal/giturl"
	"github.com/CTHua/hearth/internal/gitx"
)

// A store leaf ends in a full SHA-1 or SHA-256, even if its HEAD has moved.
var versionSuffix = regexp.MustCompile("^(?:[0-9a-f]{40}|[0-9a-f]{64})$")

// Version describes one checkout on disk. Bytes counts file contents, including
// Git metadata and untracked files, without following symlinks.
type Version struct {
	Path  string
	Bytes int64
	home  string
	pin   string
}

// Versions walks the store in path order and never descends through a symlink.
func Versions(ctx context.Context, home string) ([]Version, error) {
	if msg := checkout.PathProblem(home, Dir); msg != "" {
		return nil, errors.New(msg)
	}
	root, err := filepath.EvalSymlinks(filepath.Join(home, Dir))
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var versions []Version
	err = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if !d.IsDir() || path == root {
			return nil
		}
		if d.Name() == builtinDir && filepath.Dir(path) == root {
			return filepath.SkipDir
		}
		name, pin, leaf := strings.Cut(d.Name(), "@")
		if !leaf {
			// An in-progress clone (or a stranded directory swap) may contain
			// version-shaped names. Its worktree is outside the store namespace.
			head, err := os.Stat(filepath.Join(path, ".git", "HEAD"))
			if err == nil && head.Mode().IsRegular() {
				return filepath.SkipDir
			}
			if err != nil && !os.IsNotExist(err) && !errors.Is(err, syscall.ENOTDIR) {
				return err
			}
			return nil
		}
		if name == "" || !versionSuffix.MatchString(pin) {
			return filepath.SkipDir
		}
		rel, err := filepath.Rel(root, filepath.Join(filepath.Dir(path), name))
		if err != nil {
			return err
		}
		// A valid leaf round-trips to a catalog key, including nested owners.
		key := filepath.ToSlash(rel)
		if parsed, err := giturl.StoreKey("https://" + key + ".git"); err != nil || parsed != key {
			return filepath.SkipDir
		}
		bytes, err := size(ctx, path)
		if err != nil {
			return err
		}
		versions = append(versions, Version{Path: path, Bytes: bytes, home: filepath.Dir(root), pin: pin})
		return filepath.SkipDir
	})
	return versions, err
}

func size(ctx context.Context, dir string) (int64, error) {
	var bytes int64
	err := filepath.WalkDir(dir, func(_ string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if !d.IsDir() {
			info, err := d.Info()
			if err != nil {
				return err
			}
			bytes += info.Size()
		}
		return nil
	})
	return bytes, err
}

// Modified verifies the checkout root and checks the same tracked state as sync.
func (v Version) Modified(ctx context.Context, g *gitx.Git) (bool, error) {
	return modifiedCheckout(ctx, g, v.Path, v.pin)
}

// Remove deletes this version and its empty namespace directories, stopping at
// the store root or the first parent with another entry.
func (v Version) Remove() error {
	root := filepath.Join(v.home, Dir)
	rel, err := filepath.Rel(root, v.Path)
	if err != nil || !filepath.IsLocal(rel) || rel == "." {
		return fmt.Errorf("invalid store version path %q", v.Path)
	}
	if msg := checkout.PathProblem(v.home, filepath.Join(Dir, rel)); msg != "" {
		return errors.New(msg)
	}
	if err := os.RemoveAll(v.Path); err != nil {
		return err
	}
	for dir := filepath.Dir(v.Path); dir != root; dir = filepath.Dir(dir) {
		err := os.Remove(dir)
		if errors.Is(err, syscall.ENOTEMPTY) || errors.Is(err, syscall.EEXIST) {
			break
		}
		if err != nil {
			return err
		}
	}
	return nil
}
