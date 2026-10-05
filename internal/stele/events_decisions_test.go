package stele

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// decodeJSONString decodes command output.
func decodeJSONString(text string, value any) bool {
	return json.Unmarshal([]byte(text), value) == nil
}

// examplePlanApprovalBody is the browser's approval of every pending entry.
func examplePlanApprovalBody(t *testing.T, root string, extra string) string {
	t.Helper()
	ids := []string{evidenceScenarioID + ".unit", evidenceScenarioID + ".e2e", otherScenarioID + ".unit"}
	encoded, _ := json.Marshal(ids)
	return `{"phase":"plan","scope":{"kind":"change","id":"example"},"selection":{},"reviewer":"Ada",` +
		`"evidenceIds":` + string(encoded) + `,"expectedDigest":"` + planDigest(t, root) + `"` + extra + `}`
}

// @verifies scn.agentevents.ed8b993f73e3.unit
func TestABrowserPlanApprovalRecordsOneEvent(t *testing.T) {
	root := threeEntryPlan(t)
	digest := planDigest(t, root)
	handler := advisoryWorkspaceHandler(t, root)
	response := hostRecorderRequest(handler, http.MethodPost, "api/approve", examplePlanApprovalBody(t, root, ""))
	if response.Code != http.StatusOK {
		t.Fatalf("approve: %d %s", response.Code, response.Body.String())
	}
	feed := mustEvents(t, root, EventQuery{})
	log := readChangeLog(t, root)
	if len(feed.Events) != 1 || len(log.Decisions) != 1 {
		t.Fatalf("events = %#v, decisions = %d", feed.Events, len(log.Decisions))
	}
	event := feed.Events[0]
	if event.Kind != eventPlanApproved || event.Change != "example" || event.Digest != digest ||
		event.Actor != (EventActor{Via: viaUI, Name: "Ada"}) || event.Data.Decision != log.Decisions[0].ID ||
		len(event.Data.Approved) != 3 || event.Data.StartImplementation == nil || *event.Data.StartImplementation {
		t.Fatalf("event = %#v", event)
	}
}

// @verifies scn.agentevents.88413f732bf4.unit
func TestARemoteReviewRecordsWhoDecided(t *testing.T) {
	root := reviewFixture(t)
	backend, err := newDiskMCPReviewBackend(root)
	if err != nil {
		t.Fatal(err)
	}
	snapshot := mustChangeReview(t, root, ReviewSelection{})
	handler := remoteWorkspaceHandler(backend, backend.root)
	response := remoteRequest(handler, http.MethodPost, "api/record", map[string]any{
		"phase": "implementation", "scope": map[string]string{"kind": "change", "id": "example"},
		"selection": map[string]string{}, "decision": "changes-requested", "note": "Split the due-date rule",
		"expectedDigest": snapshot.Digest,
	}, nil)
	if response.Code != http.StatusOK {
		t.Fatalf("record: %d %s", response.Code, response.Body.String())
	}
	feed := mustEvents(t, root, EventQuery{})
	if len(feed.Events) != 1 {
		t.Fatalf("events = %#v", feed.Events)
	}
	event := feed.Events[0]
	if event.Kind != eventReviewRecorded || event.Actor != (EventActor{
		Via: viaUI, Name: "jensvansteen",
	}) || !reflect.DeepEqual(event.Data, EventData{
		Phase: "implementation", Outcome: "changes-requested", Note: "Split the due-date rule",
	}) {
		t.Fatalf("event = %#v", event)
	}
}

