package stele

import (
	"io/fs"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// computationMemo is the optional part of repository files that keeps what
// one composition computed from them, so a computation that depends only on
// the project, not on the scope being composed, runs once. A computation
// asks for it with a type assertion and runs directly without one.
type computationMemo interface {
	memoize(key string, compute func() any) any
}

// memoized runs compute once per key within a composition over files that
// keep computations, and on every call otherwise. The value it returns is
// shared by every caller of the composition and must not be changed.
func memoized[T any](files repoFiles, key string, compute func() T) T {
	memo, shared := files.(computationMemo)
	if !shared {
		return compute()
	}
	value, _ := memo.memoize(key, func() any { return compute() }).(T)
	return value
}

// gitSource is the optional part of repository files that runs the Git
// queries of one composition once each, and records them in its read set.
type gitSource interface {
	// gitOutput runs a Git query in a directory.
	gitOutput(root string, arguments ...string) ([]byte, bool)
	// gitMemo runs a query that a function other than gitOutput performs.
	gitMemo(key string, run func() ([]byte, bool)) ([]byte, bool)
	// gitRevisionFiles reads files as they were at a revision.
	gitRevisionFiles(root, revision string, paths []string) map[string][]byte
}

// repoGit runs a Git query through the composition's files when they keep
// Git queries, and directly otherwise.
func repoGit(files repoFiles, root string, arguments ...string) ([]byte, bool) {
	if source, shared := files.(gitSource); shared {
		return source.gitOutput(root, arguments...)
	}
	return executeReviewGit(root, arguments...)
}

// repoGitMemo runs a query once per key within a composition.
func repoGitMemo(files repoFiles, key string, run func() ([]byte, bool)) ([]byte, bool) {
	if source, shared := files.(gitSource); shared {
		return source.gitMemo(key, run)
	}
	return run()
}

// repoRevisionFiles reads files at a revision, once each per composition.
func repoRevisionFiles(files repoFiles, root, revision string, paths []string) map[string][]byte {
	if source, shared := files.(gitSource); shared {
		return source.gitRevisionFiles(root, revision, paths)
	}
	return revisionFiles(root, revision, paths)
}

// trackedFiles wraps repository files for the length of one composition. It
// reads each file, lists each directory, and runs each Git query once, keeps
// what the composition computed from them, and, when it records, notes
// everything it was given in a readSet, so the composition can later be
// compared with the project.
//
// @implements req.workspaceperformance.7e6de2b6bb3e Compose each shared input of a snapshot once
type trackedFiles struct {
	base repoFiles
	// disk is the base when it reads the disk, and nil otherwise; only disk
	// files can be stamped.
	disk  diskListing
	store *contentStore
	set   *readSet
	now   func() time.Time

	mutex   sync.Mutex
	cells   map[string]*trackedCell
	objects map[string]revisionFile
}

// trackedCell holds the one answer to one question.
type trackedCell struct {
	once        sync.Once
	content     []byte
	err         error
	found       bool
	files, dirs []string
	listed      []fs.DirEntry
	tree        walkTree
	value       any
}

// revisionFile is a file at a revision as Git gave it.
type revisionFile struct {
	content []byte
	found   bool
}

// diskListing is the repository files that read the disk. They list what a
// walk or a directory holds before any accept predicate applies, which is
// what lets the composition list each directory once for every predicate.
type diskListing interface {
	readDir(directory string) []fs.DirEntry
	walkTree(directory string, list dirLister) walkTree
	childTree(directory string, list dirLister) childTree
}

// newTrackedFiles wraps files for one composition. A read set and a content
// store make it record; without them it only shares.
func newTrackedFiles(base repoFiles, store *contentStore, set *readSet) *trackedFiles {
	tracked := &trackedFiles{
		base: base, store: store, set: set, now: time.Now, cells: map[string]*trackedCell{},
		objects: map[string]revisionFile{},
	}
	if disk, reads := base.(diskListing); reads {
		tracked.disk = disk
	}
	return tracked
}

// recording reports whether the composition records what it reads.
func (tracked *trackedFiles) recording() bool {
	return tracked.set != nil && tracked.disk != nil
}

func (tracked *trackedFiles) cell(key string) *trackedCell {
	tracked.mutex.Lock()
	defer tracked.mutex.Unlock()
	entry, known := tracked.cells[key]
	if !known {
		entry = &trackedCell{}
		tracked.cells[key] = entry
	}
	return entry
}

func (tracked *trackedFiles) memoize(key string, compute func() any) any {
	entry := tracked.cell("memo\x00" + key)
	entry.once.Do(func() { entry.value = compute() })
	return entry.value
}

func (tracked *trackedFiles) readFile(path string) ([]byte, error) {
	entry := tracked.cell("read\x00" + path)
	entry.once.Do(func() { entry.content, entry.err = tracked.load(path) })
	return entry.content, entry.err
}

// load reads a file, from the kept content when its stamp has not moved.
// The stamp is taken before the read, so a change in between makes the
// recorded stamp older than the content, which the next comparison reports.
func (tracked *trackedFiles) load(path string) ([]byte, error) {
	if !tracked.recording() {
		return tracked.base.readFile(path)
	}
	taken := tracked.now()
	stamp := stampOf(path)
	if content, kept := tracked.store.lookup(path, stamp); kept {
		tracked.set.addPath(path, stamp, "")
		return content, nil
	}
	content, err := tracked.base.readFile(path)
	racy := stamp.racy(taken)
	digest := ""
	if racy && err == nil {
		digest = sha256Hex(content)
	}
	tracked.set.addPath(path, stamp, digest)
	if err == nil && !racy {
		tracked.store.keep(path, stamp, content)
	}
	return content, err
}

func (tracked *trackedFiles) isFile(path string) bool {
	entry := tracked.cell("file\x00" + path)
	entry.once.Do(func() {
		var stamp pathStamp
		if tracked.recording() {
			stamp = stampOf(path)
		}
		entry.found = tracked.base.isFile(path)
		if tracked.recording() {
			tracked.set.addPath(path, stamp, "")
		}
	})
	return entry.found
}

func (tracked *trackedFiles) children(directory string) ([]string, []string) {
	entry := tracked.cell("children\x00" + directory)
	entry.once.Do(func() {
		if tracked.disk == nil {
			entry.files, entry.dirs = tracked.base.children(directory)
			return
		}
		tracked.recordPath(directory)
		listing := tracked.disk.childTree(directory, tracked.entries)
		entry.files, entry.dirs = listing.files, listing.directories
		for _, name := range listing.links {
			tracked.recordLink(filepath.Join(directory, name))
		}
	})
	return entry.files, entry.dirs
}

func (tracked *trackedFiles) walk(directory string, accept func(string) bool) []string {
	if tracked.disk == nil {
		return tracked.base.walk(directory, accept)
	}
	entry := tracked.cell("walk\x00" + directory)
	entry.once.Do(func() {
		tracked.recordPath(directory)
		entry.tree = tracked.disk.walkTree(directory, tracked.entries)
		for _, link := range entry.tree.links {
			tracked.recordLink(link)
		}
	})
	return entry.tree.accepted(accept)
}

// recordPath notes the stamp of a path a listing was asked for, before it
// is listed: a link that leads somewhere else changes it.
func (tracked *trackedFiles) recordPath(path string) {
	if tracked.recording() {
		tracked.set.addPath(path, stampOf(path), "")
	}
}

// entries lists a directory once, noting its stamp, and its names when the
// stamp cannot be trusted, before it reads them.
func (tracked *trackedFiles) entries(directory string) []fs.DirEntry {
	entry := tracked.cell("entries\x00" + directory)
	entry.once.Do(func() {
		if tracked.recording() {
			taken := tracked.now()
			stamp := stampOf(directory)
			names := ""
			if stamp.racy(taken) {
				names = namesDigest(directory)
			}
			tracked.set.addDir(directory, stamp, names)
		}
		entry.listed = tracked.disk.readDir(directory)
	})
	return entry.listed
}

// recordLink notes a symbolic link's stamp and where it leads.
func (tracked *trackedFiles) recordLink(path string) {
	if tracked.recording() {
		tracked.set.addPath(path, stampOf(path), "")
		tracked.set.addLink(path, resolveLink(path))
	}
}

func (tracked *trackedFiles) gitOutput(root string, arguments ...string) ([]byte, bool) {
	key := "git\x00" + root + "\x00" + strings.Join(arguments, "\x00")
	return tracked.gitMemo(key, func() ([]byte, bool) { return executeReviewGit(root, arguments...) })
}

func (tracked *trackedFiles) gitMemo(key string, run func() ([]byte, bool)) ([]byte, bool) {
	entry := tracked.cell("gitmemo\x00" + key)
	entry.once.Do(func() {
		entry.content, entry.found = run()
		if tracked.recording() {
			digest := gitDigest(entry.content, entry.found)
			tracked.set.addGit(key, func() string { return gitDigest(run()) }, digest)
		}
	})
	return entry.content, entry.found
}

// gitDigest fingerprints a Git query's answer, including whether it failed.
func gitDigest(output []byte, ok bool) string {
	return choose(ok, "ok:", "failed:") + sha256Hex(output)
}

func (tracked *trackedFiles) gitRevisionFiles(root, revision string, paths []string) map[string][]byte {
	result := make(map[string][]byte, len(paths))
	unknown := make([]string, 0, len(paths))
	tracked.mutex.Lock()
	for _, path := range paths {
		if known, asked := tracked.objects[revision+"\x00"+path]; !asked {
			unknown = append(unknown, path)
		} else if known.found {
			result[path] = known.content
		}
	}
	tracked.mutex.Unlock()
	if len(unknown) == 0 {
		return result
	}
	found := revisionFiles(root, revision, unknown)
	missing := make([]string, 0)
	tracked.mutex.Lock()
	for _, path := range unknown {
		content, present := found[path]
		tracked.objects[revision+"\x00"+path] = revisionFile{content: content, found: present}
		if present {
			result[path] = content
		} else {
			missing = append(missing, path)
		}
	}
	tracked.mutex.Unlock()
	if tracked.recording() && len(missing) > 0 {
		tracked.set.addMissing(root, revision, missing)
	}
	return result
}

// shareCompositionInputs switches the sharing of one composition off, for the
// tests that compare it with a composition in which every scope reads on its
// own.
var shareCompositionInputs = true

// compositionFiles gives a composition the files it shares its reads over:
// the files themselves when they already are the shared files of a host's
// composition, and a new tracked wrapper otherwise.
func compositionFiles(files repoFiles) repoFiles {
	if files == nil {
		files = diskFiles{}
	}
	if _, shared := files.(*trackedFiles); shared || !shareCompositionInputs {
		return files
	}
	return newTrackedFiles(files, nil, nil)
}
