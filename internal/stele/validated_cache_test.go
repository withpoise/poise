package stele

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

// compositionText reads the text of one file through the files of a composition.
func compositionText(files repoFiles, path string) (string, error) {
	content, err := files.readFile(path)
	return string(content), err
}

// textOf composes the text of one file.
func textOf(path string) composeFunc {
	return func(files repoFiles) (any, error) { return compositionText(files, path) }
}

// backendOver starts a backend over a project root.
func backendOver(t *testing.T, root string) *diskMCPReviewBackend {
	t.Helper()
	backend, err := newDiskMCPReviewBackend(root)
	if err != nil {
		t.Fatal(err)
	}
	return backend
}

// projectBytes is the canonical bytes of the project's complete snapshot as
// a composition from scratch gives it.
func projectBytes(t *testing.T, root string) []byte {
	t.Helper()
	snapshot, err := ComposeProjectSnapshot(root, ProjectRequest{})
	if err != nil {
		t.Fatal(err)
	}
	content, err := CanonicalProjectJSON(snapshot)
	if err != nil {
		t.Fatal(err)
	}
	return content
}

// keptProjectBytes is the same page as the backend answers it.
func keptProjectBytes(t *testing.T, backend *diskMCPReviewBackend) []byte {
	t.Helper()
	content, err := backend.Project(context.Background(), ProjectRequest{})
	if err != nil {
		t.Fatal(err)
	}
	return content
}

// @verifies scn.workspaceperformance.6b3a3386b1aa.unit
func TestEveryPageIsAnsweredFromOneSnapshot(t *testing.T) {
	requireTools(t)
	root := performanceProject(t, 3)
	backend := backendOver(t, root)
	_, page := diskWorkspaceHostOver(t, backend)
	routes := []string{"api/project?outline=1", "api/project", "api/project?capability=alpha", "api/changes"}
	for _, path := range routes {
		if status, body := hostGet(t, page, path); status != 200 {
			t.Fatalf("%s: status %d: %s", path, status, body)
		}
	}
	if composed := backend.cache.compositions.Load(); composed != 1 {
		t.Fatalf("four pages composed the project %d times, want once", composed)
	}
}

// hourLater is a clock that makes every stamp old enough to be trusted.
func hourLater() time.Time { return time.Now().Add(time.Hour) }

// diskWorkspaceHostOver starts a workspace host over a backend.
func diskWorkspaceHostOver(t *testing.T, backend *diskMCPReviewBackend) (*diskMCPReviewBackend, string) {
	t.Helper()
	return backend, startWorkspaceHost(t, backend, backend.root, workspaceRendererDir(t, "", nil))
}

// @verifies scn.workspaceperformance.25a7142d4265.unit
func TestAProjectLargerThanTheLimitGetsTheSameAnswers(t *testing.T) {
	requireTools(t)
	root := performanceProject(t, 4)
	backend := backendOver(t, root)
	backend.cache = newValidatedCache(backend.files, 2048)
	backend.cache.now = hourLater
	want := projectBytes(t, root)
	for range 2 {
		if got := keptProjectBytes(t, backend); string(got) != string(want) {
			t.Fatal("a host that keeps almost nothing answers differently from a composition from scratch")
		}
	}
	if kept := backend.cache.store.bytes(); kept > 2048 || kept == 0 {
		t.Fatalf("the store keeps %d bytes under a limit of 2048", kept)
	}
	large := backendOver(t, root)
	large.cache.now = hourLater
	keptProjectBytes(t, large)
	if large.cache.store.bytes() <= 2048 {
		t.Fatalf("the default limit kept %d bytes, which is nothing like a project", large.cache.store.bytes())
	}
}

