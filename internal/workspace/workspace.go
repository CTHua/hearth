// Package workspace writes VS Code workspace files for a home repo.
package workspace

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/CTHua/hearth/internal/apperr"
	"github.com/CTHua/hearth/internal/config"
)

const fileMode = 0o644

type document struct {
	Folders []folder `json:"folders"`
}

type folder struct {
	Name string `json:"name"`
	Path string `json:"path"`
}

// Create writes the default VS Code workspace file. Existing files are
// deliberately never replaced, because this command has no merge strategy
// for settings a user may have added.
func Create(home *config.Home, name string) error {
	data, err := Content(home)
	if err != nil {
		return apperr.New(apperr.Env, "cannot encode %s: %v", name, err)
	}

	path := filepath.Join(home.Root, name)
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, fileMode)
	if err != nil {
		if errors.Is(err, os.ErrExist) {
			return apperr.New(apperr.PathConflict, "%s already exists; left unchanged", name)
		}
		return apperr.New(apperr.PathConflict, "cannot create %s: %v", name, err)
	}
	if _, writeErr := file.Write(data); writeErr != nil {
		closeErr := file.Close()
		return apperr.New(apperr.PathConflict, "cannot write %s: %v", name, errors.Join(writeErr, closeErr))
	}
	if err := file.Close(); err != nil {
		return apperr.New(apperr.PathConflict, "cannot close %s: %v", name, err)
	}
	return nil
}

// Content returns the workspace JSON that Create writes.
func Content(home *config.Home) ([]byte, error) {
	folders := make([]folder, 0, len(home.Team.Repos))
	for _, repo := range home.Team.Repos {
		folders = append(folders, folder{Name: repo.Name, Path: filepath.ToSlash(repo.Path)})
	}
	data, err := json.MarshalIndent(document{Folders: folders}, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("encode workspace: %w", err)
	}
	return append(data, '\n'), nil
}
