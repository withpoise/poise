package stele

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// gitLaunchesOf composes the complete project snapshot of a project in a
// repository and returns the subcommands of the Git processes it started.
func gitLaunchesOf(t *testing.T, changes int, launches func() []string) []string {
	t.Helper()
	root := performanceProject(t, changes)
	performanceRepository(t, root)
	launches()
	if _, err := ComposeProjectSnapshot(root, ProjectRequest{}); err != nil {
		t.Fatal(err)
	}
	found := launches()
	slices.Sort(found)
	return found
}

// @verifies scn.workspaceperformance.135ce9004eb3.integration
func TestGitProcessesDoNotDependOnTheNumberOfChanges(t *testing.T) {
	requireTools(t)
	launches := countingGit(t)
	few, many := gitLaunchesOf(t, 6, launches), gitLaunchesOf(t, 12, launches)
	if !slices.Equal(few, many) {
		t.Fatalf("6 changes started %v, 12 changes started %v", few, many)
	}
	// ls-files twice: the untracked files, and the ignored files the repository
	// input set leaves out.
	want := []string{"cat-file", "diff", "ls-files", "ls-files", "merge-base", "rev-parse", "status", "symbolic-ref"}
	if !slices.Equal(few, want) {
		t.Fatalf("a composition started %v, want each query once and one read of the stored runs: %v", few, want)
	}
}

// workspaceRoutes are the routes of the host that compose project state.
var workspaceRoutes = []string{
	"api/changes", "api/project", "api/project?outline=1", "api/project?capability=alpha",
	"api/snapshot?change=work01&phase=implementation", "api/snapshot?change=work01&phase=plan",
	"api/snapshot?change=work02&phase=implementation&scenario=%s", "api/snapshot?specs=1&phase=implementation",
}

// answers requests every route of a host and returns what each answered.
func answers(t *testing.T, page string) map[string]string {
	t.Helper()
	_, scenario := projectIDs("work02")
	result := map[string]string{}
	for _, route := range workspaceRoutes {
		path := route
		if strings.Contains(route, "%s") {
			path = fmt.Sprintf(route, scenario)
		}
		status, body := hostGet(t, page, path)
		result[route] = fmt.Sprintf("%d %s", status, body)
	}
	return result
}

// coldAnswers asks a backend that has nothing kept, which is what the cached
// host must answer as. With alone set, nothing is shared either: every scope
// reads on its own, as it did before a composition shared its inputs.
func coldAnswers(t *testing.T, root string, alone bool) map[string]string {
	t.Helper()
	backend := backendOver(t, root)
	if alone {
		backend.cache = nil
	}
	page := startWorkspaceHost(t, backend, backend.root, workspaceRendererDir(t, "", nil))
	shareCompositionInputs = !alone
	defer func() { shareCompositionInputs = true }()
	return answers(t, page)
}

// equalAnswers fails when the cached host answered differently from the cold
// one on any route.
func equalAnswers(t *testing.T, step string, cached, cold map[string]string) {
	t.Helper()
	for route, want := range cold {
		if cached[route] != want {
			t.Fatalf("after %s, %s differs between the cached host and a composition from scratch:\ncached: %.300s\n"+
				"cold:   %.300s", step, route, cached[route], want)
		}
	}
}

// edit is one change to a project, between two requests.
type edit struct {
	name  string
	apply func(t *testing.T, root string)
}

// appendTo appends text to a project file.
func appendTo(t *testing.T, root, relative, text string) {
	t.Helper()
	file, err := os.OpenFile(filepath.Join(root, filepath.FromSlash(relative)), os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := file.WriteString(text); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
}

// replaceSameSize overwrites a file with different content of the same size
// and restores its modification time, as a tool that preserves them does.
func replaceSameSize(t *testing.T, root, relative, from, to string) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(relative))
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	replaced := strings.Replace(string(content), from, to, 1)
	if replaced == string(content) || len(replaced) != len(content) {
		t.Fatalf("%s has no %q to replace with the same size", relative, from)
	}
	time.Sleep(5 * time.Millisecond)
	if err := os.WriteFile(path, []byte(replaced), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, info.ModTime(), info.ModTime()); err != nil {
		t.Fatal(err)
	}
}