func TestContentStoreEvictsTheLeastRecentlyUsedFile(t *testing.T) {
	store := newContentStore(10)
	stamp := pathStamp{}
	store.keep("a", stamp, []byte("aaaa"))
	store.keep("b", stamp, []byte("bbbb"))
	if _, kept := store.lookup("a", stamp); !kept {
		t.Fatal("a was evicted")
	}
	store.keep("c", stamp, []byte("cccc"))
	if _, kept := store.lookup("b", stamp); kept {
		t.Fatal("b was kept although it was the least recently used")
	}
	store.keep("a", stamp, []byte("AAAAAA"))
	if content, kept := store.lookup("a", stamp); !kept || string(content) != "AAAAAA" {
		t.Fatalf("a replaced = %q, %v", content, kept)
	}
	store.keep("big", stamp, []byte("more than the limit allows"))
	if _, kept := store.lookup("big", stamp); kept || store.bytes() > 10 {
		t.Fatalf("a file larger than the limit was kept: %d bytes", store.bytes())
	}
	if _, kept := store.lookup("a", pathStamp{target: statRecord{size: 1}}); kept {
		t.Fatal("content was served for a stamp it was not read under")
	}
	var none *contentStore
	none.keep("a", stamp, []byte("a"))
	if _, kept := none.lookup("a", stamp); kept {
		t.Fatal("a store that is not there kept something")
	}
}

// @verifies scn.workspaceperformance.a619dbfe0b23.unit
func TestAFailureIsNotServedAfterItsCauseIsRepaired(t *testing.T) {
	root := performanceProject(t, 2)
	backend := backendOver(t, root)
	config := filepath.Join(root, "stele.config.json")
	writeFixture(t, root, "stele.config.json", "{ not json")
	for range 2 {
		if _, err := backend.Project(context.Background(), ProjectRequest{}); err == nil {
			t.Fatal("a project with a malformed configuration was composed")
		}
	}
	if composed := backend.cache.compositions.Load(); composed != 2 {
		t.Fatalf("a failure was kept: %d compositions for two requests", composed)
	}
	if err := os.Remove(config); err != nil {
		t.Fatal(err)
	}
	if got, want := keptProjectBytes(t, backend), projectBytes(t, root); string(got) != string(want) {
		t.Fatal("the request after the repair differs from a composition from scratch")
	}
}

// @verifies scn.workspaceperformance.b9784709aa30.unit
func TestAnEditIsSeenWithoutAnyNotification(t *testing.T) {
	requireTools(t)
	root := performanceProject(t, 3)
	backend := backendOver(t, root)
	before := keptProjectBytes(t, backend)
	if string(keptProjectBytes(t, backend)) != string(before) || backend.cache.compositions.Load() != 1 {
		t.Fatal("an unchanged project was composed again")
	}
	spec := filepath.Join(root, "openspec", "changes", "work01", "tasks.md")
	appended, err := os.OpenFile(spec, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := appended.WriteString("- [x] 1.9 Done after the first request\n"); err != nil {
		t.Fatal(err)
	}
	if err := appended.Close(); err != nil {
		t.Fatal(err)
	}
	after := keptProjectBytes(t, backend)
	if string(after) == string(before) || string(after) != string(projectBytes(t, root)) {
		t.Fatal("the request after an edit is not the composition of the edited project")
	}
	if composed := backend.cache.compositions.Load(); composed != 2 {
		t.Fatalf("%d compositions for one edit, want 2", composed)
	}
}

// gate lets a test hold a composition after it read and release it later.
type gate struct {
	reached chan struct{}
	release chan struct{}
}

func newGate() *gate { return &gate{reached: make(chan struct{}, 16), release: make(chan struct{})} }

func (held *gate) wait() {
	held.reached <- struct{}{}
	<-held.release
}

// awaitCondition polls a condition until it holds.
func awaitCondition(t *testing.T, what string, condition func() bool) {
	t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for !condition() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(time.Millisecond)
	}
}

// @verifies scn.workspaceperformance.e3689cd3c116.unit
func TestEightRequestsShareOneComposition(t *testing.T) {
	root := t.TempDir()
	writeFixture(t, root, "spec.md", "one")
	cache := newValidatedCache(diskFiles{}, 1<<20)
	held := newGate()
	compose := func(files repoFiles) (any, error) {
		held.wait()
		return textOf(filepath.Join(root, "spec.md"))(files)
	}
	var group sync.WaitGroup
	answers := make([]any, 8)
	for number := range answers {
		group.Add(1)
		go func() {
			defer group.Done()
			answers[number], _ = cache.get(context.Background(), "k", compose)
		}()
	}
	awaitCondition(t, "eight requests waiting", func() bool { return cache.joined.Load() == 8 })
	close(held.release)
	group.Wait()
	for number, answer := range answers {
		if answer != "one" {
			t.Fatalf("request %d was answered %v", number, answer)
		}
	}
	if composed := cache.compositions.Load(); composed != 1 {
		t.Fatalf("eight requests composed %d times, want once", composed)
	}
}

