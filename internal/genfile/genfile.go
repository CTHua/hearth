// Package genfile keeps the record of the files sync generates in a home
// repo: brand.StateFile holds the SHA-256 of each file as sync last wrote
// it, so a file someone edited afterwards is told apart from one sync may
// overwrite or remove. Every generator shares one state file and changes
// only its own records.
package genfile

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/CTHua/hearth/internal/apperr"
	"github.com/CTHua/hearth/internal/brand"
	"github.com/CTHua/hearth/internal/checkout"
)

const (
	dirPerm  fs.FileMode = 0o755
	filePerm fs.FileMode = 0o644
	// stateIndent keeps the state file readable when someone opens it.
	stateIndent = "  "
)

// State is the content of brand.StateFile: the hash of each file as sync
// last wrote it, keyed by its path relative to the root with "/"
// separators.
type State struct {
	Files map[string]string `json:"files"`
}

// Digest is the hash State records for data.
func Digest(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// FileProblem rejects a symlink anywhere on rel, the file itself included,
// and anything at rel that is not a regular file. It is empty when rel is
// missing or a regular file.
func FileProblem(root string, rel string) string {
	detail, _ := fileProblem(root, rel)
	return detail
}

func fileProblem(root string, rel string) (string, Status) {
	if problem, symlink := checkout.CheckPath(root, rel); problem != "" {
		if symlink {
			return problem, SymlinkBlocked
		}
		return problem, Conflict
	}
	info, err := os.Lstat(filepath.Join(root, filepath.FromSlash(rel)))
	if errors.Is(err, fs.ErrNotExist) {
		return "", ""
	}
	if err != nil {
		return fmt.Sprintf("cannot inspect %s: %v", rel, err), Conflict
	}
	if !info.Mode().IsRegular() {
		return fmt.Sprintf("%s is not a regular file", rel), Conflict
	}
	return "", ""
}

// ReadHash returns the hash of the file at rel and whether it exists.
func ReadHash(root string, rel string) (string, bool, error) {
	data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
	if errors.Is(err, fs.ErrNotExist) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return Digest(data), true, nil
}

// Load reads the state file; a missing one records nothing. A file that
// cannot be parsed is a config error: guessing would let sync overwrite an
// edited file.
func Load(root string) (State, error) {
	st := State{Files: map[string]string{}}
	data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(brand.StateFile)))
	if errors.Is(err, fs.ErrNotExist) {
		return st, nil
	}
	if err != nil {
		return State{}, apperr.New(apperr.PathConflict, "cannot read %s: %v", brand.StateFile, err)
	}
	if err := json.Unmarshal(data, &st); err != nil {
		return State{}, apperr.New(apperr.Config, "%s: %v; delete it and run `%s sync --force`", brand.StateFile, err, brand.Name)
	}
	if st.Files == nil {
		st.Files = map[string]string{}
	}
	return st, nil
}

// Status describes what sync would do at a path.
type Status string

const (
	Clone          Status = "clone"
	Create         Status = "create"
	Update         Status = "update"
	Overwrite      Status = "overwrite"
	Delete         Status = "delete"
	Unchanged      Status = "unchanged"
	HandEdited     Status = "hand-edited"
	SymlinkBlocked Status = "symlink-blocked"
	Conflict       Status = "conflict"
	Invalid        Status = "invalid"
	// DropRecord affects only the state file. It is never printed.
	DropRecord Status = "drop-record"
)

// File is the decision for one path, with the bytes needed to carry it out.
type File struct {
	Path    string
	Status  Status
	Edited  bool
	Problem *apperr.Error
	content []byte
	wanted  bool
}

// Plan holds the state before sync and the decisions in execution order.
type Plan struct {
	State State
	Files []File
}

// Begin checks the shared state path before reading it. When blocked,
// the path itself is the only decision and no outputs should be planned.
func Begin(root, generator string) (Plan, error) {
	if problem, status := fileProblem(root, brand.StateFile); problem != "" {
		e := apperr.ForRepo(apperr.PathConflict, brand.StateFile, "%s; no %s file was written", problem, generator)
		return Plan{Files: []File{{Path: brand.StateFile, Status: status, Problem: e}}}, nil
	}
	st, err := Load(root)
	return Plan{State: st}, err
}

// Blocked reports whether the state path prevents this entire generator
// from running. A missing state file is usable and has an empty map.
func (p Plan) Blocked() bool {
	return p.State.Files == nil
}

