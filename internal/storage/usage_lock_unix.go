//go:build unix

package storage

import (
	"os"

	"golang.org/x/sys/unix"
)

// The directory itself is stable across atomic archive replacements.
// Closing the descriptor releases the lock, including on process exit.
func lockUsage(dir string, exclusive bool) (*os.File, error) {
	f, err := os.Open(dir)
	if err != nil {
		return nil, err
	}
	mode := unix.LOCK_SH
	if exclusive {
		mode = unix.LOCK_EX
	}
	for {
		err = unix.Flock(int(f.Fd()), mode)
		if err != unix.EINTR {
			break
		}
	}
	if err != nil {
		f.Close()
		return nil, err
	}
	return f, nil
}

func syncUsageDir(dir *os.File) error { return dir.Sync() }
