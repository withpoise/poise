package stele

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const (
	planRequirement = "req.demo.aaaaaaaaaaaa"
	planScenario    = "scn.demo.bbbbbbbbbbbb"
)

// planProject is a project with current specifications that the plan's journeys can link, and a current
// record with two flows.
func planProject(t *testing.T, plan AppMapPlanV1) string {
	t.Helper()
	root := t.TempDir()
	writeFixture(t, root, "openspec/specs/apps/shop/demo/spec.md", `<!-- stele: spec v1 -->
# demo Specification

## Purpose

Demo.

## Requirements

### Requirement: Demo
Verification-ID: `+planRequirement+`

The shop SHALL demo.

#### Scenario: Demo scenario
Verification-ID: `+planScenario+`

- **WHEN** a thing happens
- **THEN** another thing happens
`)
	writeFixture(t, root, "stele.config.json", "{}\n")
	writePlan(t, root, plan)
	return root
}

func writePlan(t *testing.T, root string, plan AppMapPlanV1) {
	t.Helper()
	content, _ := json.MarshalIndent(plan, "", "  ")
	writeFixture(t, root, appMapPlanFile, string(content)+"\n")
}

// approved is an entry with an approval of its current content.
func approvedEntry(entry AppMapPlanEntry) AppMapPlanEntry {
	entry.Approval = &AppMapPlanApproval{Approver: "Reviewer", Date: "2026-10-04", Digest: entry.digest(), Via: "cli"}
	return entry
}

func proposeJourney(flow string, links ...string) AppMapPlanEntry {
	return AppMapPlanEntry{
		Kind: planKindJourney, ProposedBy: "agent", ID: flow, Title: "Journey " + flow,
		Category: "booking", Links: links,
	}
}

func proposeApp(path, action string) AppMapPlanEntry {
	return AppMapPlanEntry{Kind: planKindApp, ProposedBy: "agent", Path: path, Action: action}
}

func proposeEntry(app, screen string) AppMapPlanEntry {
	return AppMapPlanEntry{Kind: planKindEntry, ProposedBy: "agent", App: app, Screen: screen}
}

var knownLinks = map[string]appMapLink{
	planRequirement: {kind: "requirement", title: "Demo", area: "apps/shop/demo"},
	planScenario:    {kind: "scenario", title: "Demo scenario", area: "apps/shop/demo"},
}

func runWithStdin(t *testing.T, input string, arguments ...string) (int, string, string) {
	t.Helper()
	original := standardInput
	t.Cleanup(func() { standardInput = original })
	standardInput = strings.NewReader(input)
	return runCommand(t, arguments...)
}

