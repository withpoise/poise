package stele

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// readsOf counts how often a project snapshot of the fixture reads files with
// a suffix.
func readsOf(t *testing.T, root, suffix string) int {
	t.Helper()
	reads := new(int)
	files := failingFiles{repoFiles: diskFiles{}, suffix: suffix, after: 1 << 30, reads: reads}
	if _, err := ComposeProjectSnapshot(root, ProjectRequest{files: files}); err != nil {
		t.Fatal(err)
	}
	return *reads
}

// TestAppMapNeedsTheFilesOfItsScopes fails the read of one specification after
// the project snapshot has read it, so only the map's own pass fails: a
// specification of the current specifications fails the map, and one of a
// change only leaves that change out, as the project snapshot lists it
// unreadable.
func TestAppMapNeedsTheFilesOfItsScopes(t *testing.T) {
	root := copyAppMapFixture(t)
	archived := "openspec/specs/browse/spec.md"
	changed := "changes/reading-list/specs/readinglist/spec.md"
	whole, err := ComposeAppMap(root, AppMapRequest{})
	if err != nil {
		t.Fatal(err)
	}
	compose := func(suffix string) (ProjectAppMapV1, error) {
		files := failingFiles{repoFiles: diskFiles{}, suffix: suffix, after: readsOf(t, root, suffix), reads: new(int)}
		return ComposeAppMap(root, AppMapRequest{files: files})
	}
	if _, err := compose(archived); err == nil || !strings.Contains(err.Error(), "read failed") {
		t.Fatalf("an unreadable specification = %v", err)
	}
	appMap, err := compose(changed)
	if err != nil || len(appMap.Flows) != 1 || appMap.Counts.Flows != 1 || whole.Counts.Flows != 2 {
		t.Fatalf("an unreadable change: %v, flows %d of %d", err, len(appMap.Flows), whole.Counts.Flows)
	}
	for _, suffix := range []string{"stele.config.json", "review.json"} {
		files := failingFiles{repoFiles: diskFiles{}, suffix: suffix, reads: new(int)}
		if _, err := ComposeAppMap(root, AppMapRequest{files: files}); err == nil {
			t.Fatalf("an unreadable %s was ignored", suffix)
		}
	}
}

func TestAppMapFailsWhenTheSharedInputCannotBeLoaded(t *testing.T) {
	root := copyAppMapFixture(t)
	original := loadProjectVerifyInput
	t.Cleanup(func() { loadProjectVerifyInput = original })
	loadProjectVerifyInput = func(string, verificationScope, repoFiles) (sharedVerifyInput, error) {
		return sharedVerifyInput{}, errors.New("languages failed")
	}
	if _, err := ComposeAppMap(root, AppMapRequest{}); err == nil || !strings.Contains(err.Error(),
		"languages failed") {
		t.Fatalf("map = %v", err)
	}
	if _, err := newProjectComposition(t.TempDir(), nil); err != nil {
		t.Fatal(err)
	}
	catalogRoot := designCatalogFixture(t)
	if _, err := runUICatalog(uiCatalogRequest{root: catalogRoot}); err == nil || !strings.Contains(err.Error(),
		"languages failed") {
		t.Fatalf("catalog = %v", err)
	}
	if _, err := ComposeAppMap(t.TempDir(), AppMapRequest{files: failingFiles{
		repoFiles: diskFiles{}, suffix: "stele.config.json", reads: new(int),
	}}); err == nil {
		t.Fatal("an unreadable configuration was ignored")
	}
}

func TestAppMapRecordsTheRevisionOfAGitProject(t *testing.T) {
	root := copyAppMapFixture(t)
	fixtureGit(t, root, "init", "--quiet")
	fixtureGit(t, root, "add", "--all")
	fixtureGit(t, root, "commit", "--quiet", "--message", "fixture")
	revision := strings.TrimSpace(fixtureGit(t, root, "rev-parse", "HEAD"))
	appMap, err := ComposeAppMap(root, AppMapRequest{})
	if err != nil || appMap.Revision != revision || appMap.Repository.Dirty {
		t.Fatalf("map = %q dirty %v, %v", appMap.Revision, appMap.Repository.Dirty, err)
	}
	writeFixture(t, root, "notes.md", "uncommitted")
	dirty, err := ComposeAppMap(root, AppMapRequest{})
	if err != nil || !dirty.Repository.Dirty || dirty.Digest != appMap.Digest {
		t.Fatalf("dirty map = %v, digests %s %s", dirty.Repository.Dirty, dirty.Digest, appMap.Digest)
	}
}

