package stele

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

// Each user has its own lock directory, so a directory another user created
// first never refuses this user's locks.
func TestProjectLocksArePerUser(t *testing.T) {
	want := filepath.Join(os.TempDir(), fmt.Sprintf("stele-project-locks-%d", os.Getuid()))
	if got := projectLockDirectory(); got != want {
		t.Fatalf("lock directory = %s, want %s", got, want)
	}
}
