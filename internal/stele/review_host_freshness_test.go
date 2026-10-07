package stele

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
)

// identities are the two digests a renderer holds of a displayed project.
type identities struct{ digest, input string }

// projectIdentities loads the project through the host and returns its pair.
func projectIdentities(t *testing.T, page string) identities {
	t.Helper()
	status, body := hostGet(t, page, "api/project?outline")
	var snapshot ProjectSnapshotV1
	if status != http.StatusOK || json.Unmarshal(body, &snapshot) != nil || snapshot.Digest == "" ||
		snapshot.Repository.InputDigest == "" {
		t.Fatalf("project: %d %s", status, body)
	}
	return identities{snapshot.Digest, snapshot.Repository.InputDigest}
}

// freshnessPath is the request path for an identity pair.
func freshnessPath(pair identities) string {
	return "api/freshness?digest=" + url.QueryEscape(pair.digest) + "&inputDigest=" + url.QueryEscape(pair.input)
}

// hint asks the host for the freshness state of a pair.
func hint(t *testing.T, page string, pair identities) string {
	t.Helper()
	status, body := hostGet(t, page, freshnessPath(pair))
	var answer map[string]any
	if status != http.StatusOK || json.Unmarshal(body, &answer) != nil || len(answer) != 2 ||
		answer["schemaVersion"] != float64(1) {
		t.Fatalf("freshness: %d %s", status, body)
	}
	state, _ := answer["state"].(string)
	if state != "unchanged" && state != "refresh" {
		t.Fatalf("freshness state %q", state)
	}
	return state
}

// @verifies scn.workspacefreshness.fb3d4da4ad11.unit
func TestARetainedIdentityIsRecognizedWithoutAnotherComposition(t *testing.T) {
	requireTools(t)
	backend, page := diskWorkspaceHost(t, performanceProject(t, 3))
	pair := projectIdentities(t, page)
	composed := backend.cache.compositions.Load()
	for range 2 {
		if state := hint(t, page, pair); state != "unchanged" {
			t.Fatalf("a retained, unchanged project is %q", state)
		}
	}
	if backend.cache.compositions.Load() != composed {
		t.Fatal("a freshness check composed the project")
	}
	status, body := hostGet(t, page, "api/session")
	var session workspaceSession
	if status != http.StatusOK || json.Unmarshal(body, &session) != nil ||
		!slices.Contains(session.Routes, "api/freshness") {
		t.Fatalf("session does not advertise the route: %d %s", status, body)
	}
}

// savedInputEdits are the edits of saved files and directories a retained
// project snapshot read or looked up.
func savedInputEdits() []edit {
	chosen := []string{
		"create the configuration", "edit a current specification", "edit a delta specification",
		"approve a plan", "edit the tasks", "edit an anchored source file", "create an anchored source file",
		"delete an anchored source file", "rename a source file", "store evidence", "record a review decision",
		"create a change folder", "delete a change folder",
		"overwrite with the same size and the modification time restored",
	}
	edits := []edit{}
	for _, candidate := range freshnessEdits() {
		if slices.Contains(chosen, candidate.name) {
			edits = append(edits, candidate)
		}
	}
	return edits
}

// @verifies scn.workspacefreshness.6ac105d4a579.unit
func TestEverySavedInputChangeIsAHintToRefresh(t *testing.T) {
	requireTools(t)
	edits := savedInputEdits()
	if len(edits) != 14 {
		t.Fatalf("%d edits chosen", len(edits))
	}
	for _, step := range edits {
		t.Run(step.name, func(t *testing.T) {
			root := performanceProject(t, 5)
			backend, page := diskWorkspaceHost(t, root)
			pair := projectIdentities(t, page)
			if hint(t, page, pair) != "unchanged" {
				t.Fatal("not unchanged before the edit")
			}
			step.apply(t, root)
			if state := hint(t, page, pair); state != "refresh" {
				t.Fatalf("after %s the hint is %q", step.name, state)
			}
			if _, kept := backend.cache.kept("project"); kept {
				t.Fatal("a stale snapshot is still kept")
			}
		})
	}
}

