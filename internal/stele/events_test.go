package stele

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// fixedEventClock makes every new event's clock return one instant.
func fixedEventClock(t *testing.T, at string) {
	t.Helper()
	original := eventClock
	t.Cleanup(func() { eventClock = original })
	instant, err := time.Parse(time.RFC3339Nano, at)
	if err != nil {
		t.Fatal(err)
	}
	eventClock = func() time.Time { return instant }
}

// approveExample approves every pending entry of the example change's plan,
// as a reviewer in the browser, with an optional start intent.
func approveExample(t *testing.T, root string, start *bool) PlanApprovalResult {
	t.Helper()
	result, err := ApprovePlanEntries(PlanApprovalRequest{
		Root: root, Review: planReviewRequest, AllShown: true, Approver: "Ada", Date: "2026-10-03",
		Via: "local-review", ExpectedDigest: planDigest(t, root), StartImplementation: start,
	})
	if err != nil {
		t.Fatal(err)
	}
	return result
}

// mustEvents lists the feed of a project.
func mustEvents(t *testing.T, root string, query EventQuery) EventFeed {
	t.Helper()
	feed, err := ListEvents(root, query)
	if err != nil {
		t.Fatal(err)
	}
	return feed
}

func eventKindsOf(feed EventFeed) []string {
	kinds := make([]string, 0, len(feed.Events))
	for _, event := range feed.Events {
		kinds = append(kinds, event.Kind+" "+event.Change)
	}
	return kinds
}

func writeEventFixture(t *testing.T, root, change string, event EventV1, at string) EventV1 {
	t.Helper()
	instant, err := time.Parse(eventTimeLayout, at)
	if err != nil {
		t.Fatal(err)
	}
	if event.Actor.Name == "" {
		event.Actor = EventActor{Via: "cli", Name: "Ada"}
	}
	event.Change = change
	written, err := writeEvent(filepath.Join(root, "openspec", "changes", change), event, instant)
	if err != nil {
		t.Fatal(err)
	}
	return written
}

// @verifies scn.agentevents.2d1cd0a1206a.unit
func TestEventsWrittenInOneMillisecondKeepTheirOrder(t *testing.T) {
	fixedEventClock(t, "2026-10-03T10:45:12.123456Z")
	root := threeEntryPlan(t)
	digest := planDigest(t, root)
	if _, err := ApprovePlanEntries(PlanApprovalRequest{
		Root: root, Review: planReviewRequest, EvidenceIDs: []string{evidenceScenarioID + ".unit"},
		Approver: "Ada", Via: "local-review", ExpectedDigest: digest,
	}); err != nil {
		t.Fatal(err)
	}
	approveExample(t, root, nil)
	feed := mustEvents(t, root, EventQuery{})
	if len(feed.Events) != 2 || feed.Events[0].At != "2026-10-03T10:45:12.123Z" ||
		feed.Events[1].At != "2026-10-03T10:45:12.124Z" ||
		!strings.HasPrefix(feed.Events[1].ID, "20261003T104512.124Z-") ||
		!slices.Equal(feed.Events[0].Data.Approved, []string{evidenceScenarioID + ".unit"}) {
		t.Fatalf("feed = %#v", feed.Events)
	}
	files, _ := filepath.Glob(filepath.Join(root, "openspec/changes/example/events/*.json"))
	if len(files) != 2 || filepath.Base(files[1]) != feed.Events[1].ID+".json" {
		t.Fatalf("event files = %v", files)
	}
}

