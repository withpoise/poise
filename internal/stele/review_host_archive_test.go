package stele

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// archiveHostHandler is a scoped host of one change of a project on disk.
func archiveHostHandler(t *testing.T, root, change string) http.Handler {
	t.Helper()
	backend, err := newDiskMCPReviewBackend(root)
	if err != nil {
		t.Fatal(err)
	}
	return newReviewHostHandler(reviewHostConfig{
		backend: backend, scope: ReviewScope{Kind: "change", ID: change},
		renderer: fullReviewRenderer(fakeRendererFiles()),
	}, "http://127.0.0.1:43210", "secret")
}

// hostErrorOf reads the error body of a host response.
func hostErrorOf(t *testing.T, body []byte) (string, map[string]json.RawMessage) {
	t.Helper()
	var value map[string]json.RawMessage
	var failure struct{ Code, Message string }
	if err := json.Unmarshal(body, &value); err != nil || json.Unmarshal(value["error"], &failure) != nil ||
		failure.Message == "" {
		t.Fatalf("error body = %s", body)
	}
	return failure.Code, value
}

// @verifies scn.reviewhost.0a3f784b8ed7.unit
func TestHostServesArchiveEligibility(t *testing.T) {
	stubArchiveOpenSpec(t)
	root, _ := archiveFixture(t)
	response := hostRecorderRequest(archiveHostHandler(t, root, "example"), http.MethodGet,
		"api/archive?change=example", "")
	_, stdout, _ := runCommand(t, "archive", "--root", root, "--change", "example", "--dry-run", "--json")
	if response.Code != http.StatusOK || response.Body.String() != stdout ||
		response.Header().Get("Content-Type") != "application/json; charset=utf-8" ||
		response.Header().Get("Content-Security-Policy") == "" {
		t.Fatalf("status %d body %s, want %s", response.Code, response.Body.String(), stdout)
	}
}

// @verifies scn.reviewhost.204b5c8bcf38.integration
func TestHostArchivesAtTheDisplayedDigest(t *testing.T) {
	root, digest := configuredArchiveFixture(t, humanOnlyConfig)
	linkBundledOpenSpec(t, root)
	response := hostRecorderRequest(archiveHostHandler(t, root, "example"), http.MethodPost, "api/archive",
		`{"change":"example","digest":"`+digest+`","reviewer":"Ada"}`)
	var result ArchiveResult
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil || response.Code != http.StatusOK {
		t.Fatalf("status %d body %s", response.Code, response.Body.String())
	}
	if !result.Archived || !strings.HasSuffix(result.ArchiveDir, "-example") ||
		result.Actor != (ArchiveActor{Reviewer: "Ada", Via: localReviewVia}) ||
		!fileExists(filepath.Join(root, filepath.FromSlash(result.ArchiveDir), archivedByFile)) {
		t.Fatalf("result = %#v", result)
	}
}

// @verifies scn.reviewhost.abc536c411ba.unit
func TestHostRefusesAStaleBlockedOrUnservedArchive(t *testing.T) {
	stubArchiveOpenSpec(t)
	root, digest := archiveFixture(t)
	handler := archiveHostHandler(t, root, "example")
	before := projectFiles(t, root)
	response := hostRecorderRequest(handler, http.MethodPost, "api/archive",
		`{"change":"example","digest":"sha256:old"}`)
	code, body := hostErrorOf(t, response.Body.Bytes())
	if response.Code != http.StatusConflict || code != "stale" || string(body["currentDigest"]) != `"`+digest+`"` {
		t.Fatalf("stale: %d %s", response.Code, response.Body.String())
	}
	if err := os.Remove(filepath.Join(root, defaultReviewRecordPath)); err != nil {
		t.Fatal(err)
	}
	delete(before, defaultReviewRecordPath)
	response = hostRecorderRequest(handler, http.MethodPost, "api/archive",
		`{"change":"example","digest":"`+digest+`"}`)
	code, body = hostErrorOf(t, response.Body.Bytes())
	if response.Code != http.StatusUnprocessableEntity || code != "blocked" ||
		!strings.Contains(string(body["blockers"]), "REVIEW_MISSING") {
		t.Fatalf("blocked: %d %s", response.Code, response.Body.String())
	}
	for _, request := range []struct{ method, path, body, code string }{
		{http.MethodGet, "api/archive?change=other", "", "unavailable"},
		{http.MethodPost, "api/archive", `{"change":"other","digest":"d"}`, "unavailable"},
		{http.MethodPost, "api/archive", `{"change":"example","unknown":1}`, "bad_request"},
		{http.MethodDelete, "api/archive", "", "bad_request"},
	} {
		response := hostRecorderRequest(handler, request.method, request.path, request.body)
		if code, _ := hostErrorOf(t, response.Body.Bytes()); code != request.code {
			t.Fatalf("%s %s: %d %s", request.method, request.path, response.Code, response.Body.String())
		}
	}
	if !mapsEqual(before, projectFiles(t, root)) {
		t.Fatal("a refused archive changed files")
	}
	unrooted := newReviewHostHandler(reviewHostConfig{
		backend: &fakeMCPBackend{snapshot: fakeSnapshot()}, scope: fakeSnapshot().Scope,
		renderer: fullReviewRenderer(fakeRendererFiles()),
	}, "http://127.0.0.1:43210", "secret")
	if response := hostRecorderRequest(unrooted, http.MethodGet, "api/archive?change=x", ""); response.Code !=
		http.StatusNotFound {
		t.Fatalf("unrooted host: %d", response.Code)
	}
	writeFixture(t, root, "stele.config.json", "{")
	for _, method := range []string{http.MethodGet, http.MethodPost} {
		response := hostRecorderRequest(handler, method, "api/archive?change=example",
			`{"change":"example","digest":"d"}`)
		if code, _ := hostErrorOf(t, response.Body.Bytes()); code != "bad_request" {
			t.Fatalf("%s broken change: %d %s", method, response.Code, response.Body.String())
		}
	}
}