// @verifies scn.workspaceperformance.cf834e8d59d3.unit
func TestARequestAfterAnEditDoesNotJoinAnEarlierComposition(t *testing.T) {
	root := t.TempDir()
	file := filepath.Join(root, "spec.md")
	writeFixture(t, root, "spec.md", "old")
	cache := newValidatedCache(diskFiles{}, 1<<20)
	held := newGate()
	var mutex sync.Mutex
	starts := 0
	compose := func(files repoFiles) (any, error) {
		mutex.Lock()
		starts++
		first := starts == 1
		mutex.Unlock()
		text, err := compositionText(files, file)
		if first {
			held.wait()
		}
		return text, err
	}
	early := make(chan any, 1)
	go func() {
		value, _ := cache.get(context.Background(), "k", compose)
		early <- value
	}()
	<-held.reached
	writeFixture(t, root, "spec.md", "new, and longer")
	late, err := cache.get(context.Background(), "k", compose)
	if err != nil || late != "new, and longer" {
		t.Fatalf("a request after the edit was answered %v, %v", late, err)
	}
	close(held.release)
	if value := <-early; value != "new, and longer" {
		t.Fatalf("the earlier request was answered %v, which is older than the edit", value)
	}
	if kept, found := cache.kept("k"); !found || kept != "new, and longer" {
		t.Fatalf("kept %v, %v", kept, found)
	}
}

// @verifies scn.workspaceperformance.4e15c08122e7.unit
func TestOneWaiterGivingUpDoesNotStopTheComposition(t *testing.T) {
	root := t.TempDir()
	writeFixture(t, root, "spec.md", "one")
	cache := newValidatedCache(diskFiles{}, 1<<20)
	held := newGate()
	compose := func(files repoFiles) (any, error) {
		held.wait()
		return textOf(filepath.Join(root, "spec.md"))(files)
	}
	cancelled, cancel := context.WithCancel(context.Background())
	first := make(chan error, 1)
	go func() {
		_, err := cache.get(cancelled, "k", compose)
		first <- err
	}()
	second := make(chan any, 1)
	go func() {
		value, _ := cache.get(context.Background(), "k", compose)
		second <- value
	}()
	awaitCondition(t, "two waiters", func() bool { return cache.joined.Load() == 2 })
	cancel()
	if err := <-first; !errors.Is(err, context.Canceled) {
		t.Fatalf("the cancelled request got %v", err)
	}
	close(held.release)
	if value := <-second; value != "one" {
		t.Fatalf("the second request was answered %v", value)
	}
	if composed := cache.compositions.Load(); composed != 1 {
		t.Fatalf("%d compositions, want the one the second request waited for", composed)
	}
}

// @verifies scn.workspaceperformance.95970f1c9709.unit
func TestACompositionOvertakenByAnEditIsComposedAgain(t *testing.T) {
	root := t.TempDir()
	file := filepath.Join(root, "spec.md")
	writeFixture(t, root, "spec.md", "old")
	cache := newValidatedCache(diskFiles{}, 1<<20)
	attempts := 0
	compose := func(files repoFiles) (any, error) {
		text, err := compositionText(files, file)
		attempts++
		if attempts == 1 {
			// The edit lands after the read and before the composition ends.
			writeFixture(t, root, "spec.md", "new, and longer")
		}
		return text, err
	}
	value, err := cache.get(context.Background(), "k", compose)
	if err != nil || value != "new, and longer" || attempts != 2 {
		t.Fatalf("answered %v, %v after %d attempts, want the edited text after two", value, err, attempts)
	}
	if _, kept := cache.kept("k"); !kept {
		t.Fatal("the composition that ran across no edit was not kept")
	}
}

