package stele

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// composePages composes the pages of a project and of a change as canonical
// bytes, keyed by what was asked.
func composePages(t *testing.T, root string, files repoFiles) map[string][]byte {
	t.Helper()
	pages := map[string][]byte{}
	for name, request := range map[string]ProjectRequest{
		"outline": {Outline: true}, "complete": {}, "capability": {Capabilities: []string{"alpha"}},
	} {
		request.files = files
		snapshot, err := ComposeProjectSnapshot(root, request)
		if err != nil {
			t.Fatal(err)
		}
		if pages["project "+name], err = CanonicalProjectJSON(snapshot); err != nil {
			t.Fatal(err)
		}
	}
	for _, scope := range []ReviewScope{{Kind: "specs", ID: "specs"}, {Kind: "change", ID: "work00"}} {
		for _, phase := range []string{reviewPhaseImplementation, reviewPhasePlan} {
			if scope.Kind == "specs" && phase == reviewPhasePlan {
				continue
			}
			snapshot, err := ComposeReviewSnapshot(root, ReviewRequest{Phase: phase, Scope: scope, files: files})
			if err != nil {
				t.Fatal(err)
			}
			if pages["review "+scope.Kind+" "+phase], err = CanonicalReviewJSON(snapshot); err != nil {
				t.Fatal(err)
			}
		}
	}
	return pages
}

// @verifies scn.workspaceperformance.c9b2157085a7.unit
func TestOneCompositionReadsEachFileAndListsEachDirectoryOnce(t *testing.T) {
	requireTools(t)
	reads := map[int]int{}
	for _, changes := range []int{12, 24, 36} {
		root := performanceProject(t, changes)
		performanceRepository(t, root)
		files := newRecordingFiles(diskFiles{})
		if _, err := ComposeProjectSnapshot(root, ProjectRequest{files: files}); err != nil {
			t.Fatal(err)
		}
		if again := repeated(files.reads); len(again) > 0 {
			t.Fatalf("%d changes: files read more than once: %v", changes, again)
		}
		if again := repeated(files.listed); len(again) > 0 {
			t.Fatalf("%d changes: directories listed more than once: %v", changes, again)
		}
		if len(files.reads) == 0 || len(files.listed) == 0 {
			t.Fatalf("%d changes: nothing was recorded: %d reads, %d listings", changes, len(files.reads),
				len(files.listed))
		}
		reads[changes] = total(files.reads)
	}
	// The fixture repeats its kinds of change every twelve changes, so reads
	// that grow with the project, and not with changes times project, grow by
	// the same amount for each twelve.
	if first, second := reads[24]-reads[12], reads[36]-reads[24]; first != second {
		t.Fatalf("twelve more changes added %d reads, then %d: %v", first, second, reads)
	}
}

// @verifies scn.workspaceperformance.7f45a57b5447.unit
func TestSharedCompositionGivesTheBytesOfOneThatSharesNothing(t *testing.T) {
	requireTools(t)
	root := performanceProject(t, 5)
	performanceRepository(t, root)
	writeFixture(t, root, "notes.txt", "untracked\n")
	shared := composePages(t, root, nil)
	shareCompositionInputs = false
	t.Cleanup(func() { shareCompositionInputs = true })
	alone := composePages(t, root, nil)
	for name, page := range shared {
		if !bytes.Equal(page, alone[name]) {
			t.Fatalf("%s differs between a shared composition and one that shares nothing", name)
		}
	}
	if len(shared) != 6 {
		t.Fatalf("composed %d pages, want 6", len(shared))
	}
}

func TestComputationsAreSharedOnlyThroughTheMemoOfAComposition(t *testing.T) {
	calls := 0
	compute := func() int {
		calls++
		return calls
	}
	first, second := memoized(diskFiles{}, "k", compute), memoized(diskFiles{}, "k", compute)
	if first != 1 || second != 2 {
		t.Fatalf("files without a memo gave %d then %d", first, second)
	}
	calls = 0
	tracked := newTrackedFiles(diskFiles{}, nil, nil)
	first, second = memoized(tracked, "k", compute), memoized(tracked, "k", compute)
	if first != 1 || second != 1 {
		t.Fatalf("a memo gave %d then %d, want the first twice", first, second)
	}
	if other := memoized(tracked, "other", compute); other != 2 {
		t.Fatalf("another key gave %d, want a new computation", other)
	}
}

// walkNames lists the files a walk accepts, relative to root.
func walkNames(root string, files repoFiles, accept func(string) bool) []string {
	names := []string{}
	for _, path := range files.walk(root, accept) {
		relative, _ := filepath.Rel(root, path)
		names = append(names, filepath.ToSlash(relative))
	}
	return names
}

