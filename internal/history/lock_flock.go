//go:build linux || darwin || freebsd

package history

import (
	"errors"
	"os"
	"syscall"
)

// lock is released by the system when the program ends, even after a crash.
func lock(f *os.File) error {
	err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
	if errors.Is(err, syscall.EWOULDBLOCK) {
		return errors.New("another Overview is already using this data folder")
	}
	return err
}