func TestAProjectThatNeverStandsStillIsAnsweredButNotKept(t *testing.T) {
	root := t.TempDir()
	file := filepath.Join(root, "spec.md")
	writeFixture(t, root, "spec.md", "0")
	cache := newValidatedCache(diskFiles{}, 1<<20)
	attempts := 0
	compose := func(files repoFiles) (any, error) {
		text, err := compositionText(files, file)
		attempts++
		writeFixture(t, root, "spec.md", text+"+")
		return text, err
	}
	value, err := cache.get(context.Background(), "k", compose)
	if err != nil || attempts != compositionAttempts || value != "0++" {
		t.Fatalf("answered %v, %v after %d attempts", value, err, attempts)
	}
	if _, kept := cache.kept("k"); kept {
		t.Fatal("a result of a project that was changing all along was kept")
	}
}

func TestACompositionStopsRepeatingWhenTheHostStops(t *testing.T) {
	root := t.TempDir()
	file := filepath.Join(root, "spec.md")
	writeFixture(t, root, "spec.md", "0")
	cache := newValidatedCache(diskFiles{}, 1<<20)
	stopped, stop := context.WithCancel(context.Background())
	cache.bind(stopped)
	compose := func(files repoFiles) (any, error) {
		text, err := compositionText(files, file)
		writeFixture(t, root, "spec.md", text+"+")
		stop()
		return text, err
	}
	if _, err := cache.get(context.Background(), "k", compose); err != nil {
		t.Fatal(err)
	}
	if composed := cache.compositions.Load(); composed != 1 {
		t.Fatalf("a stopped host composed %d times", composed)
	}
	if _, kept := cache.kept("k"); kept {
		t.Fatal("a result that was overtaken was kept")
	}
}

func TestDroppedValuesAreComposedAgain(t *testing.T) {
	root := t.TempDir()
	writeFixture(t, root, "spec.md", "one")
	cache := newValidatedCache(diskFiles{}, 1<<20)
	compose := textOf(filepath.Join(root, "spec.md"))
	get := func(wantCompositions int64) {
		t.Helper()
		if _, err := cache.get(context.Background(), "k", compose); err != nil {
			t.Fatal(err)
		}
		if composed := cache.compositions.Load(); composed != wantCompositions {
			t.Fatalf("%d compositions, want %d", composed, wantCompositions)
		}
	}
	get(1)
	get(1)
	cache.drop()
	get(2)
}

func TestTheCacheKeepsOnlyTheNewestValues(t *testing.T) {
	root := t.TempDir()
	writeFixture(t, root, "spec.md", "one")
	cache := newValidatedCache(diskFiles{}, 1<<20)
	compose := textOf(filepath.Join(root, "spec.md"))
	for number := range keptValues + 5 {
		if _, err := cache.get(context.Background(), fmt.Sprintf("key %d", number), compose); err != nil {
			t.Fatal(err)
		}
	}
	if len(cache.entries) != keptValues || len(cache.order) != keptValues {
		t.Fatalf("%d entries and %d keys are kept, want %d", len(cache.entries), len(cache.order), keptValues)
	}
	if _, kept := cache.kept("key 0"); kept {
		t.Fatal("the oldest value was kept")
	}
	if _, kept := cache.kept("key 68"); !kept {
		t.Fatal("the newest value was dropped")
	}
	// A value that is composed again takes the place of its older self.
	writeFixture(t, root, "spec.md", "two, and longer")
	if value, err := cache.get(context.Background(), "key 68", compose); err != nil || value != "two, and longer" {
		t.Fatalf("answered %v, %v", value, err)
	}
	if len(cache.order) != keptValues {
		t.Fatalf("%d keys after a value was composed again", len(cache.order))
	}
}

func TestACompositionIsNotStartedInPlaceOfOneAnotherRequestReplaced(t *testing.T) {
	cache := newValidatedCache(diskFiles{}, 1<<20)
	held := newGate()
	compose := func(repoFiles) (any, error) {
		held.wait()
		return "composed", nil
	}
	started := cache.replace("k", nil, compose)
	if started == nil {
		t.Fatal("no composition was started for a key that had none")
	}
	<-held.reached
	if again := cache.replace("k", nil, compose); again != nil {
		t.Fatal("a composition replaced one that was not the one the request found")
	}
	close(held.release)
	<-started.done
	if cache.compositions.Load() != 1 {
		t.Fatalf("%d compositions", cache.compositions.Load())
	}
}
