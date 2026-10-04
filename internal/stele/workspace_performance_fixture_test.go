package stele

import (
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// requireTools skips a test that needs the tools of a real project: Git for
// the repository state, and Node.js for the TypeScript language adapter.
func requireTools(t *testing.T) {
	t.Helper()
	for _, tool := range []string{"git", "node"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("%s is not installed", tool)
		}
	}
}

// performanceProject writes a project with the two current capabilities of
// bookFixture and the given number of active changes: some anchored, some
// with approved plans, with different task counts.
func performanceProject(t *testing.T, changes int) string {
	t.Helper()
	root := bookFixture(t)
	for number := range changes {
		id := fmt.Sprintf("work%02d", number)
		writeProjectChange(t, root, id, number%4, 3, number%2 == 0)
		if number%3 == 0 {
			approveProjectChange(t, root, id)
		}
	}
	return root
}

// performanceRepository commits a project to a repository on a feature
// branch of main, whose origin points at main, as a clone of a project has.
func performanceRepository(t *testing.T, root string) {
	t.Helper()
	gitCommit(t, root)
	fixtureGit(t, root, "branch", "-M", "main")
	fixtureGit(t, root, "update-ref", "refs/remotes/origin/main", "refs/heads/main")
	fixtureGit(t, root, "symbolic-ref", "refs/remotes/origin/HEAD", "refs/remotes/origin/main")
	fixtureGit(t, root, "switch", "-c", "feature")
}

// countingTools puts wrappers for the tools on PATH that append the tool and
// its first argument to a log and run the real one, and returns a function
// that reads and clears the log. It sees every launch, whatever code started
// it.
func countingTools(t *testing.T, tools ...string) func() []string {
	t.Helper()
	directory := t.TempDir()
	log := filepath.Join(directory, "launches")
	for _, tool := range tools {
		program, err := exec.LookPath(tool)
		if err != nil {
			t.Skipf("%s is not installed", tool)
		}
		script := "#!/bin/sh\necho \"" + tool + " $1\" >> '" + log + "'\nexec '" + program + "' \"$@\"\n"
		//nolint:gosec // A wrapper script must be executable.
		if err := os.WriteFile(filepath.Join(directory, tool), []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", directory+string(os.PathListSeparator)+os.Getenv("PATH"))
	return func() []string {
		content, readErr := os.ReadFile(log)
		if readErr != nil {
			return nil
		}
		if err := os.Remove(log); err != nil {
			t.Fatal(err)
		}
		return strings.Split(strings.TrimSpace(string(content)), "\n")
	}
}

// countingGit counts the launches of git, by subcommand.
func countingGit(t *testing.T) func() []string {
	t.Helper()
	launches := countingTools(t, "git")
	return func() []string {
		subcommands := []string{}
		for _, launch := range launches() {
			subcommands = append(subcommands, strings.TrimPrefix(launch, "git "))
		}
		return subcommands
	}
}

// countingAdapter counts the launches of language adapters, which still run.
func countingAdapter(t *testing.T) *int {
	t.Helper()
	var mutex sync.Mutex
	launches := new(int)
	launch := execLanguageAdapter
	t.Cleanup(func() { execLanguageAdapter = launch })
	execLanguageAdapter = func(directory string, command []string, input []byte, timeout time.Duration) (
		languageExchange, error,
	) {
		mutex.Lock()
		*launches++
		mutex.Unlock()
		return launch(directory, command, input, timeout)
	}
	return launches
}

// recordingFiles counts what a composition asks the disk for: every file
// read, every directory listed, and every file probed.
type recordingFiles struct {
	inner  repoFiles
	mutex  sync.Mutex
	reads  map[string]int
	listed map[string]int
	probes map[string]int
}

func newRecordingFiles(inner repoFiles) *recordingFiles {
	return &recordingFiles{
		inner: inner, reads: map[string]int{}, listed: map[string]int{}, probes: map[string]int{},
	}
}

func (files *recordingFiles) readFile(path string) ([]byte, error) {
	files.mutex.Lock()
	files.reads[path]++
	files.mutex.Unlock()
	return files.inner.readFile(path)
}

func (files *recordingFiles) isFile(path string) bool {
	files.mutex.Lock()
	files.probes[path]++
	files.mutex.Unlock()
	return files.inner.isFile(path)
}

func (files *recordingFiles) walk(directory string, accept func(string) bool) []string {
	return files.walkTree(directory, files.readDir).accepted(accept)
}

func (files *recordingFiles) children(directory string) ([]string, []string) {
	listing := files.childTree(directory, files.readDir)
	return listing.files, listing.directories
}

// readDir counts every listing of a directory that reaches the disk.
func (files *recordingFiles) readDir(directory string) []fs.DirEntry {
	files.mutex.Lock()
	files.listed[directory]++
	files.mutex.Unlock()
	return readDirEntries(directory)
}

func (files *recordingFiles) walkTree(directory string, list dirLister) walkTree {
	disk, _ := files.inner.(diskListing)
	return disk.walkTree(directory, list)
}

func (files *recordingFiles) childTree(directory string, list dirLister) childTree {
	disk, _ := files.inner.(diskListing)
	return disk.childTree(directory, list)
}

// total counts every call in a tally.
func total(tally map[string]int) int {
	sum := 0
	for _, count := range tally {
		sum += count
	}
	return sum
}

// repeated names the keys a tally counts more than once.
func repeated(tally map[string]int) []string {
	names := make([]string, 0)
	for name, count := range tally {
		if count > 1 {
			names = append(names, fmt.Sprintf("%s x%d", name, count))
		}
	}
	return names
}