func TestAppMapOrdersEqualTitlesAndSharedBehavior(t *testing.T) {
	shelf := specBehavior("shelf", "Browse the shelf")
	flow := stubScope("ui.shelf.0a1b2c3d4e5f", "flow", "Same title", []stubBehavior{shelf}, "light")
	other := stubScope("ui.shelf.1b2c3d4e5f6a", "flow", "Same title", []stubBehavior{shelf}, "light")
	third := stubScope("ui.shelf.2c3d4e5f6a7b", "flow", "Same title", []stubBehavior{shelf}, "light")
	third.Variants[0].Theme = "dark"
	flowInventory := stubInventory(flow, stubMember("x", "checkpoint", 1, "key-b", "light"),
		stubMember("same", "checkpoint", 2, "key-a", "light"))
	otherInventory := stubInventory(other, stubMember("x", "checkpoint", 1, "key-a", "light"))
	thirdInventory := stubInventory(third, stubMember("x", "checkpoint", 1, "key-a", "light"))
	changed := stubProject(mapChange("lists"), stagePlanned, []stubBehavior{shelf},
		stubState(third, thirdInventory, thirdInventory, "approved"))
	// Two flows share a title and an area: the UI scope identifier orders them, and
	// two screens share a title: the key orders them.
	appMap := composeStubs(stubProject(mapSpecs, "", []stubBehavior{shelf},
		stubState(other, otherInventory, otherInventory, "approved"), stubState(flow, flowInventory, flowInventory,
			"approved")), changed)
	flows := []string{appMap.Flows[0].UiScope, appMap.Flows[1].UiScope, appMap.Flows[2].UiScope}
	if !slices.Equal(flows, []string{flow.ID, other.ID, third.ID}) {
		t.Fatalf("flows = %v", flows)
	}
	if keys := screenKeys(appMap); !slices.Equal(keys, []string{"key-a", "key-b"}) ||
		appMap.Screens[0].Title != appMap.Screens[1].Title {
		t.Fatalf("screens = %v", keys)
	}
	// The same requirement linked in two project scopes is listed once per scope.
	screen := screenOf(t, appMap, "key-a")
	if len(screen.Behavior) != 2 || screen.Behavior[0].Scope != mapSpecs ||
		screen.Behavior[1].Scope != mapChange("lists") ||
		screen.Behavior[0].ID != screen.Behavior[1].ID {
		t.Fatalf("behavior = %#v", screen.Behavior)
	}
	// The same variant key with different environments is two variants, ordered by environment.
	if len(screen.Variants) != 2 || screen.Variants[0].Key != "light" || screen.Variants[1].Key != "light" ||
		screen.Variants[0].Environment.Theme != "dark" || screen.Variants[1].Environment.Theme != "light" {
		t.Fatalf("variants = %#v", screen.Variants)
	}
}

func TestAppMapCatalogSourcesAreDistinctSortedAndSafe(t *testing.T) {
	shelf := specBehavior("shelf", "Browse the shelf")
	scope := func(id, provider, locator, selector string) *uiScopeState {
		item := stubScope(id, "flow", "", []stubBehavior{shelf}, "light")
		item.Design = UiDesign{Provider: provider, Locator: locator, Selector: selector}
		return stubState(item, nil, nil, "pending")
	}
	unsafe := scope("ui.shelf.4d5e6f7a8b9c", "figma", "https://user@example.test/x", "")
	unsafe.unsafe = true
	project := stubProject(mapSpecs, "", []stubBehavior{shelf},
		scope("ui.shelf.0a1b2c3d4e5f", "paper", "https://paper.test/a", "b"),
		scope("ui.shelf.1b2c3d4e5f6a", "figma", "https://figma.test/z", ""),
		scope("ui.shelf.2c3d4e5f6a7b", "figma", "https://figma.test/a", "two"),
		scope("ui.shelf.3d4e5f6a7b8c", "figma", "https://figma.test/a", "one"),
		scope("ui.shelf.5e6f7a8b9c0d", "figma", "https://figma.test/a", "one"), unsafe)
	got := catalogSources([]appMapScope{project})
	want := []UiCatalogSource{
		{"figma", "https://figma.test/a", "one"},
		{"figma", "https://figma.test/a", "two"},
		{"figma", "https://figma.test/z", ""},
		{"paper", "https://paper.test/a", "b"},
	}
	if !slices.Equal(got, want) {
		t.Fatalf("sources = %v", got)
	}
}

