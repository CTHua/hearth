package skill

import (
	_ "embed"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/CTHua/hearth/internal/apperr"
	"github.com/CTHua/hearth/internal/brand"
	"github.com/CTHua/hearth/internal/genfile"
)

//go:embed builtin/SKILL.md
var builtinContent []byte

//go:embed builtin/personal/SKILL.md
var personalBuiltin string

// PersonalBuiltin returns the skill shared by registered personal projects.
func PersonalBuiltin() string {
	return personalBuiltin
}

const builtinFile = builtinSkillDir + pathSeparator + File

// planBuiltin returns an empty status when sync has nothing to manage.
func planBuiltin(root string, wanted bool) (genfile.Status, error) {
	if problem := dirProblem(root, builtinSkillDir); problem != "" {
		if !wanted {
			return "", nil
		}
		return "", apperr.ForRepo(apperr.PathConflict, brand.BuiltinSkill, "%s", problem)
	}
	path := filepath.Join(root, filepath.FromSlash(builtinFile))
	info, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		if wanted {
			return genfile.Create, nil
		}
		return "", nil
	}
	if err != nil {
		return "", apperr.ForRepo(apperr.PathConflict, brand.BuiltinSkill, "cannot inspect %s: %v", builtinFile, err)
	}
	if !info.Mode().IsRegular() {
		detail := builtinFile + " is not a regular file"
		if !wanted {
			detail += "; left unchanged"
		}
		return "", apperr.ForRepo(apperr.PathConflict, brand.BuiltinSkill, "%s", detail)
	}
	if !wanted {
		return genfile.Delete, nil
	}
	if finding := builtinState(root); finding.state == OK {
		return genfile.Unchanged, nil
	}
	return genfile.Update, nil
}

// syncBuiltin writes the built-in skill whole or removes it and its empty parents.
func syncBuiltin(root string, wanted bool) (string, error) {
	status, err := planBuiltin(root, wanted)
	if err != nil || status == "" {
		return "", err
	}
	if status == genfile.Unchanged {
		return fmt.Sprintf("skill %s: up to date at %s", brand.BuiltinSkill, builtinFile), nil
	}
	path := filepath.Join(root, filepath.FromSlash(builtinFile))
	if status == genfile.Delete {
		return removeBuiltin(root, path)
	}
	if err := os.MkdirAll(filepath.Dir(path), dirPerm); err != nil {
		return "", apperr.ForRepo(apperr.PathConflict, brand.BuiltinSkill, "cannot create %s: %v", builtinSkillDir, err)
	}
	if err := os.WriteFile(path, builtinContent, filePerm); err != nil {
		return "", apperr.ForRepo(apperr.PathConflict, brand.BuiltinSkill, "cannot write %s: %v", builtinFile, err)
	}
	return fmt.Sprintf("skill %s: wrote %s", brand.BuiltinSkill, builtinFile), nil
}

func removeBuiltin(root, path string) (string, error) {
	if err := os.Remove(path); err != nil {
		return "", apperr.ForRepo(apperr.PathConflict, brand.BuiltinSkill, "cannot remove %s: %v", builtinFile, err)
	}
	for _, dir := range []string{builtinSkillDir, builtinRoot, brand.StateDir} {
		abs := filepath.Join(root, filepath.FromSlash(dir))
		entries, err := os.ReadDir(abs)
		if err != nil {
			return "", apperr.ForRepo(apperr.PathConflict, brand.BuiltinSkill, "cannot read %s: %v", dir, err)
		}
		if len(entries) > 0 {
			break
		}
		if err := os.Remove(abs); err != nil {
			return "", apperr.ForRepo(apperr.PathConflict, brand.BuiltinSkill, "cannot remove %s: %v", dir, err)
		}
	}
	return fmt.Sprintf("skill %s: removed %s", brand.BuiltinSkill, builtinFile), nil
}
