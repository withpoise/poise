package stele

import (
	"errors"
	"path/filepath"
	"testing"
)

// blockProjectLocks makes every project lock fail until the test ends or
// release is called.
func blockProjectLocks(t *testing.T) (release func()) {
	t.Helper()
	lockDirectory := projectLockDirectory
	t.Cleanup(func() { projectLockDirectory = lockDirectory })
	blocked := filepath.Join(t.TempDir(), "file")
	writeFixture(t, filepath.Dir(blocked), "file", "")
	projectLockDirectory = func() string { return filepath.Join(blocked, "locks") }
	return func() { projectLockDirectory = lockDirectory }
}

// failCoordinationWrites makes every event write fail.
func failCoordinationWrites(t *testing.T) error {
	t.Helper()
	original := writeCoordinationFile
	t.Cleanup(func() { writeCoordinationFile = original })
	failing := errors.New("disk full")
	writeCoordinationFile = func(string, any) error { return failing }
	return failing
}

func TestCoordinationWritesAndLocksReportFailures(t *testing.T) {
	stubArchiveOpenSpec(t)
	root, digest := archiveFixture(t)
	failing := failCoordinationWrites(t)
	runArchiveOpenSpec = movingArchive(func(string) error { return nil })
	if _, err := ArchiveChange(ArchiveRequest{
		Root: root, Change: "example", ExpectedDigest: digest,
		Actor: ArchiveActor{Reviewer: "Ada", Via: "cli"},
	}); !errors.Is(err, failing) {
		t.Fatalf("archive event failure = %v", err)
	}
	writeCoordinationFile = writeJSON
	release := blockProjectLocks(t)
	if err := writeUIDecision(root, PlanDecision{}, nil, nil); err == nil {
		t.Fatal("a UI decision was written without the lock")
	}
	release()
}