// @verifies scn.agentevents.e9dcc554ad17.unit
func TestArchivingKeepsTheEventsOfTheChange(t *testing.T) {
	root, digest := archiveFixture(t)
	linkBundledOpenSpec(t, root)
	for _, at := range []string{"2026-10-01T10:00:00.000Z", "2026-10-01T11:00:00.000Z"} {
		writeEventFixture(t, root, "example", EventV1{Kind: eventUIApproved, Digest: "sha256:x"}, at)
	}
	before := treeDigests(filepath.Join(root, "openspec/changes/example/events"))
	if len(before) != 3 {
		t.Fatalf("events before archiving = %v", before)
	}
	result, err := ArchiveChange(ArchiveRequest{
		Root: root, Change: "example", ExpectedDigest: digest, Date: "2026-10-03T06:00:00Z",
		Actor: ArchiveActor{Reviewer: "Ada", Via: "cli"},
	})
	if err != nil {
		t.Fatal(err)
	}
	after := treeDigests(filepath.Join(root, filepath.FromSlash(result.ArchiveDir), "events"))
	for name, digest := range before {
		if after[name] != digest {
			t.Fatalf("event %s changed when archived", name)
		}
	}
	feed := mustEvents(t, root, EventQuery{Kinds: []string{eventChangeArchived}})
	if len(after) != 4 || len(feed.Events) != 1 || feed.Events[0].Data.ArchiveDir != result.ArchiveDir ||
		feed.Events[0].Change != "example" || feed.Events[0].Actor != (EventActor{Via: "cli", Name: "Ada"}) {
		t.Fatalf("archived events = %v, feed = %#v", after, feed.Events)
	}
}

// @verifies scn.agentevents.1c6a8a30a3da.unit
func TestEventsAndRequestsLeaveTheDigestUnchanged(t *testing.T) {
	root := advisoryFixture(t)
	before := wholeReview(t, root, reviewPhaseImplementation)
	writeEventFixture(t, root, "example", EventV1{Kind: eventUIApproved, Digest: "sha256:x"},
		"2026-10-03T10:00:00.000Z")
	writeFixture(t, root, "openspec/changes/example/requests/20261003T100000.000Z-000000000000.json", "{}\n")
	after := wholeReview(t, root, reviewPhaseImplementation)
	if after.Digest != before.Digest || after.Repository.InputDigest != before.Repository.InputDigest ||
		!slices.Equal(after.Implementation.ChangedFiles, before.Implementation.ChangedFiles) {
		t.Fatalf("digest %s -> %s, changed files %v -> %v", before.Digest, after.Digest,
			before.Implementation.ChangedFiles, after.Implementation.ChangedFiles)
	}
}

// @verifies scn.agentevents.97ab3dbdbecb.unit
func TestAMalformedEventChangesNoVerdict(t *testing.T) {
	root := linkedChangeFixture(t)
	code, before, _ := runCommand(t, "check", "--root", root, "--change", "example", "--json")
	writeFixture(t, root, "openspec/changes/example/events/broken.json", "{ not json")
	again, after, _ := runCommand(t, "check", "--root", root, "--change", "example", "--json")
	if code != again || withoutVolatile(before) != withoutVolatile(after) {
		t.Fatalf("check changed: %d -> %d\n%s\n%s", code, again, before, after)
	}
}

// withoutVolatile drops the lines of a report that name times.
func withoutVolatile(report string) string {
	lines := strings.Split(report, "\n")
	return strings.Join(slices.DeleteFunc(lines, func(line string) bool {
		return strings.Contains(line, "At\"") || strings.Contains(line, "duration")
	}), "\n")
}

