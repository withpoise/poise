package stele

import (
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
)

var ada = EventActor{Via: "local-review", Name: "Ada"}

// implementationAttention is the first attention item of the example
// change's implementation review, with its digest.
func implementationAttention(t *testing.T, root string) (ReviewAttentionItem, string) {
	t.Helper()
	snapshot := wholeReview(t, root, reviewPhaseImplementation)
	if len(snapshot.Attention) == 0 {
		t.Fatal("the fixture's implementation review has no attention item")
	}
	return snapshot.Attention[0], snapshot.Digest
}

// createScenarioRequest asks an agent to implement a scenario of example.
func createScenarioRequest(t *testing.T, root string) ListedRequest {
	t.Helper()
	request, err := CreateRequest(RequestCreation{
		Root: root, Change: "example", Phase: reviewPhasePlan, Kind: requestImplement,
		Target: RequestTarget{Kind: "scenario", ID: evidenceScenarioID}, Note: "Implement the stored value",
		Digest: planDigest(t, root), Requester: ada,
	})
	if err != nil {
		t.Fatal(err)
	}
	return request
}

func listedRequest(t *testing.T, root, id string) ListedRequest {
	t.Helper()
	list := ListRequests(root, "", nil)
	index := slices.IndexFunc(list.Requests, func(request ListedRequest) bool { return request.ID == id })
	if index < 0 {
		t.Fatalf("no request %s in %#v", id, list)
	}
	return list.Requests[index]
}

func claimAs(root, id, name string) (ListedRequest, error) {
	return ClaimRequest(RequestAction{Root: root, Request: id, Actor: EventActor{Via: "cli", Name: name}})
}

// @verifies scn.agentrequests.5ff8e9bb77ed.unit
func TestAPersonAsksAnAgentToFixAnAttentionItem(t *testing.T) {
	root := advisoryFixture(t)
	item, digest := implementationAttention(t, root)
	handler := advisoryWorkspaceHandler(t, root)
	body := `{"change":"example","phase":"implementation","kind":"fix-attention","target":{"kind":"attention",` +
		`"code":"` + item.Code + `","subject":` + mustJSON(t, item.Target) + `},"note":` +
		`"The hold test fails when the last copy is on loan","digest":"` + digest + `","reviewer":"Ada"}`
	response := hostRecorderRequest(handler, http.MethodPost, "api/requests", body)
	var created ListedRequest
	if response.Code != http.StatusOK || !decodeJSONString(response.Body.String(), &created) ||
		created.State != requestOpen || created.Requester != ada || created.Digest != digest ||
		created.Target.Code != item.Code || *created.Target.Subject != item.Target {
		t.Fatalf("create: %d %s", response.Code, response.Body.String())
	}
	if !fileExists(filepath.Join(root, "openspec/changes/example/requests", created.ID+".json")) {
		t.Fatal("the request file is missing")
	}
	feed := mustEvents(t, root, EventQuery{Kinds: []string{eventRequestCreated}})
	if len(feed.Events) != 1 || feed.Events[0].Data.Request != created.ID || feed.Events[0].At != created.CreatedAt {
		t.Fatalf("created event = %#v", feed.Events)
	}
	listed := hostRecorderRequest(handler, http.MethodGet, "api/requests?change=example&state=open", "")
	var list RequestList
	if listed.Code != http.StatusOK || !decodeJSONString(listed.Body.String(), &list) || len(list.Requests) != 1 ||
		!list.Requests[0].DigestCurrent {
		t.Fatalf("list: %d %s", listed.Code, listed.Body.String())
	}
	if routes := sessionRoutes(t, handler); !slices.Contains(routes, "api/requests") ||
		!slices.Contains(routes, "api/requests/withdraw") || !slices.Contains(routes, "api/events") {
		t.Fatalf("session routes = %v", routes)
	}
}

