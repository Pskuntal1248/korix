//go:build windows

package filelock

import (
	"errors"
	"os"

	"golang.org/x/sys/windows"
)

// No O_NOFOLLOW equivalent exists on Windows; the handle-based reparse-point
// check in validateRegularHandle is the guard against symlink swaps.
const openNoFollowFlags = 0

const lockWholeFile = 0xFFFFFFFF

// validateRegularHandle inspects the actually-opened handle, closing the
// TOCTOU gap a pre-open Lstat leaves: a reparse point or non-file object
// discovered here fails closed before any lock is taken.
func validateRegularHandle(f *os.File) error {
	var info windows.ByHandleFileInformation
	if err := windows.GetFileInformationByHandle(windows.Handle(f.Fd()), &info); err != nil {
		return err
	}
	if info.FileAttributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 {
		return errors.New("lock target is a reparse point")
	}
	if info.FileAttributes&windows.FILE_ATTRIBUTE_DIRECTORY != 0 {
		return errors.New("lock target is not a regular file")
	}
	return nil
}

func lockExclusiveNonblock(f *os.File) error {
	return windows.LockFileEx(windows.Handle(f.Fd()),
		windows.LOCKFILE_EXCLUSIVE_LOCK|windows.LOCKFILE_FAIL_IMMEDIATELY,
		0, lockWholeFile, lockWholeFile, &windows.Overlapped{})
}

func unlock(f *os.File) error {
	return windows.UnlockFileEx(windows.Handle(f.Fd()), 0, lockWholeFile, lockWholeFile, &windows.Overlapped{})
}
