package stele

import (
	"maps"
	"os"
	"path/filepath"
	"sync"
)

// readSet is what one composition read from the project: the stamp of every
// file and directory it read, listed, or looked up, with the files and
// directories it found missing, the resolution of every symbolic link it
// met, and the digest of the output of every Git query it ran. A composition
// is current while the project still gives all of it back.
//
// It is recorded as the composition runs, not listed by hand, so an input a
// later feature reads is covered without anyone naming it.
type readSet struct {
	mutex   sync.Mutex
	paths   map[string]pathRead
	dirs    map[string]dirRead
	links   map[string]string
	git     map[string]gitRead
	objects map[string]*objectRead
}

// pathRead is a path's stamp when it was first read. A stamp too close to
// the time it was taken to be trusted also keeps the digest of the content.
type pathRead struct {
	stamp  pathStamp
	digest string
}

// dirRead is a directory's stamp when it was first listed, and, for a stamp
// that cannot be trusted, the digest of its names.
type dirRead struct {
	stamp pathStamp
	names string
}

// gitRead is a Git query: it runs again and gives the digest of its output.
type gitRead struct {
	again  func() string
	digest string
}

// objectRead is the files a revision did not have when they were asked for.
// A file at a revision cannot change, but a revision that arrives later, by
// a fetch, can supply one that was missing.
type objectRead struct {
	root, revision string
	missing        []string
}

func newReadSet() *readSet {
	return &readSet{
		paths: map[string]pathRead{}, dirs: map[string]dirRead{}, links: map[string]string{},
		git: map[string]gitRead{}, objects: map[string]*objectRead{},
	}
}

// addPath records a path's stamp, unless an earlier read recorded one: a
// change after the first read is the change that makes the set stale.
func (set *readSet) addPath(path string, stamp pathStamp, digest string) {
	set.mutex.Lock()
	defer set.mutex.Unlock()
	if _, known := set.paths[path]; !known {
		set.paths[path] = pathRead{stamp: stamp, digest: digest}
	}
}

func (set *readSet) addDir(path string, stamp pathStamp, names string) {
	set.mutex.Lock()
	defer set.mutex.Unlock()
	if _, known := set.dirs[path]; !known {
		set.dirs[path] = dirRead{stamp: stamp, names: names}
	}
}

func (set *readSet) addLink(path, resolved string) {
	set.mutex.Lock()
	defer set.mutex.Unlock()
	if _, known := set.links[path]; !known {
		set.links[path] = resolved
	}
}

func (set *readSet) addGit(key string, again func() string, digest string) {
	set.mutex.Lock()
	defer set.mutex.Unlock()
	if _, known := set.git[key]; !known {
		set.git[key] = gitRead{again: again, digest: digest}
	}
}

func (set *readSet) addMissing(root, revision string, paths []string) {
	set.mutex.Lock()
	defer set.mutex.Unlock()
	key := root + "\x00" + revision
	if set.objects[key] == nil {
		set.objects[key] = &objectRead{root: root, revision: revision}
	}
	set.objects[key].missing = append(set.objects[key].missing, paths...)
}

// size counts what the set holds.
func (set *readSet) size() int {
	set.mutex.Lock()
	defer set.mutex.Unlock()
	return len(set.paths) + len(set.dirs) + len(set.links) + len(set.git) + len(set.objects)
}

// current reports whether the project still gives back everything the set
// holds, as of the call. The stat comparisons come first because they are
// cheap; the Git queries run last.
//
// @implements req.workspaceperformance.1460b4d2b53e Never serve state older than the project
func (set *readSet) current() bool {
	set.mutex.Lock()
	paths, dirs, links := maps.Clone(set.paths), maps.Clone(set.dirs), maps.Clone(set.links)
	git, objects := maps.Clone(set.git), maps.Clone(set.objects)
	set.mutex.Unlock()
	for path, read := range paths {
		if !read.holds(path) {
			return false
		}
	}
	for path, read := range dirs {
		if !read.holds(path) {
			return false
		}
	}
	for path, resolved := range links {
		if resolveLink(path) != resolved {
			return false
		}
	}
	for _, read := range git {
		if read.again() != read.digest {
			return false
		}
	}
	for _, read := range objects {
		if len(revisionFiles(read.root, read.revision, read.missing)) > 0 {
			return false
		}
	}
	return true
}

// holds reports whether the path still has its stamp and, when the stamp
// could not be trusted, its content.
func (read pathRead) holds(path string) bool {
	if stampOf(path) != read.stamp {
		return false
	}
	if read.digest == "" {
		return true
	}
	content, err := os.ReadFile(path)
	return err == nil && sha256Hex(content) == read.digest
}

func (read dirRead) holds(path string) bool {
	if stampOf(path) != read.stamp {
		return false
	}
	return read.names == "" || namesDigest(path) == read.names
}

// resolveLink is where a path leads once its links are followed, or "" when
// it leads nowhere.
func resolveLink(path string) string {
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		return ""
	}
	return resolved
}