func TestTrackedFilesAnswerLikeTheFilesTheyWrap(t *testing.T) {
	root := t.TempDir()
	writeFixture(t, root, "a/one.md", "one")
	writeFixture(t, root, "a/two.txt", "two")
	writeFixture(t, root, "a/node_modules/skipped.md", "skipped")
	writeFixture(t, root, "b/three.md", "three")
	for name, base := range map[string]repoFiles{"disk": diskFiles{}, "other": hiddenDiskFiles{diskFiles{}}} {
		tracked := newTrackedFiles(base, nil, nil)
		markdown := func(path string) bool { return strings.HasSuffix(path, ".md") }
		got, want := walkNames(root, tracked, markdown), walkNames(root, base, markdown)
		if !slices.Equal(got, want) {
			t.Fatalf("%s: walk = %v, want %v", name, got, want)
		}
		everything := func(string) bool { return true }
		got, want = walkNames(root, tracked, everything), walkNames(root, base, everything)
		if !slices.Equal(got, want) {
			t.Fatalf("%s: second walk = %v, want %v", name, got, want)
		}
		files, directories := tracked.children(filepath.Join(root, "a"))
		wantFiles, wantDirectories := base.children(filepath.Join(root, "a"))
		if !slices.Equal(files, wantFiles) || !slices.Equal(directories, wantDirectories) {
			t.Fatalf("%s: children = %v %v, want %v %v", name, files, directories, wantFiles, wantDirectories)
		}
		content, err := tracked.readFile(filepath.Join(root, "a/one.md"))
		if err != nil || string(content) != "one" {
			t.Fatalf("%s: read = %q, %v", name, content, err)
		}
		if _, err := tracked.readFile(filepath.Join(root, "missing.md")); !errors.Is(err, fs.ErrNotExist) {
			t.Fatalf("%s: a missing file gave %v", name, err)
		}
		if !tracked.isFile(filepath.Join(root, "b/three.md")) || tracked.isFile(filepath.Join(root, "b")) {
			t.Fatalf("%s: isFile is wrong", name)
		}
	}
}

// hiddenDiskFiles reads the disk without saying so, as the files of the
// language server do: they cannot be stamped or listed once for every walk.
type hiddenDiskFiles struct{ inner diskFiles }

func (files hiddenDiskFiles) readFile(path string) ([]byte, error) { return files.inner.readFile(path) }

func (files hiddenDiskFiles) isFile(path string) bool { return files.inner.isFile(path) }

func (files hiddenDiskFiles) children(directory string) ([]string, []string) {
	return files.inner.children(directory)
}

func (files hiddenDiskFiles) walk(directory string, accept func(string) bool) []string {
	return files.inner.walk(directory, accept)
}

func TestTrackedFilesAnswerEachQuestionOnce(t *testing.T) {
	root := t.TempDir()
	writeFixture(t, root, "a/one.md", "one")
	recorded := newRecordingFiles(diskFiles{})
	tracked := newTrackedFiles(recorded, nil, nil)
	for range 3 {
		_, _ = tracked.readFile(filepath.Join(root, "a/one.md"))
		_ = tracked.isFile(filepath.Join(root, "a/one.md"))
		_, _ = tracked.children(filepath.Join(root, "a"))
		_ = tracked.walk(root, func(string) bool { return true })
	}
	if total(recorded.reads) != 1 || total(recorded.probes) != 1 {
		t.Fatalf("reads %v, probes %v, want one of each", recorded.reads, recorded.probes)
	}
	if again := repeated(recorded.listed); len(again) > 0 {
		t.Fatalf("directories listed more than once: %v", again)
	}
}

// symlinkTo makes a symbolic link, skipping the test where none can be made.
func symlinkTo(t *testing.T, target, link string) {
	t.Helper()
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("no symbolic links: %v", err)
	}
}