// @verifies scn.agentrequests.787641610ac1.unit
func TestARequestThePersonDidNotSeeIsRefused(t *testing.T) {
	root := threeEntryPlan(t)
	stale := RequestCreation{
		Root: root, Change: "example", Phase: reviewPhasePlan, Kind: requestImplement,
		Target: RequestTarget{Kind: "change"}, Note: "Implement it", Digest: "sha256:" + strings.Repeat("0", 64),
		Requester: ada,
	}
	_, err := CreateRequest(stale)
	var conflict *ReviewConflict
	if !errors.As(err, &conflict) || conflict.CurrentDigest != planDigest(t, root) {
		t.Fatalf("stale request = %v", err)
	}
	unknown := stale
	unknown.Digest, unknown.Target = planDigest(t, root), RequestTarget{Kind: "scenario", ID: "scn.demo.000000000000"}
	_, err = CreateRequest(unknown)
	var unresolved *RequestTargetError
	if !errors.As(err, &unresolved) || !strings.Contains(err.Error(), "scn.demo.000000000000") {
		t.Fatalf("unknown target = %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "openspec/changes/example/requests")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("a refused request wrote files: %v", err)
	}
}

// @verifies scn.agentrequests.b249dc4790f8.unit
func TestARequestFollowsItsStates(t *testing.T) {
	root := threeEntryPlan(t)
	request := createScenarioRequest(t, root)
	if listedRequest(t, root, request.ID).State != requestOpen {
		t.Fatal("a new request is not open")
	}
	claimed, err := claimAs(root, request.ID, "claude-code")
	if err != nil || claimed.State != requestClaimed || claimed.Claimant.Name != "claude-code" {
		t.Fatalf("claim = %#v, %v", claimed, err)
	}
	answered, err := AnswerRequest(RequestAction{
		Root: root, Request: request.ID, Actor: EventActor{Via: "cli", Name: "claude-code"}, State: requestBlocked,
		Summary: "The catalogue service is not reachable",
	})
	if err != nil || answered.State != requestBlocked ||
		answered.Answer.Summary != "The catalogue service is not reachable" {
		t.Fatalf("answer = %#v, %v", answered, err)
	}
}

// @verifies scn.agentrequests.1f3186bd49c7.unit
func TestARequestTurnsStaleWhenItsTargetIsGone(t *testing.T) {
	root := threeEntryPlan(t)
	open := createScenarioRequest(t, root)
	claimed := createScenarioRequest(t, root)
	if _, err := claimAs(root, claimed.ID, "claude-code"); err != nil {
		t.Fatal(err)
	}
	spec := "openspec/changes/example/specs/demo/spec.md"
	writeFixture(t, root, spec, strings.ReplaceAll(readTestFile(t, root, spec), evidenceScenarioID,
		"scn.demo.111111111111"))
	if got := listedRequest(t, root, open.ID); got.State != requestStale || !strings.Contains(got.StaleReason,
		evidenceScenarioID) {
		t.Fatalf("open request = %#v", got)
	}
	if got := listedRequest(t, root, claimed.ID); got.State != requestClaimed {
		t.Fatalf("claimed request = %#v", got)
	}
	if _, err := claimAs(root, open.ID, "codex"); err == nil || !strings.Contains(err.Error(), "stale") {
		t.Fatalf("claiming a stale request = %v", err)
	}
}

// @verifies scn.agentrequests.e55fe845c0cc.unit
func TestOnlyOneOfTwoAgentsClaimsARequest(t *testing.T) {
	root := threeEntryPlan(t)
	request := createScenarioRequest(t, root)
	var wait sync.WaitGroup
	errs := make([]error, 2)
	for index, name := range []string{"claude-code", "codex"} {
		wait.Add(1)
		go func() {
			defer wait.Done()
			_, errs[index] = claimAs(root, request.ID, name)
		}()
	}
	wait.Wait()
	feed := mustEvents(t, root, EventQuery{Kinds: []string{eventRequestClaimed}})
	if len(feed.Events) != 1 || (errs[0] == nil) == (errs[1] == nil) {
		t.Fatalf("claims = %v, events = %#v", errs, feed.Events)
	}
	winner := feed.Events[0].Actor.Name
	refused := errs[slices.IndexFunc(errs, func(err error) bool { return err != nil })]
	var claimed *RequestRefusedError
	if !errors.As(refused, &claimed) || !strings.Contains(refused.Error(), "claimed by "+winner) {
		t.Fatalf("refusal = %v", refused)
	}
}

// @verifies scn.agentrequests.cb44fe303a79.unit
func TestAClaimantAnswersWithCommitsAndEvidence(t *testing.T) {
	root := threeEntryPlan(t)
	request := createScenarioRequest(t, root)
	if _, err := claimAs(root, request.ID, "claude-code"); err != nil {
		t.Fatal(err)
	}
	commit := strings.Repeat("a1", 20)
	answered, err := AnswerRequest(RequestAction{
		Root: root, Request: request.ID, Actor: EventActor{Via: "cli", Name: "claude-code"}, State: requestDone,
		Summary: "Stored values are returned", Commits: []string{commit},
		Evidence: []string{evidenceScenarioID + ".unit"},
	})
	if err != nil || answered.State != requestDone || !slices.Equal(answered.Answer.Commits, []string{commit}) ||
		!slices.Equal(answered.Answer.Evidence, []string{evidenceScenarioID + ".unit"}) {
		t.Fatalf("answer = %#v, %v", answered, err)
	}
	feed := mustEvents(t, root, EventQuery{Kinds: []string{eventRequestAnswered}})
	if len(feed.Events) != 1 || feed.Events[0].Data.State != requestDone {
		t.Fatalf("answered event = %#v", feed.Events)
	}
}

// @verifies scn.agentrequests.e78978099a95.unit
func TestAnAnswerFromSomeoneElseIsRefused(t *testing.T) {
	root := threeEntryPlan(t)
	request := createScenarioRequest(t, root)
	if _, err := claimAs(root, request.ID, "claude-code"); err != nil {
		t.Fatal(err)
	}
	for name, action := range map[string]RequestAction{
		"another agent": {Actor: EventActor{Name: "codex"}, State: requestDone, Summary: "Done"},
		"unknown evidence": {
			Actor: EventActor{Name: "claude-code"}, State: requestDone, Summary: "Done",
			Evidence: []string{"scn.demo.000000000000.unit"},
		},
	} {
		action.Root, action.Request = root, request.ID
		if _, err := AnswerRequest(action); err == nil {
			t.Fatalf("%s: answer accepted", name)
		}
	}
	if feed := mustEvents(t, root, EventQuery{Kinds: []string{eventRequestAnswered}}); len(feed.Events) != 0 {
		t.Fatalf("answered events = %#v", feed.Events)
	}
}

func TestRequestOperationsValidateTheirInput(t *testing.T) {
	root := threeEntryPlan(t)
	request := createScenarioRequest(t, root)
	base := RequestCreation{
		Root: root, Change: "example", Phase: reviewPhasePlan, Kind: requestImplement,
		Target: RequestTarget{Kind: "change"}, Note: "Implement it", Digest: planDigest(t, root), Requester: ada,
	}
	for name, change := range map[string]func(*RequestCreation){
		"kind":      func(creation *RequestCreation) { creation.Kind = "approve" },
		"phase":     func(creation *RequestCreation) { creation.Phase = "review" },
		"requester": func(creation *RequestCreation) { creation.Requester.Name = " " },
		"note":      func(creation *RequestCreation) { creation.Note = "bell\a" },
		"empty":     func(creation *RequestCreation) { creation.Note = strings.Repeat("x", requestNoteLimit+1) },
		"change":    func(creation *RequestCreation) { creation.Change = "missing" },
		"target":    func(creation *RequestCreation) { creation.Target = RequestTarget{Kind: "attention"} },
		"review": func(creation *RequestCreation) {
			creation.Kind, creation.Target = requestAddressReview, RequestTarget{Kind: "review", Event: "x"}
		},
		"plan": func(creation *RequestCreation) {
			creation.Kind, creation.Target = requestFixAttention, RequestTarget{
				Kind: "attention", Code: "X",
				Subject: &ReviewTarget{Kind: "scenario"},
			}
		},
	} {
		creation := base
		change(&creation)
		if _, err := CreateRequest(creation); err == nil {
			t.Errorf("%s: request created", name)
		}
	}
	for name, action := range map[string]RequestAction{
		"unknown request": {Request: "nope", Actor: ada},
		"no actor":        {Request: request.ID},
		"answer state":    {Request: request.ID, Actor: ada, State: "finished", Summary: "x"},
		"answer summary":  {Request: request.ID, Actor: ada, State: requestDone},
		"answer commit": {
			Request: request.ID, Actor: ada, State: requestDone, Summary: "x",
			Commits: []string{"abc"},
		},
		"not claimed": {Request: request.ID, Actor: ada, State: requestDone, Summary: "x"},
	} {
		action.Root = root
		operation := ClaimRequest
		if strings.HasPrefix(name, "answer") || name == "not claimed" {
			operation = AnswerRequest
		}
		if _, err := operation(action); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if _, err := claimAs(root, request.ID, "claude-code"); err != nil {
		t.Fatal(err)
	}
	if _, err := claimAs(root, request.ID, "claude-code"); err == nil || !strings.Contains(err.Error(),
		"already claimed") {
		t.Fatalf("second claim = %v", err)
	}
	if _, err := AnswerRequest(RequestAction{
		Root: root, Request: request.ID, Actor: EventActor{Name: "claude-code"},
		State: requestDeclined, Summary: "Not mine",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := claimAs(root, request.ID, "codex"); err == nil || !strings.Contains(err.Error(), "is declined") {
		t.Fatalf("claim after the answer = %v", err)
	}
}

// @verifies scn.agentrequests.ae45d4ff0239.unit
func TestTheRequesterWithdrawsAClaimedRequest(t *testing.T) {
	root := threeEntryPlan(t)
	request := createScenarioRequest(t, root)
	if _, err := claimAs(root, request.ID, "claude-code"); err != nil {
		t.Fatal(err)
	}
	withdrawn, err := WithdrawRequest(RequestAction{Root: root, Request: request.ID, Actor: ada})
	if err != nil || withdrawn.State != requestWithdrawn {
		t.Fatalf("withdraw = %#v, %v", withdrawn, err)
	}
	if _, err := AnswerRequest(RequestAction{
		Root: root, Request: request.ID, Actor: EventActor{Name: "claude-code"},
		State: requestDone, Summary: "Done",
	}); err == nil {
		t.Fatal("an answer to a withdrawn request was accepted")
	}
	if claimedRequestOf(root, "example") != "" {
		t.Fatal("a withdrawn request still counts as claimed")
	}
	feed := mustEvents(t, root, EventQuery{Kinds: []string{eventRequestWithdrawn, eventRequestAnswered}})
	if len(feed.Events) != 1 || feed.Events[0].Kind != eventRequestWithdrawn {
		t.Fatalf("events = %#v", feed.Events)
	}
}

// @verifies scn.agentrequests.2b4ba6d867c9.unit
func TestAWithdrawalBySomeoneElseIsRefused(t *testing.T) {
	root := threeEntryPlan(t)
	open := createScenarioRequest(t, root)
	if _, err := WithdrawRequest(RequestAction{
		Root: root, Request: open.ID,
		Actor: EventActor{Name: "Grace"},
	}); err == nil {
		t.Fatal("another reviewer withdrew the request")
	}
	done := createScenarioRequest(t, root)
	if _, err := claimAs(root, done.ID, "claude-code"); err != nil {
		t.Fatal(err)
	}
	if _, err := AnswerRequest(RequestAction{
		Root: root, Request: done.ID, Actor: EventActor{Name: "claude-code"},
		State: requestDone, Summary: "Done",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := WithdrawRequest(RequestAction{Root: root, Request: done.ID, Actor: ada}); err == nil {
		t.Fatal("a done request was withdrawn")
	}
	if feed := mustEvents(t, root, EventQuery{Kinds: []string{eventRequestWithdrawn}}); len(feed.Events) != 0 {
		t.Fatalf("withdrawn events = %#v", feed.Events)
	}
	remote, err := CreateRequest(RequestCreation{
		Root: root, Change: "example", Phase: reviewPhasePlan, Kind: requestImplement,
		Target: RequestTarget{Kind: "change"}, Note: "Implement it", Digest: planDigest(t, root),
		Requester: EventActor{Via: remoteReviewVia, Name: "Ada", Login: "ada@example.com"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := WithdrawRequest(RequestAction{
		Root: root, Request: remote.ID,
		Actor: EventActor{Via: remoteReviewVia, Name: "Ada", Login: "other@example.com"},
	}); err == nil {
		t.Fatal("another tailnet login withdrew the request")
	}
}

// @verifies scn.agentrequests.71defde4b418.unit
func TestAnAgentApprovalIsRefusedWhileARequestIsClaimed(t *testing.T) {
	root := threeEntryPlan(t)
	request := createScenarioRequest(t, root)
	if _, err := claimAs(root, request.ID, "claude-code"); err != nil {
		t.Fatal(err)
	}
	plan := readTestFile(t, root, "openspec/changes/example/linkage-plan.json")
	before := mustEvents(t, root, EventQuery{})
	withTerminal(t, false, "")
	code, _, stderr := runCommand(t, "approve", "--root", root, "--change", "example", "--confirmed-in-chat",
		"--expect-digest", planDigest(t, root))
	if code != 2 || !strings.Contains(stderr, "request "+request.ID) {
		t.Fatalf("agent approval: %d %s", code, stderr)
	}
	if readTestFile(t, root, "openspec/changes/example/linkage-plan.json") != plan ||
		fileExists(filepath.Join(root, changeLogPath)) || len(mustEvents(t, root,
		EventQuery{}).Events) != len(before.Events) {
		t.Fatal("the refused approval changed the plan, the log, or the events")
	}
	if _, err := ApprovePlanEntries(PlanApprovalRequest{
		Root: root, Review: planReviewRequest, AllShown: true, Approver: "Ada", Via: viaUI, Agent: true,
		ExpectedDigest: planDigest(t, root),
	}); err == nil || !strings.Contains(err.Error(), "claimed") {
		t.Fatalf("MCP approval = %v", err)
	}
	if response := hostRecorderRequest(advisoryWorkspaceHandler(t, root), http.MethodPost, "api/approve",
		examplePlanApprovalBody(t, root, "")); response.Code != http.StatusOK {
		t.Fatalf("browser approval: %d %s", response.Code, response.Body.String())
	}
}

// @verifies scn.agentrequests.85081fad4525.unit
func TestAPlanRequestEndsAtAwaitingApproval(t *testing.T) {
	root := evidenceFixture(t)
	writeEvidencePlan(t, root, map[string][]EvidenceEntry{
		evidenceScenarioID: {entry(evidenceScenarioID, "unit", "Pure logic.")},
	})
	request, err := CreateRequest(RequestCreation{
		Root: root, Change: "example", Phase: reviewPhasePlan, Kind: requestPlan, Target: RequestTarget{Kind: "change"},
		Note: "Plan the loan rules", Digest: planDigest(t, root), Requester: ada,
	})
	if err != nil {
		t.Fatal(err)
	}
	agent := EventActor{Via: "mcp", Name: "claude-code"}
	if _, err := ClaimRequest(RequestAction{Root: root, Request: request.ID, Actor: agent}); err != nil {
		t.Fatal(err)
	}
	done := RequestAction{Root: root, Request: request.ID, Actor: agent, State: requestDone, Summary: "Planned"}
	if _, err := AnswerRequest(done); err == nil || !strings.Contains(err.Error(), "does not await approval") {
		t.Fatalf("answer with an unplanned scenario = %v", err)
	}
	writeEvidencePlan(t, root, map[string][]EvidenceEntry{
		evidenceScenarioID: {entry(evidenceScenarioID, "unit", "Pure logic.")},
		otherScenarioID:    {entry(otherScenarioID, "unit", "Pure logic.")},
	})
	answered, err := AnswerRequest(done)
	if err != nil || answered.State != requestDone {
		t.Fatalf("answer at awaiting approval = %#v, %v", answered, err)
	}
	if snapshot := wholeReview(t, root, reviewPhasePlan); snapshot.Status.PlanApproval == "approved" ||
		fileExists(filepath.Join(root, changeLogPath)) {
		t.Fatalf("the plan request approved something: %#v", snapshot.Status)
	}
}

// @verifies scn.agentrequests.534c1b9aa143.unit
func TestAStartApprovalOpensOneImplementRequest(t *testing.T) {
	root := threeEntryPlan(t)
	start := true
	if _, err := ApprovePlanEntries(PlanApprovalRequest{
		Root: root, Review: planReviewRequest, EvidenceIDs: []string{evidenceScenarioID + ".unit"}, Approver: "Ada",
		Via: viaUI, ExpectedDigest: planDigest(t, root), StartImplementation: &start,
	}); err != nil {
		t.Fatal(err)
	}
	approveExample(t, root, nil)
	list := ListRequests(root, "example", []string{requestOpen})
	feed := mustEvents(t, root, EventQuery{})
	if len(list.Requests) != 1 || list.Requests[0].Kind != requestImplement ||
		list.Requests[0].Target.Kind != "change" ||
		list.Requests[0].Requester != (EventActor{Via: viaUI, Name: "Ada"}) ||
		!slices.Equal(eventKindsOf(feed)[:2], []string{
			eventPlanApproved + " example", eventRequestCreated + " example",
		}) {
		t.Fatalf("requests = %#v, events = %v", list.Requests, eventKindsOf(feed))
	}
}
