package store_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/CTHua/hearth/internal/brand"
	"github.com/CTHua/hearth/internal/genfile"
	"github.com/CTHua/hearth/internal/skill"
	"github.com/CTHua/hearth/internal/store"
)

func TestBuiltinPlanAndInstall(t *testing.T) {
	home := filepath.Join(t.TempDir(), "missing")
	file := filepath.Join(home, store.Dir, "_builtin", brand.BuiltinSkill, skill.File)
	check := func(want genfile.Status) {
		t.Helper()
		path, status, err := store.PlanBuiltin(home)
		if err != nil || path != file || status != want {
			t.Fatalf("plan %s: got %s %s, %v", want, status, path, err)
		}
	}
	check(genfile.Create)
	if _, err := os.Lstat(home); !os.IsNotExist(err) {
		t.Fatalf("preview created the personal home: %v", err)
	}
	install := func() {
		t.Helper()
		dir, err := store.EnsureBuiltin(home)
		if err != nil {
			t.Fatal(err)
		}
		want, err := filepath.EvalSymlinks(filepath.Dir(file))
		if err != nil || dir != want {
			t.Fatalf("link target %q, want %q: %v", dir, want, err)
		}
		data, err := os.ReadFile(file)
		if err != nil || string(data) != skill.PersonalBuiltin() {
			t.Fatalf("unexpected built-in content: %v", err)
		}
		check(genfile.Unchanged)
	}
	install()
	if err := os.WriteFile(file, []byte("edited"), 0o644); err != nil {
		t.Fatal(err)
	}
	check(genfile.Update)
	install()
	versions, err := store.Versions(t.Context(), home)
	if err != nil || len(versions) != 0 {
		t.Fatal(versions, err)
	}
}