// @verifies scn.agentevents.7bc59fba13b2.unit
func TestEventsAreListedSinceACursorAcrossChanges(t *testing.T) {
	root := threeEntryPlan(t)
	writeFixture(t, root, "openspec/changes/other/proposal.md", "## Why\n\nOther.\n")
	ids := make([]string, 0, 5)
	for index, change := range []string{"example", "other", "example", "other", "example"} {
		at := "2026-10-03T10:00:0" + string(rune('0'+index)) + ".000Z"
		ids = append(ids, writeEventFixture(t, root, change, EventV1{Kind: eventUIApproved, Digest: "sha256:x"}, at).ID)
	}
	code, stdout, stderr := runCommand(t, "events", "--root", root, "--since", ids[1], "--json")
	var feed EventFeed
	if code != 0 || !decodeJSONString(stdout, &feed) || len(feed.Events) != 3 || feed.Cursor != ids[4] ||
		feed.Events[0].ID != ids[2] || feed.Events[1].Change != "other" || feed.TimedOut {
		t.Fatalf("events: %d %s %s", code, stdout, stderr)
	}
	if only := mustEvents(t, root, EventQuery{Change: "other"}); len(only.Events) != 2 || only.Cursor != ids[3] {
		t.Fatalf("one change = %#v", only)
	}
	if none := mustEvents(t, root, EventQuery{Since: ids[4]}); len(none.Events) != 0 || none.Cursor != ids[4] {
		t.Fatalf("after the newest = %#v", none)
	}
	code, stdout, _ = runCommand(t, "events", "--root", root, "--kind", eventPlanApproved)
	if code != 0 || stdout != "No events.\n" {
		t.Fatalf("no matching events: %d %q", code, stdout)
	}
	code, stdout, _ = runCommand(t, "events", "--root", root, "--change", "other")
	if code != 0 || strings.Count(stdout, "ui.approved") != 2 || !strings.Contains(stdout, "Ada via cli") {
		t.Fatalf("text listing: %d %s", code, stdout)
	}
}

// @verifies scn.agentevents.0af2ee8f0f27.unit
func TestATamperedEventIsReportedAsAProblem(t *testing.T) {
	root := threeEntryPlan(t)
	kept := writeEventFixture(t, root, "example", EventV1{Kind: eventUIApproved, Digest: "sha256:x"},
		"2026-10-03T10:00:00.000Z")
	edited := writeEventFixture(t, root, "example", EventV1{
		Kind: eventReviewRecorded, Digest: "sha256:x",
		Data: EventData{Outcome: "approved"},
	}, "2026-10-03T10:00:01.000Z")
	path := "openspec/changes/example/events/" + edited.ID + ".json"
	writeFixture(t, root, path, strings.Replace(readTestFile(t, root, path), `"approved"`, `"changes-requested"`, 1))
	code, stdout, stderr := runCommand(t, "events", "--root", root, "--json")
	var feed EventFeed
	if code != 0 || !decodeJSONString(stdout, &feed) || len(feed.Events) != 1 || feed.Events[0].ID != kept.ID ||
		len(feed.Problems) != 1 || feed.Problems[0].Path != path || feed.Problems[0].Code != "EVENT_INVALID" {
		t.Fatalf("events: %d %s %s", code, stdout, stderr)
	}
	code, _, stderr = runCommand(t, "events", "--root", root)
	if code != 0 || !strings.Contains(stderr, "warning: "+path) {
		t.Fatalf("text warning: %d %s", code, stderr)
	}
}

func TestEventFilesAreValidated(t *testing.T) {
	root := t.TempDir()
	valid := writeEventFixture(t, root, "example", EventV1{Kind: eventUIApproved, Digest: "sha256:x"},
		"2026-10-03T10:00:00.000Z")
	content := readTestFile(t, root, "openspec/changes/example/events/"+valid.ID+".json")
	for name, body := range map[string]string{
		"a.json":           "[]",
		"version.json":     strings.Replace(content, `"schemaVersion": 1`, `"schemaVersion": 2`, 1),
		"kind.json":        strings.Replace(content, eventUIApproved, "plan.started", 1),
		"time.json":        strings.Replace(content, `"2026-10-03T10:00:00.000Z"`, `"yesterday"`, 1),
		"renamed.json":     content,
		"unknownkey.json":  strings.Replace(content, `"kind"`, `"extra": 1, "kind"`, 1),
		"directory.json/x": "",
	} {
		writeFixture(t, root, "openspec/changes/example/events/"+name, body)
	}
	writeFixture(t, root, "openspec/changes/archive/2026-10-01-old/events/x.json", "{}")
	writeFixture(t, root, "openspec/changes/archive/notes/events/x.json", "{}")
	writeFixture(t, root, "openspec/changes/.hidden/events/x.json", "{}")
	events, problems := readEventFeed(root)
	if len(events) != 1 || len(problems) != 8 {
		t.Fatalf("events = %#v, problems = %#v", events, problems)
	}
	if _, err := ListEvents(root, EventQuery{Since: "yesterday"}); !errors.Is(err, errEventCursor) {
		t.Fatalf("malformed cursor = %v", err)
	}
	if code, _, stderr := runCommand(t, "events", "--root", root, "--since", "yesterday"); code != 2 ||
		!strings.Contains(stderr, "--since") {
		t.Fatalf("malformed cursor command: %d %s", code, stderr)
	}
}