// uiApproveBody is an api/ui-approve body for the checkout UI fixture.
func uiApproveBody(uiID, digest string) string {
	return `{"change":"checkout","phase":"plan","uiId":"` + uiID + `","digest":"` + digest + `","reviewer":"Ada"}`
}

func planUIDigest(t *testing.T, root string) string {
	t.Helper()
	report, model := uiContext(t, root)
	scope, err := reviewVerificationScope(root, diskFiles{}, ReviewScope{Kind: "change", ID: "checkout"})
	if err != nil {
		t.Fatal(err)
	}
	return composeUIReview(report, model, scope, reviewPhasePlan, uiReviewSelection{}).Digest
}

// @verifies scn.reviewhost.652417e256b6.unit
func TestHostApprovesAUIMapping(t *testing.T) {
	root := uiFixture(t)
	writeCurrentInventory(t, root, inventoryOf(uiFlowScope, "file", flowMembers()))
	stubUIApproval(t)
	linkage := readTestFile(t, root, "openspec/changes/checkout/linkage-plan.json")
	response := hostRecorderRequest(archiveHostHandler(t, root, "checkout"), http.MethodPost, "api/ui-approve",
		uiApproveBody(uiFlowScope, planUIDigest(t, root)))
	var review UiReviewV1
	if err := json.Unmarshal(response.Body.Bytes(), &review); err != nil || response.Code != http.StatusOK ||
		review.Phase != reviewPhasePlan {
		t.Fatalf("status %d body %s", response.Code, response.Body.String())
	}
	var approval *UiApproval
	for _, scope := range readUIPlanFile(t, root).Scopes {
		if scope.ID == uiFlowScope {
			approval = scope.Approval
		}
	}
	if approval == nil || approval.Approver != "Ada" || approval.Via != localReviewVia {
		t.Fatalf("approval = %#v", approval)
	}
	if !fileExists(filepath.Join(root, "openspec/changes/checkout/ui-inventories", uiFlowScope+".json")) ||
		readTestFile(t, root, "openspec/changes/checkout/linkage-plan.json") != linkage ||
		fileExists(filepath.Join(root, defaultReviewRecordPath)) {
		t.Fatal("the UI approval wrote the wrong files")
	}
	for _, item := range verifyUI(t, root, "proposal", nil).Diagnostics {
		if item.Code == "UI_MAPPING_UNAPPROVED" && strings.Contains(item.Message, uiFlowScope) ||
			strings.Contains(item.Message, "field approval") {
			t.Fatalf("verification still reports %s: %s", item.Code, item.Message)
		}
	}
}