// @verifies scn.appmap.893985a15302.unit
func TestApproveShowListsUnapprovedProposalsAndWritesNothing(t *testing.T) {
	plan := AppMapPlanV1{SchemaVersion: 1, Entries: []AppMapPlanEntry{
		proposeApp("ops/partner", "declare"), proposeJourney("book", planRequirement),
		approvedEntry(proposeJourney("share", planScenario)),
	}}
	root := planProject(t, plan)
	before := appMapTreeDigest(t, root)
	code, stdout, stderr := runCommand(t, "ui", "map", "approve", "--show", "--root", root)
	if code != 0 || stderr != "" || !strings.Contains(stdout, "2 entries to decide") ||
		!strings.Contains(stdout, "app:ops/partner (pending, proposed by agent)") ||
		!strings.Contains(stdout, "journey:book (pending") || strings.Contains(stdout, "journey:share") ||
		!strings.Contains(stdout, "Review digest: sha256:") {
		t.Fatalf("show = %d\n%s%s", code, stdout, stderr)
	}
	if appMapTreeDigest(t, root) != before {
		t.Fatal("--show wrote a file")
	}
	// The map lists them as proposed.
	load := loadAppMapPlan(diskFiles{}, root, knownLinks)
	if len(load.problems) != 0 || len(load.unapproved()) != 2 {
		t.Fatalf("plan = %#v", load)
	}
	record, _ := parseAppMapRecord([]byte(jsonlOf(header(), screenEntry("a", "A"), screenEntry("b", "B"),
		edgeEntry("a", "b", "tap", ""), flowEntry("book", "", RecordStep{Screen: "a"}, RecordStep{Screen: "b"}),
		flowEntry("share", "", RecordStep{Screen: "a"}), flowEntry("other", "", RecordStep{Screen: "b"}))))
	appMap := composeAppMap(appMapInput{
		project: ProjectIdentity{Name: "shop"}, plan: load, links: knownLinks,
		record: recordLoad{state: recordRecorded, record: record},
		identified: func() appMapIdentified {
			identified, err := identifyApps(appMapAppsInput{specs: []string{"apps/shop/demo"}, plan: load.appEntries()})
			if err != nil {
				t.Fatal(err)
			}
			return identified
		}(),
	})
	journeys := map[string]AppMapFlow{}
	for _, flow := range appMap.Flows {
		journeys[flow.ID] = flow
	}
	if journeys["book"].Journey != journeyProposed || journeys["share"].Journey != journeyKey ||
		journeys["other"].Journey != journeyRecorded {
		t.Fatalf("journeys = %#v", journeys)
	}
	if appMap.Counts.Apps != 1 || len(appMap.Apps) != 2 || !appMap.Apps[1].Proposed ||
		appMap.Apps[1].ProposedBy != "agent" {
		t.Fatalf("apps = %#v", appMap.Apps)
	}
	// A proposed journey takes none of the entry's behavior, an approved one takes all of it.
	if len(journeys["book"].Behavior) != 0 || journeys["book"].Area != "" || journeys["book"].Category != "" ||
		len(journeys["share"].Behavior) != 1 || journeys["share"].Area != "apps/shop/demo" ||
		journeys["share"].Category != "booking" || journeys["share"].Title != "Journey share" ||
		journeys["share"].App != "shop" {
		t.Fatalf("journeys = %#v", journeys)
	}
	// With nothing unapproved there is nothing to show.
	writePlan(t, root, AppMapPlanV1{SchemaVersion: 1, Entries: []AppMapPlanEntry{approvedEntry(proposeApp("ops/x",
		"declare"))}})
	if code, stdout, _ := runCommand(t, "ui", "map", "approve", "--show", "--root", root); code != 0 ||
		!strings.Contains(stdout, "No unapproved or stale entries") {
		t.Fatalf("empty show = %d %s", code, stdout)
	}
}

