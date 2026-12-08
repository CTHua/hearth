package dirlock_test

import (
	"errors"
	"os"
	"testing"

	"github.com/CTHua/hearth/internal/apperr"
	"github.com/CTHua/hearth/internal/dirlock"
)

func TestContentionAndRelease(t *testing.T) {
	dir := t.TempDir()
	failure := errors.New("action failed")
	_, err := dirlock.With(dir, func() (int, error) {
		_, err := dirlock.With(dir, func() (int, error) {
			t.Fatal("second writer entered")
			return 0, nil
		})
		var issue *apperr.Error
		if !errors.As(err, &issue) || issue.Category != apperr.Locked {
			t.Fatalf("second writer: %v", err)
		}
		return 0, failure
	})
	if !errors.Is(err, failure) {
		t.Fatal(err)
	}
	value, err := dirlock.With(dir, func() (int, error) { return 42, nil })
	if value != 42 || err != nil {
		t.Fatalf("after release: %d, %v", value, err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 0 {
		t.Fatalf("lock left files: %v, %v", entries, err)
	}
}
