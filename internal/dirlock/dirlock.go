// Package dirlock serializes writers that share a directory.
package dirlock

import (
	"errors"
	"os"
	"syscall"

	"github.com/CTHua/hearth/internal/apperr"
	"github.com/CTHua/hearth/internal/brand"
)

// With runs action while holding an exclusive, nonblocking lock on dir.
// Closing the descriptor releases the lock, including on process exit.
// Network filesystems such as NFS may not honor advisory flock locks.
func With[T any](dir string, action func() (T, error)) (result T, err error) {
	file, err := os.OpenFile(dir, os.O_RDONLY|syscall.O_DIRECTORY, 0)
	if err != nil {
		return result, err
	}
	defer func() {
		if closeErr := file.Close(); closeErr != nil {
			err = errors.Join(err, closeErr)
		}
	}()
	if err = tryLock(file, dir); err != nil {
		return result, err
	}
	return action()
}

// Busy returns the locked error when another process holds the lock on dir,
// and nil otherwise, including when dir cannot be opened. It is a
// point-in-time probe that explains a failed read, such as a config file
// caught between versions by upgrade; it does not keep the lock. Never call
// it while this process holds the lock: the probe would report its own lock.
func Busy(dir string) error {
	file, err := os.OpenFile(dir, os.O_RDONLY|syscall.O_DIRECTORY, 0)
	if err != nil {
		return nil
	}
	err = tryLock(file, dir)
	// Closing releases the probe's lock; a read-only descriptor has nothing
	// to flush, so a close error cannot lose data.
	_ = file.Close()
	var locked *apperr.Error
	if errors.As(err, &locked) && locked.Category == apperr.Locked {
		return err
	}
	return nil
}

// tryLock takes the exclusive lock without waiting, retrying when a signal
// interrupts the call.
func tryLock(file *os.File, dir string) error {
	var err error
	for {
		err = syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
		if !errors.Is(err, syscall.EINTR) {
			break
		}
	}
	if errors.Is(err, syscall.EWOULDBLOCK) || errors.Is(err, syscall.EAGAIN) {
		return apperr.New(apperr.Locked, "another %s process is running in %s", brand.Name, dir)
	}
	return err
}