// @verifies scn.appmap.d30afa8f35d7.unit
func TestApproveRecordsTheShownDigestOnceAndRefusesItAgain(t *testing.T) {
	plan := AppMapPlanV1{SchemaVersion: 1, Entries: []AppMapPlanEntry{
		proposeApp("ops/partner", "declare"), proposeJourney("book", planRequirement), proposeEntry("shop", "a"),
	}}
	root := planProject(t, plan)
	_, stdout, _ := runCommand(t, "ui", "map", "approve", "--show", "--root", root)
	digest := stdout[strings.Index(stdout, "Review digest: ")+len("Review digest: "):]
	digest = strings.TrimSpace(strings.SplitN(digest, "\n", 2)[0])
	args := []string{
		"ui", "map", "approve", "--confirmed-in-chat", "--expect-digest", digest, "--by", "Reviewer",
		"--root", root,
	}
	code, stdout, stderr := runCommand(t, args...)
	if code != 0 || !strings.Contains(stdout, "approved app:ops/partner by Reviewer") ||
		!strings.Contains(stdout, "approved journey:book") || !strings.Contains(stdout, "approved entry:shop:a") {
		t.Fatalf("approve = %d\n%s%s", code, stdout, stderr)
	}
	load := loadAppMapPlan(diskFiles{}, root, knownLinks)
	for _, planned := range load.entries {
		if planned.state != planApproved || planned.entry.Approval.Approver != "Reviewer" ||
			planned.entry.Approval.Via != "agent-confirmed" || planned.entry.Approval.Decision == "" {
			t.Fatalf("entry = %#v", planned)
		}
	}
	log, err := readApprovalLog(diskFiles{}, filepath.Join(root, "openspec/app-map/approval-log.json"))
	if err != nil || len(log.Decisions) != 1 || log.Decisions[0].Kind != decisionKindMap ||
		len(log.Decisions[0].Entries) != 3 || log.Decisions[0].ReviewDigest != digest ||
		!decisionIntact(log.Decisions[0]) || log.SchemaVersion != approvalLogUIVersion {
		t.Fatalf("log = %#v %v", log, err)
	}
	// The same digest is refused: the entries it covered are approved now.
	written := appMapTreeDigest(t, root)
	if code, _, stderr := runCommand(t, args...); code != 2 || !strings.Contains(stderr,
		"changed since the review digest") {
		t.Fatalf("again = %d %s", code, stderr)
	}
	if appMapTreeDigest(t, root) != written {
		t.Fatal("a refused approval wrote a file")
	}
	if code, _, stderr := runCommand(t, "ui", "map", "approve", "--confirmed-in-chat", "--expect-digest",
		reviewDigest(nil),
		"--by", "Reviewer", "--root", root); code != 2 || !strings.Contains(stderr, "nothing to approve") {
		t.Fatalf("nothing = %d %s", code, stderr)
	}
	// The map lists the approved entries as approved: the app is declared, the journey is a key journey.
	appEntries := load.appEntries()
	if len(appEntries) != 1 || !appEntries[0].approved {
		t.Fatalf("apps = %#v", appEntries)
	}
}

func TestApproveNeedsADecisionAnApproverAndAValidPlan(t *testing.T) {
	plan := AppMapPlanV1{SchemaVersion: 1, Entries: []AppMapPlanEntry{proposeJourney("book", planRequirement)}}
	root := planProject(t, plan)
	original := gitUserName
	t.Cleanup(func() { gitUserName = original })
	gitUserName = func(string) string { return "" }
	// Without a terminal, an approval needs a digest in chat.
	originalTerminal := inputIsTerminal
	t.Cleanup(func() { inputIsTerminal = originalTerminal })
	inputIsTerminal = func() bool { return false }
	if code, _, stderr := runCommand(t, "ui", "map", "approve", "--root", root); code != 2 ||
		!strings.Contains(stderr, "needs a human decision") && !strings.Contains(stderr, "confirm") {
		t.Fatalf("no decision = %d %s", code, stderr)
	}
	if code, _, stderr := runCommand(t, "ui", "map", "approve", "--confirmed-in-chat", "--expect-digest", "x", "--root",
		root); code != 2 || !strings.Contains(stderr, "no approver") {
		t.Fatalf("no approver = %d %s", code, stderr)
	}
	// An invalid plan is named, not approved.
	writeFixture(t, root, appMapPlanFile,
		`{"schemaVersion": 1, "entries": [{"kind": "journey", "proposedBy": "agent", "id": "book", `+
			`"title": "Book", "links": ["req.demo.999999999999"]}]}`)
	for _, arguments := range [][]string{{"--show"}, {
		"--confirmed-in-chat", "--expect-digest", "x", "--by",
		"Reviewer",
	}} {
		args := append(append([]string{"ui", "map", "approve"}, arguments...), "--root", root)
		if code, _, stderr := runCommand(t, args...); code != 2 || !strings.Contains(stderr,
			"req.demo.999999999999 is no "+
				"requirement or scenario of the current specifications") {
			t.Fatalf("%v = %d %s", arguments, code, stderr)
		}
	}
}

