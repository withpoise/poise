package stele

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"
)

var errRunInProgress = errors.New("an evidence run is already in progress for this project")

// projectLockDirectory holds the advisory lock files of every project. It is
// outside the project, so taking a lock never changes the reviewed inputs. It
// is one per user: the first user to create a shared one owns it with mode
// 0700, and every other user of the machine could then take no lock.
var projectLockDirectory = func() string {
	return filepath.Join(os.TempDir(), fmt.Sprintf("stele-project-locks-%d", os.Getuid()))
}

// lockFile applies an advisory lock; tests replace it to simulate failures.
var lockFile = syscall.Flock

// lockProjectMutations waits for, then holds, the lock that serializes every
// review, approval, and run-refresh mutation of one project across processes
// and clients.
func lockProjectMutations(root string) (func(), error) {
	return lockProject(root, "mutations", syscall.LOCK_EX)
}

// lockProjectRun holds the lock that allows one evidence run per project at a
// time, or fails at once while another run holds it.
func lockProjectRun(root string) (func(), error) {
	return lockProject(root, "run", syscall.LOCK_EX|syscall.LOCK_NB)
}

func lockProject(root, name string, mode int) (func(), error) {
	absolute, err := absolutePath(root)
	if err != nil {
		return nil, err
	}
	if canonical, resolveErr := filepath.EvalSymlinks(absolute); resolveErr == nil {
		absolute = canonical
	}
	digest := sha256.Sum256([]byte(absolute))
	directory := projectLockDirectory()
	if err := os.MkdirAll(directory, 0o700); err != nil {
		return nil, fmt.Errorf("create project lock directory: %w", err)
	}
	path := filepath.Join(directory, hex.EncodeToString(digest[:])+"."+name+".lock")
	file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, fmt.Errorf("open project lock: %w", err)
	}
	if err := lockFile(int(file.Fd()), mode); err != nil {
		_ = file.Close()
		if errors.Is(err, syscall.EWOULDBLOCK) {
			return nil, errRunInProgress
		}
		return nil, fmt.Errorf("acquire project lock: %w", err)
	}
	return func() {
		_ = syscall.Flock(int(file.Fd()), syscall.LOCK_UN)
		_ = file.Close()
	}, nil
}
