package stele

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"
)

// blockProjectLocks makes every project lock fail until the test ends or
// release is called.
func blockProjectLocks(t *testing.T) (release func()) {
	t.Helper()
	lockDirectory := projectLockDirectory
	t.Cleanup(func() { projectLockDirectory = lockDirectory })
	blocked := filepath.Join(t.TempDir(), "file")
	writeFixture(t, filepath.Dir(blocked), "file", "")
	projectLockDirectory = func() string { return filepath.Join(blocked, "locks") }
	return func() { projectLockDirectory = lockDirectory }
}

// failCoordinationWrites makes every event and request write fail.
func failCoordinationWrites(t *testing.T) error {
	t.Helper()
	original := writeCoordinationFile
	t.Cleanup(func() { writeCoordinationFile = original })
	failing := errors.New("disk full")
	writeCoordinationFile = func(string, any) error { return failing }
	return failing
}

func TestAClaimedRequestRefusesAgentDecisionsEverywhere(t *testing.T) {
	stubArchiveOpenSpec(t)
	root, digest := archiveFixture(t)
	request, err := CreateRequest(RequestCreation{
		Root: root, Change: "example", Phase: reviewPhaseImplementation, Kind: requestImplement,
		Target: RequestTarget{Kind: "change"}, Note: "Shelve the returned books",
		Digest: wholeReview(t, root, reviewPhaseImplementation).Digest, Requester: ada,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := claimAs(root, request.ID, "claude-code"); err != nil {
		t.Fatal(err)
	}
	if _, err := ArchiveChange(ArchiveRequest{
		Root: root, Change: "example", ExpectedDigest: digest,
		Actor: ArchiveActor{Reviewer: "Ada", Via: "agent-confirmed"},
	}); err == nil || !strings.Contains(err.Error(), request.ID) {
		t.Fatalf("agent archive = %v", err)
	}
	snapshot := mustChangeReview(t, root, ReviewSelection{})
	if _, err := RecordReviewDecision(RecordReviewRequest{
		Root: root, Review: ReviewRequest{Scope: ReviewScope{Kind: "change", ID: "example"}}, Reviewer: "Ada",
		Decision: "approved", ExpectedDigest: snapshot.Digest,
	}); err == nil || !strings.Contains(err.Error(), "claimed") {
		t.Fatalf("MCP review decision = %v", err)
	}
	if err := writeUIDecision(root, PlanDecision{
		Scope: ReviewScope{Kind: "change", ID: "example"},
		Via:   "agent-confirmed",
	}, map[string][]byte{}, nil); err == nil {
		t.Fatal("an agent UI decision was written while a request is claimed")
	}
	withTerminal(t, false, "")
	if code, _, stderr := runCommand(t, "archive", "--root", root, "--change", "example", "--yes",
		"--expect-digest", digest); code != 2 || !strings.Contains(stderr, request.ID) {
		t.Fatalf("non-interactive archive: %d %s", code, stderr)
	}
}

func TestCoordinationWritesAndLocksReportFailures(t *testing.T) {
	stubArchiveOpenSpec(t)
	root, digest := archiveFixture(t)
	failing := failCoordinationWrites(t)
	runArchiveOpenSpec = movingArchive(func(string) error { return nil })
	if _, err := ArchiveChange(ArchiveRequest{
		Root: root, Change: "example", ExpectedDigest: digest,
		Actor: ArchiveActor{Reviewer: "Ada", Via: "cli"},
	}); !errors.Is(err, failing) {
		t.Fatalf("archive event failure = %v", err)
	}
	plan := threeEntryPlan(t)
	creation := RequestCreation{
		Root: plan, Change: "example", Phase: reviewPhasePlan, Kind: requestImplement,
		Target: RequestTarget{Kind: "change"}, Note: "Implement it", Digest: planDigest(t, plan), Requester: ada,
	}
	if _, err := CreateRequest(creation); !errors.Is(err, failing) {
		t.Fatalf("request write failure = %v", err)
	}
	writeCoordinationFile = writeJSON
	request := createScenarioRequest(t, plan)
	writeCoordinationFile = func(string, any) error { return failing }
	if _, err := claimAs(plan, request.ID, "claude-code"); !errors.Is(err, failing) {
		t.Fatalf("claim write failure = %v", err)
	}
	writeCoordinationFile = writeJSON
	release := blockProjectLocks(t)
	if _, err := CreateRequest(creation); err == nil || !strings.Contains(err.Error(), "project lock") {
		t.Fatalf("create lock failure = %v", err)
	}
	if _, err := claimAs(plan, request.ID, "claude-code"); err == nil || !strings.Contains(err.Error(),
		"project lock") {
		t.Fatalf("claim lock failure = %v", err)
	}
	if err := writeUIDecision(plan, PlanDecision{}, nil, nil); err == nil {
		t.Fatal("a UI decision was written without the lock")
	}
	release()
}

func TestRequestTargetsResolveInBothPhases(t *testing.T) {
	root := advisoryFixture(t)
	digest := wholeReview(t, root, reviewPhaseImplementation).Digest
	implementation := RequestCreation{
		Root: root, Change: "example", Phase: reviewPhaseImplementation,
		Kind: requestImplement, Note: "Implement it", Digest: digest, Requester: ada,
	}
	for target, ok := range map[RequestTarget]bool{
		{Kind: "requirement", ID: "req.demo.aaaaaaaaaaaa"}: true,
		{Kind: "scenario", ID: evidenceScenarioID}:         true,
		{Kind: "scenario", ID: "scn.demo.000000000000"}:    false,
	} {
		creation := implementation
		creation.Target = target
		if _, err := CreateRequest(creation); (err == nil) != ok {
			t.Errorf("%v: %v", target, err)
		}
	}
	fixAbsent := implementation
	fixAbsent.Kind, fixAbsent.Target = requestFixAttention, RequestTarget{
		Kind: "attention", Code: "NOT_A_CODE",
		Subject: &ReviewTarget{Kind: "scenario", ID: evidenceScenarioID},
	}
	if _, err := CreateRequest(fixAbsent); err == nil || !strings.Contains(err.Error(), "NOT_A_CODE") {
		t.Fatalf("absent attention item = %v", err)
	}
}

func TestAReviewToAddressResolvesUntilANewerReview(t *testing.T) {
	root := reviewFixture(t)
	recordDecision(t, root, ReviewSelection{}, "changes-requested")
	review := mustEvents(t, root, EventQuery{Kinds: []string{eventReviewRecorded}}).Events[0]
	creation := RequestCreation{
		Root: root, Change: "example", Phase: reviewPhaseImplementation,
		Kind: requestAddressReview, Target: RequestTarget{Kind: "review", Event: review.ID},
		Note: "Address the due-date note", Digest: mustChangeReview(t, root, ReviewSelection{}).Digest, Requester: ada,
	}
	request, err := CreateRequest(creation)
	if err != nil {
		t.Fatal(err)
	}
	recordDecision(t, root, ReviewSelection{}, "approved")
	if got := listedRequest(t, root, request.ID); got.State != requestStale || !strings.Contains(got.StaleReason,
		"newer review") {
		t.Fatalf("superseded review request = %#v", got)
	}
	approved := mustEvents(t, root, EventQuery{Kinds: []string{eventReviewRecorded}}).Events[1]
	creation.Target.Event, creation.Digest = approved.ID, mustChangeReview(t, root, ReviewSelection{}).Digest
	if _, err := CreateRequest(creation); err == nil || !strings.Contains(err.Error(),
		"not a changes-requested review") {
		t.Fatalf("approved review target = %v", err)
	}
}

func TestRequestFilesAndClaimsAreValidated(t *testing.T) {
	root := threeEntryPlan(t)
	writeFixture(t, root, "openspec/changes/other/proposal.md", "## Why\n\nOther.\n")
	request := createScenarioRequest(t, root)
	path := "openspec/changes/example/requests/" + request.ID + ".json"
	content := readTestFile(t, root, path)
	for name, body := range map[string]string{
		"broken.json":  "{",
		"kind.json":    strings.Replace(content, `"implement"`, `"approve"`, 1),
		"renamed.json": content,
	} {
		writeFixture(t, root, "openspec/changes/example/requests/"+name, body)
	}
	writeFixture(t, root, "openspec/changes/archive/2026-10-01-old/requests/"+request.ID+".json", content)
	list := ListRequests(root, "", nil)
	if len(list.Requests) != 2 || len(list.Problems) != 3 {
		t.Fatalf("requests = %#v, problems = %#v", list.Requests, list.Problems)
	}
	archived := list.Requests[1]
	if archived.State != requestStale || archived.StaleReason != "the change was archived" || archived.DigestCurrent {
		t.Fatalf("archived request = %#v", archived)
	}
	if only := ListRequests(root, "other", nil); len(only.Requests) != 0 {
		t.Fatalf("another change's requests = %#v", only.Requests)
	}
	code, _, stderr := runCommand(t, "requests", "--root", root)
	if code != 0 || !strings.Contains(stderr, "warning: openspec/changes/example/requests/broken.json") {
		t.Fatalf("text warnings: %d %s", code, stderr)
	}
	if _, err := claimAs(root, request.ID, "claude-code"); err != nil {
		t.Fatal(err)
	}
	writeEventFixture(t, root, "example", EventV1{
		Kind: eventRequestClaimed, Actor: EventActor{Via: "cli", Name: "codex"},
		Data: EventData{Request: request.ID},
	}, "2099-01-01T00:00:00.000Z")
	list = ListRequests(root, "example", nil)
	if list.Requests[0].Claimant.Name != "claude-code" || list.Problems[0].Code != "REQUEST_CLAIM_LOST" {
		t.Fatalf("lost claim = %#v", list)
	}
}

func TestAnswersNeedAComposableChange(t *testing.T) {
	root := threeEntryPlan(t)
	plan, err := CreateRequest(RequestCreation{
		Root: root, Change: "example", Phase: reviewPhasePlan, Kind: requestPlan, Target: RequestTarget{Kind: "change"},
		Note: "Plan it", Digest: planDigest(t, root), Requester: ada,
	})
	if err != nil {
		t.Fatal(err)
	}
	scenario := createScenarioRequest(t, root)
	for _, id := range []string{plan.ID, scenario.ID} {
		if _, err := claimAs(root, id, "claude-code"); err != nil {
			t.Fatal(err)
		}
	}
	writeFixture(t, root, "stele.config.json", `{"schemaVersion":1,"adapter":"nothing"}`)
	if got := listedRequest(t, root, scenario.ID); got.State != requestClaimed || got.DigestCurrent {
		t.Fatalf("claimed request of a broken change = %#v", got)
	}
	for _, action := range []RequestAction{
		{Request: plan.ID, State: requestDone, Summary: "Planned"},
		{Request: scenario.ID, State: requestDone, Summary: "Done", Evidence: []string{evidenceScenarioID + ".unit"}},
	} {
		action.Root, action.Actor = root, EventActor{Name: "claude-code"}
		if _, err := AnswerRequest(action); err == nil {
			t.Errorf("answer of %s with a broken configuration was accepted", action.Request)
		}
	}
	open := RequestV1{Kind: requestImplement, Target: RequestTarget{Kind: "change"}}
	if reason := requestStaleReason(open, false, nil, nil); !strings.Contains(reason, "cannot be composed") {
		t.Fatalf("stale reason = %q", reason)
	}
}

func TestAPlanRequestNeedsAPlanThatIsNotApproved(t *testing.T) {
	root := threeEntryPlan(t)
	approveExample(t, root, nil)
	_, err := CreateRequest(RequestCreation{
		Root: root, Change: "example", Phase: reviewPhasePlan, Kind: requestPlan, Target: RequestTarget{Kind: "change"},
		Note: "Plan it", Digest: planDigest(t, root), Requester: ada,
	})
	var unresolved *RequestTargetError
	if !errors.As(err, &unresolved) || !strings.Contains(err.Error(), "already approved") {
		t.Fatalf("plan request for an approved plan = %v", err)
	}
}
