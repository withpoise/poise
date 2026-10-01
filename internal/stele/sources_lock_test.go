package stele

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// @verifies scn.specsources.348220ff7a15.unit
func TestResolveFillsTheLockAndChangesNothingOnASecondRun(t *testing.T) {
	command, _ := useSourceStub(t, "replay", map[string]string{"kept": "kept text", "new": "new text"})
	root := commandSourceProject(t, command, "kept")
	fixedSourceClock(t, "2026-10-01T09:00:00Z")
	if code, stdout, stderr := runSources(t, "", "resolve", "--root", root); code != 0 {
		t.Fatalf("resolve = %d, %q, %q", code, stdout, stderr)
	}
	lock := readLock(t, root)
	unused := lockEntryOf(sourceConfig{Name: "docs", Excerpt: true}, "old", recordedAdapter,
		resolvedContent{Title: "Old", Text: "old"})
	lock.Entries = append(lock.Entries, unused)
	if err := writeSourceLock(root, lock); err != nil {
		t.Fatal(err)
	}
	kept := lockEntry(t, lock, "docs", "kept")
	writeFixture(t, root, "openspec/changes/split/specs/rent/spec.md", sourceSpecV2(
		[]string{"<!-- source: docs ADM-CHG-04 -->", "<!-- source: docs ADM-CHG-05 https://docs.example.com/x -->"},
		[]string{"<!-- source: docs ADM-CHG-06 docs:new -->"}))
	fixedSourceClock(t, "2026-10-05T09:00:00Z")
	code, stdout, _ := runSources(t, "", "resolve", "--root", root, "--json")
	result := sourceResultJSON(t, stdout)
	if code != 0 || len(result.Added) != 1 || result.Added[0].Locator != "new" || len(result.Removed) != 1 ||
		result.Removed[0].Locator != "old" || !result.Passed {
		t.Fatalf("resolve = %d, %#v", code, result)
	}
	after := readLock(t, root)
	if !sameEntry(lockEntry(t, after, "docs", "kept"), kept) || len(after.Entries) != 2 {
		t.Fatalf("lock = %#v", after.Entries)
	}
	written := readTestFile(t, root, sourceLockFile)
	if !strings.HasSuffix(written, "}\n") || !strings.Contains(written, "\n  \"entries\": [\n") {
		t.Fatalf("lock format = %q", written)
	}
	info, _ := os.Stat(filepath.Join(root, sourceLockFile))
	code, stdout, _ = runSources(t, "", "resolve", "--root", root)
	again, _ := os.Stat(filepath.Join(root, sourceLockFile))
	if code != 0 || !strings.Contains(stdout, "the lock is unchanged") || readTestFile(t, root,
		sourceLockFile) != written ||
		!again.ModTime().Equal(info.ModTime()) {
		t.Fatalf("second resolve = %d, %q", code, stdout)
	}
}

// @verifies scn.specsources.cbed124ad940.unit
func TestReferencesAreVerifiedAgainstTheLockAlone(t *testing.T) {
	command, log := useSourceStub(t, "replay", map[string]string{"edited": "original"})
	root := commandSourceProject(t, command, "missing")
	writeLock(t, root, map[string]string{"docs edited": "original"})
	edited := strings.Replace(readTestFile(t, root, sourceLockFile), `"text": "original"`, `"text": "edited"`, 1)
	writeFixture(t, root, sourceLockFile, edited)
	writeFixture(t, root, "openspec/changes/split/specs/rent/spec.md", sourceSpecV2(nil,
		[]string{"<!-- source: docs edited docs:edited -->"}))
	var stdout, stderr strings.Builder
	code := Run([]string{"verify", "--root", root, "--change", "split", "--stage", "proposal", "--json"}, &stdout,
		&stderr)
	if code != 1 || !strings.Contains(stdout.String(), `"code": "SOURCE_UNRESOLVED"`) ||
		!strings.Contains(stdout.String(), `"code": "SOURCE_LOCK_MISMATCH"`) {
		t.Fatalf("verify = %d, %s %s", code, stdout.String(), stderr.String())
	}
	found := map[string]Diagnostic{}
	for _, item := range changeSourceFindings(t, root) {
		found[item.Code] = item
	}
	unresolved, mismatch := found["SOURCE_UNRESOLVED"], found["SOURCE_LOCK_MISMATCH"]
	if len(found) != 2 || unresolved.Source.Path != "openspec/changes/split/proposal.md" ||
		!strings.Contains(unresolved.Message, "stele sources resolve") ||
		!strings.Contains(unresolved.Message, "stele sources record") || mismatch.Source.Line != 10 {
		t.Fatalf("findings = %#v", found)
	}
	if requests := stubRequests(t, log); len(requests) != 0 {
		t.Fatalf("verification started the adapter: %#v", requests)
	}
}