func TestApproveAsksOnceInATerminalAndApprovesWithAllAndYes(t *testing.T) {
	plan := AppMapPlanV1{SchemaVersion: 1, Entries: []AppMapPlanEntry{proposeEntry("shop", "a"), proposeEntry("shop",
		"b")}}
	root := planProject(t, plan)
	original := inputIsTerminal
	t.Cleanup(func() { inputIsTerminal = original })
	inputIsTerminal = func() bool { return true }
	if code, stdout, _ := runWithStdin(t, "n\n", "ui", "map", "approve", "--by", "Reviewer", "--root",
		root); code != 0 ||
		!strings.Contains(stdout, "Nothing was approved.") {
		t.Fatalf("declined = %d %s", code, stdout)
	}
	if load := loadAppMapPlan(diskFiles{}, root, knownLinks); len(load.unapproved()) != 2 {
		t.Fatal("a declined approval was recorded")
	}
	if code, stdout, stderr := runWithStdin(t, "y\n", "ui", "map", "approve", "--by", "Reviewer", "--root",
		root); code != 0 ||
		!strings.Contains(stdout, "approved entry:shop:a by Reviewer") {
		t.Fatalf("accepted = %d %s%s", code, stdout, stderr)
	}
	log, _ := readApprovalLog(diskFiles{}, filepath.Join(root, "openspec/app-map/approval-log.json"))
	if len(log.Decisions) != 1 || log.Decisions[0].Via != "cli" {
		t.Fatalf("log = %#v", log)
	}
	// An invalid plan stops the question, and nothing pending stops it too.
	writeFixture(t, root, appMapPlanFile, "nonsense")
	if code, _, stderr := runWithStdin(t, "y\n", "ui", "map", "approve", "--by", "Reviewer", "--root",
		root); code != 2 ||
		!strings.Contains(stderr, "the app map plan is invalid") {
		t.Fatalf("invalid = %d %s", code, stderr)
	}
	writePlan(t, root, AppMapPlanV1{SchemaVersion: 1})
	if code, stdout, _ := runWithStdin(t, "y\n", "ui", "map", "approve", "--by", "Reviewer", "--root",
		root); code != 0 ||
		!strings.Contains(stdout, "No unapproved or stale entries") {
		t.Fatalf("nothing pending = %d %s", code, stdout)
	}
	// --all --yes approves without a question.
	writePlan(t, root, AppMapPlanV1{SchemaVersion: 1, Entries: []AppMapPlanEntry{proposeEntry("shop", "c")}})
	if code, stdout, _ := runCommand(t, "ui", "map", "approve", "--all", "--yes", "--by", "Reviewer", "--root",
		root); code != 0 ||
		!strings.Contains(stdout, "approved entry:shop:c") {
		t.Fatalf("all yes = %d %s", code, stdout)
	}
}

// @verifies scn.appmap.051283ca1dfa.unit
func TestAnApprovalGoesStaleWhenItsEntryChanges(t *testing.T) {
	entry := approvedEntry(proposeJourney("book", planRequirement))
	root := planProject(t, AppMapPlanV1{SchemaVersion: 1, Entries: []AppMapPlanEntry{entry}})
	if load := loadAppMapPlan(diskFiles{}, root, knownLinks); load.entries[0].state != planApproved {
		t.Fatalf("state = %s", load.entries[0].state)
	}
	// The entry's linked behavior changes.
	changed := entry
	changed.Links = []string{planScenario}
	writePlan(t, root, AppMapPlanV1{SchemaVersion: 1, Entries: []AppMapPlanEntry{changed}})
	load := loadAppMapPlan(diskFiles{}, root, knownLinks)
	if load.entries[0].state != planStale || len(load.unapproved()) != 1 {
		t.Fatalf("plan = %#v", load.entries)
	}
	code, stdout, _ := runCommand(t, "ui", "map", "approve", "--show", "--root", root)
	if code != 0 || !strings.Contains(stdout, "journey:book (stale") {
		t.Fatalf("show = %d %s", code, stdout)
	}
	// The map lists the journey as proposed again.
	record, _ := parseAppMapRecord([]byte(jsonlOf(header(), screenEntry("a", "A"),
		flowEntry("book", "", RecordStep{Screen: "a"}))))
	appMap := composeAppMap(appMapInput{
		project: ProjectIdentity{Name: "shop"}, plan: load, links: knownLinks,
		record: recordLoad{state: recordRecorded, record: record},
	})
	if len(appMap.Flows) != 1 || appMap.Flows[0].Journey != journeyProposed || len(appMap.Flows[0].Behavior) != 0 {
		t.Fatalf("flows = %#v", appMap.Flows)
	}
}