// @verifies scn.agentevents.98edd7d242e9.unit
func TestADecisionThatApprovesAndRejectsWritesBothEvents(t *testing.T) {
	root := threeEntryPlan(t)
	result, err := ApprovePlanEntries(PlanApprovalRequest{
		Root: root, Review: planReviewRequest, EvidenceIDs: []string{evidenceScenarioID + ".unit"},
		Reject: []string{otherScenarioID + ".unit"}, Note: "Needs a library example", Approver: "Ada",
		Via: viaUI, ExpectedDigest: planDigest(t, root),
	})
	if err != nil {
		t.Fatal(err)
	}
	feed := mustEvents(t, root, EventQuery{})
	if !slices.Equal(eventKindsOf(feed), []string{eventPlanApproved + " example", eventPlanRejected + " example"}) {
		t.Fatalf("events = %v", eventKindsOf(feed))
	}
	approved, rejected := feed.Events[0].Data, feed.Events[1].Data
	if approved.Decision != result.Decisions[0].ID || rejected.Decision != approved.Decision ||
		!slices.Equal(approved.Approved, []string{evidenceScenarioID + ".unit"}) ||
		!slices.Equal(rejected.Rejected, []string{otherScenarioID + ".unit"}) ||
		rejected.Note != "Needs a library example" || rejected.StartImplementation != nil {
		t.Fatalf("events = %#v", feed.Events)
	}
}

// @verifies scn.agentevents.ffeea17379a5.unit
func TestUIApprovalsAndArchivesRecordEvents(t *testing.T) {
	root := uiFixture(t)
	component := componentScope(root)
	component.Links = UiLinks{Scenarios: []string{uiSystemScn}}
	writeUIPlan(t, root, UiPlan{SchemaVersion: 1, ChangeID: "checkout", Scopes: []UiScope{flowScope(root), component}})
	writeCurrentInventory(t, root, inventoryOf(uiFlowScope, "file", flowMembers()))
	writeCurrentInventory(t, root, inventoryOf(uiComponentScope, "file", []UiInventoryMember{{
		Key: "button", Kind: "component", Title: "Button", SourceDigest: digestOf("button"),
		Variants: map[string][]string{"light": {"render"}},
	}}))
	approveUIFixture(t, root)
	feed := mustEvents(t, root, EventQuery{})
	if len(feed.Events) != 1 || feed.Events[0].Kind != eventUIApproved || feed.Events[0].Change != "checkout" ||
		!slices.Equal(feed.Events[0].Data.Scopes, []string{uiFlowScope, uiComponentScope}) ||
		feed.Events[0].Actor != (EventActor{Via: "cli", Name: "Jens"}) {
		t.Fatalf("events = %#v", feed.Events)
	}
	archived, digest := archiveFixture(t)
	linkBundledOpenSpec(t, archived)
	result, err := ArchiveChange(ArchiveRequest{
		Root: archived, Change: "example", ExpectedDigest: digest, Actor: ArchiveActor{Reviewer: "Ada", Via: "cli"},
	})
	if err != nil {
		t.Fatal(err)
	}
	events, _ := filepath.Glob(filepath.Join(archived, filepath.FromSlash(result.ArchiveDir), "events", "*.json"))
	last := mustEvents(t, archived, EventQuery{Kinds: []string{eventChangeArchived}})
	if len(events) != 2 || len(last.Events) != 1 || last.Events[0].Data.ArchiveDir != result.ArchiveDir {
		t.Fatalf("archived events = %v, feed = %#v", events, last.Events)
	}
}

