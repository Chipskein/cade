package ingestrun

import "errors"

// ErrLocked means another process holds the lock.
var ErrLocked = errors.New("another cade process holds the lock")

// Lock keeps a second ingestion from running at the same time: two would
// compete for the database and the GPU.
type Lock interface {
	// Acquire takes the lock without waiting, or fails with ErrLocked.
	Acquire() (release func(), err error)
}

// FileLock is a lock on a file in Dir.
type FileLock struct {
	Dir Dir
	// ForDaemon locks the daemon's file instead of the ingestion's (#109):
	// both may run at once, two of either may not.
	ForDaemon bool
}

func (l FileLock) path() string {
	if l.ForDaemon {
		return l.Dir.DaemonLockPath()
	}
	return l.Dir.LockPath()
}