func TestPlanParsingReportsEveryKindOfProblem(t *testing.T) {
	entries := func(entries ...AppMapPlanEntry) []byte {
		content, _ := json.Marshal(AppMapPlanV1{SchemaVersion: 1, Entries: entries})
		return content
	}
	for name, test := range map[string]struct {
		content []byte
		want    string
	}{
		"not JSON":         {[]byte("nonsense"), "the plan is invalid"},
		"an unknown field": {[]byte(`{"schemaVersion":1,"entries":[],"extra":1}`), "unknown field"},
		"another version":  {[]byte(`{"schemaVersion":2,"entries":[]}`), "schemaVersion 2 is not supported"},
		"an unknown kind":  {entries(AppMapPlanEntry{Kind: "tab", ProposedBy: "agent"}), `the entry kind "tab"`},
		"no proposer": {
			entries(AppMapPlanEntry{Kind: planKindEntry, App: "a", Screen: "b"}),
			"proposedBy must be agent or human",
		},
		"a foreign field": {entries(AppMapPlanEntry{
			Kind: planKindEntry, ProposedBy: "agent", App: "a",
			Screen: "b", Title: "x",
		}), `a entry entry has no field "title"`},
		"a bad entry app": {entries(AppMapPlanEntry{
			Kind: planKindEntry, ProposedBy: "agent", App: "A b",
			Screen: "b",
		}), "an entry names an app id"},
		"a bad app path": {entries(AppMapPlanEntry{
			Kind: planKindApp, ProposedBy: "agent", Path: "/x",
			Action: "declare",
		}), "not absolute"},
		"a bad app id": {entries(AppMapPlanEntry{
			Kind: planKindApp, ProposedBy: "agent", Path: "x/y",
			ID: "Y", Action: "declare",
		}), `the app id "Y"`},
		"a bad action": {entries(AppMapPlanEntry{
			Kind: planKindApp, ProposedBy: "agent", Path: "x/y",
			Action: "keep",
		}), "the action must be declare or exclude"},
		"a journey without title": {
			entries(AppMapPlanEntry{Kind: planKindJourney, ProposedBy: "agent", ID: "f"}),
			"names a recorded flow id and a title",
		},
		"a bad category": {entries(AppMapPlanEntry{
			Kind: planKindJourney, ProposedBy: "agent", ID: "f",
			Title: "F", Category: "No pe",
		}), `the category "No pe"`},
		"a link that is no ID": {entries(AppMapPlanEntry{
			Kind: planKindJourney, ProposedBy: "agent", ID: "f",
			Title: "F", Links: []string{"nope"},
		}), `"nope" is not a requirement or scenario ID`},
		"a twice named entry": {entries(proposeEntry("a", "b"), proposeEntry("a", "b")), "appears twice"},
	} {
		load := parseAppMapPlan(test.content, knownLinks)
		if len(load.problems) == 0 || !strings.Contains(strings.Join(load.problems, "|"), test.want) ||
			len(load.entries) != 0 {
			t.Fatalf("%s: %v", name, load.problems)
		}
	}
	good := parseAppMapPlan(entries(proposeJourney("b", planRequirement), proposeApp("x/y", "declare"),
		proposeEntry("a", "b"),
		proposeEntry("a", "a")), knownLinks)
	keys := make([]string, 0)
	for _, planned := range good.entries {
		keys = append(keys, planned.key)
	}
	if len(good.problems) != 0 || !slices.Equal(keys, []string{"app:x/y", "journey:b", "entry:a:a", "entry:a:b"}) {
		t.Fatalf("good = %v %v", good.problems, keys)
	}
	if absent := loadAppMapPlan(diskFiles{}, t.TempDir(), nil); absent.present || len(absent.entries) != 0 {
		t.Fatalf("absent = %#v", absent)
	}
	root := t.TempDir()
	writeFixture(t, root, appMapPlanFile, "{}")
	unreadable := failingFiles{repoFiles: diskFiles{}, suffix: "plan.json", reads: new(int)}
	if load := loadAppMapPlan(unreadable, root, nil); !load.present || len(load.problems) != 1 ||
		!strings.Contains(load.problems[0], "cannot be read") {
		t.Fatalf("unreadable = %#v", load)
	}
	// Entries describe themselves for a reviewer.
	for _, planned := range good.entries {
		if text := describePlannedEntry(planned); !strings.Contains(text, planned.key) {
			t.Fatalf("description = %s", text)
		}
	}
	if text := describePlannedEntry(plannedEntry{
		entry: proposeJourney("f", planRequirement), key: "journey:f",
		state: planPending,
	}); !strings.Contains(text,
		"in category booking, linking "+planRequirement) {
		t.Fatalf("journey = %s", text)
	}
	if text := describePlannedEntry(plannedEntry{entry: AppMapPlanEntry{
		Kind: planKindJourney, ID: "f", Title: "F",
		ProposedBy: "human",
	}, key: "journey:f"}); strings.Contains(text, "category") || strings.Contains(text,
		"linking") {
		t.Fatalf("plain journey = %s", text)
	}
}