// Decide checks one wanted or previously recorded file without changing it.
// An unrecorded file that is no longer wanted is outside sync's scope.
func Decide(root, rel string, wanted bool, content []byte, st State, force bool) File {
	recorded, managed := st.Files[rel]
	if !wanted && !managed {
		return File{}
	}
	if problem, status := fileProblem(root, rel); problem != "" {
		e := apperr.ForRepo(apperr.PathConflict, rel, "%s; left unchanged, even with --force", problem)
		return File{Path: rel, Status: status, Problem: e}
	}
	current, exists, err := ReadHash(root, rel)
	if err != nil {
		e := apperr.ForRepo(apperr.PathConflict, rel, "cannot read: %v", err)
		return File{Path: rel, Status: Conflict, Problem: e}
	}
	f := File{Path: rel, content: content, wanted: wanted, Edited: exists && (!managed || current != recorded)}
	switch {
	case f.Edited && !force:
		f.Status = HandEdited
	case !wanted && !exists:
		f.Status = DropRecord
	case !wanted:
		f.Status = Delete
	case !exists:
		f.Status = Create
	case f.Edited:
		f.Status = Overwrite
	case current == Digest(content):
		f.Status = Unchanged
	default:
		f.Status = Update
	}
	return f
}

// Apply decides the file again from the same inputs, then carries that
// decision out, so an edit made after Plan but before this file's turn is
// still left alone. It returns the decision it carried out and whether the
// state needs saving. source names the file to edit instead of the
// generated output.
func (f File) Apply(root string, st State, force bool, source string) (File, bool, *apperr.Error) {
	if f.Problem != nil {
		return f, false, f.Problem
	}
	f = Decide(root, f.Path, f.wanted, f.content, st, force)
	changed, problem := f.apply(root, st, source)
	return f, changed, problem
}

func (f File) apply(root string, st State, source string) (bool, *apperr.Error) {
	if f.Problem != nil {
		return false, f.Problem
	}
	path := filepath.Join(root, filepath.FromSlash(f.Path))
	switch f.Status {
	case HandEdited:
		action := "not overwritten"
		if !f.wanted {
			action = "not removed"
		}
		return false, apperr.ForRepo(apperr.GeneratedModified, f.Path,
			"changed since `%s sync` last wrote it, or not written by it; %s. Move your changes into %s, then run `%s sync --force`",
			brand.Name, action, source, brand.Name)
	case Delete, DropRecord:
		if f.Status == Delete {
			if err := os.Remove(path); err != nil {
				return false, apperr.ForRepo(apperr.PathConflict, f.Path, "cannot remove: %v", err)
			}
		}
		delete(st.Files, f.Path)
	case Create, Update, Overwrite:
		if err := WriteFile(path, f.content); err != nil {
			return false, apperr.ForRepo(apperr.PathConflict, f.Path, "cannot write: %v", err)
		}
		st.Files[f.Path] = Digest(f.content)
	default:
		return false, nil
	}
	return true, nil
}

// Save writes the state file, or removes it, and StateDir when that is
// left empty, once nothing is recorded.
func Save(root string, st State) error {
	path := filepath.Join(root, filepath.FromSlash(brand.StateFile))
	if len(st.Files) == 0 {
		if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		return RemoveIfEmpty(filepath.Dir(path))
	}
	data, err := json.MarshalIndent(st, "", stateIndent)
	if err != nil {
		return err
	}
	return WriteFile(path, append(data, '\n'))
}

// WriteFile writes through a temporary file in the same directory and
// renames it, so a failed write never leaves a truncated file behind. The
// caller has already refused a symlink at path.
func WriteFile(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), dirPerm); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".*")
	if err != nil {
		return err
	}
	_, writeErr := tmp.Write(data)
	closeErr := tmp.Close()
	err = errors.Join(writeErr, closeErr)
	if err == nil {
		err = os.Chmod(tmp.Name(), filePerm)
	}
	if err == nil {
		err = os.Rename(tmp.Name(), path)
	}
	if err != nil {
		return errors.Join(err, os.Remove(tmp.Name()))
	}
	return nil
}

// RemoveIfEmpty removes dir when it exists and holds nothing.
func RemoveIfEmpty(dir string) error {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if len(entries) > 0 {
		return nil
	}
	return os.Remove(dir)
}