func TestCoordinationPathsAreRecognized(t *testing.T) {
	for file, want := range map[string]bool{
		"openspec/changes/a/events/x.json":                 true,
		"openspec/changes/a/requests/x.json":               true,
		"openspec/changes/a/advisory/plan.json":            true,
		"openspec/changes/archive/2026-10-01-a/events/x":   true,
		"openspec/changes/archive/2026-10-01-a/requests/x": true,
		"openspec/changes/a/specs/events/spec.md":          false,
		"openspec/changes/archive/x/events":                false,
		"openspec/changes/a/proposal.md":                   false,
		"openspec/specs/events/x/y":                        false,
		"src/events/a/b/c":                                 false,
	} {
		if got := isCoordinationPath(file); got != want {
			t.Errorf("isCoordinationPath(%q) = %v", file, got)
		}
	}
}

func TestTheEventsCommandRejectsBadOptions(t *testing.T) {
	root := t.TempDir()
	for _, arguments := range [][]string{
		{"--kind", "plan.started"}, {"--timeout", "2h"}, {"--timeout", "0s"}, {"extra"}, {"--bogus"},
	} {
		if code, _, _ := runCommand(t, append([]string{"events", "--root", root}, arguments...)...); code != 2 {
			t.Errorf("events %v exited %d", arguments, code)
		}
	}
	original := currentWorkingDirectory
	t.Cleanup(func() { currentWorkingDirectory = original })
	currentWorkingDirectory = func() (string, error) { return "", errors.New("cwd failed") }
	if code, _, _ := runCommand(t, "events"); code != 2 {
		t.Fatalf("no working directory exited %d", code)
	}
}

// @verifies scn.agentevents.7e344cd0f51d.unit
func TestWaitingTimesOutWithoutAnEvent(t *testing.T) {
	root := threeEntryPlan(t)
	writeEventFixture(t, root, "example", EventV1{Kind: eventUIApproved, Digest: "sha256:x"},
		"2026-10-03T10:00:00.000Z")
	started := time.Now()
	code, stdout, stderr := runCommand(t, "events", "--root", root, "--wait", "--json", "--timeout", "2s")
	var feed EventFeed
	elapsed := time.Since(started)
	if code != 0 || !decodeJSONString(stdout, &feed) || len(feed.Events) != 0 || !feed.TimedOut ||
		elapsed < 2*time.Second || elapsed > 10*time.Second {
		t.Fatalf("wait: %d %s %s after %s", code, stdout, stderr, elapsed)
	}
	code, stdout, _ = runCommand(t, "events", "--root", root, "--wait", "--timeout", "10ms")
	if code != 0 || stdout != "No new event before the timeout.\n" {
		t.Fatalf("text wait: %d %q", code, stdout)
	}
}