func TestRootedTreeResolvesLinksAsItsFilesDo(t *testing.T) {
	root, err := canonicalProjectRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	writeFixture(t, root, "src/real.md", "real")
	outside := t.TempDir()
	writeFixture(t, outside, "secret.md", "secret")
	symlinkTo(t, filepath.Join(root, "src", "real.md"), filepath.Join(root, "src", "inside.md"))
	symlinkTo(t, filepath.Join(outside, "secret.md"), filepath.Join(root, "src", "outside.md"))
	rooted := rootedDiskFiles{root: root}
	markdown := func(path string) bool { return strings.HasSuffix(path, ".md") }
	tracked := newTrackedFiles(rooted, nil, newReadSet())
	want, got := walkNames(root, rooted, markdown), walkNames(root, tracked, markdown)
	if !slices.Equal(got, want) || !slices.Equal(got, []string{"src/inside.md", "src/real.md"}) {
		t.Fatalf("walk = %v, rooted files give %v", got, want)
	}
	names, _ := tracked.children(filepath.Join(root, "src"))
	if !slices.Equal(names, []string{"inside.md", "real.md"}) {
		t.Fatalf("children = %v", names)
	}
	if _, err := tracked.readFile(filepath.Join(root, "src", "outside.md")); err == nil {
		t.Fatal("a link out of the project was read")
	}
	if tracked.walk(filepath.Join(root, "missing"), markdown) != nil {
		t.Fatal("a directory that is not there listed files")
	}
	if !tracked.set.current() {
		t.Fatal("the composition is stale before anything changed")
	}
	if err := os.Remove(filepath.Join(root, "src", "inside.md")); err != nil {
		t.Fatal(err)
	}
	symlinkTo(t, filepath.Join(root, "src", "real.md"), filepath.Join(root, "src", "inside.md"))
	if tracked.set.current() {
		t.Fatal("a link made again was not noticed")
	}
}

func TestDiskFilesWalkAndListLikeBefore(t *testing.T) {
	root := t.TempDir()
	writeFixture(t, root, "x/a.md", "a")
	writeFixture(t, root, "x-y/b.md", "b")
	writeFixture(t, root, "dist/skipped.md", "skipped")
	if err := os.WriteFile(filepath.Join(root, "dist.md"), []byte("d"), 0o644); err != nil {
		t.Fatal(err)
	}
	all := func(string) bool { return true }
	// Paths sort as strings, so the file of x-y precedes the file of x.
	if got := walkNames(root, diskFiles{}, all); !slices.Equal(got, []string{"dist.md", "x-y/b.md", "x/a.md"}) {
		t.Fatalf("walk = %v", got)
	}
	if files := walkFiles(filepath.Join(root, "dist"), all); len(files) != 0 {
		t.Fatalf("a skipped folder walked as the root gave %v", files)
	}
	if files := walkFiles(filepath.Join(root, "absent"), all); files == nil || len(files) != 0 {
		t.Fatalf("an absent root gave %#v, want an empty list", files)
	}
}

// quiet makes a composition take its stamps an hour later, so that no stamp
// is too recent to be trusted: a change time cannot be backdated.
func quiet(tracked *trackedFiles) *trackedFiles {
	tracked.now = func() time.Time { return time.Now().Add(time.Hour) }
	return tracked
}

func TestStampsSeeASameSizeOverwriteWithTheModificationTimeRestored(t *testing.T) {
	root := t.TempDir()
	file := filepath.Join(root, "spec.md")
	writeFixture(t, root, "spec.md", "AAAA")
	before := stampOf(file)
	info, err := os.Stat(file)
	if err != nil {
		t.Fatal(err)
	}
	// The change time moves with the write, which no tool can set back.
	time.Sleep(10 * time.Millisecond)
	writeFixture(t, root, "spec.md", "BBBB")
	if err := os.Chtimes(file, info.ModTime(), info.ModTime()); err != nil {
		t.Fatal(err)
	}
	after := stampOf(file)
	if after.target.size != before.target.size || after.target.modified != before.target.modified {
		t.Fatalf("the overwrite changed the size or the modification time: %v %v", before, after)
	}
	if after == before {
		t.Fatal("a same-size overwrite with the modification time restored has the stamp it had")
	}
}

func TestRacyStampsAreComparedByContent(t *testing.T) {
	root := t.TempDir()
	file := filepath.Join(root, "spec.md")
	writeFixture(t, root, "spec.md", "AAAA")
	tracked := newTrackedFiles(diskFiles{}, nil, newReadSet())
	if _, err := tracked.readFile(file); err != nil {
		t.Fatal(err)
	}
	if read := tracked.set.paths[file]; read.digest == "" {
		t.Fatal("a file written a moment ago was trusted by its stamp")
	}
	if !tracked.set.current() {
		t.Fatal("an unchanged file is stale")
	}
	// A write within the clock's resolution, restored to the same stamp, can
	// only be seen in the content.
	stamp := tracked.set.paths[file]
	writeFixture(t, root, "spec.md", "BBBB")
	tracked.set.paths[file] = pathRead{stamp: stampOf(file), digest: stamp.digest}
	if tracked.set.current() {
		t.Fatal("a racy file whose content changed is current")
	}
	calm := quiet(newTrackedFiles(diskFiles{}, nil, newReadSet()))
	if _, err := calm.readFile(file); err != nil {
		t.Fatal(err)
	}
	if calm.set.paths[file].digest != "" {
		t.Fatal("a file that was quiet for an hour was compared by content")
	}
}