// @verifies scn.reviewhost.a04c3e504583.unit
func TestHostRefusesAStaleOrUnknownUIApproval(t *testing.T) {
	root := uiFixture(t)
	writeCurrentInventory(t, root, inventoryOf(uiFlowScope, "file", flowMembers()))
	stubUIApproval(t)
	handler := archiveHostHandler(t, root, "checkout")
	digest := planUIDigest(t, root)
	before := projectFiles(t, root)
	for _, request := range []struct {
		method, body, code string
		status             int
	}{
		{http.MethodPost, uiApproveBody(uiFlowScope, "sha256:old"), "stale", http.StatusConflict},
		{http.MethodPost, uiApproveBody("ui.checkout.unknown", digest), "invalid", http.StatusBadRequest},
		{http.MethodPost, `{"change":"checkout","phase":"plan","digest":"d"}`, "bad_request", http.StatusBadRequest},
		{http.MethodPost, `{"change":"other","phase":"plan","uiId":"x","digest":"d"}`, "unavailable", 404},
		{http.MethodPost, `{"change":"checkout","extra":1}`, "bad_request", http.StatusBadRequest},
		{http.MethodGet, "", "bad_request", http.StatusMethodNotAllowed},
	} {
		response := hostRecorderRequest(handler, request.method, "api/ui-approve", request.body)
		if code, _ := hostErrorOf(t, response.Body.Bytes()); code != request.code || response.Code != request.status {
			t.Fatalf("%s: %d %s", request.body, response.Code, response.Body.String())
		}
	}
	if !mapsEqual(before, projectFiles(t, root)) {
		t.Fatal("a refused UI approval changed files")
	}
	approve := hostRecorderRequest(handler, http.MethodPost, "api/ui-approve", uiApproveBody(uiFlowScope, digest))
	if approve.Code != http.StatusOK {
		t.Fatalf("approve: %d %s", approve.Code, approve.Body.String())
	}
	again := hostRecorderRequest(handler, http.MethodPost, "api/ui-approve",
		uiApproveBody(uiFlowScope, planUIDigest(t, root)))
	if code, _ := hostErrorOf(t, again.Body.Bytes()); code != "invalid" || !strings.Contains(again.Body.String(),
		"already approved") {
		t.Fatalf("already approved: %d %s", again.Code, again.Body.String())
	}
	plain, _ := archiveFixture(t)
	response := hostRecorderRequest(archiveHostHandler(t, plain, "example"), http.MethodPost, "api/ui-approve",
		`{"change":"example","phase":"plan","uiId":"ui.x","digest":"d","reviewer":"Ada"}`)
	if code, _ := hostErrorOf(t, response.Body.Bytes()); code != "unavailable" {
		t.Fatalf("no UI plan: %d %s", response.Code, response.Body.String())
	}
	original := loadHostUIContext
	t.Cleanup(func() { loadHostUIContext = original })
	loadHostUIContext = func(string, verificationScope) (Report, *uiModel, error) {
		return Report{}, nil, errors.New("reload failed")
	}
	fresh := uiFixture(t)
	writeCurrentInventory(t, fresh, inventoryOf(uiFlowScope, "file", flowMembers()))
	response = hostRecorderRequest(archiveHostHandler(t, fresh, "checkout"), http.MethodPost, "api/ui-approve",
		uiApproveBody(uiFlowScope, planUIDigest(t, fresh)))
	if code, _ := hostErrorOf(t, response.Body.Bytes()); code != "bad_request" {
		t.Fatalf("reload failure: %d %s", response.Code, response.Body.String())
	}
	broken := archiveHostHandler(t, fresh, "checkout")
	writeFixture(t, fresh, "stele.config.json", "{")
	response = hostRecorderRequest(broken, http.MethodPost, "api/ui-approve", uiApproveBody(uiFlowScope, digest))
	if code, _ := hostErrorOf(t, response.Body.Bytes()); code != "bad_request" {
		t.Fatalf("invalid configuration: %d %s", response.Code, response.Body.String())
	}
}

func TestWorkspaceHostServesTheArchiveRoutes(t *testing.T) {
	stubArchiveOpenSpec(t)
	root, _ := archiveFixture(t)
	backend, err := newDiskMCPReviewBackend(root)
	if err != nil {
		t.Fatal(err)
	}
	handler := newReviewHostHandler(reviewHostConfig{
		backend: backend, workspace: true, root: backend.root, renderer: fullReviewRenderer(fakeRendererFiles()),
	}, "http://127.0.0.1:43210", "secret")
	_, stdout, _ := runCommand(t, "archive", "--root", root, "--change", "example", "--dry-run", "--json")
	if response := hostRecorderRequest(handler, http.MethodGet, "api/archive?change=example", ""); response.Code !=
		http.StatusOK || response.Body.String() != stdout {
		t.Fatalf("workspace eligibility: %d %s", response.Code, response.Body.String())
	}
	response := hostRecorderRequest(handler, http.MethodGet, "api/archive?change=missing", "")
	if code, _ := hostErrorOf(t, response.Body.Bytes()); code != "unavailable" || response.Code != http.StatusNotFound {
		t.Fatalf("unknown change: %d %s", response.Code, response.Body.String())
	}
	response = hostRecorderRequest(handler, http.MethodPost, "api/ui-approve",
		`{"change":"example","phase":"plan","uiId":"ui.x","digest":"d","reviewer":"Ada"}`)
	if code, _ := hostErrorOf(t, response.Body.Bytes()); code != "unavailable" {
		t.Fatalf("workspace UI approval without a plan: %d %s", response.Code, response.Body.String())
	}
}