func TestWaitingReturnsANewEventAndStopsWhenCancelled(t *testing.T) {
	original := eventPollInterval
	t.Cleanup(func() { eventPollInterval = original })
	eventPollInterval = 5 * time.Millisecond
	root := t.TempDir()
	go func() {
		time.Sleep(50 * time.Millisecond)
		writeEventFixture(t, root, "example", EventV1{Kind: eventUIApproved, Digest: "sha256:x"},
			"2026-10-03T10:00:00.000Z")
	}()
	feed, err := WaitForEvents(context.Background(), root, EventQuery{}, time.Minute)
	if err != nil || len(feed.Events) != 1 || feed.TimedOut {
		t.Fatalf("wait = %#v, %v", feed, err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := WaitForEvents(ctx, root, EventQuery{}, time.Minute); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled wait = %v", err)
	}
	if _, err := WaitForEvents(ctx, root, EventQuery{Since: "x"}, time.Minute); !errors.Is(err, errEventCursor) {
		t.Fatalf("malformed cursor wait = %v", err)
	}
	signals := eventsSignalContext
	t.Cleanup(func() { eventsSignalContext = signals })
	eventsSignalContext = func() (context.Context, context.CancelFunc) { return ctx, func() {} }
	if code, _, _ := runCommand(t, "events", "--root", root, "--wait"); code != 2 {
		t.Fatalf("interrupted wait exited %d", code)
	}
}

// @verifies scn.agentevents.14f8a64619f7.unit
func TestAnApprovalIsNoLongerCurrentAfterThePlanChanges(t *testing.T) {
	root := threeEntryPlan(t)
	start := true
	approveExample(t, root, &start)
	feed := mustEvents(t, root, EventQuery{Kinds: []string{eventPlanApproved}})
	if len(feed.Events) != 1 || feed.Events[0].ApprovalCurrent == nil || !*feed.Events[0].ApprovalCurrent {
		t.Fatalf("before the edit = %#v", feed.Events)
	}
	code, stdout, _ := runCommand(t, "events", "--root", root, "--kind", eventPlanApproved)
	if code != 0 || !strings.Contains(stdout, "start implementation  (current)") {
		t.Fatalf("text listing: %s", stdout)
	}
	spec := "openspec/changes/example/specs/demo/spec.md"
	writeFixture(t, root, spec, strings.Replace(readTestFile(t, root, spec), "it is returned", "it is returned again",
		1))
	feed = mustEvents(t, root, EventQuery{Kinds: []string{eventPlanApproved}})
	if feed.Events[0].ApprovalCurrent == nil || *feed.Events[0].ApprovalCurrent {
		t.Fatalf("after the edit = %#v", feed.Events)
	}
	code, stdout, _ = runCommand(t, "events", "--root", root, "--kind", eventPlanApproved)
	if code != 0 || !strings.Contains(stdout, "(no longer current)") {
		t.Fatalf("text listing: %s", stdout)
	}
	if err := os.RemoveAll(filepath.Join(root, "openspec/changes/example/specs")); err != nil {
		t.Fatal(err)
	}
	if feed = mustEvents(t, root, EventQuery{}); *feed.Events[0].ApprovalCurrent {
		t.Fatalf("a change without a review = %#v", feed.Events)
	}
}

// @verifies scn.agentevents.5001a9189c6c.unit
func TestApplySkillActsOnEventsAndRequests(t *testing.T) {
	skill := installedSkill(t, "stele-apply")
	assertOrdered(t, skill,
		"`stele requests --change <change> --state open`",
		"`stele events --change <change>`",
		"`stele requests claim <request> --by <agent>`",
		"`startImplementation.value` `true` and `approvalCurrent` `true`",
		"claim the `implement` request",
		"`stele requests answer <request>",
		"Stop at the implementation review",
		"never record an approval or a review decision on a person's behalf",
	)
}

// committedReviewFixture is the reviewed example project, committed.
func committedReviewFixture(t *testing.T) string {
	t.Helper()
	root := reviewFixture(t)
	writeFixture(t, root, ".gitignore", "artifacts/\nnode_modules/\n")
	gitCommit(t, root)
	return root
}

// @verifies scn.agentevents.b017d4093b2f.unit
func TestEventAndRequestFilesDoNotMakeTheRepositoryDirty(t *testing.T) {
	root := committedReviewFixture(t)
	writeFixture(t, root, "openspec/changes/example/events/tracked.json", "{}\n")
	fixtureGit(t, root, "add", ".")
	fixtureGit(t, root, "commit", "--quiet", "--message", "an event")
	if got := wholeReview(t, root, reviewPhaseImplementation); got.Repository.Dirty {
		t.Fatal("a committed project is dirty")
	}
	writeEventFixture(t, root, "example", EventV1{Kind: eventUIApproved, Digest: "sha256:x"},
		"2026-10-03T10:00:00.000Z")
	writeFixture(t, root, "openspec/changes/example/events/tracked.json", "{\"edited\":true}\n")
	writeFixture(t, root, "openspec/changes/example/requests/20261003T100000.000Z-000000000000.json", "{}\n")
	writeFixture(t, root, "openspec/changes/archive/2026-01-01-old/requests/20261003T100000.000Z-000000000000.json",
		"{}\n")
	if _, dirty := gitState(root); dirty {
		t.Fatal("uncommitted event and request files make the repository dirty")
	}
	if got := wholeReview(t, root, reviewPhaseImplementation); got.Repository.Dirty {
		t.Fatal("the snapshot calls uncommitted event and request files changes")
	}
	writeFixture(t, root, "src/demo.mts", readTestFile(t, root, "src/demo.mts")+"// changed\n")
	if got := wholeReview(t, root, reviewPhaseImplementation); !got.Repository.Dirty {
		t.Fatal("an edited source file leaves the repository clean")
	}
	fixtureGit(t, root, "checkout", "--", "src/demo.mts")
	writeFixture(t, root, "openspec/changes/example/notes/events.json", "{}\n")
	if _, dirty := gitState(root); !dirty {
		t.Fatal("a file that only has events in its name is ignored")
	}
}

// @verifies scn.agentevents.d023d98632bd.unit
func TestANestedProjectIsJudgedByItsOwnPaths(t *testing.T) {
	repository := t.TempDir()
	project := filepath.Join(repository, "app")
	writeFixture(t, project, "openspec/changes/example/proposal.md", "## Why\n\nIt.\n")
	writeFixture(t, project, "src/a.txt", "a\n")
	writeFixture(t, repository, "sibling/openspec/changes/example/proposal.md", "## Why\n\nIt.\n")
	gitCommit(t, repository)
	revision, dirty := gitState(project)
	if revision == "" || dirty {
		t.Fatalf("committed nested project = %q, %v", revision, dirty)
	}
	writeFixture(t, project, "openspec/changes/example/events/20261003T100000.000Z-000000000000.json", "{}\n")
	writeFixture(t, project, "openspec/changes/example/requests/20261003T100000.000Z-000000000000.json", "{}\n")
	if _, dirty := gitState(project); dirty {
		t.Fatal("a nested project's event and request files make it dirty")
	}
	writeFixture(t, repository, "sibling/openspec/changes/example/events/20261003T100000.000Z-000000000000.json",
		"{}\n")
	if _, dirty := gitState(project); !dirty {
		t.Fatal("a sibling directory's event file was taken for the project's own")
	}
}

func TestAnUnreadableGitStatusEntryCountsAsUncommitted(t *testing.T) {
	for status, want := range map[string]bool{
		"":                 false,
		"ab\x00":           true,
		"?? src/a.txt\x00": true,
		"?? openspec/changes/x/events/e.json\x00 M openspec/changes/x/requests/r.json\x00": false,
		" M openspec/changes/x/specs/a/spec.md\x00":                                        true,
	} {
		if got := hasUncommittedPaths([]byte(status), ""); got != want {
			t.Errorf("status %q: uncommitted = %v", status, got)
		}
	}
	if hasUncommittedPaths([]byte("?? app/openspec/changes/x/events/e.json\x00"), "app/") {
		t.Error("the project prefix was not removed")
	}
}