func TestReadSetNoticesEveryKindOfChange(t *testing.T) {
	root := t.TempDir()
	writeFixture(t, root, "dir/read.md", "read")
	writeFixture(t, root, "dir/other.md", "other")
	compose := func() *trackedFiles {
		tracked := quiet(newTrackedFiles(diskFiles{}, nil, newReadSet()))
		_, _ = tracked.readFile(filepath.Join(root, "dir", "read.md"))
		_ = tracked.isFile(filepath.Join(root, "dir", "probed.md"))
		_, _ = tracked.children(filepath.Join(root, "dir"))
		_ = tracked.walk(filepath.Join(root, "dir"), func(string) bool { return true })
		return tracked
	}
	edits := map[string]func(){
		"edit":   func() { writeFixture(t, root, "dir/read.md", "edited, and longer") },
		"create": func() { writeFixture(t, root, "dir/probed.md", "now there") },
		"add":    func() { writeFixture(t, root, "dir/new.md", "new") },
		"delete": func() { _ = os.Remove(filepath.Join(root, "dir", "other.md")) },
		"rename": func() {
			_ = os.Rename(filepath.Join(root, "dir", "other.md"), filepath.Join(root, "dir", "renamed.md"))
		},
		"subdir": func() { writeFixture(t, root, "dir/sub/file.md", "nested") },
		"replace": func() {
			_ = os.Remove(filepath.Join(root, "dir", "read.md"))
			writeFixture(t, root, "dir/read.md", "read")
		},
		"unlisted": func() { writeFixture(t, root, "elsewhere.md", "not read") },
	}
	for name, edit := range edits {
		tracked := compose()
		if !tracked.set.current() {
			t.Fatalf("%s: stale before the edit", name)
		}
		edit()
		if got, want := tracked.set.current(), name == "unlisted"; got != want {
			t.Fatalf("%s: current = %v, want %v", name, got, want)
		}
		if name != "unlisted" {
			_ = os.RemoveAll(root)
			writeFixture(t, root, "dir/read.md", "read")
			writeFixture(t, root, "dir/other.md", "other")
		}
	}
}

func TestReadSetRecordsGitQueriesAndTheRevisionsItAskedFor(t *testing.T) {
	root := t.TempDir()
	original, originalRevisions := executeReviewGit, revisionFiles
	t.Cleanup(func() { executeReviewGit, revisionFiles = original, originalRevisions })
	answer, launches := "one", 0
	executeReviewGit = func(_ string, _ ...string) ([]byte, bool) {
		launches++
		return []byte(answer), true
	}
	available := map[string][]byte{}
	revisionFiles = func(_, _ string, paths []string) map[string][]byte {
		found := map[string][]byte{}
		for _, path := range paths {
			if content, ok := available[path]; ok {
				found[path] = content
			}
		}
		return found
	}
	tracked := newTrackedFiles(diskFiles{}, nil, newReadSet())
	for range 2 {
		if output, _ := repoGit(tracked, root, "status"); string(output) != "one" {
			t.Fatalf("git gave %q", output)
		}
	}
	if launches != 1 || tracked.set.size() != 1 {
		t.Fatalf("%d launches and %d records for one query", launches, tracked.set.size())
	}
	if got := repoRevisionFiles(tracked, root, "r1", []string{"a", "b"}); len(got) != 0 {
		t.Fatalf("revision files = %v", got)
	}
	if got := repoRevisionFiles(tracked, root, "r1", []string{"a"}); len(got) != 0 {
		t.Fatalf("a missing file was found: %v", got)
	}
	if !tracked.set.current() {
		t.Fatal("stale with nothing changed")
	}
	available["b"] = []byte("arrived")
	if tracked.set.current() {
		t.Fatal("a file a revision gained later was not noticed")
	}
	delete(available, "b")
	answer = "two"
	if tracked.set.current() {
		t.Fatal("a Git query that answers differently was not noticed")
	}
	available["a"] = []byte("here")
	fresh := newTrackedFiles(diskFiles{}, nil, newReadSet())
	for range 2 {
		if got := repoRevisionFiles(fresh, root, "r2", []string{"a"}); string(got["a"]) != "here" {
			t.Fatalf("revision files = %v", got)
		}
	}
	if fresh.set.size() != 0 {
		t.Fatal("a file that was found was recorded as missing")
	}
	before := launches
	_, _ = repoGit(diskFiles{}, root, "status")
	if launches != before+1 {
		t.Fatalf("files without Git queries launched %d times, want one", launches-before)
	}
	if got := repoRevisionFiles(diskFiles{}, root, "r2", []string{"a"}); string(got["a"]) != "here" {
		t.Fatalf("revision files without a source = %v", got)
	}
	output, _ := repoGitMemo(diskFiles{}, "k", func() ([]byte, bool) { return []byte("x"), true })
	if string(output) != "x" {
		t.Fatalf("a query without a source gave %q", output)
	}
}