func TestApprovingFailsBeforeWritingWhenTheLogOrTheFilesCannotBeWritten(t *testing.T) {
	plan := AppMapPlanV1{SchemaVersion: 1, Entries: []AppMapPlanEntry{proposeEntry("shop", "a")}}
	root := planProject(t, plan)
	writeFixture(t, root, "openspec/app-map/approval-log.json", `{"schemaVersion": 9, "decisions": []}`)
	request := appMapApprovalRequest{
		root: root, files: diskFiles{}, approver: "Reviewer", date: "2026-10-04",
		via: "cli",
	}
	if _, err := approveAppMapPlan(request, knownLinks); err == nil || !strings.Contains(err.Error(),
		"unsupported approval log") {
		t.Fatalf("log = %v", err)
	}
	if err := os.Remove(filepath.Join(root, "openspec/app-map/approval-log.json")); err != nil {
		t.Fatal(err)
	}
	original := createTemporaryFile
	t.Cleanup(func() { createTemporaryFile = original })
	createTemporaryFile = func(string, string) (*os.File, error) { return nil, errors.New("disk full") }
	before := appMapTreeDigest(t, root)
	if _, err := approveAppMapPlan(request, knownLinks); err == nil || !strings.Contains(err.Error(), "disk full") {
		t.Fatalf("write = %v", err)
	}
	if appMapTreeDigest(t, root) != before {
		t.Fatal("a failed approval changed the project")
	}
	// A project that cannot load its specifications names the failure too.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"ui", "map", "approve", "--show", "--root", filepath.Join(root, "missing")}, &stdout,
		&stderr); code != 0 &&
		code != 2 {
		t.Fatalf("code = %d", code)
	}
}