// @verifies scn.specsources.7b2e2f4fa03e.unit
func TestLinksAreNeverLocked(t *testing.T) {
	root := fixtureRoot(t)
	sourceConfigJSON(t, root, map[string]any{"notion": map[string]any{"adapter": "recorded"}}, "")
	writeFixture(t, root, "openspec/changes/split/specs/rent/spec.md", sourceSpecV2(nil, []string{
		"<!-- source: notion ADM-CHG-01 https://www.notion.so/acme/ADM-CHG-01-3f2a9c -->",
		"<!-- source: notion ADM-CHG-02 -->",
	}))
	for _, command := range []string{"resolve", "refresh"} {
		if code, stdout, stderr := runSources(t, "", command, "--root", root); code != 0 {
			t.Fatalf("%s = %d, %q, %q", command, code, stdout, stderr)
		}
	}
	if fileExists(filepath.Join(root, sourceLockFile)) {
		t.Fatal("a link must not be locked")
	}
	if found := changeSourceFindings(t, root); len(found) != 0 {
		t.Fatalf("findings = %#v", found)
	}
	snapshot, err := ComposeReviewSnapshot(root, ReviewRequest{
		Phase: reviewPhasePlan, Scope: ReviewScope{Kind: "change", ID: "split"},
	})
	if err != nil {
		t.Fatal(err)
	}
	sources := snapshot.Plan.Requirements[0].Scenarios[0].Sources
	if len(sources) != 2 || sources[0].URL != "https://www.notion.so/acme/ADM-CHG-01-3f2a9c" ||
		sources[0].Resolved != nil || sources[0].Unresolved || sources[1].Resolved != nil || sources[1].Unresolved ||
		snapshot.SourceEntries != nil {
		t.Fatalf("sources = %#v", sources)
	}
}

// @verifies scn.specsources.53408fc84281.unit
func TestALocatorWithoutAnAdapterIsAWarning(t *testing.T) {
	titled := fixtureRoot(t)
	sourceConfigJSON(t, titled, map[string]any{"notion": map[string]any{"title": "Colochousing Notion"}}, "")
	writeFixture(t, titled, "openspec/changes/split/specs/rent/spec.md", sourceSpecV2(nil,
		[]string{"<!-- source: notion ADM-CHG-01 notion:3f2a9c -->"}))
	unregistered := fixtureRoot(t)
	writeFixture(t, unregistered, "stele.config.json", `{"schemaVersion":1,"adapter":"openspec"}`+"\n")
	writeFixture(t, unregistered, "openspec/changes/split/specs/rent/spec.md", sourceSpecV2(nil,
		[]string{"<!-- source: jira PROJ-12 jira:PROJ-12 -->"}))
	for root, source := range map[string]string{titled: "notion", unregistered: "jira"} {
		found := changeSourceFindings(t, root)
		if len(found) != 1 || found[0].Code != "SOURCE_NO_ADAPTER" || found[0].Severity != "warning" ||
			found[0].Source.Line != 10 || !strings.Contains(found[0].Message, source) {
			t.Fatalf("%s findings = %#v", source, found)
		}
		if code, stdout, stderr := runSources(t, "", "resolve", "--root", root); code != 0 ||
			fileExists(filepath.Join(root, sourceLockFile)) {
			t.Fatalf("%s resolve = %d, %q, %q", source, code, stdout, stderr)
		}
	}
	code, _, stderr := runSources(t, "{}", "record", "--root", titled, "notion", "3f2a9c")
	if code != 2 || !strings.Contains(stderr, "has no adapter") {
		t.Fatalf("record = %d, %q", code, stderr)
	}
}

func TestAnInvalidLockIsReportedOnce(t *testing.T) {
	root := recordedProject(t)
	writeFixture(t, root, "openspec/changes/split/specs/rent/spec.md", sourceSpecV2(nil,
		[]string{"<!-- source: notion other notion:other -->"}))
	writeFixture(t, root, sourceLockFile, `{"schemaVersion": 1, "entries": [], "extra": 1}`)
	found := changeSourceFindings(t, root)
	if len(found) != 3 || found[0].Code != "SOURCE_LOCK_MALFORMED" || found[1].Code != "SOURCE_UNRESOLVED" ||
		found[2].Code != "SOURCE_UNRESOLVED" {
		t.Fatalf("findings = %#v", found)
	}
}

