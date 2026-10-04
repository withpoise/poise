package stele

import (
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

// measuringFiles counts what a composition asks of the repository files, for
// the figures in the design's Results section. It wraps the files below any
// cache, so it counts what reaches the disk.
type measuringFiles struct {
	repoFiles
	mutex *sync.Mutex
	count *measureCounts
}

type measureCounts struct {
	reads, missing, readBytes, isFiles, children, walks, listings int
	paths                                                         map[string]int
}

func (counts *measureCounts) reset() { *counts = measureCounts{paths: map[string]int{}} }

func (files measuringFiles) readFile(path string) ([]byte, error) {
	content, err := files.repoFiles.readFile(path)
	files.mutex.Lock()
	files.count.reads++
	if err != nil {
		files.count.missing++
	}
	files.count.readBytes += len(content)
	files.count.paths[path]++
	files.mutex.Unlock()
	return content, err
}

func (files measuringFiles) isFile(path string) bool {
	files.mutex.Lock()
	files.count.isFiles++
	files.mutex.Unlock()
	return files.repoFiles.isFile(path)
}

// readDir counts a directory listing that reaches the disk.
func (files measuringFiles) readDir(directory string) []fs.DirEntry {
	files.mutex.Lock()
	files.count.listings++
	files.mutex.Unlock()
	return readDirEntries(directory)
}

func (files measuringFiles) walkTree(directory string, list dirLister) walkTree {
	disk, _ := files.repoFiles.(diskListing)
	return disk.walkTree(directory, list)
}

func (files measuringFiles) childTree(directory string, list dirLister) childTree {
	disk, _ := files.repoFiles.(diskListing)
	return disk.childTree(directory, list)
}

func (files measuringFiles) children(directory string) ([]string, []string) {
	files.mutex.Lock()
	files.count.children++
	files.mutex.Unlock()
	return files.repoFiles.children(directory)
}

func (files measuringFiles) walk(directory string, accept func(string) bool) []string {
	files.mutex.Lock()
	files.count.walks++
	files.mutex.Unlock()
	return files.repoFiles.walk(directory, accept)
}

// processCPU is the user and system time this process and the processes it
// started and waited for have used, which the load of other processes on the
// machine does not change.
func processCPU() time.Duration {
	total := time.Duration(0)
	for _, who := range []int{syscall.RUSAGE_SELF, syscall.RUSAGE_CHILDREN} {
		var usage syscall.Rusage
		if err := syscall.Getrusage(who, &usage); err == nil {
			total += time.Duration(usage.Utime.Nano() + usage.Stime.Nano())
		}
	}
	return total
}

// measureGitWrapper puts a git on PATH that logs each launch and runs the
// real one, and returns the log's path.
func measureGitWrapper(t *testing.T) string {
	t.Helper()
	program, err := exec.LookPath("git")
	if err != nil {
		t.Skip("git is not installed")
	}
	directory := t.TempDir()
	log := filepath.Join(directory, "git.log")
	script := "#!/bin/sh\necho \"$1\" >> '" + log + "'\nexec '" + program + "' \"$@\"\n"
	//nolint:gosec // A wrapper script must be executable.
	if err := os.WriteFile(filepath.Join(directory, "git"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", directory+string(os.PathListSeparator)+os.Getenv("PATH"))
	return log
}

func measureGitLaunches(t *testing.T, log string) int {
	t.Helper()
	content, err := os.ReadFile(log)
	if err != nil {
		return 0
	}
	return len(strings.Split(strings.TrimSpace(string(content)), "\n"))
}

// TestMeasureWorkspaceRoutes prints the counts and times of the workspace
// routes over a project, for design.md. It runs only when STELE_MEASURE_ROOT
// names the project; STELE_MEASURE_EDIT names a file to append to, and
// STELE_MEASURE_CHANGE the change whose snapshot is requested.
func TestMeasureWorkspaceRoutes(t *testing.T) {
	root := os.Getenv("STELE_MEASURE_ROOT")
	if root == "" {
		t.Skip("set STELE_MEASURE_ROOT to measure")
	}
	edit, change := os.Getenv("STELE_MEASURE_EDIT"), os.Getenv("STELE_MEASURE_CHANGE")
	hostClient.Timeout = 0
	log := measureGitWrapper(t)
	var mutex sync.Mutex
	counts := &measureCounts{paths: map[string]int{}}
	launches := 0
	launch := execLanguageAdapter
	t.Cleanup(func() { execLanguageAdapter = launch })
	adapterCPU := time.Duration(0)
	execLanguageAdapter = func(directory string, command []string, input []byte, timeout time.Duration) (
		languageExchange, error,
	) {
		var before, after syscall.Rusage
		_ = syscall.Getrusage(syscall.RUSAGE_CHILDREN, &before)
		exchange, err := launch(directory, command, input, timeout)
		_ = syscall.Getrusage(syscall.RUSAGE_CHILDREN, &after)
		mutex.Lock()
		launches++
		adapterCPU += time.Duration(after.Utime.Nano() + after.Stime.Nano() - before.Utime.Nano() - before.Stime.Nano())
		mutex.Unlock()
		return exchange, err
	}
	newPage := func() string {
		languageMemo.Clear()
		backend, err := newDiskMCPReviewBackend(root)
		if err != nil {
			t.Fatal(err)
		}
		measured := measuringFiles{repoFiles: backend.files, mutex: &mutex, count: counts}
		backend.files, backend.backend = measured, backendWithFiles(backend.backend, measured)
		backend.cache.base = measured
		return startWorkspaceHost(t, backend, backend.root, workspaceRendererDir(t, "", nil))
	}
	routes := map[string]string{
		"api/changes": "api/changes", "api/project": "api/project",
		"api/project?outline=1": "api/project?outline=1",
		"api/snapshot":          "api/snapshot?change=" + change + "&phase=implementation",
	}
	request := func(label, page string, names ...string) {
		mutex.Lock()
		counts.reset()
		launches, adapterCPU = 0, 0
		mutex.Unlock()
		_ = os.Remove(log)
		start, cpuStart := time.Now(), processCPU()
		sizes := make([]string, 0, len(names))
		for _, name := range names {
			status, body := hostGet(t, page, routes[name])
			if status != 200 {
				t.Fatalf("%s: status %d: %s", name, status, body)
			}
			sizes = append(sizes, fmt.Sprintf("%dB", len(body)))
		}
		wall, cpu := time.Since(start), processCPU()-cpuStart
		mutex.Lock()
		repeated := 0
		for _, number := range counts.paths {
			if number > 1 {
				repeated += number - 1
			}
		}
		fmt.Printf("MEASURE %-8s %-34s wall=%7.2fs cpu=%6.2fs reads=%6d (%d failed, %7.1f MB, %d repeats of %d files) ",
			label, strings.Join(names, "+"), wall.Seconds(), cpu.Seconds(), counts.reads, counts.missing,
			float64(counts.readBytes)/1e6, repeated, len(counts.paths))
		fmt.Printf("isFile=%5d children=%5d walks=%5d listings=%5d git=%3d adapters=%d (%.2fs cpu) out=%s\n",
			counts.isFiles, counts.children, counts.walks, counts.listings, measureGitLaunches(t, log), launches,
			adapterCPU.Seconds(), strings.Join(sizes, ","))
		mutex.Unlock()
	}
	only := os.Getenv("STELE_MEASURE_ONLY")
	for _, name := range []string{"api/changes", "api/project?outline=1", "api/project", "api/snapshot"} {
		if (name == "api/snapshot" && change == "") || edit != "" || (only != "" && only != name) {
			continue
		}
		request("cold", newPage(), name)
	}
	if only != "" {
		return
	}
	page := newPage()
	pageLoad := []string{"api/changes", "api/project?outline=1"}
	if change != "" {
		pageLoad = append(pageLoad, "api/snapshot")
	}
	request("cold", page, pageLoad...)
	request("warm", page, pageLoad...)
	if edit != "" {
		file := filepath.Join(root, filepath.FromSlash(edit))
		handle, err := os.OpenFile(file, os.O_APPEND|os.O_WRONLY, 0)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := handle.WriteString("\n"); err != nil {
			t.Fatal(err)
		}
		if err := handle.Close(); err != nil {
			t.Fatal(err)
		}
		request("edited", page, pageLoad...)
		request("rewarm", page, pageLoad...)
	}
}