// @verifies scn.appmap.b33f4ef73de3.unit
func TestAnEntryForOneTargetChangesOnlyThatTargetsSkeleton(t *testing.T) {
	// An agent proposes the entry q for the target a and a person approves it, through the command.
	entry := proposeEntry("rider", "q")
	entry.Target = "a"
	root := planProject(t, AppMapPlanV1{SchemaVersion: 1, Entries: []AppMapPlanEntry{entry}})
	_, stdout, _ := runCommand(t, "ui", "map", "approve", "--show", "--root", root)
	if !strings.Contains(stdout, "entry:rider:q@a (pending, proposed by agent)") ||
		!strings.Contains(stdout, "screen q as the entry of app rider on the target a") {
		t.Fatalf("show = %s", stdout)
	}
	digest := strings.TrimSpace(strings.SplitN(stdout[strings.Index(stdout,
		"Review digest: ")+len("Review digest: "):], "\n", 2)[0])
	if code, stdout, stderr := runCommand(t, "ui", "map", "approve", "--confirmed-in-chat", "--expect-digest", digest,
		"--by", "Reviewer", "--root", root); code != 0 || !strings.Contains(stdout, "approved entry:rider:q@a") {
		t.Fatalf("approve = %d\n%s%s", code, stdout, stderr)
	}
	load := loadAppMapPlan(diskFiles{}, root, knownLinks)
	if len(load.problems) != 0 || len(load.entries) != 1 || load.entries[0].state != planApproved {
		t.Fatalf("plan = %#v", load)
	}
	// The skeleton of a lists the approved entry instead of the recorded one; the skeleton of b keeps its own.
	scope := stubScope("ui.rider.0a1b2c3d4e5f", "flow", "Rider", []stubBehavior{riderBehavior}, "light")
	specs := specsOf(targetState(scope, targetMemberOf("p", "p", 1), targetMemberOf("q", "q", 2)))
	recorded := func(target string) recordLoad {
		return targetRecordOf(t, target, screenEntry("p", "P"), screenEntry("q", "Q"), edgeEntry("p", "q", "tap", ""),
			recordEntry{Kind: "entry", App: "rider", Screen: "p"})
	}
	appMap := composeAppMap(appMapInput{
		project: ProjectIdentity{Name: "ride"}, scopes: []appMapScope{specs}, identified: targetApps(t, "a", "b"),
		targetRecords: map[string]recordLoad{"a": recorded("a"), "b": recorded("b")}, plan: load,
	})
	a, b := targetSkeletonOf(t, appMap, "a"), targetSkeletonOf(t, appMap, "b")
	if len(a.Entries) != 1 || a.Entries[0] != (AppMapEntry{Screen: "q", Source: entryApproved}) ||
		len(b.Entries) != 1 || b.Entries[0] != (AppMapEntry{Screen: "p", Source: entryRecorded}) {
		t.Fatalf("entries: a %#v b %#v", a.Entries, b.Entries)
	}
	// An entry of an app with targets must name one of them, and an entry without a target keeps its digest.
	plain := proposeEntry("rider", "q")
	if content, _ := json.Marshal(plain); strings.Contains(string(content), "target") ||
		plain.key() != "entry:rider:q" || plain.digest() == entry.digest() {
		t.Fatalf("plain entry = %s", content)
	}
	apps := targetApps(t, "a", "b")
	byID := map[string]appMapAppDef{}
	for _, app := range apps.apps {
		byID[app.id] = app
	}
	findings := func(entries ...AppMapPlanEntry) []string {
		planned := make([]plannedEntry, 0, len(entries))
		for _, item := range entries {
			planned = append(planned, plannedEntry{entry: item, key: item.key()})
		}
		messages := make([]string, 0)
		for _, finding := range planFindings(appMapPlanLoad{entries: planned}, byID, apps.apps) {
			messages = append(messages, finding.Code+" "+finding.Message)
		}
		return messages
	}
	journey := func(target string) AppMapPlanEntry {
		return AppMapPlanEntry{Kind: planKindJourney, ID: "book", Title: "Book", Target: target}
	}
	driver, wrong, unknownApp := proposeEntry("driver", "q"), proposeEntry("rider", "q"), proposeEntry("nobody", "q")
	driver.Target, wrong.Target, unknownApp.Target = "a", "z", "a"
	for name, test := range map[string]struct {
		entries []AppMapPlanEntry
		want    []string
	}{
		"no target for an app with targets": {
			[]AppMapPlanEntry{plain},
			[]string{findingPlanInvalid +
				" the plan entry entry:rider:q names no target, and app rider has the targets a, b"},
		},
		"a target for an app without targets": {
			[]AppMapPlanEntry{driver},
			[]string{findingPlanInvalid +
				" the plan entry entry:driver:q@a names the target a, and app driver has no targets"},
		},
		"a target the app does not have": {
			[]AppMapPlanEntry{wrong},
			[]string{findingPlanInvalid +
				" the plan entry entry:rider:q@z names the target z, which app rider does not have"},
		},
		"an app that is none": {
			[]AppMapPlanEntry{unknownApp},
			[]string{findingEntryUnknown +
				" the plan entry entry:nobody:q@a names app nobody, which is no app of the project"},
		},
		"a journey for a target no app has": {
			[]AppMapPlanEntry{journey("z")},
			[]string{findingPlanInvalid + " the plan entry journey:book@z names the target z, which no app has"},
		},
		"a journey for a target, a journey for none, and an app": {[]AppMapPlanEntry{
			journey("a"), journey(""),
			proposeApp("ops/x", "declare"), entry,
		}, []string{}},
	} {
		if got := findings(test.entries...); !slices.Equal(got, test.want) {
			t.Fatalf("%s = %q", name, got)
		}
	}
	// A plan entry that names a target in an app entry or a bad name breaks the plan.
	appEntry := proposeApp("ops/x", "declare")
	appEntry.Target = "a"
	badName := proposeEntry("rider", "q")
	badName.Target = "A_target"
	if problem := appEntry.problem(); !strings.Contains(problem, `a app entry has no field "target"`) {
		t.Fatalf("app problem = %q", problem)
	}
	if problem := badName.problem(); !strings.Contains(problem, `the target "A_target" is not a target name`) {
		t.Fatalf("name problem = %q", problem)
	}
	journeyEntry := proposeJourney("book", planRequirement)
	journeyEntry.Target = "b"
	if journeyEntry.problem() != "" || journeyEntry.key() != "journey:book@b" ||
		!strings.Contains(describePlannedEntry(plannedEntry{entry: journeyEntry}), `"Journey book" on the target b`) {
		t.Fatal("a journey for a target")
	}
}