// @verifies scn.agentevents.5a9f5b0dc4a5.unit
func TestARefusedDecisionWritesNoEvent(t *testing.T) {
	root := threeEntryPlan(t)
	_, err := ApprovePlanEntries(PlanApprovalRequest{
		Root: root, Review: planReviewRequest, AllShown: true, Approver: "Ada", Via: viaUI,
		ExpectedDigest: "sha256:" + strings.Repeat("0", 64),
	})
	var conflict *ReviewConflict
	if !errors.As(err, &conflict) {
		t.Fatalf("stale approval = %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "openspec/changes/example/events")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("events directory after a refusal: %v", err)
	}
}

// @verifies scn.agentevents.4aeea9ab69ca.unit
func TestAStartIntentIsRecordedOnlyInTheEvent(t *testing.T) {
	withIntent, without := threeEntryPlan(t), threeEntryPlan(t)
	handler := advisoryWorkspaceHandler(t, withIntent)
	if response := hostRecorderRequest(handler, http.MethodPost, "api/approve",
		examplePlanApprovalBody(t, withIntent, `,"startImplementation":true`)); response.Code != http.StatusOK {
		t.Fatalf("approve: %d %s", response.Code, response.Body.String())
	}
	if response := hostRecorderRequest(advisoryWorkspaceHandler(t, without), http.MethodPost, "api/approve",
		examplePlanApprovalBody(t, without, "")); response.Code != http.StatusOK {
		t.Fatalf("approve: %d %s", response.Code, response.Body.String())
	}
	feed := mustEvents(t, withIntent, EventQuery{Kinds: []string{eventPlanApproved}})
	if len(feed.Events) != 1 || feed.Events[0].Data.StartImplementation == nil ||
		!*feed.Events[0].Data.StartImplementation {
		t.Fatalf("event = %#v", feed.Events)
	}
	left := readTestFile(t, withIntent, changeLogPath)
	right := readTestFile(t, without, changeLogPath)
	if !bytes.Equal([]byte(left), []byte(right)) {
		t.Fatalf("approval logs differ:\n%s\n%s", left, right)
	}
}

// @verifies scn.agentevents.250fc347775e.unit
func TestTheProjectDefaultStartsUnlessTheApprovalSaysOtherwise(t *testing.T) {
	withTerminal(t, false, "")
	for flag, want := range map[string]bool{"": true, "--no-start": false, "--start": true} {
		root := threeEntryPlan(t)
		writeFixture(t, root, "stele.config.json",
			`{"schemaVersion":1,"adapter":"openspec","agents":{"onPlanApproved":"start"}}`)
		arguments := []string{"approve", "--root", root, "--change", "example", "--all", "--yes", "--by", "Ada"}
		if flag != "" {
			arguments = append(arguments, flag)
		}
		if code, stdout, stderr := runCommand(t, arguments...); code != 0 {
			t.Fatalf("approve %s: %d %s %s", flag, code, stdout, stderr)
		}
		feed := mustEvents(t, root, EventQuery{Kinds: []string{eventPlanApproved}})
		if len(feed.Events) != 1 || feed.Events[0].Data.StartImplementation == nil ||
			*feed.Events[0].Data.StartImplementation != want {
			t.Fatalf("%q: event = %#v", flag, feed.Events)
		}
	}
	root := threeEntryPlan(t)
	if code, _, stderr := runCommand(t, "approve", "--root", root, "--change", "example", "--all", "--yes",
		"--start", "--no-start"); code != 2 || !strings.Contains(stderr, "--start") {
		t.Fatalf("both flags: %d %s", code, stderr)
	}
}

// @verifies scn.agentevents.2a95f3a2ecd3.unit
func TestAnUnknownStartPolicyIsRejected(t *testing.T) {
	root := threeEntryPlan(t)
	writeFixture(t, root, "stele.config.json",
		`{"schemaVersion":1,"adapter":"openspec","agents":{"onPlanApproved":"always"}}`)
	code, _, stderr := runCommand(t, "approve", "--root", root, "--change", "example", "--all", "--yes")
	if code != 2 || !strings.Contains(stderr, `"ask" or "start"`) {
		t.Fatalf("invalid policy: %d %s", code, stderr)
	}
	writeFixture(t, root, "stele.config.json", `{"schemaVersion":1,"adapter":"openspec","agents":{"start":true}}`)
	if code, _, stderr := runCommand(t, "approve", "--root", root, "--change", "example", "--all",
		"--yes"); code != 2 ||
		!strings.Contains(stderr, "invalid agents") {
		t.Fatalf("unknown key: %d %s", code, stderr)
	}
}

func TestDecisionEventsReportWriteFailures(t *testing.T) {
	original := writeCoordinationFile
	t.Cleanup(func() { writeCoordinationFile = original })
	failing := errors.New("disk full")
	writeCoordinationFile = func(string, any) error { return failing }
	root := threeEntryPlan(t)
	if _, err := ApprovePlanEntries(PlanApprovalRequest{
		Root: root, Review: planReviewRequest, AllShown: true, Approver: "Ada", Via: viaUI,
		ExpectedDigest: planDigest(t, root),
	}); !errors.Is(err, failing) {
		t.Fatalf("approval event failure = %v", err)
	}
	reviewed := reviewFixture(t)
	snapshot := mustChangeReview(t, reviewed, ReviewSelection{})
	if _, err := RecordReviewDecision(RecordReviewRequest{
		Root: reviewed, Review: ReviewRequest{Scope: ReviewScope{Kind: "change", ID: "example"}}, Reviewer: "Ada",
		Decision: "approved", ExpectedDigest: snapshot.Digest,
	}); !errors.Is(err, failing) {
		t.Fatalf("review event failure = %v", err)
	}
}

// @verifies scn.revieweridentity.648f9ccc19dd.unit
func TestAServiceDecisionNamesThePersonAndHowInItsEvent(t *testing.T) {
	cloud := newDecideSigner("cloud", 1)
	root := threeEntryPlan(t)
	pinKeys(t, root, true, cloud.pin(false))
	statement := serviceStatement(t, root)
	if code, _, stderr := runDecide(t, root, writeEnvelope(t, statement, cloud.sign(statement))); code != 0 {
		t.Fatalf("decide = %d, %q", code, stderr)
	}
	feed := mustEvents(t, root, EventQuery{Kinds: []string{eventPlanApproved}})
	log := readChangeLog(t, root)
	if len(feed.Events) != 1 || feed.Events[0].Actor != (EventActor{Via: viaUI, Name: "maya"}) ||
		feed.Events[0].Data.Decision != log.Decisions[0].ID || feed.Events[0].Digest != statement.ReviewDigest {
		t.Fatalf("events = %#v", feed.Events)
	}
	content, err := os.ReadFile(filepath.Join(root, "openspec/changes/example/events", feed.Events[0].ID+".json"))
	if err != nil || strings.Contains(string(content), "maya@example.com") ||
		strings.Contains(string(content), "login") {
		t.Fatalf("event file = %s, %v", content, err)
	}
	// Events are excluded from every digest and verdict.
	digest, report := planDigest(t, root), verifyFixture(t, root, "proposal")
	if err := os.RemoveAll(filepath.Join(root, "openspec/changes/example/events")); err != nil {
		t.Fatal(err)
	}
	if planDigest(t, root) != digest || len(verifyFixture(t, root, "proposal").Diagnostics) != len(report.Diagnostics) {
		t.Fatal("an event changed a digest or a verdict")
	}
}

func TestOnlyDecisionEventsReadEarlierProvenanceAsUI(t *testing.T) {
	for _, kind := range decisionEventKinds {
		event := presentedEvent(EventV1{Kind: kind, Actor: EventActor{Via: "remote-review", Name: "Ada", Login: "x"}})
		if event.Actor != (EventActor{Via: viaUI, Name: "Ada"}) {
			t.Fatalf("%s actor = %#v", kind, event.Actor)
		}
	}
}

// @verifies scn.approvalpolicy.b5c7dcec29fa.unit
func TestAPolicyApprovalResolvesTheStartIntentLikeEveryApproval(t *testing.T) {
	policy := `{"version":1,"classifier":{"command":["node","classify.mjs"]},` +
		`"ratings":{"routine":["ui","cli","agent-confirmed","policy"]}}`
	config := `{"schemaVersion":1,"adapter":"openspec","agents":{"onPlanApproved":"start"},"approvalPolicy":` + policy +
		"}\n"
	project := func(t *testing.T) string {
		root := threeEntryPlan(t)
		writeFixture(t, root, "classify.mjs", "// the classifier\n")
		writeFixture(t, root, "stele.config.json", config)
		commitFixture(t, root)
		stubClassifier(t, classifierRoutine, nil)
		classifyProject(t, root)
		return root
	}
	started := project(t)
	before := projectFiles(t, started)
	if code, _, stderr := approveByPolicy(t, started); code != 0 {
		t.Fatalf("approve --policy = %d, %q", code, stderr)
	}
	feed := mustEvents(t, started, EventQuery{Kinds: []string{eventPlanApproved}})
	if len(feed.Events) != 1 {
		t.Fatalf("events = %#v", feed.Events)
	}
	event := feed.Events[0]
	if event.Actor != (EventActor{Via: viaPolicy, Name: policyReviewer}) || event.Data.StartImplementation == nil ||
		!*event.Data.StartImplementation || event.Data.Policy == nil || event.Data.Policy.Version != 1 ||
		event.Data.Policy.Rating != ratingRoutine || event.ApprovalCurrent == nil || !*event.ApprovalCurrent ||
		len(event.Data.Approved) != 3 {
		t.Fatalf("event = %#v", event)
	}
	// Nothing else is written for the intent: the plan, the log, and the event.
	changed := []string{}
	for path, digest := range projectFiles(t, started) {
		if before[path] != digest && !strings.HasSuffix(path, "/events/"+event.ID+".json") {
			changed = append(changed, path)
		}
	}
	slices.Sort(changed)
	if !slices.Equal(changed, []string{changeLogPath, changePlanPath}) {
		t.Fatalf("changed files = %v", changed)
	}
	declined := project(t)
	if code, _, stderr := approveByPolicy(t, declined, "--no-start"); code != 0 {
		t.Fatalf("approve --policy --no-start = %d, %q", code, stderr)
	}
	second := mustEvents(t, declined, EventQuery{Kinds: []string{eventPlanApproved}}).Events[0]
	if second.Data.StartImplementation == nil || *second.Data.StartImplementation {
		t.Fatalf("second event = %#v", second)
	}
	// An agent-confirmed approval under the policy resolves the intent the same way.
	confirmed := project(t)
	stubApprovalEnvironment(t, false, "")
	if code, _, stderr := runApprove(t, confirmed, "--change", "example", "--confirmed-in-chat", "--expect-digest",
		planDigest(t, confirmed)); code != 0 {
		t.Fatalf("confirmed = %d, %q", code, stderr)
	}
	third := mustEvents(t, confirmed, EventQuery{Kinds: []string{eventPlanApproved}}).Events[0]
	if third.Actor.Via != viaAgentConfirmed || *third.Data.StartImplementation != true || third.Data.Policy == nil {
		t.Fatalf("third event = %#v", third)
	}
}

// @verifies scn.approvalpolicy.b6f765a2ecd4.unit
func TestAPolicyApprovalThatIsNotMetIsNotCurrent(t *testing.T) {
	root := ratedProject(t, policyJSON, classifierRoutine)
	if code, _, stderr := approveByPolicy(t, root); code != 0 {
		t.Fatalf("approve --policy = %d, %q", code, stderr)
	}
	current := func() bool {
		events := mustEvents(t, root, EventQuery{Kinds: []string{eventPlanApproved}}).Events
		if len(events) != 1 || events[0].ApprovalCurrent == nil {
			t.Fatalf("events = %#v", events)
		}
		return *events[0].ApprovalCurrent
	}
	if !current() {
		t.Fatal("a fresh policy approval is not current")
	}
	digest := planDigest(t, root)
	mutateFile(t, root, changeSpecPath, "an error is reported", "an error is raised")
	if current() {
		t.Fatal("a policy approval of an edited plan is current")
	}
	if planDigest(t, root) == digest {
		t.Fatal("the edit left the review digest alone")
	}
}