// @verifies scn.workspacefreshness.847c0a453de0.integration
func TestGitChangesAreAHintToRefresh(t *testing.T) {
	requireTools(t)
	steps := []edit{
		{"move HEAD", func(t *testing.T, root string) {
			fixtureGit(t, root, "commit", "--quiet", "--allow-empty", "--message", "move")
		}},
		{"edit a tracked file", func(t *testing.T, root string) { appendTo(t, root, "package.json", "\n") }},
		{"add an untracked file", func(t *testing.T, root string) { writeFixture(t, root, "scratch.txt", "x\n") }},
	}
	for _, step := range steps {
		t.Run(step.name, func(t *testing.T) {
			root := performanceProject(t, 3)
			performanceRepository(t, root)
			_, page := diskWorkspaceHost(t, root)
			pair := projectIdentities(t, page)
			if hint(t, page, pair) != "unchanged" {
				t.Fatal("not unchanged before the change")
			}
			before, composed := fixtureGit(t, root, "rev-parse", "HEAD"), projectBytes(t, root)
			step.apply(t, root)
			if bytes.Equal(composed, projectBytes(t, root)) {
				t.Fatalf("%s does not change the project snapshot, so no hint is expected to differ", step.name)
			}
			if state := hint(t, page, pair); state != "refresh" {
				t.Fatalf("after %s the hint is %q (HEAD %s)", step.name, state, strings.TrimSpace(before))
			}
		})
	}
	t.Run("a missing object becomes available", func(t *testing.T) {
		root := performanceProject(t, 3)
		performanceRepository(t, root)
		fixtureGit(t, root, "branch", "extra")
		backend, page := diskWorkspaceHost(t, root)
		pair := projectIdentities(t, page)
		backend.cache.mutex.Lock()
		set := backend.cache.entries["project"].set
		backend.cache.mutex.Unlock()
		set.addMissing(root, "extra", []string{"arriving.md"})
		if hint(t, page, pair) != "unchanged" {
			t.Fatal("a still missing object changed the hint")
		}
		publishOnBranch(t, root, "extra", "arriving.md", "here\n")
		if state := hint(t, page, pair); state != "refresh" {
			t.Fatalf("a revision that gained a missing file leaves the hint %q", state)
		}
	})
}

// publishOnBranch commits a file to a branch without touching the working
// tree, the index or HEAD, as a fetch makes new objects available.
func publishOnBranch(t *testing.T, root, branch, name, content string) {
	t.Helper()
	index := filepath.Join(t.TempDir(), "index")
	run := func(input string, arguments ...string) string {
		command := exec.Command("git", append([]string{"-C", root}, arguments...)...)
		command.Env = append(fixtureGitEnvironment(root), "GIT_INDEX_FILE="+index)
		command.Stdin = strings.NewReader(input)
		output, err := command.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", arguments, err, output)
		}
		return strings.TrimSpace(string(output))
	}
	run("", "read-tree", branch)
	blob := run(content, "hash-object", "-w", "--stdin")
	run("", "update-index", "--add", "--cacheinfo", "100644,"+blob+","+name)
	commit := run("", "commit-tree", run("", "write-tree"), "-p", branch, "-m", "arrive")
	run("", "update-ref", "refs/heads/"+branch, commit)
}

// freshCall is one freshness question a spy backend received.
type freshCall struct{ digest, input string }

// freshnessSpy counts the questions that reach the project inputs.
type freshnessSpy struct {
	mcpReviewBackend
	mutex sync.Mutex
	calls []freshCall
	fresh bool
}

func (spy *freshnessSpy) ProjectFresh(digest, input string) bool {
	spy.mutex.Lock()
	defer spy.mutex.Unlock()
	spy.calls = append(spy.calls, freshCall{digest, input})
	return spy.fresh
}

func (spy *freshnessSpy) count() int {
	spy.mutex.Lock()
	defer spy.mutex.Unlock()
	return len(spy.calls)
}

// countGitQueries replaces the Git boundary with one that counts each query
// by its full arguments, and returns the tally.
func countGitQueries(t *testing.T) map[string]int {
	t.Helper()
	original := executeReviewGit
	t.Cleanup(func() { executeReviewGit = original })
	var mutex sync.Mutex
	tally := map[string]int{}
	executeReviewGit = func(root string, arguments ...string) ([]byte, bool) {
		mutex.Lock()
		tally[strings.Join(arguments, " ")]++
		mutex.Unlock()
		return original(root, arguments...)
	}
	return tally
}