func TestAJourneyEntryForOneTargetMarksOnlyThatTargetsFlow(t *testing.T) {
	scope := stubScope("ui.rider.0a1b2c3d4e5f", "flow", "Rider", []stubBehavior{riderBehavior}, "light")
	specs := specsOf(targetState(scope, targetMemberOf("p", "p", 1)))
	walk := recordFlow{Kind: "flow", ID: "walk", Title: "Walk", Steps: []RecordStep{{Screen: "p"}}}
	journey := plannedEntry{
		entry: AppMapPlanEntry{
			Kind: planKindJourney, ID: "walk", Title: "Walk to it",
			Target: "b",
		}, state: planApproved,
	}
	appMap := composeAppMap(appMapInput{
		project: ProjectIdentity{Name: "ride"}, scopes: []appMapScope{specs}, identified: targetApps(t, "a", "b"),
		targetRecords: map[string]recordLoad{
			"a": targetRecordOf(t, "a", screenEntry("p", "P"), walk), "b": targetRecordOf(t, "b", screenEntry("p",
				"P"), walk),
		},
		plan: appMapPlanLoad{entries: []plannedEntry{journey}},
	})
	titles := map[string]string{}
	for _, flow := range appMap.Flows {
		if flow.Origin == flowOriginRecord {
			titles[flow.Target] = flow.Title
		}
	}
	if titles["a"] != "Walk" || titles["b"] != "Walk to it" {
		t.Fatalf("titles = %v", titles)
	}
}