func TestUICatalogReportsWhatItCannotWrite(t *testing.T) {
	root := designCatalogFixture(t)
	writeCatalog(t, root, fileCatalog(catalogScreens(t, root, 1)))
	// A stored catalog that is a directory cannot be replaced.
	writeFixture(t, root, uiCatalogPath+"/keep.txt", "x")
	if _, err := runUICatalog(uiCatalogRequest{root: root}); err == nil {
		t.Fatal("a catalog that cannot be written was reported as stored")
	}
	if err := os.RemoveAll(filepath.Join(root, uiCatalogPath)); err != nil {
		t.Fatal(err)
	}
	// A refresh record that cannot be written is an error too.
	writeFixture(t, root, uiCatalogRefresh+"/keep.txt", "x")
	if _, err := runUICatalog(uiCatalogRequest{root: root}); err == nil {
		t.Fatal("a refresh record that cannot be written was reported as recorded")
	}
	// So is a request that cannot be written.
	rootBlocked := designCatalogFixture(t)
	writeFixture(t, rootBlocked, "artifacts/ui", "a file where the directory belongs")
	if _, err := runUICatalog(uiCatalogRequest{root: rootBlocked}); err == nil {
		t.Fatal("a request that cannot be written was ignored")
	}
}

func TestUIMapSummarizesTheCatalogRevisionAndAFailedRefresh(t *testing.T) {
	root := materializedAppMap(t)
	catalog := readTestFile(t, root, uiCatalogPath)
	var stored UiDesignCatalogV1
	mustJSONUnmarshal(t, catalog, &stored)
	stored.Revision = "etag-7"
	content, _ := json.Marshal(stored)
	writeFixture(t, root, uiCatalogPath, string(content))
	writeFixture(t, root, uiCatalogRefresh, `{"schemaVersion":1,"status":"unavailable","reason":"offline"}`)
	_, stdout, _ := runMap(t, root)
	if !strings.Contains(stdout, "Catalog: stored · file 1.0.0 · 5 screens · revision etag-7 · "+
		"last refresh unavailable — offline\n") {
		t.Fatalf("summary:\n%s", stdout)
	}
	// A failed refresh without a stored catalog is shown with the catalog absent.
	if err := os.Remove(filepath.Join(root, uiCatalogPath)); err != nil {
		t.Fatal(err)
	}
	if _, stdout, _ := runMap(t, root); !strings.Contains(stdout,
		"Catalog: absent · last refresh unavailable — offline\n") {
		t.Fatalf("absent summary:\n%s", stdout)
	}
	// A stored catalog that no longer meets the contract is treated as absent.
	writeFixture(t, root, uiCatalogPath, `{"schemaVersion":2}`)
	if _, stdout, _ := runMap(t, root); !strings.Contains(stdout, "Catalog: absent") {
		t.Fatalf("invalid summary:\n%s", stdout)
	}
}

func TestWorkspaceHostNamesTheCommittedBaselinesOfTheMapsPlans(t *testing.T) {
	root := materializedAppMap(t)
	plan := "openspec/changes/archive/2026-09-01-storefront/ui-verification-plan.json"
	var document map[string]any
	mustJSONUnmarshal(t, readTestFile(t, root, plan), &document)
	document["baselines"], document["baselineDir"] = "committed", "design"
	content, _ := json.Marshal(document)
	writeFixture(t, root, plan, string(content))
	backend, err := newDiskMCPReviewBackend(root)
	if err != nil {
		t.Fatal(err)
	}
	appMap, err := ComposeAppMap(root, AppMapRequest{})
	if err != nil || len(appMapMediaRefs(appMap)) == 0 {
		t.Fatalf("map = %v", err)
	}
	digest := appMapMediaRefs(appMap)[0].media.Digest
	match, err := backend.appMapMedia(t.Context(), digest)
	if err != nil || !slices.Equal(match.baselines, []string{"design"}) {
		t.Fatalf("match = %#v, %v", match, err)
	}
}

func TestAppMapSkipsChangesWithoutSpecificationsOrWithAnUnreadablePlan(t *testing.T) {
	root := copyAppMapFixture(t)
	whole, err := ComposeAppMap(root, AppMapRequest{})
	if err != nil {
		t.Fatal(err)
	}
	writeFixture(t, root, "openspec/changes/notes/proposal.md", "## Why\n\nNotes only.\n")
	writeFixture(t, root, "openspec/changes/broken/specs/readinglist/spec.md",
		readTestFile(t, root, "openspec/changes/reading-list/specs/readinglist/spec.md"))
	writeFixture(t, root, "openspec/changes/broken/linkage-plan.json", "{")
	writeFixture(t, root, "openspec/changes/broken/ui-verification-plan.json",
		readTestFile(t, root, "openspec/changes/reading-list/ui-verification-plan.json"))
	appMap, err := ComposeAppMap(root, AppMapRequest{})
	if err != nil || appMap.Digest != whole.Digest {
		t.Fatalf("map = %v, digest %s, want %s", err, appMap.Digest, whole.Digest)
	}
}