// remove deletes a project path.
func remove(t *testing.T, root, relative string) {
	t.Helper()
	if err := os.RemoveAll(filepath.Join(root, filepath.FromSlash(relative))); err != nil {
		t.Fatal(err)
	}
}

// recordHumanDecision records a human review decision for a change, as the review
// service writes it.
func recordHumanDecision(t *testing.T, root, change, decision string) {
	t.Helper()
	review := ReviewRequest{Scope: ReviewScope{Kind: "change", ID: change}}
	current, err := ComposeReviewSnapshot(root, review)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := RecordReviewDecision(RecordReviewRequest{
		Root: root, Review: review, Reviewer: "Reviewer", Decision: decision, ExpectedDigest: current.Digest,
		Date: "2026-09-30T12:00:00Z",
	}); err != nil {
		t.Fatal(err)
	}
}

// freshnessEdits change every kind of input: the configuration, a current
// specification, a delta specification, a plan, the tasks, the review
// record, the stored evidence, a source file that carries an anchor and one
// that does not, a change folder, and the Git state.
func freshnessEdits() []edit {
	return []edit{
		{"nothing", func(*testing.T, string) {}},
		{"create the configuration", func(t *testing.T, root string) {
			writeFixture(t, root, "stele.config.json", "{\"schemaVersion\":1}\n")
		}},
		{"edit a current specification", func(t *testing.T, root string) {
			appendTo(t, root, "openspec/specs/beta/spec.md", "\nA late paragraph.\n")
		}},
		{"edit a delta specification", func(t *testing.T, root string) {
			appendTo(t, root, "openspec/changes/work01/specs/work01/spec.md", "\n- **AND** more\n")
		}},
		{"approve a plan", func(t *testing.T, root string) { approveProjectChange(t, root, "work02") }},
		{"edit the tasks", func(t *testing.T, root string) {
			appendTo(t, root, "openspec/changes/work01/tasks.md", "- [x] 1.9 Done late\n")
		}},
		{"edit an anchored source file", func(t *testing.T, root string) {
			appendTo(t, root, "src/work02.ts", "export function extra() { return 2; }\n")
		}},
		{"create an anchored source file", func(t *testing.T, root string) {
			requirement, _ := projectIDs("work04")
			writeFixture(t, root, "src/second.ts", "// @implements "+requirement+"\nexport function second() {}\n")
		}},
		{"delete an anchored source file", func(t *testing.T, root string) { remove(t, root, "src/work02.ts") }},
		{"rename a source file", func(t *testing.T, root string) {
			from, to := filepath.Join(root, "src", "work04.ts"), filepath.Join(root, "src", "moved.ts")
			if err := os.Rename(from, to); err != nil {
				t.Fatal(err)
			}
		}},
		{"store evidence", func(t *testing.T, root string) {
			writeProjectRuns(t, root, map[string]string{"tests/work00.test.ts#work00 works": "passed"},
				map[string]string{})
		}},
		{"record a review decision", func(t *testing.T, root string) {
			recordHumanDecision(t, root, "work02", "approved")
		}},
		{"create a change folder", func(t *testing.T, root string) {
			writeProjectChange(t, root, "work90", 1, 2, true)
		}},
		{"delete a change folder", func(t *testing.T, root string) { remove(t, root, "openspec/changes/work03") }},
		{"overwrite with the same size and the modification time restored", func(t *testing.T, root string) {
			replaceSameSize(t, root, "openspec/changes/work01/tasks.md", "Do part 1", "Do part 2")
		}},
		{"edit a file outside the specifications", func(t *testing.T, root string) {
			appendTo(t, root, "package.json", "\n")
		}},
		{"add an untracked file", func(t *testing.T, root string) {
			writeFixture(t, root, "scratch.txt", "untracked\n")
		}},
		{"commit", func(t *testing.T, root string) {
			fixtureGit(t, root, "add", ".")
			fixtureGit(t, root, "commit", "--quiet", "--message", "work")
		}},
		{"stash", func(t *testing.T, root string) {
			appendTo(t, root, "package.json", "\n")
			fixtureGit(t, root, "stash", "push", "--quiet")
		}},
		{"move the default branch", func(t *testing.T, root string) {
			fixtureGit(t, root, "update-ref", "refs/remotes/origin/main", "refs/heads/feature")
		}},
	}
}

