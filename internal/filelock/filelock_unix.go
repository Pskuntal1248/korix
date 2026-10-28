//go:build unix

package filelock

import (
	"errors"
	"os"
	"syscall"
)

const openNoFollowFlags = syscall.O_NOFOLLOW

func validateRegularHandle(f *os.File) error {
	st, err := f.Stat()
	if err != nil {
		return err
	}
	if !st.Mode().IsRegular() {
		return errors.New("lock target is not a regular file")
	}
	return nil
}

func lockExclusiveNonblock(f *os.File) error {
	return syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
}

func unlock(f *os.File) error {
	return syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
}