func TestLockEntriesAreValidated(t *testing.T) {
	valid := lockEntryOf(sourceConfig{Name: "docs"}, "a", recordedAdapter, resolvedContent{Title: "A", Text: "a"})
	valid.ResolvedAt = "2026-10-01T09:00:00Z"
	for problem, change := range map[string]func(*SourceLockEntry){
		"source name":  func(entry *SourceLockEntry) { entry.Source = "none" },
		"no locator":   func(entry *SourceLockEntry) { entry.Locator = "" },
		"no adapter":   func(entry *SourceLockEntry) { entry.Adapter.Name = "" },
		"no title":     func(entry *SourceLockEntry) { entry.Title = "" },
		"digest":       func(entry *SourceLockEntry) { entry.Digest = "md5:1" },
		"resolvedAt":   func(entry *SourceLockEntry) { entry.ResolvedAt = "2026-10-01T09:00:00+02:00" },
		"drift is not": func(entry *SourceLockEntry) { entry.Drift = &SourceDrift{Status: "changed", ObservedAt: "x"} },
	} {
		entry := valid
		change(&entry)
		if got := lockEntryProblem(entry); !strings.Contains(got, problem) {
			t.Errorf("%s: problem = %q", problem, got)
		}
	}
	for _, drift := range []SourceDrift{
		{Status: driftMissing, ObservedAt: "2026-10-01T09:00:00Z"},
		{Status: driftChanged, ObservedAt: "2026-10-01T09:00:00Z", Title: "A", Digest: valid.Digest},
	} {
		if !validDrift(drift) {
			t.Errorf("drift %#v must be valid", drift)
		}
	}
	if validDrift(SourceDrift{Status: "moved", ObservedAt: "2026-10-01T09:00:00Z"}) {
		t.Fatal("an unknown drift status must be invalid")
	}
	root := fixtureRoot(t)
	for content, problem := range map[string]string{
		`{"schemaVersion": 2, "entries": []}`:   "schemaVersion",
		`{"schemaVersion": 1}`:                  "schemaVersion",
		`{"schemaVersion": 1, "entries": [{}]}`: "entry 1",
		`{"schemaVersion": 1, "entries": [` + entryJSON(t, valid) + `,` + entryJSON(t, valid) + `]}`: "not after",
	} {
		writeFixture(t, root, sourceLockFile, content)
		if _, err := readSourceLock(diskFiles{}, root); err == nil || !strings.Contains(err.Error(), problem) {
			t.Errorf("%s: err = %v", content, err)
		}
	}
	if err := os.Remove(filepath.Join(root, sourceLockFile)); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(root, sourceLockFile), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := readSourceLock(diskFiles{}, root); err == nil || errors.Is(err, errLockMissing) {
		t.Fatalf("a directory lock = %v", err)
	}
	blocked := fixtureRoot(t)
	writeFixture(t, blocked, "openspec", "file")
	if err := writeSourceLock(blocked, SourceLock{SchemaVersion: 1, Entries: []SourceLockEntry{valid}}); err == nil {
		t.Fatal("writing below a file must fail")
	}
	original := marshalJSON
	t.Cleanup(func() { marshalJSON = original })
	marshalJSON = func(any, string, string) ([]byte, error) { return nil, os.ErrInvalid }
	if err := writeSourceLock(blocked, SourceLock{}); err == nil {
		t.Fatal("a marshal failure must be returned")
	}
}

// entryJSON encodes one lock entry.
func entryJSON(t *testing.T, entry SourceLockEntry) string {
	t.Helper()
	content, err := MarshalDeterministic(entry)
	if err != nil {
		t.Fatal(err)
	}
	return string(content)
}

func TestResolveListsRecordedReferencesAndSkipsUndeclaredOnes(t *testing.T) {
	root := recordedProject(t)
	writeFixture(t, root, "openspec/changes/split/specs/rent/spec.md", sourceSpecV2(
		[]string{"<!-- source: jira PROJ-1 jira:PROJ-1 -->", "<!-- source: none -->"}, nil))
	writeFixture(t, root, "openspec/specs/rent/spec.md",
		sourceSpecV2(nil, []string{"<!-- source: notion 3f2a9c notion:3f2a9c -->"}))
	writeFixture(t, root, "openspec/changes/archive/2026-09-01-old/proposal.md",
		sourceProposal("- Source: notion old notion:old"))
	writeFixture(t, root, "openspec/changes/archive/not-a-change/proposal.md",
		sourceProposal("- Source: notion x notion:x"))
	if err := os.MkdirAll(filepath.Join(root, "openspec/changes/archive/2026-09-02-empty"), 0o755); err != nil {
		t.Fatal(err)
	}
	code, stdout, _ := runSources(t, "", "resolve", "--root", root)
	if code != 1 || !strings.Contains(stdout, "needs stele sources record: notion 3f2a9c") ||
		!strings.Contains(stdout, "needs stele sources record: notion old") ||
		strings.Contains(stdout, "jira") || strings.Contains(stdout, "notion x") {
		t.Fatalf("resolve = %d, %q", code, stdout)
	}
	if fileExists(filepath.Join(root, sourceLockFile)) {
		t.Fatal("a project without entries must not get a lock")
	}
}