// treeContents lists every file of a project outside .git with its content.
func treeContents(t *testing.T, root string) map[string]string {
	t.Helper()
	files := map[string]string{}
	err := filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() && entry.Name() == ".git" {
			return filepath.SkipDir
		}
		if !entry.IsDir() {
			content, readErr := os.ReadFile(path)
			files[path] = string(content)
			return readErr
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

// @verifies scn.workspacefreshness.8f12a6f8840e.unit
func TestAColdEvictedMismatchedOrUnvalidatedIdentityIsAHintToRefresh(t *testing.T) {
	requireTools(t)
	root := performanceProject(t, 3)
	performanceRepository(t, root)
	backend, page := diskWorkspaceHost(t, root)
	unknown := identities{"sha256:" + strings.Repeat("0", 64), "sha256:" + strings.Repeat("1", 64)}
	if backend.ProjectFresh(unknown.digest, unknown.input) {
		t.Fatal("a cold host claims a project is current")
	}
	if backend.cache.compositions.Load() != 0 {
		t.Fatal("a check on a cold host composed the project")
	}
	pair := projectIdentities(t, page)
	other := "sha256:" + strings.Repeat("f", 64)
	for name, wrong := range map[string]identities{
		"project digest": {other, pair.input}, "input digest": {pair.digest, other}, "both": {other, other},
	} {
		if hint(t, page, wrong) != "refresh" {
			t.Fatalf("a different %s was called unchanged", name)
		}
	}
	if hint(t, page, pair) != "unchanged" {
		t.Fatal("a mismatching check discarded the retained project")
	}
	failing := executeReviewGit
	t.Cleanup(func() { executeReviewGit = failing })
	executeReviewGit = func(string, ...string) ([]byte, bool) { return nil, false }
	if hint(t, page, pair) != "refresh" {
		t.Fatal("inputs that cannot be validated were called unchanged")
	}
	executeReviewGit = failing
	pair = projectIdentities(t, page)
	for number := range keptValues {
		backend.cache.mutex.Lock()
		backend.cache.keep("other"+strings.Repeat("x", number), &cacheEntry{value: "other", set: newReadSet()})
		backend.cache.mutex.Unlock()
	}
	if hint(t, page, pair) != "refresh" {
		t.Fatal("an evicted project was called unchanged")
	}
	pair = projectIdentities(t, page)
	backend.cache.drop()
	if hint(t, page, pair) != "refresh" {
		t.Fatal("a project dropped by a host action was called unchanged")
	}
	if backend.cache.compositions.Load() != 3 {
		t.Fatalf("%d compositions, want only the three project loads", backend.cache.compositions.Load())
	}
}

// @verifies scn.workspacefreshness.c9a00b398220.unit
func TestAFreshnessCheckDoesOnlyTheValidationOfRetainedInputs(t *testing.T) {
	requireTools(t)
	root := performanceProject(t, 4)
	performanceRepository(t, root)
	tools := []string{"git", "node"}
	if _, err := exec.LookPath("openspec"); err == nil {
		tools = append(tools, "openspec")
	}
	launches := countingTools(t, tools...)
	adapters := countingAdapter(t)
	tally := countGitQueries(t)
	backend := backendOver(t, root)
	reads := newRecordingFiles(backend.files)
	backend.cache.base = reads
	page := startWorkspaceHost(t, backend, backend.root, workspaceRendererDir(t, "", nil))
	pair := projectIdentities(t, page)
	composed, readsBefore, written := backend.cache.compositions.Load(), total(reads.reads), treeContents(t, root)
	for step, want := range []string{"unchanged", "refresh"} {
		if step == 1 {
			appendTo(t, root, "openspec/changes/work01/tasks.md", "- [x] 1.9 Done late\n")
			written = treeContents(t, root)
		}
		launches()
		*adapters = 0
		clear(tally)
		if state := hint(t, page, pair); state != want {
			t.Fatalf("step %d: %q, want %q", step, state, want)
		}
		for _, launch := range launches() {
			if !strings.HasPrefix(launch, "git ") {
				t.Fatalf("step %d started %q", step, launch)
			}
		}
		if *adapters != 0 || backend.cache.compositions.Load() != composed || total(reads.reads) != readsBefore {
			t.Fatalf("step %d: %d adapters, %d compositions, %d content reads", step, *adapters,
				backend.cache.compositions.Load()-composed, total(reads.reads)-readsBefore)
		}
		if step == 0 && len(tally) == 0 {
			t.Fatal("an unchanged check validated no Git query")
		}
		for query, times := range tally {
			if times > 1 {
				t.Fatalf("step %d ran Git query %q %d times", step, query, times)
			}
		}
		after := treeContents(t, root)
		if len(after) != len(written) {
			t.Fatalf("step %d changed the files of the project", step)
		}
		for path, content := range written {
			if after[path] != content {
				t.Fatalf("step %d wrote %s", step, path)
			}
		}
	}
}

// @verifies scn.workspacefreshness.0e9481f8bcd3.unit
func TestAFreshnessCheckDoesNotWaitForAComposition(t *testing.T) {
	root := t.TempDir()
	writeFixture(t, root, "spec.md", "one")
	file := filepath.Join(root, "spec.md")
	cache := newValidatedCache(diskFiles{}, 1<<20)
	backend := &diskMCPReviewBackend{root: root, cache: cache}
	pair := identities{"sha256:" + strings.Repeat("a", 64), "sha256:" + strings.Repeat("b", 64)}
	snapshot := ProjectSnapshotV1{Digest: pair.digest, Repository: ReviewRepository{InputDigest: pair.input}}
	held := newGate()
	var mutex sync.Mutex
	starts := 0
	compose := func(files repoFiles) (any, error) {
		mutex.Lock()
		starts++
		blocked := starts > 1
		mutex.Unlock()
		_, err := compositionText(files, file)
		if blocked {
			held.wait()
		}
		return snapshot, err
	}
	_, err := cache.get(context.Background(), "project", compose)
	if err != nil || !backend.ProjectFresh(pair.digest, pair.input) {
		t.Fatalf("the retained project is not recognized: %v", err)
	}
	writeFixture(t, root, "spec.md", "another, and longer")
	done := make(chan struct{})
	go func() {
		defer close(done)
		_, _ = cache.get(context.Background(), "project", compose)
	}()
	<-held.reached
	joined, composed := cache.joined.Load(), cache.compositions.Load()
	if backend.ProjectFresh(pair.digest, pair.input) {
		t.Fatal("an edited project was called unchanged during a composition")
	}
	if backend.ProjectFresh("sha256:"+strings.Repeat("c", 64), pair.input) {
		t.Fatal("an unknown identity was called unchanged during a composition")
	}
	cache.mutex.Lock()
	kept := len(cache.entries)
	cache.mutex.Unlock()
	if kept != 0 || cache.joined.Load() != joined || cache.compositions.Load() != composed {
		t.Fatalf("the checks installed %d snapshots, joined %d or started %d compositions", kept,
			cache.joined.Load()-joined, cache.compositions.Load()-composed)
	}
	close(held.release)
	<-done
	if !backend.ProjectFresh(pair.digest, pair.input) {
		t.Fatal("the composition's own result was not kept")
	}
}

// @verifies scn.workspacefreshness.f38f33bf2407.unit
func TestFreshnessRequestsAreRefusedBeforeAnyProjectInput(t *testing.T) {
	tally := countGitQueries(t)
	spy := &freshnessSpy{mcpReviewBackend: &fakeMCPBackend{snapshot: fakeSnapshot()}, fresh: true}
	root := t.TempDir()
	handler := remoteWorkspaceHandler(spy, root)
	valid := "api/freshness?digest=sha256:" + strings.Repeat("a", 64) + "&inputDigest=sha256:" + strings.Repeat("b", 64)
	guards := map[string]func(*http.Request){
		"no login":      func(request *http.Request) { request.Header.Del(tailscaleLoginHeader) },
		"unknown login": func(request *http.Request) { request.Header.Set(tailscaleLoginHeader, "eve@example.com") },
		"two logins":    func(request *http.Request) { request.Header.Add(tailscaleLoginHeader, "jens@example.com") },
		"loopback host": func(request *http.Request) { request.Host = "127.0.0.1:7420" },
		"other host":    func(request *http.Request) { request.Host = "other.example.ts.net:7443" },
		"remote peer":   func(request *http.Request) { request.RemoteAddr = "100.64.0.2:53000" },
		"other origin": func(request *http.Request) {
			request.Header.Set("Origin", "https://other.example.ts.net:7443")
		},
	}
	for name, change := range guards {
		response := remoteRequest(handler, http.MethodGet, valid, nil, change)
		if response.Code != http.StatusForbidden || workspaceErrorCode(t, response.Body.Bytes()) != "forbidden" {
			t.Fatalf("%s: %d %s", name, response.Code, response.Body.String())
		}
	}
	good, digest := "sha256:"+strings.Repeat("a", 64), "digest="
	malformed := []string{
		"", "?inputDigest=" + good, "?digest=" + good, "?digest=" + good + "&digest=" + good + "&inputDigest=" + good,
		"?digest=" + good + "&inputDigest=" + good + "&inputDigest=" + good,
		"?digest=" + strings.ToUpper(good) + "&inputDigest=" + good,
		"?digest=sha256:" + strings.Repeat("A", 64) + "&inputDigest=" + good,
		"?digest=sha256:" + strings.Repeat("a", 63) + "&inputDigest=" + good,
		"?digest=" + good + "0&inputDigest=" + good, "?digest=sha1:" + strings.Repeat("a", 64) + "&inputDigest=" + good,
		"?digest=&inputDigest=" + good, "?" + digest + good + "&inputDigest=sha256:" + strings.Repeat("g", 64),
	}
	for _, query := range malformed {
		response := remoteRequest(handler, http.MethodGet, "api/freshness"+query, nil, nil)
		if response.Code != http.StatusBadRequest || workspaceErrorCode(t, response.Body.Bytes()) != "bad_request" ||
			!strings.HasPrefix(response.Header().Get("Content-Type"), "application/json") {
			t.Fatalf("%q: %d %s", query, response.Code, response.Body.String())
		}
	}
	posted := remoteRequest(handler, http.MethodPost, valid, map[string]string{}, nil)
	if posted.Code != http.StatusMethodNotAllowed {
		t.Fatalf("POST: %d", posted.Code)
	}
	if spy.count() != 0 || len(tally) != 0 {
		t.Fatalf("refused requests reached the project inputs: %d calls, %v", spy.count(), tally)
	}
	response := remoteRequest(handler, http.MethodGet, valid, nil, nil)
	if response.Code != http.StatusOK || spy.count() != 1 ||
		strings.TrimSpace(response.Body.String()) != `{"schemaVersion":1,"state":"unchanged"}` {
		t.Fatalf("a trusted request: %d %s, %d calls", response.Code, response.Body.String(), spy.count())
	}
	scoped := newReviewHostHandler(reviewHostConfig{backend: spy, root: root}, "http://127.0.0.1:7420", "secret")
	request := httptest.NewRequest(http.MethodGet, "/secret/"+valid, nil)
	request.Host, request.RemoteAddr = "127.0.0.1:7420", "127.0.0.1:53000"
	scopedResponse := httptest.NewRecorder()
	scoped.ServeHTTP(scopedResponse, request)
	if scopedResponse.Code == http.StatusOK || spy.count() != 1 {
		t.Fatalf("a scoped host served the workspace route: %d", scopedResponse.Code)
	}
}

// @verifies scn.workspacefreshness.8f12a6f8840e.unit
func TestAnEntryReplacedWhileItsInputsAreCheckedIsNotCurrent(t *testing.T) {
	cache := newValidatedCache(diskFiles{}, 1<<20)
	backend := &diskMCPReviewBackend{cache: cache}
	pair := identities{"sha256:" + strings.Repeat("a", 64), "sha256:" + strings.Repeat("b", 64)}
	snapshot := ProjectSnapshotV1{Digest: pair.digest, Repository: ReviewRepository{InputDigest: pair.input}}
	set := newReadSet()
	set.addGit("query", func() string {
		cache.mutex.Lock()
		defer cache.mutex.Unlock()
		cache.keep("project", &cacheEntry{value: snapshot, set: newReadSet()})
		return "same"
	}, "same")
	cache.mutex.Lock()
	cache.keep("project", &cacheEntry{value: snapshot, set: set})
	cache.mutex.Unlock()
	if backend.ProjectFresh(pair.digest, pair.input) {
		t.Fatal("an entry replaced during validation was called unchanged")
	}
	if !backend.ProjectFresh(pair.digest, pair.input) {
		t.Fatal("the replacement entry, whose inputs hold, was not recognized")
	}
	if (&diskMCPReviewBackend{}).ProjectFresh(pair.digest, pair.input) {
		t.Fatal("a backend without a cache called a project unchanged")
	}
}