func TestRemoteArchiveRequestsActAsTheMappedReviewer(t *testing.T) {
	stubArchiveOpenSpec(t)
	root, digest := archiveFixture(t)
	context := archiveRouteContext{
		root: root, serves: func(string) bool { return true },
		actor: hostActor{Reviewer: "jensvansteen", Login: "jens@github", Via: "remote-review"},
	}
	post := func(body string) *httptest.ResponseRecorder {
		request := httptest.NewRequest(http.MethodPost, "/secret/api/archive", strings.NewReader(body))
		response := httptest.NewRecorder()
		serveArchive(context, response, request)
		return response
	}
	if response := post(`{"change":"example","digest":"` + digest + `","reviewer":"Ada"}`); response.Code !=
		http.StatusForbidden {
		t.Fatalf("another reviewer: %d %s", response.Code, response.Body.String())
	}
	request := httptest.NewRequest(http.MethodPost, "/secret/api/ui-approve",
		strings.NewReader(`{"change":"example","phase":"plan","uiId":"u","digest":"d","reviewer":"Ada"}`))
	response := httptest.NewRecorder()
	serveUIApprove(context, response, request)
	if response.Code != http.StatusForbidden {
		t.Fatalf("another UI reviewer: %d %s", response.Code, response.Body.String())
	}
	runArchiveOpenSpec = movingArchive(func(string) error { return nil })
	response = post(`{"change":"example","digest":"` + digest + `"}`)
	var result ArchiveResult
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil || result.Actor != (ArchiveActor{
		Reviewer: "jensvansteen", Via: "remote-review", Login: "jens@github",
	}) {
		t.Fatalf("remote archive: %d %s", response.Code, response.Body.String())
	}
}

func TestRemoteUIApprovalRecordsTheMappedReviewer(t *testing.T) {
	root := uiFixture(t)
	writeCurrentInventory(t, root, inventoryOf(uiFlowScope, "file", flowMembers()))
	stubUIApproval(t)
	context := archiveRouteContext{
		root: root, serves: func(string) bool { return true },
		actor: hostActor{Reviewer: "jensvansteen", Login: "jens@github", Via: remoteReviewVia},
	}
	request := httptest.NewRequest(http.MethodPost, "/secret/api/ui-approve", strings.NewReader(
		`{"change":"checkout","phase":"plan","uiId":"`+uiFlowScope+`","digest":"`+planUIDigest(t, root)+`"}`))
	response := httptest.NewRecorder()
	serveUIApprove(context, response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("remote UI approval: %d %s", response.Code, response.Body.String())
	}
	for _, scope := range readUIPlanFile(t, root).Scopes {
		if scope.ID == uiFlowScope && (scope.Approval == nil || scope.Approval.Approver != "jensvansteen" ||
			scope.Approval.Via != remoteReviewVia || scope.Approval.Login != "jens@github") {
			t.Fatalf("approval = %#v", scope.Approval)
		}
	}
}

// @verifies scn.uiverification.2ac8baf920b5.unit
func TestHostRecordsAUIMappingDecision(t *testing.T) {
	root := pendingTwoScopeFixture(t)
	stubUIApproval(t)
	digest := planUIDigest(t, root)
	body := `{"change":"checkout","phase":"plan","uiId":"` + uiFlowScope + `","mappings":["` + uiComponentScope +
		`"],"digest":"` + digest + `","reviewer":"Ada"}`
	response := hostRecorderRequest(archiveHostHandler(t, root, "checkout"), http.MethodPost, "api/ui-approve", body)
	if response.Code != http.StatusOK {
		t.Fatalf("status %d body %s", response.Code, response.Body.String())
	}
	log := readUILog(t, root)
	if len(log.Decisions) != 1 {
		t.Fatalf("log = %#v", log)
	}
	decision := log.Decisions[0]
	if decision.Kind != decisionKindUI || decision.Via != localReviewVia || decision.Reviewer != "Ada" ||
		decision.Phase != reviewPhasePlan || decision.ReviewDigest != digest || len(decision.Entries) != 2 ||
		decision.Entries[0].ID != uiFlowScope || decision.Entries[1].ID != uiComponentScope {
		t.Fatalf("decision = %#v", decision)
	}
}