// @verifies scn.workspaceperformance.144f00ccf064.integration
// @verifies scn.workspaceperformance.2dec3ca78e05.integration
// @verifies scn.workspaceperformance.65d35b75253f.integration
// @verifies scn.workspaceperformance.2ed2a1fa0e19.integration
func TestCachedHostEqualsACompositionFromScratchAfterEveryKindOfEdit(t *testing.T) {
	requireTools(t)
	root := performanceProject(t, 6)
	performanceRepository(t, root)
	cachedBackend := backendOver(t, root)
	cachedPage := startWorkspaceHost(t, cachedBackend, cachedBackend.root, workspaceRendererDir(t, "", nil))
	answers(t, cachedPage)
	for _, step := range freshnessEdits() {
		before := cachedBackend.cache.compositions.Load()
		step.apply(t, root)
		alone := slices.Contains([]string{"nothing", "approve a plan", "commit"}, step.name)
		cached, cold := answers(t, cachedPage), coldAnswers(t, root, alone)
		equalAnswers(t, step.name, cached, cold)
		composed := cachedBackend.cache.compositions.Load() - before
		if (step.name == "nothing") != (composed == 0) {
			t.Fatalf("after %s the host composed %d times", step.name, composed)
		}
		// Asking again changes nothing.
		again := cachedBackend.cache.compositions.Load()
		equalAnswers(t, step.name+", asked again", answers(t, cachedPage), cold)
		if cachedBackend.cache.compositions.Load() != again {
			t.Fatalf("after %s an unchanged project was composed again", step.name)
		}
	}
}

// @verifies scn.workspaceperformance.aacc916bd4da.integration
func TestARepeatedRequestComposesNothingAndReadsNoContent(t *testing.T) {
	requireTools(t)
	launches := countingTools(t, "git", "node")
	adapters := countingAdapter(t)
	gitLaunches := map[int]int{}
	for _, changes := range []int{3, 9} {
		root := performanceProject(t, changes)
		performanceRepository(t, root)
		backend := backendOver(t, root)
		reads := newRecordingFiles(backend.files)
		backend.cache.base = reads
		page := startWorkspaceHost(t, backend, backend.root, workspaceRendererDir(t, "", nil))
		first := answers(t, page)
		composed, readsBefore := backend.cache.compositions.Load(), total(reads.reads)
		launches()
		*adapters = 0
		second := answers(t, page)
		equalAnswers(t, "a repeated request", second, first)
		if backend.cache.compositions.Load() != composed || total(reads.reads) != readsBefore {
			t.Fatalf("%d changes: a repeated request composed or read file content", changes)
		}
		found := launches()
		for _, launch := range found {
			if !strings.HasPrefix(launch, "git ") {
				t.Fatalf("%d changes: a repeated request started %q", changes, launch)
			}
		}
		if *adapters != 0 {
			t.Fatalf("%d changes: a repeated request started %d language adapters", changes, *adapters)
		}
		gitLaunches[changes] = len(found)
	}
	if gitLaunches[3] != gitLaunches[9] || gitLaunches[3] == 0 {
		t.Fatalf("the Git queries of a repeated request depend on the changes: %v", gitLaunches)
	}
}