// fakeInfo is file information that no operating system made.
type fakeInfo struct{ fs.FileInfo }

func (fakeInfo) Sys() any { return nil }

func TestStampsOfFileInformationWithoutOperatingSystemDetailsAreEmpty(t *testing.T) {
	if change, inode, device := statTimes(fakeInfo{}); change != 0 || inode != 0 || device != 0 {
		t.Fatalf("statTimes = %d %d %d", change, inode, device)
	}
	root := t.TempDir()
	if digest := namesDigest(filepath.Join(root, "missing")); digest != "unreadable" {
		t.Fatalf("the names of a directory that is not there digest as %q", digest)
	}
}

func TestReadSetSeesAChangeInANestedDirectoryAndInARecentOne(t *testing.T) {
	root := t.TempDir()
	writeFixture(t, root, "dir/nested/inner.md", "inner")
	tracked := quiet(newTrackedFiles(diskFiles{}, nil, newReadSet()))
	_ = tracked.walk(filepath.Join(root, "dir"), func(string) bool { return true })
	if !tracked.set.current() {
		t.Fatal("stale before anything changed")
	}
	// The directory that was walked is the same; one below it gained a file.
	writeFixture(t, root, "dir/nested/added.md", "added")
	if tracked.set.current() {
		t.Fatal("a file added in a nested directory was not noticed")
	}
	recent := newTrackedFiles(diskFiles{}, nil, newReadSet())
	_, _ = recent.children(filepath.Join(root, "dir", "nested"))
	if recent.set.dirs[filepath.Join(root, "dir", "nested")].names == "" {
		t.Fatal("a directory listed a moment after it changed was trusted by its stamp")
	}
	if !recent.set.current() {
		t.Fatal("an unchanged recent directory is stale")
	}
	// A change within the clock's resolution leaves the stamp as it was; only
	// the names show it.
	read := recent.set.dirs[filepath.Join(root, "dir", "nested")]
	writeFixture(t, root, "dir/nested/another.md", "another")
	read.stamp = stampOf(filepath.Join(root, "dir", "nested"))
	recent.set.dirs[filepath.Join(root, "dir", "nested")] = read
	if recent.set.current() {
		t.Fatal("a recent directory whose names changed is current")
	}
}

func TestReadSetSeesALinkThatLeadsElsewhereUnderTheSameStamp(t *testing.T) {
	root, err := canonicalProjectRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	writeFixture(t, root, "one/target.md", "same file")
	if err := os.Mkdir(filepath.Join(root, "two"), 0o755); err != nil {
		t.Fatal(err)
	}
	// Both names are one file, so the stamp of what the link reaches is the
	// same whichever directory it goes through.
	if err := os.Link(filepath.Join(root, "one", "target.md"), filepath.Join(root, "two", "target.md")); err != nil {
		t.Skipf("no hard links: %v", err)
	}
	symlinkTo(t, "one", filepath.Join(root, "mid"))
	if err := os.Mkdir(filepath.Join(root, "walked"), 0o755); err != nil {
		t.Fatal(err)
	}
	symlinkTo(t, filepath.Join(root, "mid", "target.md"), filepath.Join(root, "walked", "link.md"))
	symlinkTo(t, filepath.Join(root, "absent"), filepath.Join(root, "walked", "dangling.md"))
	tracked := quiet(newTrackedFiles(rootedDiskFiles{root: root}, nil, newReadSet()))
	_ = tracked.walk(filepath.Join(root, "walked"), func(string) bool { return true })
	if !tracked.set.current() {
		t.Fatal("stale before anything changed")
	}
	if got, recorded := tracked.set.links[filepath.Join(root, "walked", "dangling.md")]; !recorded || got != "" {
		t.Fatalf("a link to nothing resolves to %q", got)
	}
	if err := os.Remove(filepath.Join(root, "mid")); err != nil {
		t.Fatal(err)
	}
	symlinkTo(t, "two", filepath.Join(root, "mid"))
	if tracked.set.current() {
		t.Fatal("a link that now goes through another directory is current")
	}
}
