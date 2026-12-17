package store

import (
	"errors"
	"os"
	"path/filepath"

	"github.com/CTHua/hearth/internal/brand"
	"github.com/CTHua/hearth/internal/checkout"
	"github.com/CTHua/hearth/internal/genfile"
	"github.com/CTHua/hearth/internal/skill"
)

const (
	builtinDir  = "_builtin"
	builtinFile = Dir + "/" + builtinDir + "/" + brand.BuiltinSkill + "/" + skill.File
)

// PlanBuiltin inspects the shared file without creating the personal home.
// Its path and status are available even when a conflict blocks installation.
func PlanBuiltin(home string) (path string, status genfile.Status, problem error) {
	path = filepath.Join(home, builtinFile)
	if msg := genfile.FileProblem(home, builtinFile); msg != "" {
		if _, symlink := checkout.CheckPath(home, builtinFile); symlink {
			return path, genfile.SymlinkBlocked, errors.New(msg)
		}
		return path, genfile.Conflict, errors.New(msg)
	}
	data, err := os.ReadFile(path)
	switch {
	case os.IsNotExist(err):
		return path, genfile.Create, nil
	case err != nil:
		return path, genfile.Conflict, err
	case string(data) != skill.PersonalBuiltin():
		return path, genfile.Update, nil
	default:
		return path, genfile.Unchanged, nil
	}
}

// EnsureBuiltin restores the embedded content and returns the physical
// directory for agent links. Other projects can still need it after unlinking.
func EnsureBuiltin(home string) (string, error) {
	path, status, err := PlanBuiltin(home)
	if err != nil {
		return "", err
	}
	if status != genfile.Unchanged {
		if err := genfile.WriteFile(path, []byte(skill.PersonalBuiltin())); err != nil {
			return "", err
		}
	}
	return filepath.EvalSymlinks(filepath.Dir(path))
}
