// Package filelock provides the exclusive, non-blocking advisory file locks
// Korix uses for run ownership, history ownership and recovery journals.
//
// OpenLocked opens path and takes the lock as one fail-closed operation:
// the opened handle itself is validated as a non-reparse-point regular file
// AFTER opening, so a swapped symlink cannot win the race a pre-open Lstat
// would lose. On unix the open also carries O_NOFOLLOW. Windows has no
// O_NOFOLLOW equivalent, so the handle-based reparse check is the guard
// there; it is verified on the handle actually locked, not on a path lookup.
//
// Two stated limits, both inherent to advisory path locking:
//   - Hard links are indistinguishable from the original file (same inode).
//     That is safe for mutual exclusion - every path to the inode locks the
//     same object - but it means validation cannot detect that path is an
//     alias. Lock files must live in directories Korix owns.
//   - Deleting a lock file while it is held breaks mutual exclusion: the
//     held lock stays on the unlinked inode and a recreated path locks
//     independently. Callers must never remove a lock file they hold;
//     TestUnlinkWhileHeldBreaksMutualExclusion pins this behavior.
package filelock

import "os"

// OpenLocked opens path with the given flags/perm, validates the opened
// handle is a regular, non-reparse-point file, and acquires an exclusive
// non-blocking advisory lock. Any failure closes the handle. Unlock releases
// the lock and closes the handle.
func OpenLocked(path string, flag int, perm os.FileMode) (*os.File, error) {
	f, err := os.OpenFile(path, flag|openNoFollowFlags, perm)
	if err != nil {
		return nil, err
	}
	if err := validateRegularHandle(f); err != nil {
		f.Close()
		return nil, err
	}
	if err := lockExclusiveNonblock(f); err != nil {
		f.Close()
		return nil, err
	}
	return f, nil
}

// OpenValidated opens path with the platform no-follow flags and validates
// the opened handle exactly as OpenLocked does, without taking a lock. Use
// it for journals and other files that must not be swapped for a symlink.
func OpenValidated(path string, flag int, perm os.FileMode) (*os.File, error) {
	f, err := os.OpenFile(path, flag|openNoFollowFlags, perm)
	if err != nil {
		return nil, err
	}
	if err := validateRegularHandle(f); err != nil {
		f.Close()
		return nil, err
	}
	return f, nil
}

// Unlock releases the lock held on f and closes it.
func Unlock(f *os.File) error {
	e := unlock(f)
	ce := f.Close()
	if e != nil {
		return e
	}
	return ce
}
